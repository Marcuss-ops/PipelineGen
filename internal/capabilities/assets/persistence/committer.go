// Package persistence — AssetCommitter (PR-ASSET-COMMITTER, July 2026).
//
// AssetCommitter is the SOLE canonical owner of the asset commit
// boundary. Every code path that durably creates or updates an asset
// (media_assets row), its locations (asset_locations), its typed
// metadata (metadata_json), and the canonical asset.index.requested
// outbox event MUST route through this port.
//
// Design goals:
//   - One transaction for all four writes.
//   - Typed metadata so producers cannot silently drop canonical keys
//     (content_hash, source_version, publish_action, etc.).
//   - Caller-owned-tx mode (CommitTx) for orchestrators like JobFinalizer
//     that already manage a transaction.
//   - Self-owned-tx mode (CommitAndIndex) for standalone producers like
//
// godlike/06 SSOT: after cutover, no other package is allowed to
// INSERT/UPSERT into media_assets, asset_locations, or outbox_events
// for asset.index.requested directly. AssetCommitter is the single
// point of commit.
package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/pkg/sqlport"
)

// TypedMetadata carries the canonical semantic fields that must be
// persisted inside media_assets.metadata_json. Using a struct instead
// of a raw map prevents callers from forgetting canonical keys and
// gives the committer a single place to merge source-specific extras.
//
// Extra is reserved for source-specific fields that do not yet
// deserve a first-class column. The committer merges Extra on top
// of the typed fields (with typed fields winning on conflict for
// the canonical keys).
type TypedMetadata = asset.TypedMetadata

// LocationCommit describes one row to write into asset_locations.
// At least one location should be marked primary (IsPrimary=true);
// the committer will treat the first location as primary if none is.
type LocationCommit = asset.LocationCommit

// CommitRequest is the canonical input for committing an asset.
//
// Required fields: AssetID, Source, Filename, MediaType, LifecycleState.
// ContentHash is required only when an index outbox event is requested;
// discovery-only assets may legitimately have unknown content bytes.
// Locations may be empty for callers that do not yet
// have a concrete storage location (e.g. discovery-only staging rows).
// OutboxEvent is an additional event emitted atomically with the asset commit.
// It is intentionally transport-neutral so application producers can request
// durable post-commit work without importing the SQLite outbox adapter.
type OutboxEvent struct {
	EventType     string
	AggregateID   string
	AggregateType string
	PayloadJSON   string
	EventKey      string
}

