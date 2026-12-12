package script

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type backgroundAvailabilityStub struct {
	available bool
	reason    string
	err       error
	asked     []string
}

func (s *backgroundAvailabilityStub) BackgroundAvailable(_ context.Context, assetID string) (bool, string, error) {
	s.asked = append(s.asked, assetID)
	return s.available, s.reason, s.err
}

func backgroundPreflightReport(t *testing.T, mode, assetID string, reader BackgroundAvailabilityReader) preflightReport {
	t.Helper()
	h := &HandlerGenerate{}
	h.SetBackgroundPreflight(reader)
	report := preflightReport{}
	h.collectPreflightBackground(context.Background(), &scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{
			ID: "item-1",
			Output: scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{
				Background: &scriptpkg.VideoBackgroundSpec{Mode: mode, AssetID: assetID},
			}},
		}},
	}, &report)
	return report
}

func TestPreflightRejectsUnavailableBackgroundPlate(t *testing.T) {
	reader := &backgroundAvailabilityStub{available: false, reason: "HTTP 404"}
	report := backgroundPreflightReport(t, "asset", "drive-background-04", reader)
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "BACKGROUND_PLATE_UNAVAILABLE") {
		t.Fatalf("errors = %v, want BACKGROUND_PLATE_UNAVAILABLE", report.Errors)
	}
	if !strings.Contains(report.Errors[0], "HTTP 404") {
		t.Fatalf("error lost the reason: %s", report.Errors[0])
	}
	if report.BackgroundResolved != "drive-background-04" {
		t.Fatalf("background_resolved = %q", report.BackgroundResolved)
	}
}

// backgroundAvailabilitySet answers per plate and exposes the adapter the
// policy selection uses, so the fallback path is exercised exactly as in the
// wired gate.
type backgroundAvailabilitySet struct {
	available map[string]bool
	asked     []string
}

func (s *backgroundAvailabilitySet) BackgroundAvailable(_ context.Context, assetID string) (bool, string, error) {
	s.asked = append(s.asked, assetID)
	if s.available[assetID] {
		return true, "", nil
	}
	return false, "Drive metadata: HTTP 404", nil
}

func (s *backgroundAvailabilitySet) AvailableFunc() func(string) bool {
	return func(assetID string) bool {
		s.asked = append(s.asked, assetID)
		return s.available[assetID]
	}
}

func implicitBackgroundPreflightReport(t *testing.T, reader BackgroundAvailabilityReader) (preflightReport, string) {
	t.Helper()
	h := &HandlerGenerate{}
	h.SetBackgroundPreflight(reader)
	report := preflightReport{}
	h.collectPreflightBackground(context.Background(), &scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{ID: "item-1"}},
	}, &report)
	preferred, err := mediaregistry.DefaultEditingAssetsPolicy().SelectBackground("")
	if err != nil {
		t.Fatalf("preferred plate: %v", err)
	}
	return report, preferred.ID
}

// TestPreflightFallsBackWhenImplicitPlateUnavailable pins ticket 01/02: a plate
// the payload never asked for must never block the job. The fallback is
// reported, so a green run does not hide it.
func TestPreflightFallsBackWhenImplicitPlateUnavailable(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	// The fallback must walk the same deterministic rotation the selector uses,
	// so the neighbour is read from the selection order and not from the pool
	// order: a pool-order neighbour made this test unsatisfiable.
	// Refusing every plate is the way to read the whole rotation back: the
	// skipped list is the selection order.
	_, rotation, err := policy.SelectAvailableBackground("", "", func(string) bool { return false })
	if !errors.Is(err, mediaregistry.ErrNoAvailableBackground) {
		t.Fatalf("rotation: %v", err)
	}
	if len(rotation) < 2 {
		t.Fatalf("rotation too short to fall back: %v", rotation)
	}
	preferred, skipped := rotation[0], rotation[1]
	if skipped == preferred {
		t.Fatalf("rotation repeats the preferred plate: %v", rotation)
	}
	reader := &backgroundAvailabilitySet{available: map[string]bool{skipped: true}}

	report, _ := implicitBackgroundPreflightReport(t, reader)
	if len(report.Errors) != 0 {
		t.Fatalf("implicit unavailable plate produced errors: %v", report.Errors)
	}
	if report.BackgroundResolved != skipped {
		t.Fatalf("resolved %q, want the rotation neighbour %q", report.BackgroundResolved, skipped)
	}
	if report.BackgroundFallbackFrom != preferred {
		t.Fatalf("fallback from %q, want %q", report.BackgroundFallbackFrom, preferred)
	}
	if report.BackgroundFallbackFrom == "" {
		t.Fatalf("fallback not recorded: resolved=%q warnings=%v", report.BackgroundResolved, report.Warnings)
	}
	if len(report.Warnings) == 0 || !strings.Contains(strings.Join(report.Warnings, " "), "BACKGROUND_PLATE_FALLBACK") {
		t.Fatalf("warnings = %v, want BACKGROUND_PLATE_FALLBACK", report.Warnings)
	}
}

func TestPreflightWarnsWhenNoImplicitPlateIsAvailable(t *testing.T) {
	reader := &backgroundAvailabilitySet{available: map[string]bool{}}
	report, _ := implicitBackgroundPreflightReport(t, reader)
	if len(report.Errors) != 0 {
		t.Fatalf("no available plate produced errors: %v", report.Errors)
	}
	if len(report.Warnings) == 0 || !strings.Contains(strings.Join(report.Warnings, " "), "BACKGROUND_PLATE_NONE_AVAILABLE") {
		t.Fatalf("warnings = %v, want BACKGROUND_PLATE_NONE_AVAILABLE", report.Warnings)
	}
	if report.BackgroundResolved != "" {
		t.Fatalf("resolved = %q, want empty", report.BackgroundResolved)
	}
}

func TestPreflightSkipsBackgroundCheckForModeNone(t *testing.T) {
	reader := &backgroundAvailabilityStub{available: false}
	report := backgroundPreflightReport(t, "none", "", reader)
	if len(report.Errors) != 0 || len(reader.asked) != 0 {
		t.Fatalf("mode=none checked a plate: errors=%v asked=%v", report.Errors, reader.asked)
	}
}

func TestPreflightNamesResolvedPlateWithoutAReader(t *testing.T) {
	report := backgroundPreflightReport(t, "asset", "drive-background-04", nil)
	if len(report.Errors) != 0 || len(report.Warnings) != 0 {
		t.Fatalf("unwired reader added verdicts: errors=%v warnings=%v", report.Errors, report.Warnings)
	}
	if report.BackgroundResolved != "drive-background-04" {
		t.Fatalf("background_resolved = %q, want the explicit plate", report.BackgroundResolved)
	}
}

func TestPreflightBackgroundReaderErrorIsUnverified(t *testing.T) {
	reader := &backgroundAvailabilityStub{err: errors.New("drive timeout")}
	report := backgroundPreflightReport(t, "asset", "drive-background-04", reader)
	if !report.Unverified || len(report.Errors) != 1 {
		t.Fatalf("reader error = unverified:%v errors:%v", report.Unverified, report.Errors)
	}
}
