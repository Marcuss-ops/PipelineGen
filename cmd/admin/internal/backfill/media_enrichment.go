package backfill

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/models"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	pgbackfill "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media/backfill"
	pgmediaops "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/mediaops"
)

// RunMediaEnrichmentBackfill implements the `backfill-media-enrichment`
// admin command: the FASE-4 enrichment backfill over the PostgreSQL media
// SSOT (POSTGRES-MEDIA-CUTOVER TODO 4).
//
// For every ACTIVE video asset the command runs the missing enrichment
// legs — hard visual features (MediaFeatureAnalyzer), semantic embedding
// (text channel), visual embedding (SigLIP pipeline) — and prints the
// live coverage report. The command exits non-zero when the coverage is
// incomplete (fail-closed certification evidence).
//
// Usage:
//
//	admin backfill-media-enrichment \
//	  --postgres-dsn postgres://.../pipelinegen_media?sslmode=disable \
//	  [--limit 0] [--batch-size 100] [--force]
//	  [--legs features,semantic,visual]
//
// The sidecar (--sidecar-url) provides what the derived surfaces actually
// measure: the SigLIP image encoder for the visual leg and the E5 text
// encoder for the semantic leg. The features leg needs no model — the
// dominant colour and the motion score are computed locally by ffmpeg.
// (Face detection is RETIRED: the endpoint the features leg used to require
// was never served, which made the whole media_asset_features surface
// unproducible. See migration 009.)
func RunMediaEnrichmentBackfill(args []string) error {
	fs := flag.NewFlagSet("backfill-media-enrichment", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	pgDSN := fs.String("postgres-dsn", "", "PostgreSQL media SSOT DSN (required)")
	sidecarURL := fs.String("sidecar-url", "", "Python embedding sidecar base URL (required for features+visual legs)")
	batchSize := fs.Int("batch-size", 100, "Keyset-pagination page size")
	limit := fs.Int("limit", 0, "Maximum assets to process; zero means all")
	force := fs.Bool("force", false, "Re-process assets even when already covered")
	legs := fs.String("legs", "", "Comma-separated subset: features,semantic,visual (default: all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*pgDSN) == "" {
		return fmt.Errorf("--postgres-dsn is required")
	}

	db, err := sql.Open("pgx", *pgDSN)
	if err != nil {
		return fmt.Errorf("open postgres: %w", err)
	}
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping postgres: %w", err)
	}
	// Self-bootstrapping schema (idempotent) so a fresh media database
	// carries the family registry + HNSW indexes before any write. The
	// canonical ORDERED sequence AND its checksum-verified ledger live in
	// RunMediaMigrations (audit points 9 + D2): this runner previously
	// applied only 001–003+009, leaving a fresh database without the 004 _ts
	// columns the dual-writers write and without the 006–008 surfaces.
	if _, err := pgmediaops.RunMediaMigrations(ctx, db); err != nil {
		return fmt.Errorf("apply media migrations: %w", err)
	}

	vectors := pgmedia.NewVectorSurfaceWriter(db)
	cfg := pgbackfill.EnrichmentBackfillConfig{BatchSize: *batchSize, Limit: *limit, Force: *force}
	switch strings.TrimSpace(*legs) {
	case "", "all":
		// all legs (zero-value selects all)
	default:
		for _, l := range strings.Split(*legs, ",") {
			switch strings.TrimSpace(l) {
			case "features":
				cfg.AnalyzeFeatures = true
			case "semantic":
				cfg.BackfillSemantic = true
			case "visual":
				cfg.BackfillVisual = true
			default:
				return fmt.Errorf("unknown leg %q (valid: features,semantic,visual)", l)
			}
		}
	}

	// Visual leg: needs the sidecar's SigLIP image encoder plus the ffmpeg
	// sampler. An unavailable sidecar with that leg requested = typed
	// fail-closed error, never a zero vector. The features leg runs without
	// any model (ffmpeg only).
	wantFeatures := cfg.AnalyzeFeatures || (!cfg.AnalyzeFeatures && !cfg.BackfillSemantic && !cfg.BackfillVisual)
	wantVisual := cfg.BackfillVisual || (!cfg.AnalyzeFeatures && !cfg.BackfillSemantic && !cfg.BackfillVisual)
	var analyzer *pgbackfill.MediaFeatureAnalyzer
	var visual *pgmedia.VisualEmbeddingPipeline
	var registry *pgmedia.VisualEmbeddingModelRegistry
	if sidecar := strings.TrimSpace(*sidecarURL); sidecar != "" {
		registry = pgmedia.DefaultVisualEmbeddingModelRegistry()
		if wantFeatures {
			probe := pgbackfill.NewFFMPEGProbeAdapter("")
			sampler, serr := pgbackfill.NewFFMPEGKeyframeSamplerAdapter("")
			if serr != nil {
				return serr
			}
			analyzer = pgbackfill.NewMediaFeatureAnalyzer(pgbackfill.FeatureAnalyzerDeps{
				Probe: probe, Keyframes: sampler,
			})
		}
		if wantVisual {
			visualEmbedder, verr := pgmedia.NewSidecarVisualEmbedder(sidecar, registry, pgmedia.DefaultVisualModelID, 0)
			if verr != nil {
				return verr
			}
			sampler, serr := pgbackfill.NewFFMPEGKeyframeSamplerAdapter("")
			if serr != nil {
				return serr
			}
			visual, err = pgmedia.NewVisualEmbeddingPipeline(pgmedia.VisualEmbeddingDeps{
				Keyframes: sampler, Embedder: visualEmbedder,
				Registry: registry, ModelID: pgmedia.DefaultVisualModelID,
			})
			if err != nil {
				return err
			}
		}
	} else if wantVisual {
		return fmt.Errorf("--sidecar-url is required when the visual leg is requested (no fake availability: a visual vector cannot be fabricated)")
	}

	// Semantic leg: the canonical E5 text embedder over the sidecar
	// (same family as the index worker's embedder).
	var semantic pgmedia.AssetEmbedder
	var semanticModel string
	if sidecar := strings.TrimSpace(*sidecarURL); sidecar != "" {
		semanticModel = models.CanonicalTextModelID
		semantic = pgmedia.NewEmbedAssetTextAdapter(db, pgbackfill.NewSidecarTextEmbedderAdapter(sidecar))
	}

	engine, err := pgbackfill.NewEnrichmentEngine(db, vectors, analyzer, visual, semantic, semanticModel)
	if err != nil {
		return err
	}
	report, err := engine.Run(ctx, pgbackfill.ResolveAssetPathFromDB(db), cfg)
	if report != nil {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
	}
	if err != nil {
		return err
	}
	if !report.AllComplete {
		return fmt.Errorf("enrichment coverage incomplete: features=%d/%d semantic=%d/%d visual=%d/%d",
			report.FeatureCoverage, report.TotalAssets,
			report.SemanticCoverage, report.TotalAssets,
			report.VisualCoverage, report.TotalAssets)
	}
	fmt.Println("media enrichment OK: 100% feature/semantic/visual coverage")
	return nil
}
