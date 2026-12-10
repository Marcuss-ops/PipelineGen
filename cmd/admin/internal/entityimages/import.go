// Package entityimages — import.go owns the operator command that fills the
// durable PERSON image catalog from a trusted encyclopedia (a Wikipedia
// article and the Wikimedia Commons files it uses).
//
// Two steps, because identity is not decidable from a file name:
//
//	propose   resolve the article, download the images it uses and write them to
//	          the archive plus a review document. Nothing is catalogued.
//	apply     read the review document and catalogue ONLY the candidates an
//	          operator marked approved, with the manual visual identity review
//	          verdict the catalog already accepts.
//
// The file name is a hint, never a decision: an article about Giovanni Falcone
// also uses a photo of the plaque at his birthplace and the wreck of his escort
// car, and both carry his name. Only a reviewed document may admit them.
package entityimages

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	vidrushwiring "github.com/Marcuss-ops/PipelineGen/internal/app/modules/vidrush"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/cas"
	sqentity "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/entitycatalog"
	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
)

// reviewSchema tags the operator review document.
const reviewSchema = "entity_image_review.v1"

// reviewQualityReason is the catalog verdict for an image an operator has looked
// at. It is the manual counterpart of the visual model verdict and the only
// reason this command ever writes.
const reviewQualityReason = "manual visual identity review confirmed"

// trustedSourceQualityReason is the catalog verdict for a candidate whose
// identity is proven by the encyclopedia source itself (article lead image,
// Commons category membership, Commons "depicts" statement, or a file name
// that states the full name). It is the deterministic counterpart of the
// manual review above and is accepted by IsUsableCandidateQuality.
const trustedSourceQualityReason = "deterministic identity verification confirmed (trusted source)"