type CommitRequest struct {
	AssetID        string
	Source         string
	Name           string
	Filename       string
	MediaType      string
	Category       string
	GroupName      string
	DurationMs     int64
	ContentHash    string
	Description    string
	SearchText     string
	LifecycleState string
	IndexState     string
	LocalPath      string
	FolderID       string
	FolderPath     string
	ThumbnailURL   string
	DownloadLink   string
	SourceURL      string
	ClipPageURL    string

	// AssetVersion is the source-specific version label (e.g. "v1").
	AssetVersion string
	// AssetLocation is the canonical source URI/path for the asset.
	AssetLocation string
	// Rendition is the technical rendition label (e.g. "1080p").
	Rendition string
	// Title is the canonical title, persisted to both metadata_json
	// and the dedicated media_assets.title column.
	Title string
	// SourceProvider is persisted to media_assets.source_provider.
	SourceProvider string
	// Origin is persisted to media_assets.origin (image-specific:
	// generated, downloaded, etc.). Written atomically inside the
	// commit transaction alongside metadata_json → no post-commit
	// second write needed.
	Origin string
	// Provider is persisted to media_assets.provider (image-specific:
	// flux, dalle, wikipedia, etc.). Written atomically alongside
	// source_provider in the same commit transaction.
	Provider string
	// SourceVideoID is persisted to media_assets.source_video_id.
	SourceVideoID string
	// PolicyVersion is persisted to media_assets.policy_version. It is the
	// third component of the canonical YouTube clip identity
	// (`yt_<videoID>_<start>_<end>_<policy>`), so it MUST be persisted
	// whenever the identity carries one: the DB-level clip-identity index
	// (ux_media_assets_youtube_clip_identity) compares it, and a row whose
	// id says v2 while the column says v1 would collide with the v1 asset of
	// the same window. Empty keeps the schema default ('v1'), which is the
	// behaviour every pre-2026-09-17 caller already had.
	PolicyVersion string
	// StartMs/EndMs are millisecond timestamps persisted to
	// media_assets.start_ms/end_ms.
	StartMs int64
	EndMs   int64

	// Metadata is the typed metadata envelope.
	Metadata TypedMetadata

	// RequireCertification is the fail-closed policy flag: when the caller
	// declares that these bytes must carry an executor receipt, a commit of
	// new bytes without a valid receipt is rejected with
	// asset.ErrCertificationWithoutReceipt instead of silently dropping the
	// certification (CP-01). It is opt-in so historical callers keep their
	// existing metadata semantics.
	RequireCertification bool

	// Taxonomy is the canonical media taxonomy (namespace, media_type,
	// asset_kind, source_type, semantic_role). When non-zero it is
	// validated and persisted to the media_assets taxonomy columns in the
	// SAME upsert as the asset row. Zero is accepted so legacy producers
	// can converge incrementally without regressing existing writes.
	Taxonomy mediaregistry.AssetTaxonomy

	// Locations are the storage locations to upsert.
	Locations []LocationCommit

	// EmitIndexEvent controls whether an asset.index.requested outbox
	// event is emitted inside the same transaction. Most callers want
	// true; discovery-only paths may set false.
	EmitIndexEvent bool

	// IndexPriority is the outbox scheduling priority stamped on the
	// emitted asset.index.requested event (migration 186). 0 means the
	// adapter default (normal). Producers whose assets unblock script
	// generation (stock pipeline finalizer) set persistence.IndexPriorityHigh
	// so ClaimNext claims their index request before a bulk-folder-sync
	// backlog.
	IndexPriority int

	// IndexEventKeySuffix differentiates a deterministic reindex request when
	// the asset bytes stay unchanged but the searchable projection changes.
	IndexEventKeySuffix string

	// RequestedAt is the timestamp used for the outbox event. When
	// zero, the adapter uses time.Now().
	RequestedAt time.Time

	// AdditionalOutboxEvents are emitted in the same transaction as the
	// canonical asset row and index event. Use this for durable external
	// work such as Drive delivery; never perform that work inline here.
	AdditionalOutboxEvents []OutboxEvent
}

// IndexPriorityHigh is the outbox scheduling priority for
// script-required asset.index.requested events. Mirrors
// outboxevents.PriorityHigh (infra owns the canonical constant; this
// is the application-layer alias so application producers do not
// import the infrastructure package).
const IndexPriorityHigh = 10

// CommitResult carries the outcome of a successful commit.
type CommitResult struct {
	AssetRowsAffected    int64
	OutboxEventKey       string
	OutboxInserted       bool
	OutboxExistingStatus string // status of the existing outbox row when OutboxInserted=false; empty otherwise
	AdditionalOutbox     []AdditionalOutboxResult
}

// AdditionalOutboxResult describes whether a post-commit intent was newly
// inserted or already existed, including the existing terminal status when
// applicable.
type AdditionalOutboxResult struct {
	EventKey       string
	Inserted       bool
	ExistingStatus string
}

// AssetCommitRequest is the canonical alias of CommitRequest, exposed at
// the application-layer port boundary. The user-facing surface name
// (AssetCommitRequest / CommittedAsset) makes the single-function
// Contract (CommitAsset) self-documenting at the call site:
//
//	persistence.AssetCommitter.CommitAsset(ctx, persistence.AssetCommitRequest) (persistence.CommittedAsset, error)
//
// is the canonical read; underlying type identity is preserved
// (alias, not new struct), so existing callers passing CommitRequest
// continue to compile byte-equivalent.
type AssetCommitRequest = CommitRequest

