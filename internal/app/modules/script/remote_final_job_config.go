package script

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/app/knobs"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

// remote_final_job_config.go — adapter construction and the operator knobs
// (worker pin, queue budget, attach budget) the hand-off reads at startup.

const defaultFinalJobMasterURL = "https://veloxmanager.duckdns.org"

// defaultFinalJobAttachBudget is unbounded at the hand-off layer. The remote
// client owns the outer poll deadline, which is longer than the supported
// three-hour output duration. Operators can opt into a bounded first wait with
// VELOX_FINAL_JOB_ATTACH_SECONDS when they need resumable hand-offs.
const defaultFinalJobAttachBudget = 0

// deprecatedFinalJobWorker51ID is the pin this build used to apply when no
// operator override was configured. Worker 51 was quarantined on 2026-11-02, so
// a hardcoded default silently routed every handoff to an unhealthy worker: r9
// sat PENDING for 43 minutes against it. The pin is now opt-in
// (VELOX_FINAL_JOB_WORKER_ID); with no override, the Master places the job.
const deprecatedFinalJobWorker51ID = "velox-worker-523925eb"

// finalJobWorkerPin is the placement pin for a handoff, or "" when the Master
// must place the job itself. There is deliberately no default: an operator pin
// is a deployment fact (which worker is healthy), not something this binary can
// know. The retired worker-51 default is rejected loudly instead of silently
// resurrected by a stale environment file.
func finalJobWorkerPin() (string, error) {
	pin := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_WORKER_ID"))
	if pin == "" {
		return "", nil
	}
	if pin == deprecatedFinalJobWorker51ID {
		return "", fmt.Errorf("VELOX_FINAL_JOB_WORKER_ID pins the retired worker %s; unset it to let the Master place the job", pin)
	}
	return pin, nil
}

// finalJobDriveCopyRequested reports whether THIS payload asked for a Drive copy
// of the composite at all: the explicit flag, or the job folder that routes the
// run's deliverables.
func finalJobDriveCopyRequested(req scriptgen.GenerateRequest) bool {
	return req.PublishFinalVideoToDrive || strings.TrimSpace(req.Render.DriveFolderID) != ""
}

// finalJobDriveDeliveryRequested reports whether THIS job hands the composite to
// the Master to be delivered. Two independent facts decide it, and both must
// hold:
//
//   - the destination id is a deployment fact (where Drive files go), so a
//     certification or URL-only run must never create a Drive file just
//     because the operator configured a destination: the payload has to ask;
//   - the delivery contract has to want a copy. `required` and `optional` both
//     want one and both hand it to the Master, which is the only actor already
//     holding the finished bytes; they differ in whether the run WAITS for the
//     upload, which is a poll decision, not a plan decision. `none` asks for no
//     copy and gets no destination.
func finalJobDriveDeliveryRequested(req scriptgen.GenerateRequest) bool {
	if !req.Delivery.DeliversThroughMaster() {
		return false
	}
	return finalJobDriveCopyRequested(req)
}

// finalJobDriveDestinationID is the deployment-wide Drive destination the plan
// delivers to. Empty means this deployment cannot deliver from the Master, which
// is why the Producer keeps its own deferred publication as the fallback.
func finalJobDriveDestinationID() string {
	return strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID"))
}

// finalJobMasterOwnsCompositeDelivery reports whether the Master is the ONLY
// actor that will handle the composite's bytes. It is true only when the
// contract does not wait (optional), a copy was asked for, and the plan can
// actually carry a Drive destination: in that case the Producer must not
// download the composite at all — the Master uploads it once, and a Producer
// download followed by a Producer upload would move the whole file twice for a
// copy the run does not even read.
//
// With no destination configured the Master has nothing to deliver to, so the
// Producer keeps the old deferred path instead of silently dropping the copy.
func finalJobMasterOwnsCompositeDelivery(req scriptgen.GenerateRequest) bool {
	if req.Delivery.WaitsForDriveDelivery() {
		return false
	}
	if !finalJobDriveDeliveryRequested(req) {
		return false
	}
	return finalJobDriveDestinationID() != ""
}

// finalJobDeliveryRetryBudget is the per-destination retry budget this producer
// asks the Master for. It is the same for Drive and social: a delivery is
// retried because the provider failed, and the reason does not change how many
// attempts are worth spending.
const finalJobDeliveryRetryBudget = 3

