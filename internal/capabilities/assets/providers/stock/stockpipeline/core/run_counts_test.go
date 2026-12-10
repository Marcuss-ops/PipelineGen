package core

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

func TestDeriveRunCountsUsesCompletedStages(t *testing.T) {
	input := &RunInput{DirectURLs: []string{"a", "b"}}
	state := &RunState{
		Plan:         []ClipPlan{{SourceID: "a"}, {SourceID: "a"}, {SourceID: "b"}},
		StagedAssets: []*assets.StagedAsset{{SourceID: "a"}, {SourceID: "b"}},
		CutPaths:     []string{"one", "two", "three"},
		Published:    []ChunkState{{}, {}, {}},
		FinalStatus:  job.StatusSucceeded,
	}
	got := DeriveRunCounts(input, state)
	if got.RequestedVideoCount != 2 || got.SelectedVideoCount != 2 || got.DownloadedVideoCount != 2 {
		t.Fatalf("source counts = %+v", got)
	}
	if got.PlannedClipCount != 3 || got.CreatedClipCount != 3 || got.PublishedClipCount != 3 || got.IndexedClipCount != 3 {
		t.Fatalf("clip counts = %+v", got)
	}
	if got.ClipsProduced != 3 {
		t.Fatalf("clips_produced = %d, want 3 (created clips)", got.ClipsProduced)
	}
}

func TestValidateRunCountsRejectsPartialSuccess(t *testing.T) {
	if err := ValidateRunCounts(RunCounts{
		SelectedVideoCount: 10, DownloadedVideoCount: 10,
		PlannedClipCount: 150, CreatedClipCount: 150,
		PublishedClipCount: 149, PersistedClipCount: 149, IndexedClipCount: 149,
	}); err == nil {
		t.Fatal("expected partial publication to prevent SUCCEEDED")
	}
}

func TestValidateRunCountsAcceptsCompleteRun(t *testing.T) {
	if err := ValidateRunCounts(RunCounts{
		SelectedVideoCount: 10, DownloadedVideoCount: 10,
		PlannedClipCount: 150, CreatedClipCount: 150,
		PublishedClipCount: 150, PersistedClipCount: 150, IndexedClipCount: 150,
	}); err != nil {
		t.Fatalf("complete run rejected: %v", err)
	}
}

func TestDeriveRunCountsSectionsOnlyUsesSourceIDForStagedSources(t *testing.T) {
	input := &RunInput{
		DirectURLs:   []string{"source"},
		DownloadMode: "sections_only",
	}
	state := &RunState{
		Plan: []ClipPlan{
			{SourceID: "source", StageKey: "planner:clip:0"},
			{SourceID: "source", StageKey: "planner:clip:1"},
		},
		StagedAssets: []*assets.StagedAsset{{SourceID: "source"}},
	}

	got := DeriveRunCounts(input, state)
	if got.SelectedVideoCount != 1 || got.DownloadedVideoCount != 1 {
		t.Fatalf("source counts = %+v, want selected=1 downloaded=1", got)
	}
}