// CommittedAsset is the canonical alias of CommitResult — see
// AssetCommitRequest for the rationale.
type CommittedAsset = CommitResult

// Transaction is the narrow write surface consumed by AssetCommitter.
// Production concrete: *sql.Tx, which satisfies sqlport.WriteTx.
type Transaction = sqlport.WriteTx

// Result is the narrow result surface from Transaction.ExecContext.
type Result = sqlport.Result

// Row is the narrow result surface from Transaction.QueryRowContext.
type Row = sqlport.Row

// AssetCommitter is the canonical port for committing an asset and
// its indexing outbox event in a single atomic transaction.
// AssetMutationCommitter is the post-commit mutation port owned by the
// canonical asset persistence boundary. It is intentionally separate from
// AssetCommitter so existing test doubles for the create/commit contract do
// not accidentally become second writers. Production implementations are
// the same canonical committer instance used for AssetCommitter.
type AssetMutationCommitter interface {
	PersistEmbeddingJSON(ctx context.Context, assetID, channel string, embedding []float64, status string) error
	SetIndexState(ctx context.Context, assetID string, state asset.IndexState, lastError string) error
	SetIndexed(ctx context.Context, assetID, contentHash, sourceVersion, embeddingModel, embeddingVersion, contractHash string) (bool, error)
	PatchMetadataJSON(ctx context.Context, assetID, patchJSON, updatedAt string) error
	PatchMetadataJSONTx(ctx context.Context, tx Transaction, assetID, patchJSON, updatedAt string) error
	ReplaceMetadataJSON(ctx context.Context, assetID, metadataJSON, updatedAt string) error
	UpdateFolderPath(ctx context.Context, assetID, folderID, folderPath, updatedAt string) error
	UpdateFolderPathTx(ctx context.Context, tx Transaction, assetID, folderID, folderPath, updatedAt string) error
	UpdateLifecycle(ctx context.Context, assetID string, state, deletedAt, updatedAt string) error
	UpdateTaxonomy(ctx context.Context, taxonomy mediaregistry.AssetTaxonomy) error
	LinkContent(ctx context.Context, assetID, contentSHA256 string) error
	UpdateSearchText(ctx context.Context, assetID, searchText, updatedAt string) error
	RefreshUpdatedAt(ctx context.Context, assetID, updatedAt string) error
	UpdateOrphanMetadata(ctx context.Context, assetID string, detectedAt time.Time, kind string) error
	UpdateDriveDeliveryByLegacyHash(ctx context.Context, hash string, mutation DriveDeliveryMutation) error
}

// AssetSoftDeleter is the narrow media-retirement port owned by the
// canonical asset persistence boundary.
//
// WHY IT EXISTS SEPARATELY FROM AssetMutationCommitter. Retirement is the one
// media mutation that capabilities apply directly (as opposed to through the
// commit/dispatcher entry points), and reaching it through the generic
// detail.Repository seam carried no information about which database owned the
// write: in PostgreSQL mode the composition root could satisfy that seam with
// the operational SQLite facade, so DeleteMedia/DeleteAssetRecord silently
// retired the row on the wrong engine while every SQL-level gate stayed green.
// Naming the retirement in the port package removes that ambiguity: the
// PostgreSQL committer answers SoftDeleteAsset (the documented mirror of
// imagesregistry.ClipsRepository.SoftDelete, same lifecycle_state + deleted_at
// pair), and the production concrete is resolved by
// CanonicalAssetSoftDeleter below.
//
// Narrowness is deliberate (Pattern 0): a caller that only retires an asset
// cannot reach the other fifteen mutation methods by accident.
type AssetSoftDeleter interface {
	SoftDeleteAsset(ctx context.Context, assetID string) error
}