// attachFinalJobDeliveryPlan tells the Master WHERE to deliver the composite.
// It is the ONE builder for every destination class: Google Drive when the job
// asked for a copy, plus one entry per resolved social target. Two properties
// are load-bearing:
//
//   - it APPENDS. A second caller (Drive after social, or a retry that kept an
//     existing plan) must add destinations, never discard the ones already
//     attached. The previous Drive-only builder overwrote the slice, so the
//     last writer silently won.
//   - it clears render_only. A render-only PREPARE makes the Master replace the
//     whole delivery envelope with {"render_only": true}; attaching any plan is
//     exactly the statement that this job has an external delivery target.
//
// The Drive destination id is a deployment-wide provider identity, while the
// folder, subfolder and filename are the per-job facts: without them the Master
// deposits the file in the destination root instead of the folder this run's
// own publisher resolves, and the direct delivery cannot replace the
// Master→Producer→Drive double hop.
func attachFinalJobDeliveryPlan(prepare *scriptgen.FinalJobPrepareV1, req scriptgen.GenerateRequest, result *scriptgen.GenerateResult, driveRequested bool, targets []scriptgen.PublishingTarget) error {
	if prepare == nil {
		return nil
	}
	entries := make([]scriptgen.FinalJobDeliveryPlanEntryV1, 0, len(targets)+1)
	seen := make(map[string]struct{}, len(targets)+1)

	if driveRequested {
		if destinationID := finalJobDriveDestinationID(); destinationID != "" {
			retryBudget := finalJobDeliveryRetryBudget
			priority := 0
			title := ""
			if result != nil {
				title = result.Title
			}
			entries = append(entries, scriptgen.FinalJobDeliveryPlanEntryV1{
				DestinationID: destinationID,
				Priority:      priority,
				RetryBudget:   &retryBudget,
				// render.drive_folder_id is the job's artifact root: the deferred
				// publisher pins it as the video's resolved folder, so the Master
				// must use the same one for the delivery to be equivalent.
				FolderID:      strings.TrimSpace(req.Render.DriveFolderID),
				SubfolderName: strings.TrimSpace(req.Render.DriveSubfolderName),
				// The manifest and the delivery plan must name the file
				// identically, otherwise the published Drive file cannot be
				// matched to the run's certified artifact.
				Filename: scriptgen.FinalVideoFilename(title, req.Title),
			})
			seen[destinationID] = struct{}{}
		}
	}

	metadata := finalJobPublicationMetadata(req, result)
	for index, target := range targets {
		destinationID := strings.TrimSpace(target.DestinationID)
		if destinationID == "" {
			return fmt.Errorf("final_job delivery target %d has no destination_id after resolution", index)
		}
		if _, duplicate := seen[destinationID]; duplicate {
			return fmt.Errorf("final_job delivery target %d resolves to destination %q, which the plan already delivers to; one destination is delivered once", index, destinationID)
		}
		seen[destinationID] = struct{}{}
		retryBudget := finalJobDeliveryRetryBudget
		entries = append(entries, scriptgen.FinalJobDeliveryPlanEntryV1{
			DestinationID: destinationID,
			// Drive keeps priority 0 (it is the cheapest destination and the
			// historical behaviour), social entries follow in payload order.
			Priority:    index + 1,
			RetryBudget: &retryBudget,
			Metadata:    clonePublicationMetadataMap(metadata),
		})
	}

	if len(entries) == 0 {
		return nil
	}
	prepare.DeliveryPlan = append(prepare.DeliveryPlan, entries...)
	prepare.RenderOnly = false
	return nil
}

// finalJobPublicationMetadata projects the publication metadata the Master
// persists per destination. An absent title falls back to the run's own title:
// YouTube rejects a titleless upload only after the whole render has completed,
// so the provisional name the run already carries is always better than an
// empty string.
func finalJobPublicationMetadata(req scriptgen.GenerateRequest, result *scriptgen.GenerateResult) map[string]any {
	metadata := map[string]any{}
	source := req.PublicationMetadata
	title := ""
	if source != nil {
		title = strings.TrimSpace(source.Title)
		if description := strings.TrimSpace(source.Description); description != "" {
			metadata["description"] = description
		}
		if privacyStatus := strings.ToLower(strings.TrimSpace(source.PrivacyStatus)); privacyStatus != "" {
			// InstaEdit's velox.delivery.v1 metadata field is privacy_status; a
			// local spelling is silently dropped and the upload would publish
			// with the provider default instead of the requested visibility.
			metadata["privacy_status"] = privacyStatus
		}
		if tags := trimPublicationTags(source.Tags); len(tags) > 0 {
			metadata["tags"] = tags
		}
	}
	if title == "" && result != nil {
		title = strings.TrimSpace(result.Title)
	}
	if title == "" {
		title = strings.TrimSpace(req.Title)
	}
	if title != "" {
		metadata["title"] = title
	}
	return metadata
}

