package script

import (
	"context"
	"errors"
	"strings"
	"testing"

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