// CanonicalAssetSoftDeleter resolves the media-retirement surface behind a
// committer. The PostgreSQL media engine is the ONLY implementation that
// answers; nil means the media plane is closed and the caller MUST fail closed
// rather than select an engine of its own.
//
// This is the single owner of that decision. Capabilities compose it instead
// of type-asserting the committer themselves, so a second resolution rule
// cannot drift into existence, and no capability can silently keep an
// operational SQLite fallback alive for a write the canonical committer owns.
func CanonicalAssetSoftDeleter(committer AssetCommitter) AssetSoftDeleter {
	if committer == nil {
		return nil
	}
	deleter, ok := committer.(AssetSoftDeleter)
	if !ok {
		return nil
	}
	return deleter
}

// DriveDeliveryMutation is the canonical post-commit Drive projection update.
type DriveDeliveryMutation struct {
	DriveFileID  string
	DriveLink    string
	DownloadLink string
	Status       string
}

// AssetDriveDeliveryWriter records the Drive side effect against the
// canonical asset identity. Outbox payloads carry AssetID; content hashes are
// byte identities and must not be used as a second lookup key here.
type AssetDriveDeliveryWriter interface {
	UpdateDriveDeliveryByAssetID(ctx context.Context, assetID string, mutation DriveDeliveryMutation) error
}

type AssetCommitter interface {
	// CommitTx writes the asset, locations, metadata and optional
	// outbox event inside the caller-owned transaction.
	CommitTx(ctx context.Context, tx Transaction, req CommitRequest) (CommitResult, error)

	// CommitAndIndex opens a new transaction, calls CommitTx, and
	// commits it. Use this for standalone producers that do not
	// already own a transaction.
	CommitAndIndex(ctx context.Context, req CommitRequest) (CommitResult, error)

	// CommitAsset is the SINGLE canonical user-facing entry point
	// for the asset commit surface (PR-ASSET-COMMITTER-COMMITASSET,
	// July 2026). It opens a fresh SQLite transaction, writes
	// media_assets + asset_locations + typed metadata (metadata_json)
	// + the asset.index.requested outbox event, and commits
	// atomically. Caller-owned-tx orchestrators should use CommitTx;
	// standalone producers should use CommitAsset (or its
	// back-compat alias CommitAndIndex).
	//
	// godlike/06 SSOT: CommitAsset is the ONLY canonical producer
	// of the asset.index.requested outbox event. After cutover, no
	// other code path is allowed to insert into outbox_events for
	// this event_type — the dispatcher is the only consumer.
	CommitAsset(ctx context.Context, req AssetCommitRequest) (CommittedAsset, error)
}

// RenditionCommit describes one technical rendition to persist alongside
// its asset. The persistence port owns the SQL representation so capability
// finalizers never need to know the schema of asset_locations or
// asset_renditions.
type RenditionCommit struct {
	Kind        string
	Provider    string
	FileID      string
	URI         string
	WebViewLink string
	DownloadURL string
	MimeType    string
	SizeBytes   int64
	SHA256      string
	Width       int
	Height      int
	FPS         float64
	Bitrate     int64
	Container   string
	Codec       string
}

// AssetRenditionCommitter is the canonical tx-bound seam for persisting
// technical renditions. It is separate from AssetCommitter so existing
// producer fakes do not gain a second write surface; production committers
// implement both interfaces.
type AssetRenditionCommitter interface {
	CommitRenditionTx(ctx context.Context, tx Transaction, assetID string, rendition RenditionCommit, nowStr string) error
}

// AssetIndexEventCommitter is the canonical tx-bound seam for emitting an
// asset.index.requested event when the caller already owns the asset
// transaction. It is deliberately separate from AssetCommitter so existing
// producer fakes do not gain a second method, while production adapters can
// still prove that the outbox write has the same canonical owner.
type AssetIndexEventCommitter interface {
	CommitIndexEventTx(ctx context.Context, tx Transaction, assetID, source, contentHash, mediaType string) error
}

// ── Typed sentinels ──────────────────────────────────────────────────