// trimPublicationTags drops blank tags and trims the rest, so the Master never
// stores an entry the provider would reject.
func trimPublicationTags(tags []string) []string {
	trimmed := make([]string, 0, len(tags))
	for _, tag := range tags {
		if value := strings.TrimSpace(tag); value != "" {
			trimmed = append(trimmed, value)
		}
	}
	if len(trimmed) == 0 {
		return nil
	}
	return trimmed
}

// clonePublicationMetadataMap gives every entry its own snapshot: the Master
// persists metadata per destination, so two destinations must not share one map
// that a later mutation would change for both.
func clonePublicationMetadataMap(metadata map[string]any) map[string]any {
	if len(metadata) == 0 {
		return nil
	}
	cloned := make(map[string]any, len(metadata))
	for key, value := range metadata {
		if tags, ok := value.([]string); ok {
			cloned[key] = append([]string(nil), tags...)
			continue
		}
		cloned[key] = value
	}
	return cloned
}

// finalJobQueueBudget reads VELOX_FINAL_JOB_QUEUE_SECONDS: how long a handoff
// may wait for the Master to lease and START the job before the wait is handed
// back. It bounds the failure mode r9 exposed (46 minutes in PENDING, then a
// cancellation): a queued job cannot finish, so holding the local worker for
// the whole render budget buys nothing. 0 disables the queue budget. A
// malformed value is a configuration error, not a silent default.
func finalJobQueueBudget() (time.Duration, error) {
	raw := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_QUEUE_SECONDS"))
	if raw == "" {
		return defaultFinalJobQueueBudget, nil
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 0 {
		return 0, fmt.Errorf("VELOX_FINAL_JOB_QUEUE_SECONDS must be a non-negative integer number of seconds, got %q", raw)
	}
	return time.Duration(seconds) * time.Second, nil
}

// defaultFinalJobQueueBudget is generous for a healthy Master (r101 leased in
// 0 s, r103 in 58 s) and far below the 46-minute stall that motivated it.
const defaultFinalJobQueueBudget = 3 * time.Minute

// finalJobAttachBudget reads VELOX_FINAL_JOB_ATTACH_SECONDS. 0 disables the
// hand-off (every wait runs to completion: the pre-split blocking contract).
// A malformed value is a configuration error, not a silent default.
func finalJobAttachBudget() (time.Duration, error) {
	raw := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_ATTACH_SECONDS"))
	if raw == "" {
		return defaultFinalJobAttachBudget, nil
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 0 {
		return 0, fmt.Errorf("VELOX_FINAL_JOB_ATTACH_SECONDS must be a non-negative integer number of seconds, got %q", raw)
	}
	return time.Duration(seconds) * time.Second, nil
}

type RemoteFinalJobAdapter struct {
	tempRoot             string
	media                *pgmedia.MediaSearcher
	stock                drive.Reader
	client               *remotejob.Client
	rendererCapabilities finalJobRendererCapabilitySource
	segments             scriptgen.FinalJobVideoSegmentPreparer
	preflight            finalJobMediaPreflighter
	// prepareCheckpoint persists the accepted PREPARE identity before FINALIZE.
	// It is wired by the runner's durable repository; nil means the adapter is
	// used in a unit test without a run store.
	prepareCheckpoint func(context.Context, string, *scriptgen.GenerateResult, scriptgen.RemoteFinalJobResult) error
	// artifactToken is the Master admin bearer used only for the final
	// artifact GET. It is deliberately separate from the M2M token in
	// client.Token: the M2M credential submits jobs, while artifact download
	// is an operator-scoped read (`velox download-final` uses the same one).
	artifactToken string
	// attachBudget bounds a single attempt's wait on the Master render; see
	// defaultFinalJobAttachBudget and finalJobAttachBudget.
	attachBudget time.Duration
	// queueBudget bounds the NOT-STARTED portion of that wait; see
	// defaultFinalJobQueueBudget and finalJobQueueBudget. It is carried on the
	// transport client so the resume path shares the same rule.
	queueBudget time.Duration
	// resolverNS is the accumulated runtime-asset resolution time reported in
	// the receipt as handoff_resolve_ms (diagnostics only).
	resolverNS atomic.Int64
	// Stock size provenance (ticket belen-stefano-postmortem/12). A healthy
	// handoff reads every size from the catalogue and makes zero Drive calls;
	// stock_size_drive_calls > 0 is the regression signal.
	stockSizeCatalog    atomic.Int64
	stockSizeFallback   atomic.Int64
	stockSizeDriveCalls atomic.Int64
	// resolved caches one handoff's runtime-asset resolution by identity. The
	// payload builder asks for the SAME source once per timeline window (85
	// windows over ~13 sources in r50, 65,1 s of resolution); publishing and
	// signing those bytes again per window answers a question the identity has
	// already answered. Cleared when a new handoff starts, never shared across
	// runs, and only ever stores a reference to immutable content.
	resolvedMu sync.Mutex
	resolved   map[string]map[string]any
	// prewarmRuns holds one content-deduplicating batcher per run. The
	// canonical prewarm targets an explicit worker, so the batcher is shared
	// by the t=0 initial set and the overlay stream of the same run.
	prewarmMu   sync.Mutex
	prewarmRuns map[string]*finalJobPrewarmBatcher
	hits        int
	// publishingCatalog resolves channel names to opaque destinations. Nil is a
	// valid configuration: payloads may name destinations explicitly.
	publishingCatalog PublishingCatalog
	// resolvedRunID scopes the cache to ONE run. An earlier attempt of the SAME
	// run keeps what was already resolved; a different run (or a retry reusing
	// this adapter) must never inherit another run's identities.
	resolvedRunID string
	// inflight is the single-flight index over identities currently being
	// resolved. Two timeline windows can ask for the same source, and two
	// folders may offer the same file; the second caller waits for the first
	// instead of downloading and publishing those bytes again. Entries hold
	// immutable content, so a waiter always receives the same answer the
	// builder produced.
	inflightMu sync.Mutex
	inflight   map[string]*finalJobResolveCall
	// splitHandoffs keeps the base PREPARE payload between the early PREPARE
	// (which overlaps the overlay render) and the late FINALIZE (which carries
	// the overlay projection). It is keyed by Master job id, so a resumed
	// process can rebuild deterministically instead of trusting process state.
	splitMu                                                                   sync.Mutex
	splitHandoffs                                                             map[string]finalJobSplitCache
	splitCacheBytes                                                           int64
	splitCacheHits, splitCacheMisses, splitCacheEvictions, splitCacheReleases int64
}

// finalJobSplitCache is process-local: it makes the common path avoid a second
// base-plan build and segment preparation. The durable receipt remains the
// authority; a cache miss rebuilds the same deterministic base handoff.
type finalJobSplitCache struct {
	handoff scriptgen.FinalJobSourceHandoff
	bytes   int64
	created time.Time
}

type finalJobMediaPreflighter interface {
	Preflight(context.Context, rustexec.PreflightRequest) (rustexec.PreflightDecision, error)
}

type finalJobRendererCapabilitySource interface {
	Capabilities(context.Context) ([]string, error)
}

// PublishingCatalog maps a human channel selection to the opaque destination id
// the Master's delivery plan resolves. The handoff owns only this interface: the
// producer contract must not depend on a social provider's SDK, and a deployment
// without publishing credentials can still resolve targets that already carry an
// explicit destination_id. The source (the Master's unified catalog by default)
// is chosen at wiring time by NewFinalJobPublishingCatalog.
type PublishingCatalog interface {
	ResolveDestinationID(ctx context.Context, workspaceID int64, platform, channelName string) (string, error)
}

// SetPublishingCatalog installs the catalog used to resolve channel names.
// Without it a payload must name destinations by their opaque id.
func (a *RemoteFinalJobAdapter) SetPublishingCatalog(catalog PublishingCatalog) {
	if a != nil {
		a.publishingCatalog = catalog
	}
}

// resolvePublishingTargets turns the payload's selection into the exact list of
// destinations the delivery plan will carry. An explicit destination_id is
// authoritative and needs no catalog: it is the same opaque identity the Master
// resolves, so a caller that already knows it must never be able to trigger a
// catalog lookup that could disagree.
func (a *RemoteFinalJobAdapter) resolvePublishingTargets(ctx context.Context, req scriptgen.GenerateRequest) ([]scriptgen.PublishingTarget, error) {
	if len(req.PublishingTargets) == 0 {
		return nil, nil
	}
	resolved := make([]scriptgen.PublishingTarget, 0, len(req.PublishingTargets))
	for index, target := range req.PublishingTargets {
		if destinationID := strings.TrimSpace(target.DestinationID); destinationID != "" {
			resolved = append(resolved, scriptgen.PublishingTarget{DestinationID: destinationID, Platform: target.Platform, ChannelName: target.ChannelName, WorkspaceID: target.WorkspaceID})
			continue
		}
		label := target.ChannelName
		if label == "" {
			label = fmt.Sprintf("workspace %d", target.WorkspaceID)
		}
		if a == nil || a.publishingCatalog == nil {
			return nil, fmt.Errorf("final_job publishing target %d (%s) names no destination_id and no publishing catalog is configured to resolve it", index, label)
		}
		if target.WorkspaceID <= 0 {
			return nil, fmt.Errorf("final_job publishing target %d (%s) needs a workspace_id to resolve a destination", index, label)
		}
		destinationID, err := a.publishingCatalog.ResolveDestinationID(ctx, target.WorkspaceID, target.Platform, target.ChannelName)
		if err != nil {
			return nil, fmt.Errorf("final_job publishing target %d (%s): %w", index, label, err)
		}
		resolved = append(resolved, scriptgen.PublishingTarget{DestinationID: destinationID, Platform: target.Platform, ChannelName: target.ChannelName, WorkspaceID: target.WorkspaceID})
	}
	return resolved, nil
}

// SetRendererCapabilitySource wires the live RenderingGen queue inventory used
// to gate explicit image effects before TTS/media work begins.
func (a *RemoteFinalJobAdapter) SetRendererCapabilitySource(source finalJobRendererCapabilitySource) {
	if a != nil {
		a.rendererCapabilities = source
	}
}

// SetMediaPreflighter installs the Rust mediaexec.v2 validator used before a
// final-job PREPARE. The compiled plan is already sealed here, so the request
// checks the exact track windows that will be sent to the Master.
func (a *RemoteFinalJobAdapter) SetMediaPreflighter(preflighter finalJobMediaPreflighter) {
	if a != nil {
		a.preflight = preflighter
	}
}

// finalJobSegmentHandoffTracer is the optional handoff-scoped timing surface of
// the fragment preparer. It lives here, not in the capability port, because the
// scope is a wiring detail: the capability receives only the resulting block.
// A preparer that cannot report fragment phases leaves the block nil instead of
// claiming zero work.
type finalJobSegmentHandoffTracer interface {
	BeginHandoff(context.Context) (context.Context, uint64)
	Timing(scope uint64) scriptgen.RemoteFinalJobSegmentPrepTiming
}

// SetVideoSegmentPreparer installs the local fragment certifier for
// Producer-owned clips and overlays. The payload builder explicitly skips
// stock-pool slots, so this component never lists or opens stock Drive files.
func (a *RemoteFinalJobAdapter) SetVideoSegmentPreparer(preparer scriptgen.FinalJobVideoSegmentPreparer) {
	if a != nil {
		a.segments = preparer
	}
}

// finalJobResolveCall is one in-progress resolution. `done` is closed exactly
// once, after ref/err are written, so a waiter needs no further lock.
type finalJobResolveCall struct {
	done chan struct{}
	ref  map[string]any
	err  error
}

// RemoteFinalJobConfig contains the resolved service dependencies. The app
// composition root owns ComposeRoot traversal; this package owns the handoff.
type RemoteFinalJobConfig struct {
	TempRoot     string
	Media        *pgmedia.MediaSearcher
	Stock        drive.Reader
	Client       *remotejob.Client
	AttachBudget time.Duration
	QueueBudget  time.Duration
	// ArtifactToken is the bearer for the final artifact GET. Empty disables
	// automatic download; the finalizer then fails closed instead of silently
	// completing a final job without its video.
	ArtifactToken string
}

func NewRemoteFinalJobAdapter(cfg RemoteFinalJobConfig) (*RemoteFinalJobAdapter, error) {
	if cfg.Media == nil || cfg.Stock == nil || cfg.Client == nil {
		return nil, fmt.Errorf("remote final-job adapter requires media search, Drive stock reader, and client")
	}
	if cfg.AttachBudget <= 0 {
		cfg.AttachBudget = defaultFinalJobAttachBudget
	}
	if cfg.QueueBudget < 0 {
		return nil, fmt.Errorf("remote final-job queue budget cannot be negative")
	}
	cfg.Client.QueueTimeout = cfg.QueueBudget
	if strings.TrimSpace(cfg.TempRoot) == "" {
		return nil, fmt.Errorf("remote final-job adapter requires configured persistent temp root")
	}
	return &RemoteFinalJobAdapter{tempRoot: strings.TrimSpace(cfg.TempRoot), media: cfg.Media, stock: cfg.Stock, client: cfg.Client, attachBudget: cfg.AttachBudget, queueBudget: cfg.QueueBudget, artifactToken: strings.TrimSpace(cfg.ArtifactToken)}, nil
}

// SetPrepareCheckpoint wires the durable PREPARE receipt writer. FINALIZE is
// forbidden until this callback succeeded, so a process that dies between the
// two phases can only resume the job whose id was actually saved.
func (a *RemoteFinalJobAdapter) SetPrepareCheckpoint(checkpoint func(context.Context, string, *scriptgen.GenerateResult, scriptgen.RemoteFinalJobResult) error) {
	if a != nil {
		a.prepareCheckpoint = checkpoint
	}
}

func (a *RemoteFinalJobAdapter) BaseURL() string {
	if a == nil || a.client == nil {
		return ""
	}
	return a.client.BaseURL
}

// masterHandoffCredential reads the M2M token and Master URL the final-job
// handoff uses. It is the ONE place that knows the two spellings of the token
// (inline secret or credentials file) and the HTTPS requirement, because the
// catalog read and the job submit must present the same credential: a
// deployment that lists channels with a token that cannot deliver is the
// failure this selector removes.
func masterHandoffCredential() (baseURL, token string, err error) {
	token = strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_M2M_SECRET"))
	if token == "" {
		path := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_CREDENTIALS_FILE"))
		if path == "" {
			home, _ := os.UserHomeDir()
			path = filepath.Join(home, "creator-77-master.env")
		}
		token, err = remotejob.ReadTokenFile(path)
		if err != nil {
			return "", "", err
		}
	}
	baseURL = strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_MASTER_URL"))
	if baseURL == "" {
		baseURL = defaultFinalJobMasterURL
	}
	masterURL, parseErr := url.Parse(baseURL)
	if parseErr != nil || masterURL == nil || masterURL.Scheme != "https" || masterURL.Host == "" {
		return "", "", fmt.Errorf("remote final-job master URL must use HTTPS")
	}
	return baseURL, token, nil
}

func NewRemoteFinalJobAdapterFromEnvironment(media *pgmedia.MediaSearcher, stock drive.Reader, tempRoot string) (*RemoteFinalJobAdapter, error) {
	if media == nil || stock == nil {
		return nil, fmt.Errorf("remote final-job handoff requires the media SSOT and Drive stock reader")
	}
	if strings.TrimSpace(os.Getenv("OBJECTSTORE_PUBLIC_URL")) == "" {
		return nil, fmt.Errorf("remote final-job HTTPS handoff requires OBJECTSTORE_PUBLIC_URL; only stock assets may use Drive")
	}
	base, token, err := masterHandoffCredential()
	if err != nil {
		return nil, err
	}
	budget, err := finalJobAttachBudget()
	if err != nil {
		return nil, err
	}
	queueBudget, err := finalJobQueueBudget()
	if err != nil {
		return nil, err
	}
	artifactToken := strings.TrimSpace(knobs.String("VELOX_ARTIFACT_TOKEN"))
	if artifactToken == "" {
		artifactToken = strings.TrimSpace(knobs.String("VELOX_MASTER_ADMIN_TOKEN"))
	}
	return NewRemoteFinalJobAdapter(RemoteFinalJobConfig{
		TempRoot: tempRoot, Media: media, Stock: stock, Client: remotejob.New(base, token),
		AttachBudget: budget, QueueBudget: queueBudget, ArtifactToken: artifactToken,
	})
}
