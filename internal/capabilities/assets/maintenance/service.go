package maintenance

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"syscall"
	"time"

	jobscheduling "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/scheduling"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/assettree"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/deletion"
	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assetindex"
)

// ForegroundPressureReader reports how many foreground production jobs are
// active. The maintenance handler defers while it is positive; it never owns
// the jobs plane and never assigns work.
type ForegroundPressureReader interface {
	ActiveForegroundJobs(ctx context.Context) (int, error)
}

// ForegroundJobLister is the narrow read surface of the jobs service.
type ForegroundJobLister interface {
	List(ctx context.Context, filter kerneljob.Filter) ([]kerneljob.Job, error)
}

// NewJobListerPressure adapts the existing jobs service to the pressure port.
// Any non-zero count of a foreground type is pressure; maintenance and
// reconciliation types are deliberately excluded so a running cleanup cannot
// defer itself forever.
func NewJobListerPressure(lister ForegroundJobLister) ForegroundPressureReader {
	if lister == nil {
		return nil
	}
	return jobListerPressure{lister: lister}
}

type jobListerPressure struct {
	lister ForegroundJobLister
}

func (p jobListerPressure) ActiveForegroundJobs(ctx context.Context) (int, error) {
	status := kerneljob.StatusRunning
	jobs, err := p.lister.List(ctx, kerneljob.Filter{Status: &status, Limit: 500})
	if err != nil {
		return 0, err
	}
	active := 0
	for _, job := range jobs {
		if IsForegroundJobType(job.Type) {
			active++
		}
	}
	return active, nil
}

// IsForegroundJobType classifies the production types whose CPU/GPU/disk
// pressure the maintenance gate yields to. Lease renewal, reconciliation and
// the stale-job sweeper are intentionally absent: they are essential and never
// deferred.
func IsForegroundJobType(jobType string) bool {
	switch jobType {
	case "script.generate", "script.generate.item", "script.generate_item",
		"clip.render", "images.generate", "media.generate",
		"voiceover.batch", "voiceover.generate", "voiceover.generate_item", "voiceover.generate.item",
		"voiceover.promo", "youtube_clip.extract":
		return true
	default:
		return false
	}
}

const (
	defaultMaintenanceMaxDeferral = 30 * time.Minute
	backupMaintenanceMaxDeferral  = 2 * time.Hour
	defaultMaintenanceDeferDelay  = 5 * time.Minute
	// Emergency disk threshold: below this, cleanup runs even during a
	// production. A full disk is an outage, not a deferrable chore.
	maintenanceEmergencyDiskFreeBytes int64 = 15 << 30
)

// DriveFileChecker is the minimal interface needed by deep_cleanup.
type DriveFileChecker interface {
	FileIsNotTrashed(ctx context.Context, fileID string) (bool, error)
}

// Service coordinates system-wide maintenance tasks. Required dependencies are
// fixed at construction time; optional cleanup tuning remains explicit.
type Service struct {
	cfg            *config.Config
	log            *zap.Logger
	assetIndexSvc  *assetindex.Service
	assetTreeSvc   *assettree.Service
	deletionSvc    *deletion.DeletionService
	jobsSvc        *appjobs.Service
	driveFileCheck DriveFileChecker
	repos          []assets.MaintenanceRepository

	// deepCleanupBatch caps how many rows per pass to keep the maintenance
	// job from monopolising the DB. Zero means use the default.
	deepCleanupBatch int

	// Foreground admission gate. foreground == nil keeps the historical
	// timer-only behaviour (tests and partial deploys).
	foreground    ForegroundPressureReader
	diskFree      func() (int64, error)
	now           func() time.Time
	maxDeferral   time.Duration
	deferralDelay time.Duration
	deferredSince time.Time
	deferredMu    sync.Mutex
	// runCleanup is the test seam over RunCleanup; nil uses the real path.
	runCleanup func(context.Context, bool, bool) (map[string]any, error)
}

// NewService creates a maintenance service with all required collaborators.
func NewService(
	cfg *config.Config,
	log *zap.Logger,
	assetIndexSvc *assetindex.Service,
	assetTreeSvc *assettree.Service,
	deletionSvc *deletion.DeletionService,
	jobsSvc *appjobs.Service,
	repos ...assets.MaintenanceRepository,
) *Service {
	return &Service{
		cfg:           cfg,
		log:           log,
		assetIndexSvc: assetIndexSvc,
		assetTreeSvc:  assetTreeSvc,
		deletionSvc:   deletionSvc,
		jobsSvc:       jobsSvc,
		repos:         repos,
		diskFree:      defaultDiskFreeBytes,
		now:           time.Now,
		maxDeferral:   defaultMaintenanceMaxDeferral,
		deferralDelay: defaultMaintenanceDeferDelay,
	}
}