var (
	ErrAssetCommitAssetIDRequired       = errors.New("asset commit: AssetID is required")
	ErrAssetCommitSourceRequired        = errors.New("asset commit: Source is required")
	ErrAssetCommitFilenameRequired      = errors.New("asset commit: Filename is required")
	ErrAssetCommitMediaTypeRequired     = errors.New("asset commit: MediaType is required")
	ErrAssetCommitContentHashRequired   = errors.New("asset commit: ContentHash is required")
	ErrAssetCommitLifecycleRequired     = errors.New("asset commit: LifecycleState is required")
	ErrAssetCommitLocationInvalid       = errors.New("asset commit: location kind is not a canonical asset location kind")
	ErrAssetCommitIndexTaxonomyRequired = errors.New("asset commit: indexable assets require complete valid taxonomy")
	ErrAssetCommitOutboxTerminal        = errors.New("asset commit: outbox event suppressed by existing terminal row")

	// ErrAssetCommitContentAddressInvalid is returned when the ContentHash
	// content-address slot carries a value that is not a canonical SHA-256.
	ErrAssetCommitContentAddressInvalid = errors.New("asset commit: ContentHash is not a canonical SHA-256 content address")
)

// ValidateContentAddressSlot fails closed on a non-content-address value in a
// content-address slot (godlike/06 one owner per fact; media-identity
// programme, September 2026).
//
// The content address IS the byte identity: it is `media_assets.content_sha256`
// and it is the key the supersede gate, the dedup decision and the index
// outbox event all compare. Exactly three value shapes are accepted:
//
//	""  or "UNKNOWN"   → the byte identity is NOT KNOWN (the only honest way
//	                     to say "these bytes have not been hashed")
//	64-hex SHA-256      → the byte identity
//	any NON-digest token → an operator-curated label. Tolerated at this seam:
//	                     the value does not CLAIM to be a digest, so it is not
//	                     a fabricated identity (see the scope note below)
//
// and one shape is REJECTED: a hex string of digest length that is not a
// 64-hex SHA-256 — an MD5 (32), a SHA-1 (40), a SHA-512 (128). That is a
// digest PRETENDING to be the content address, which is exactly the reported
// production failure: a digest from the legacy compatibility field travelled
// into a content-address slot, so the row claimed a byte identity it could not
// prove while every consumer looked locally correct — the disagreement only
// surfaced much later, in another process, as "the hash does not match the
// bytes". An MD5 is classified explicitly in the error (rather than lumped in
// with "some other digest") so an operator reads the real cause.
//
// WHY SHAPE-SCOPED RATHER THAN STRICTLY `IsSHA256Hex`: the strict form is the
// right end state, and it is measurable work — the tree carries dozens of
// fixture/curated labels (`"sha256:content"`, `"hash"`, provider tokens) in
// existing callers, and rejecting all of them here would fail closed on values
// that never claimed to be a digest. Enforcing the strict rule is a
// test-fixture migration owned by that follow-up; this seam closes the defect
// class that actually shipped (a real digest in the wrong slot) without
// turning a curated label into a boot-time failure.
//
// This does NOT ban MD5. `asset_locations.content_sha256` is the
// compatibility bucket and keeps accepting an MD5 forever (see
// mediaregistry's hash contract). What is banned is an MD5 in a slot that
// claims BYTE IDENTITY.
func ValidateContentAddressSlot(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == mediaregistry.ContentSHA256Unknown {
		return nil
	}
	if mediaregistry.IsSHA256Hex(trimmed) {
		return nil
	}
	if mediaregistry.IsMD5Hex(trimmed) {
		return fmt.Errorf("%w: %q is a legacy MD5 digest — MD5 is a compatibility-only bucket (asset_locations.content_sha256) and never a content identity; resolve the value with asset.ResolveContentAddress(...) / (*asset.Asset).ContentAddress() so an unknown identity stays empty (or UNKNOWN) instead of becoming an MD5", ErrAssetCommitContentAddressInvalid, trimmed)
	}
	if isHexDigestShape(trimmed) {
		return fmt.Errorf("%w: the %d-char hex digest %q is not a 64-hex SHA-256 (a SHA-1, SHA-512 or other digest-sized token): a digest in the content-address slot must BE the byte identity, never another algorithm's digest and never a truncated one", ErrAssetCommitContentAddressInvalid, len(trimmed), trimmed)
	}
	return nil
}