// RunEntityImagesImport proposes candidates for a person, or applies a reviewed
// document. See the package comment for why the two steps are separate.
func RunEntityImagesImport(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("entity-images-import", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	entitiesFlag := fs.String("entities", "", "Comma-separated PERSON names (canonical full name)")
	entitiesFile := fs.String("entities-file", "", "File with one PERSON name per line")
	reviewPath := fs.String("review", "", "Review document: created/updated by a proposal run, read by --apply")
	applyReview := fs.Bool("apply", false, "Catalogue the approved candidates of an existing review document")
	trustedSource := fs.Bool("trusted-source", false, "Catalogue only candidates whose identity the source proves (lead image, Commons category/depicts, or a file name stating the full name); no manual pixel review is claimed")
	maxPerEntity := fs.Int("max-per-entity", 3, "Maximum approved images to catalogue per entity")
	maxCandidates := fs.Int("max-candidates", 12, "Maximum candidates to download and propose per entity")
	lang := fs.String("lang", "it", "Wikipedia language edition")
	archiveDir := fs.String("archive-dir", "", "Reviewed image archive root (default ../ops/assets-store/entities)")
	jsonOut := fs.Bool("json", false, "Emit the report as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *maxPerEntity < 1 || *maxCandidates < 1 {
		return fmt.Errorf("entity-images-import: --max-per-entity and --max-candidates must be positive")
	}
	if strings.TrimSpace(*reviewPath) == "" {
		return fmt.Errorf("entity-images-import: --review <path> is required (the document is created when missing, applied when present)")
	}

	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
	set, err := cli.OpenDatabaseSet(cfg, log)
	if err != nil {
		return err
	}
	defer func() { _ = set.Close() }()

	archiveRoot := strings.TrimSpace(*archiveDir)
	if archiveRoot == "" {
		archiveRoot = defaultArchiveRoot()
	}

	doc, err := loadReview(*reviewPath)
	if err != nil {
		return err
	}
	applying := *applyReview
	if applying && doc == nil {
		return fmt.Errorf("entity-images-import: --apply needs an existing review document at %s", *reviewPath)
	}
	if doc == nil {
		doc = &reviewDoc{Schema: reviewSchema, Entities: map[string]reviewEntity{}}
	}
	repo := sqentity.NewSQLiteEntityImageCatalogAdapter(set.Primary.DB)

	var store *cas.Store
	if applying {
		store = vidrushwiring.BuildVidRushCASStore(cfg, log)
		if store == nil {
			return fmt.Errorf("entity-images-import: content-addressed store unavailable (data dir %s)", cfg.Storage.AbsDataDir())
		}
	}

	names, err := resolveEntityNames(*entitiesFlag, *entitiesFile)
	if err != nil {
		return err
	}
	// Applying a document does not need the entity list: the document owns it.
	if applying {
		names = reviewEntityNames(doc)
	}
	if len(names) == 0 {
		return fmt.Errorf("entity-images-import: one of --entities, --entities-file or a non-empty review document is required")
	}

	deps := seedDeps{
		repo:          repo,
		client:        NewSourceClient(nil, *lang),
		store:         store,
		archiveRoot:   archiveRoot,
		maxPerEntity:  *maxPerEntity,
		maxCandidates: *maxCandidates,
		trustedSource: *trustedSource,
	}
	reports := make([]entityReport, 0, len(names))
	for _, name := range names {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if applying {
			reports = append(reports, applyEntity(ctx, deps, doc, name))
			continue
		}
		report, entry := proposeEntity(ctx, deps, name)
		doc.Entities[entryName(report)] = entry
		reports = append(reports, report)
	}

	if !applying {
		doc.Schema = reviewSchema
		if err := writeReview(*reviewPath, doc); err != nil {
			return err
		}
	}

	if *jsonOut {
		encoded, err := json.MarshalIndent(reports, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(encoded))
	} else {
		printReports(reports, applying, *reviewPath)
	}

	if applying {
		failed := 0
		for _, report := range reports {
			if report.Error != "" {
				failed++
			}
		}
		if failed > 0 {
			return fmt.Errorf("entity-images-import: %d of %d entities failed to apply the review", failed, len(reports))
		}
	}
	return nil
}

type seedDeps struct {
	repo          entitycatalog.Repository
	client        *SourceClient
	store         *cas.Store
	archiveRoot   string
	maxPerEntity  int
	maxCandidates int
	// trustedSource selects the deterministic source verdict instead of the
	// manual review verdict, and refuses candidates whose source carries no
	// identity evidence.
	trustedSource bool
}

type entityReport struct {
	Entity            string   `json:"entity"`
	CanonicalEntityID string   `json:"canonical_entity_id"`
	Article           string   `json:"article,omitempty"`
	Mode              string   `json:"mode"`
	Proposed          int      `json:"proposed"`
	Approved          int      `json:"approved"`
	Imported          []string `json:"imported,omitempty"`
	Skipped           []string `json:"skipped,omitempty"`
	Existing          int      `json:"existing_usable"`
	Usable            int      `json:"usable_after"`
	Error             string   `json:"error,omitempty"`
}

func resolveEntityNames(csv, file string) ([]string, error) {
	names := append([]string(nil), cli.SplitCSV(csv)...)
	if path := strings.TrimSpace(file); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("entity-images-import: read %s: %w", path, err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			names = append(names, line)
		}
	}
	seen := make(map[string]struct{}, len(names))
	out := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.Join(strings.Fields(name), " ")
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out, nil
}

// defaultArchiveRoot mirrors the repository's reviewed-asset layout
// (<project>/ops/assets-store/...), resolved from the module directory.
func defaultArchiveRoot() string {
	if info, err := os.Stat(filepath.Join("..", "ops", "assets-store")); err == nil && info.IsDir() {
		return filepath.Join("..", "ops", "assets-store", "entities")
	}
	return filepath.Join("ops", "assets-store", "entities")
}

