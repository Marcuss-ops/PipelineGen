package script

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// PostgresClipSemanticReader answers "is this clip about the episode's
// theme?" with the catalog's own text evidence (ticket 10, step 5). Both
// vectors come from the same pinned text channel: the clip's row in
// media_embeddings and the theme embedded through the configured service.
// Nothing is re-probed and no second index is introduced.
type PostgresClipSemanticReader struct {
	db       *sql.DB
	embedder ClipSemanticEmbedder

	mu     sync.Mutex
	fits   map[string]scriptapi.ClipSemanticFit
	themes map[string][]float32
}

// ClipSemanticEmbedder is the narrow embedding seam the reader needs.
type ClipSemanticEmbedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// ClipSemanticEmbedderFunc adapts a function to the seam.
type ClipSemanticEmbedderFunc func(ctx context.Context, text string) ([]float32, error)

func (f ClipSemanticEmbedderFunc) Embed(ctx context.Context, text string) ([]float32, error) {
	return f(ctx, text)
}

// NewPostgresClipSemanticReader builds the reader. A nil db or embedder
// returns nil: the preflight then reports its clips as unmeasured instead of
// pretending the gate ran.
func NewPostgresClipSemanticReader(db *sql.DB, embedder ClipSemanticEmbedder) *PostgresClipSemanticReader {
	if db == nil || embedder == nil {
		return nil
	}
	return &PostgresClipSemanticReader{
		db: db, embedder: embedder,
		fits: make(map[string]scriptapi.ClipSemanticFit), themes: make(map[string][]float32),
	}
}

var _ scriptapi.ClipSemanticReader = (*PostgresClipSemanticReader)(nil)

// Fit returns the cosine similarity between the clip's indexed text embedding
// and the theme embedding, plus any explicit negative topic the theme
// violates. Results are cached by (asset_id, brief_hash), so a retried
// preflight does not pay for the same embedding twice.
func (r *PostgresClipSemanticReader) Fit(ctx context.Context, clipID, theme string) (scriptapi.ClipSemanticFit, error) {
	clipID = strings.TrimSpace(clipID)
	theme = strings.TrimSpace(theme)
	if clipID == "" {
		return scriptapi.ClipSemanticFit{}, fmt.Errorf("clip_semantic: empty clip id")
	}
	if theme == "" {
		return scriptapi.ClipSemanticFit{Reason: "tema vuoto"}, nil
	}
	key := clipID + "\x00" + hashText(theme)
	r.mu.Lock()
	if cached, ok := r.fits[key]; ok {
		r.mu.Unlock()
		return cached, nil
	}
	r.mu.Unlock()

	fit, err := r.measure(ctx, clipID, theme)
	if err != nil {
		return scriptapi.ClipSemanticFit{}, err
	}
	r.mu.Lock()
	if len(r.fits) >= 1024 {
		r.fits = make(map[string]scriptapi.ClipSemanticFit, 128)
	}
	r.fits[key] = fit
	r.mu.Unlock()
	return fit, nil
}