// isHexDigestShape reports whether s is an unbroken all-hex token at least as
// long as the shortest digest the tree has ever written, i.e. long enough that
// it can only be read as a digest rather than as a name or an id. The 64-hex
// SHA-256 case is already accepted by ValidateContentAddressSlot before this is
// consulted, so this identifies the NON-SHA-256 digest shapes (MD5 32, SHA-1
// 40, SHA-512 128 — the MD5 case scoring its own, more specific error first).
func isHexDigestShape(s string) bool {
	if len(s) < 32 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'f':
		case r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}

// Validate performs the pre-flight validation shared by all adapters.
func (r CommitRequest) Validate() error {
	if r.AssetID == "" {
		return ErrAssetCommitAssetIDRequired
	}
	if r.Source == "" {
		return ErrAssetCommitSourceRequired
	}
	if r.Filename == "" {
		return ErrAssetCommitFilenameRequired
	}
	if r.MediaType == "" {
		return ErrAssetCommitMediaTypeRequired
	}
	if r.EmitIndexEvent && r.ContentHash == "" {
		return ErrAssetCommitContentHashRequired
	}
	// MEDIA-IDENTITY (Sept 2026): the content address is fail-closed. This is
	// the ONE choke point every adapter shares (PostgreSQL and SQLite both call
	// Validate() before writing), so an MD5 — or any other fabricated digest —
	// cannot reach media_assets.content_sha256 through ANY producer, including a
	// future one that forgets to resolve.
	if err := ValidateContentAddressSlot(r.ContentHash); err != nil {
		return err
	}
	if r.EmitIndexEvent {
		taxonomy := r.Taxonomy
		if taxonomy.AssetID == "" {
			taxonomy.AssetID = r.AssetID
		}
		if taxonomy.IsZero() || taxonomy.Namespace == "" || taxonomy.SourceType == "" || taxonomy.MediaType == "" || taxonomy.AssetKind == "" || taxonomy.MediaType != mediaregistry.MediaType(r.MediaType) {
			return ErrAssetCommitIndexTaxonomyRequired
		}
		if err := taxonomy.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrAssetCommitIndexTaxonomyRequired, err)
		}
	}
	if r.LifecycleState == "" {
		return ErrAssetCommitLifecycleRequired
	}
	if !r.Taxonomy.IsZero() {
		taxonomy := r.Taxonomy
		if taxonomy.AssetID == "" {
			taxonomy.AssetID = r.AssetID
		}
		if taxonomy.AssetID != r.AssetID {
			return fmt.Errorf("asset commit: Taxonomy.AssetID must be empty or match AssetID")
		}
		if err := taxonomy.Validate(); err != nil {
			return fmt.Errorf("asset commit: %w", err)
		}
	}
	// The location kind is a closed enum in PostgreSQL (local|drive|
	// object_storage). Validate it here, at the one choke point every adapter
	// and producer shares, so an unknown provider can never surface as a raw
	// SQLSTATE 23514 after the asset row was already half written.
	for i := range r.Locations {
		loc := r.Locations[i]
		kind, err := asset.CanonicalLocationKind(loc.Kind)
		if err != nil {
			return fmt.Errorf("%w: Locations[%d] kind %q: %v", ErrAssetCommitLocationInvalid, i, loc.Kind, err)
		}
		if loc.Kind != string(kind) {
			return fmt.Errorf("%w: Locations[%d] kind %q is not canonical (want %q)", ErrAssetCommitLocationInvalid, i, loc.Kind, kind)
		}
	}
	return nil
}