// proposeEntity downloads the article images into the archive and returns the
// review entry. It never writes to the catalog.
func proposeEntity(ctx context.Context, deps seedDeps, name string) (entityReport, reviewEntity) {
	report := entityReport{Entity: name, Mode: "propose"}
	entry := reviewEntity{Requested: deps.maxPerEntity}
	identity, err := entitycatalog.CanonicalizePersonName(name)
	if err != nil {
		report.Error = err.Error()
		return report, entry
	}
	if identity.Unresolved {
		report.Error = fmt.Sprintf("identity is ambiguous: %s", strings.Join(identity.Candidates, ", "))
		return report, entry
	}
	report.CanonicalEntityID = identity.CanonicalEntityID
	report.Entity = identity.CanonicalName
	entry.CanonicalEntityID = identity.CanonicalEntityID

	existing, err := usableCount(ctx, deps.repo, identity.CanonicalEntityID)
	if err != nil {
		report.Error = err.Error()
		return report, entry
	}
	report.Existing = existing

	article, err := deps.client.Article(ctx, identity.CanonicalName)
	if err != nil {
		report.Error = err.Error()
		return report, entry
	}
	if article.Missing {
		report.Error = fmt.Sprintf("no %s.wikipedia.org article for %q", deps.client.lang, identity.CanonicalName)
		return report, entry
	}
	report.Article = article.Title
	entry.Article = article.Title
	if !textNamesPerson(article.Title, identity.CanonicalName) {
		report.Error = fmt.Sprintf("article %q does not name %q", article.Title, identity.CanonicalName)
		return report, entry
	}

	candidates := orderCandidates(identity.CanonicalName, article.Images, &report)
	for _, candidate := range candidates {
		if len(entry.Candidates) >= deps.maxCandidates {
			break
		}
		proposal := reviewCandidate{
			FileTitle: candidate.FileTitle,
			SourceURL: candidate.SourceURL,
			PageURL:   candidate.PageURL,
			Width:     candidate.Width,
			Height:    candidate.Height,
			Lead:      candidate.Lead,
		}
		proposal.NameMatch, proposal.NameLeading = FileNameStatesPerson(candidate.FileTitle, identity.CanonicalName)
		if archived, sha, ok := reusedArchiveCopy(deps.archiveRoot, identity.CanonicalEntityID, candidate.FileTitle); ok {
			proposal.Archive = &reviewArchive{LocalPath: archived}
			proposal.SHA256 = sha
		} else if body, err := deps.client.Download(ctx, candidate.SourceURL); err != nil {
			report.Skipped = append(report.Skipped, fmt.Sprintf("%s: %v", candidate.SourceURL, err))
			entry.Candidates = append(entry.Candidates, proposal)
			continue
		} else {
			sha := digest.SHA256Bytes(body)
			path, err := writeArchiveCopy(deps.archiveRoot, identity.CanonicalEntityID, len(entry.Candidates)+1, candidate.FileTitle, body)
			if err != nil {
				report.Error = err.Error()
				return report, entry
			}
			proposal.Archive = &reviewArchive{LocalPath: path}
			proposal.SHA256 = sha
		}
		entry.Candidates = append(entry.Candidates, proposal)
	}
	report.Proposed = len(entry.Candidates)
	if report.Proposed == 0 && report.Error == "" {
		report.Error = "no article image passed the trusted-source identity and quality gate"
	}
	return report, entry
}

// applyEntity catalogues exactly the approved candidates of one entity.
func applyEntity(ctx context.Context, deps seedDeps, doc *reviewDoc, name string) entityReport {
	report := entityReport{Entity: name, Mode: "apply"}
	entry, ok := doc.Entities[name]
	if !ok {
		// The document key is the canonical display name; accept a lookup by
		// the surface name the caller used as well.
		for key, candidate := range doc.Entities {
			if strings.EqualFold(strings.TrimSpace(key), strings.TrimSpace(name)) {
				entry, ok = candidate, true
				break
			}
		}
	}
	if !ok {
		report.Error = "entity is not present in the review document"
		return report
	}
	report.Entity = name
	report.CanonicalEntityID = entry.CanonicalEntityID
	report.Article = entry.Article
	if strings.TrimSpace(entry.CanonicalEntityID) == "" {
		report.Error = "review entry has no canonical_entity_id"
		return report
	}

	existing, err := usableCount(ctx, deps.repo, entry.CanonicalEntityID)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	report.Existing = existing

	if err := deps.repo.UpsertEntity(ctx, entitycatalog.Entity{
		CanonicalEntityID: entry.CanonicalEntityID,
		EntityType:        entitycatalog.EntityTypePerson,
		CanonicalName:     name,
	}); err != nil {
		report.Error = err.Error()
		return report
	}

	for _, candidate := range entry.Candidates {
		if !candidate.Approved {
			continue
		}
		if deps.trustedSource && !candidateTrustedBySource(candidate) {
			report.Skipped = append(report.Skipped, fmt.Sprintf("%s: no trusted-source identity evidence", candidate.SourceURL))
			continue
		}
		if len(report.Imported) >= deps.maxPerEntity {
			report.Skipped = append(report.Skipped, fmt.Sprintf("%s: over --max-per-entity, not catalogued", candidate.SourceURL))
			continue
		}
		report.Approved++
		rank := report.Approved
		sha, err := catalogueCandidate(ctx, deps, entry.CanonicalEntityID, candidate, rank)
		if err != nil {
			report.Skipped = append(report.Skipped, fmt.Sprintf("%s: %v", candidate.SourceURL, err))
			continue
		}
		report.Imported = append(report.Imported, fmt.Sprintf("%s %s", sha, candidate.SourceURL))
	}

	usable, err := usableCount(ctx, deps.repo, entry.CanonicalEntityID)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	report.Usable = usable
	status := entitycatalog.RefreshStatusSucceeded
	lastError := ""
	if usable < len(report.Imported)+existing || usable < entry.Requested {
		status = entitycatalog.RefreshStatusFailed
		lastError = fmt.Sprintf("verified pool %d/%d after reviewed import", usable, entry.Requested)
	}
	if err := deps.repo.SetRefreshState(ctx, entry.CanonicalEntityID, status, time.Now().UTC(), lastError); err != nil {
		report.Error = err.Error()
	}
	return report
}