func (r *PostgresClipSemanticReader) measure(ctx context.Context, clipID, theme string) (scriptapi.ClipSemanticFit, error) {
	var name, searchText, metadata string
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(NULLIF(title, ''), name), COALESCE(search_text, ''), COALESCE(metadata_json, '{}')
		FROM media_assets WHERE id = $1`, clipID).Scan(&name, &searchText, &metadata)
	if err == sql.ErrNoRows {
		return scriptapi.ClipSemanticFit{Reason: "asset assente dal catalogo media"}, nil
	}
	if err != nil {
		return scriptapi.ClipSemanticFit{}, fmt.Errorf("clip_semantic: read asset %s: %w", clipID, err)
	}

	fit := scriptapi.ClipSemanticFit{}
	fit.NegativeTopics = matchedNegativeTopics(metadata, theme)
	if strings.TrimSpace(name) == "" && strings.TrimSpace(searchText) == "" {
		fit.Reason = "asset senza titolo né search_text"
		return fit, nil
	}

	clipVector, err := r.clipVector(ctx, clipID)
	if err != nil {
		return scriptapi.ClipSemanticFit{}, err
	}
	if len(clipVector) == 0 {
		fit.Reason = "nessun embedding testo indicizzato (media_embeddings)"
		return fit, nil
	}
	themeVector, err := r.themeVector(ctx, theme)
	if err != nil {
		return scriptapi.ClipSemanticFit{}, err
	}
	if len(themeVector) == 0 {
		fit.Reason = "embedding del tema non disponibile"
		return fit, nil
	}
	similarity, ok := CosineSimilarity(themeVector, clipVector)
	if !ok {
		fit.Reason = fmt.Sprintf("dimensioni embedding incompatibili (%d vs %d)", len(themeVector), len(clipVector))
		return fit, nil
	}
	fit.Measured = true
	fit.Similarity = similarity
	return fit, nil
}

func (r *PostgresClipSemanticReader) clipVector(ctx context.Context, clipID string) ([]float32, error) {
	var literal string
	err := r.db.QueryRowContext(ctx, `
		SELECT embedding::text FROM media_embeddings
		WHERE asset_id = $1 AND embedding_type = 'text'
		ORDER BY created_at DESC LIMIT 1`, clipID).Scan(&literal)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clip_semantic: read embedding %s: %w", clipID, err)
	}
	return ParseVectorLiteral(literal)
}

func (r *PostgresClipSemanticReader) themeVector(ctx context.Context, theme string) ([]float32, error) {
	key := hashText(theme)
	r.mu.Lock()
	if vector, ok := r.themes[key]; ok {
		r.mu.Unlock()
		return vector, nil
	}
	r.mu.Unlock()
	vector, err := r.embedder.Embed(ctx, theme)
	if err != nil {
		return nil, fmt.Errorf("clip_semantic: embed theme: %w", err)
	}
	r.mu.Lock()
	if len(r.themes) >= 256 {
		r.themes = make(map[string][]float32, 32)
	}
	r.themes[key] = vector
	r.mu.Unlock()
	return vector, nil
}

// matchedNegativeTopics reads the clip's explicit constraints from its
// metadata and returns those the theme names. The vocabulary is the catalog's:
// `negative_topics` (array of strings) or the legacy `negative_constraints`.
func matchedNegativeTopics(metadata, theme string) []string {
	var doc map[string]any
	if err := json.Unmarshal([]byte(metadata), &doc); err != nil {
		return nil
	}
	topics := stringList(doc["negative_topics"])
	if len(topics) == 0 {
		topics = stringList(doc["negative_constraints"])
	}
	lowerTheme := strings.ToLower(theme)
	matched := make([]string, 0, len(topics))
	for _, topic := range topics {
		topic = strings.TrimSpace(topic)
		if topic == "" {
			continue
		}
		if strings.Contains(lowerTheme, strings.ToLower(topic)) {
			matched = append(matched, topic)
		}
	}
	return matched
}

func stringList(value any) []string {
	switch typed := value.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return out
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		return []string{typed}
	default:
		return nil
	}
}

// CosineSimilarity compares two vectors of equal length. ok=false means the
// vectors are unusable together, never a zero score.
func CosineSimilarity(a, b []float32) (float64, bool) {
	if len(a) == 0 || len(a) != len(b) {
		return 0, false
	}
	var dot, normA, normB float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}
	if normA == 0 || normB == 0 {
		return 0, false
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB)), true
}

// ParseVectorLiteral decodes pgvector's text form ("[0.1,0.2,...]").
func ParseVectorLiteral(raw string) ([]float32, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "[")
	raw = strings.TrimSuffix(raw, "]")
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]float32, 0, len(parts))
	for _, part := range parts {
		value, err := strconv.ParseFloat(strings.TrimSpace(part), 32)
		if err != nil {
			return nil, fmt.Errorf("parse vector component %q: %w", part, err)
		}
		out = append(out, float32(value))
	}
	return out, nil
}

func hashText(text string) string {
	return digest.SHA256Bytes([]byte(text))[:16]
}