// SetForegroundPressureReader wires the admission gate. Without it the
// service keeps the legacy timer-only behaviour.
func (s *Service) SetForegroundPressureReader(reader ForegroundPressureReader) {
	if s == nil {
		return
	}
	s.foreground = reader
}

// SetDiskFreeReader overrides the free-space probe (tests / non-Linux hosts).
func (s *Service) SetDiskFreeReader(fn func() (int64, error)) {
	if s == nil {
		return
	}
	s.diskFree = fn
}

// SetMaintenanceDeferral overrides the anti-starvation window and the delay
// requested on each deferral. Zero keeps the defaults.
func (s *Service) SetMaintenanceDeferral(maxDeferral, delay time.Duration) {
	if s == nil {
		return
	}
	if maxDeferral > 0 {
		s.maxDeferral = maxDeferral
	}
	if delay > 0 {
		s.deferralDelay = delay
	}
}

func defaultDiskFreeBytes() (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil {
		return 0, err
	}
	return int64(stat.Bavail) * int64(stat.Bsize), nil
}

// shouldDefer is the admission decision. It returns false (run now) when:
//   - no pressure reader is wired or no foreground job is active;
//   - free disk is below the emergency threshold (cleanup must run);
//   - the deferral has lasted MaxDeferral (anti-starvation).
func (s *Service) shouldDefer(ctx context.Context, label string) bool {
	if s == nil || s.foreground == nil {
		return false
	}
	active, err := s.foreground.ActiveForegroundJobs(ctx)
	if err != nil || active <= 0 {
		s.resetDeferral()
		return false
	}
	if s.lowDisk() {
		s.resetDeferral()
		return false
	}
	max := s.maxDeferral
	if max <= 0 {
		max = defaultMaintenanceMaxDeferral
	}
	if label == "backup" {
		max = backupMaintenanceMaxDeferral
	}
	now := time.Now()
	if s.now != nil {
		now = s.now()
	}
	s.deferredMu.Lock()
	defer s.deferredMu.Unlock()
	if s.deferredSince.IsZero() {
		s.deferredSince = now
	}
	if now.Sub(s.deferredSince) >= max {
		// Anti-starvation: a continuous production must not postpone
		// maintenance forever. The caller runs at concurrency 1.
		s.deferredSince = time.Time{}
		return false
	}
	return true
}

func (s *Service) lowDisk() bool {
	if s == nil || s.diskFree == nil {
		return false
	}
	free, err := s.diskFree()
	if err != nil {
		return false
	}
	return free >= 0 && free < maintenanceEmergencyDiskFreeBytes
}

func (s *Service) resetDeferral() {
	s.deferredMu.Lock()
	s.deferredSince = time.Time{}
	s.deferredMu.Unlock()
}

// SetDriveFileChecker wires the optional Drive-side existence check used by
// deep_cleanup. Leave nil to skip the Drive orphan pass.
// SetDeepCleanupBatch overrides the per-pass row cap (default 1000).
// HandleJob processes system maintenance jobs.
func (s *Service) HandleJob(ctx context.Context, job *appjobs.Job, tools *appjobs.JobTools) (map[string]any, error) {
	s.log.Info("Handling maintenance job", zap.String("job_id", job.ID))

	var payload struct {
		Deep   bool   `json:"deep"`
		DryRun bool   `json:"dry_run"`
		Label  string `json:"label"`
	}
	if len(job.Payload) > 0 {
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			return nil, fmt.Errorf("failed to unmarshal maintenance payload: %w", err)
		}
	}

	if s.shouldDefer(ctx, payload.Label) {
		s.log.Info("maintenance deferred: foreground production active",
			zap.String("job_id", job.ID),
			zap.String("label", payload.Label))
		delay := s.deferralDelay
		if delay <= 0 {
			delay = defaultMaintenanceDeferDelay
		}
		return nil, kerneljob.DeferredAfter(delay, "foreground production active")
	}

	if tools.Progress != nil {
		tools.Progress(10, "Starting system maintenance")
	}

	results, err := s.runCleanupNow(ctx, payload.Deep, payload.DryRun)
	if err != nil {
		return nil, err
	}

	if tools.Progress != nil {
		tools.Progress(100, "System maintenance completed")
	}

	return results, nil
}

func (s *Service) runCleanupNow(ctx context.Context, deep, dryRun bool) (map[string]any, error) {
	if s.runCleanup != nil {
		return s.runCleanup(ctx, deep, dryRun)
	}
	return s.RunCleanup(ctx, deep, dryRun)
}

// RegisterHandler registers the maintenance job handler.
func (s *Service) RegisterHandler() error {
	if s.jobsSvc != nil {
		if err := s.jobsSvc.RegisterHandler(jobscheduling.TypeSystemCleanup, appjobs.HandlerFunc(s.HandleJob)); err != nil {
			return err
		}
		s.log.Info("Registered system maintenance job handler")
	}
	return nil
}