// candidateTrustedBySource reports whether the source itself proves the
// identity: the article lead image, a file name that states the full name, or
// an explicit Commons category/"depicts" provenance recorded by the seeder.
// A plain article illustration is not enough; it may show an award, a jersey
// or a different person.
func candidateTrustedBySource(candidate reviewCandidate) bool {
	return candidate.Lead || candidate.NameMatch || candidate.TrustedSource
}

// catalogueCandidate promotes the reviewed bytes into the CAS and writes the
// candidate with the verdict selected by the caller (manual review or the
// deterministic trusted-source admission). Bytes come from the archive copy
// when the reviewer kept it, so the catalogued bytes are the reviewed bytes.
func catalogueCandidate(ctx context.Context, deps seedDeps, canonicalEntityID string, candidate reviewCandidate, rank int) (string, error) {
	body, err := reviewedBytes(ctx, deps, candidate)
	if err != nil {
		return "", err
	}
	sha := digest.SHA256Bytes(body)
	if candidate.SHA256 != "" && !strings.EqualFold(candidate.SHA256, sha) {
		return "", fmt.Errorf("reviewed bytes hash %s does not match the recorded sha256 %s", sha, candidate.SHA256)
	}
	if err := promoteToCAS(ctx, deps.store, sha, body); err != nil {
		return "", err
	}
	provider := "wikimedia_commons"
	if !strings.Contains(candidate.SourceURL, "/wikipedia/commons/") {
		provider = "wikipedia"
	}
	qualityReason := reviewQualityReason
	if deps.trustedSource {
		qualityReason = trustedSourceQualityReason
	}
	candidateID, err := deps.repo.UpsertCandidate(ctx, entitycatalog.Candidate{
		CanonicalEntityID: canonicalEntityID,
		Provider:          provider,
		Rank:              rank,
		SourceURL:         candidate.SourceURL,
		SourcePageURL:     candidate.PageURL,
		ThumbnailURL:      candidate.SourceURL,
		Width:             candidate.Width,
		Height:            candidate.Height,
		Status:            entitycatalog.CandidateStatusFresh,
		SemanticStatus:    entitycatalog.CandidateSemanticAccepted,
		SemanticScore:     1.0,
		TechnicalScore:    0.9,
		ContentSHA256:     sha,
		VerifierVersion:   entitycatalog.CandidateVerifierVersion,
		QualityReason:     qualityReason,
	})
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	if err := deps.repo.UpsertMaterialization(ctx, entitycatalog.Materialization{
		CandidateID:    candidateID,
		AssetID:        sha,
		ContentSHA256:  sha,
		Status:         entitycatalog.MaterializationStatusMaterialized,
		MaterializedAt: now,
		LastVerifiedAt: now,
	}); err != nil {
		return "", err
	}
	return sha, nil
}

