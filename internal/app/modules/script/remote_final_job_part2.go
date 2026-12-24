package script

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/app/knobs"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

func optionalFloat64(value float64, reported bool) *float64 {
	if !reported {
		return nil
	}
	return &value
}

// mergeFinalJobTiming adds the phases only one side observed: the handoff is
// measured locally, the queue/execution/poll phases come from the attach. The
// capability owns the merge (see RemoteFinalJobTiming.Merge) so the runner's
// resume path cannot drop the handoff.
func mergeFinalJobTiming(base, extra *scriptgen.RemoteFinalJobTiming) *scriptgen.RemoteFinalJobTiming {
	return base.Merge(extra)
}

// finalJobCapabilityError maps the transport's deterministic 422 capability
// verdict onto the capability-owned sentinel. It is used on the PREPARE and
// FINALIZE paths, where the wait mapper is not on the call stack.
func finalJobCapabilityError(err error) error {
	if errors.Is(err, remotejob.ErrRemoteCapabilityUnavailable) {
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobCapabilityMissing, err)
	}
	return err
}

// finalJobWaitError maps the transport's "not terminal yet" sentinel onto the
// capability-owned one, so the runner branches on a typed error it owns without
// importing the transport package. Both sentinels stay in the chain (`%w`
// twice): the capability matches the one it owns, the wiring keeps the
// transport's for logs. A terminal Master failure or a transport fault passes
// through unchanged.
func finalJobWaitError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, remotejob.ErrRemoteCapabilityUnavailable) {
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobCapabilityMissing, err)
	}
	if errors.Is(err, remotejob.ErrRemoteInvalidPlan) {
		// A rejected plan is not a stale identity: report it as its own terminal
		// class so the run fails on the plan instead of rotating the attempt.
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobInvalidPlan, err)
	}
	if errors.Is(err, remotejob.ErrRemoteJobCancelled) {
		// A cancelled FINALIZE is the owner's terminal verdict. Unlike a
		// cancelled PREPARE (stale receipt, fresh identity allowed), replaying
		// the same durable run must never start a new preparation. Both
		// sentinels stay in the chain so the structured Master fields survive.
		return fmt.Errorf("%w: %w", scriptgen.ErrRemoteJobCancelled, err)
	}
	if errors.Is(err, remotejob.ErrRemoteStaleJob) {
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobStaleReceipt, err)
	}
	if errors.Is(err, remotejob.ErrRemotePending) {
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobPending, err)
	}
	return err
}

// keepFinalJobEnvelopes writes the exact prepare/finalize envelopes to
// VELOX_FINAL_JOB_DUMP_DIR when it is set. A copy-only rejection from the
// worker names a cache path on a machine this Producer cannot read, so the only
// way to answer "which segment was that" is the plan that produced it. Off by
// default: the envelopes carry script text and asset locators.
func keepFinalJobEnvelope(runID, phase string, body map[string]any) {
	dir := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_DUMP_DIR"))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("final_job envelope dump dir %s: %v", dir, err)
		return
	}
	raw, err := json.MarshalIndent(body, "", "  ")
	if err != nil {
		log.Printf("final_job envelope dump %s: %v", phase, err)
		return
	}
	key, _ := body["idempotency_key"].(string)
	key = strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(strings.TrimSpace(key))
	if key == "" {
		key = "unknown-key"
	}
	path := filepath.Join(dir, runID+"-"+phase+"-"+key+".json")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if !errors.Is(err, os.ErrExist) {
			log.Printf("final_job envelope dump %s: %v", path, err)
		}
		return
	}
	if _, err := file.Write(raw); err != nil {
		log.Printf("final_job envelope dump %s: %v", path, err)
	}
	if err := file.Close(); err != nil {
		log.Printf("final_job envelope dump %s: %v", path, err)
	}
}

// keepFinalJobEnvelopes is retained for the serial handoff, which records its
// two payloads as one observation. Split PREPARE/FINALIZE uses the phase-local
// append-only writer above so a later phase never rewrites PREPARE evidence.
func keepFinalJobEnvelopes(runID string, prepare, finalize map[string]any) {
	dir := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_DUMP_DIR"))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("final_job envelope dump dir %s: %v", dir, err)
		return
	}
	for name, body := range map[string]map[string]any{"prepare": prepare, "finalize": finalize} {
		raw, err := json.MarshalIndent(body, "", "  ")
		if err != nil {
			log.Printf("final_job envelope dump %s: %v", name, err)
			continue
		}
		path := filepath.Join(dir, runID+"-"+name+".json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			log.Printf("final_job envelope dump %s: %v", path, err)
		}
	}
}