func reviewedBytes(ctx context.Context, deps seedDeps, candidate reviewCandidate) ([]byte, error) {
	if path := candidate.archivePath(); path != "" {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			body, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("read reviewed copy %s: %w", path, err)
			}
			if len(body) > 0 {
				return body, nil
			}
		}
	}
	if strings.TrimSpace(candidate.SourceURL) == "" {
		return nil, fmt.Errorf("no local copy and no source URL")
	}
	return deps.client.Download(ctx, candidate.SourceURL)
}

// orderCandidates keeps the images the catalog can consider and orders them by
// how likely they are to be a portrait of the person: the article's lead image
// first, then file names that state the person, then the largest remaining.
func orderCandidates(canonicalName string, images []ArticleImage, report *entityReport) []ArticleImage {
	type ranked struct {
		image ArticleImage
		rank  int
	}
	var keep []ranked
	seen := make(map[string]struct{}, len(images))
	for _, image := range images {
		// The lead image and the same file resolved through Commons differ only
		// by tracking parameters, and the catalog stores the normalized URL.
		sourceURL := entitycatalog.NormalizeSourceURL(strings.TrimSpace(image.SourceURL))
		if sourceURL == "" {
			continue
		}
		if _, dup := seen[strings.ToLower(sourceURL)]; dup {
			continue
		}
		seen[strings.ToLower(sourceURL)] = struct{}{}
		image.SourceURL = sourceURL

		mime := strings.ToLower(strings.TrimSpace(image.MIME))
		if mime == "" {
			mime = mimeFromURL(sourceURL)
		}
		switch mime {
		case "image/jpeg", "image/png", "image/webp":
		default:
			report.Skipped = append(report.Skipped, fmt.Sprintf("%s: unsupported media type %q", sourceURL, mime))
			continue
		}
		if !entitycatalog.ImageMeetsCatalogMinimum(image.Width, image.Height) {
			report.Skipped = append(report.Skipped, fmt.Sprintf("%s: %dx%d below the catalog minimum (%dpx long side, %d px)",
				sourceURL, image.Width, image.Height, entitycatalog.CatalogImageMinLongSide, entitycatalog.CatalogImageMinPixels))
			continue
		}
		// Identity is NOT decided here. The shared provenance gate stays on the
		// runtime read path; a proposal must show the reviewer every usable
		// image the article uses, including the ones whose file name says
		// nothing (a real portrait is often "Festival di Open 2024 46.jpg")
		// and the ones whose name is a place, a plaque or a wrecked car.
		rank := 3
		if matched, leading := FileNameStatesPerson(image.FileTitle, canonicalName); matched {
			rank = 1
			if leading {
				rank = 1
			}
		}
		if image.Lead {
			rank = 0
		}
		keep = append(keep, ranked{image: image, rank: rank})
	}
	sort.SliceStable(keep, func(i, j int) bool {
		if keep[i].rank != keep[j].rank {
			return keep[i].rank < keep[j].rank
		}
		return keep[i].image.Width*keep[i].image.Height > keep[j].image.Width*keep[j].image.Height
	})
	out := make([]ArticleImage, 0, len(keep))
	for _, entry := range keep {
		out = append(out, entry.image)
	}
	return out
}

// promoteToCAS stores the bytes under their content address and fails closed: a
// catalog row may only name a durable asset when the address it recorded is the
// address the store actually holds.
func promoteToCAS(ctx context.Context, store *cas.Store, sha string, body []byte) error {
	if store == nil {
		return fmt.Errorf("content-addressed store unavailable")
	}
	object, err := store.Put(ctx, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("CAS put: %w", err)
	}
	if !strings.EqualFold(object.SHA256, sha) {
		return fmt.Errorf("CAS address %s disagrees with the reviewed digest %s", object.SHA256, sha)
	}
	return nil
}

// writeArchiveCopy keeps the reviewed bytes in a browsable archive and returns
// the path the review document records.
func writeArchiveCopy(root, canonicalEntityID string, rank int, fileTitle string, body []byte) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", nil
	}
	dir := filepath.Join(root, slug(canonicalEntityID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create archive dir %s: %w", dir, err)
	}
	path := filepath.Join(dir, archiveFileName(rank, fileTitle))
	if err := atomicwrite.WriteFile(path, body, 0o644); err != nil {
		return "", fmt.Errorf("write archive copy %s: %w", path, err)
	}
	return path, nil
}

// reusedArchiveCopy answers "are these bytes already on disk from a previous
// proposal?", so a throttled re-run does not download the same image again.
func reusedArchiveCopy(root, canonicalEntityID, fileTitle string) (string, string, bool) {
	if strings.TrimSpace(root) == "" {
		return "", "", false
	}
	dir := filepath.Join(root, slug(canonicalEntityID))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", false
	}
	suffix := strings.TrimPrefix(archiveFileName(1, fileTitle), "01-")
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "-"+suffix) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		body, err := os.ReadFile(path)
		if err != nil || len(body) == 0 {
			continue
		}
		return path, digest.SHA256Bytes(body), true
	}
	return "", "", false
}

// archiveFileName keeps the archive browsable: the rank orders the candidates,
// the source file name keeps the provenance readable.
func archiveFileName(rank int, fileTitle string) string {
	return fmt.Sprintf("%02d-%s", rank, sanitizeFileName(fileTitle))
}

func sanitizeFileName(fileTitle string) string {
	base := strings.TrimSpace(fileTitle)
	base = strings.TrimPrefix(strings.TrimPrefix(base, "File:"), "file:")
	if base == "" {
		base = "image.jpg"
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func slug(canonicalEntityID string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(canonicalEntityID)), "person:")
}

func usableCount(ctx context.Context, repo entitycatalog.Repository, canonicalID string) (int, error) {
	if strings.TrimSpace(canonicalID) == "" {
		return 0, nil
	}
	rows, err := repo.ListCandidates(ctx, canonicalID, 100)
	if err != nil {
		if err == entitycatalog.ErrEntityNotFound {
			return 0, nil
		}
		return 0, err
	}
	count := 0
	for _, row := range rows {
		if entitycatalog.IsUsableCandidateStatus(row.Status) && entitycatalog.IsUsableCandidateQuality(row) {
			count++
		}
	}
	return count, nil
}

func mimeFromURL(sourceURL string) string {
	lower := strings.ToLower(sourceURL)
	switch {
	case strings.Contains(lower, ".png"):
		return "image/png"
	case strings.Contains(lower, ".webp"):
		return "image/webp"
	case strings.Contains(lower, ".jpg"), strings.Contains(lower, ".jpeg"):
		return "image/jpeg"
	default:
		return ""
	}
}

func textNamesPerson(text, canonicalName string) bool {
	have := importTokens(text)
	want := importTokens(canonicalName)
	if len(want) == 0 || len(have) < len(want) {
		return false
	}
	present := make(map[string]int, len(have))
	for _, token := range have {
		present[token]++
	}
	missing := false
	for _, token := range want {
		if present[token] == 0 {
			missing = true
			break
		}
		present[token]--
	}
	if !missing {
		return true
	}
	// An encyclopedia redirect may split or join a given name
	// ("Giancarlo Caselli" -> "Gian Carlo Caselli"). That is the same identity
	// spelled differently, not a different person; anything less exact stays
	// rejected.
	return strings.Join(have, "") == strings.Join(want, "")
}

func printReports(reports []entityReport, applying bool, reviewPath string) {
	for _, report := range reports {
		fmt.Printf("%s (%s)\n", report.Entity, report.CanonicalEntityID)
		if report.Article != "" {
			fmt.Printf("  article: %s\n", report.Article)
		}
		fmt.Printf("  verified pool: %d (was %d)\n", report.Usable, report.Existing)
		if applying {
			fmt.Printf("  catalogued %d of %d approved image(s)\n", len(report.Imported), report.Approved)
		} else {
			fmt.Printf("  proposed %d candidate(s)\n", report.Proposed)
		}
		for _, item := range report.Imported {
			fmt.Printf("    %s\n", item)
		}
		for _, item := range report.Skipped {
			fmt.Printf("    skipped %s\n", item)
		}
		if report.Error != "" {
			fmt.Printf("  error: %s\n", report.Error)
		}
	}
	if !applying {
		fmt.Printf("\nReview %s and set \"approved\": true on the images that depict the person, then re-run with the same --review path.\n", reviewPath)
	}
}
