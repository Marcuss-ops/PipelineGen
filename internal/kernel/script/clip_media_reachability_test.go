package script

import (
	"strings"
	"testing"
)

// TestClipMediaProblemsTreatsResolvedDriveAsUsable pins the Gratteri r7 fix:
// a clip with no local binary but a resolvable Drive copy goes through the
// normal Drive materialization lane, so the preflight must not emit the stale
// "copia Drive disponibile ... solo drive-only" warning for it.
func TestClipMediaProblemsTreatsResolvedDriveAsUsable(t *testing.T) {
	problems, warnings := ClipMediaProblems(ClipMediaReachability{
		ClipID:       "yt_4IpB8dN6p9Y_164_176_v1",
		DriveLink:    "https://drive.google.com/file/d/yt_4IpB8dN6p9Y_164_176_v1/view",
		HasDriveFile: true,
	})
	if len(problems) != 0 || len(warnings) != 0 {
		t.Fatalf("resolved Drive clip produced problems=%v warnings=%v, want none", problems, warnings)
	}
}

// TestClipMediaProblemsTreatsUsableLocalAsResolved guards the other lane.
func TestClipMediaProblemsTreatsUsableLocalAsResolved(t *testing.T) {
	problems, warnings := ClipMediaProblems(ClipMediaReachability{
		ClipID:       "yt_R4cvKf7y3e8_1850_1901_v1",
		LocalPath:    "data/media/clips/yt_R4cvKf7y3e8_1850_1901_v1.mp4",
		HasLocalFile: true,
	})
	if len(problems) != 0 || len(warnings) != 0 {
		t.Fatalf("usable local clip produced problems=%v warnings=%v, want none", problems, warnings)
	}
}

// TestClipMediaProblemsNamesUnreachableClip keeps the fatal case: no local
// binary and no Drive identity cannot render and must name the clip.
func TestClipMediaProblemsNamesUnreachableClip(t *testing.T) {
	problems, warnings := ClipMediaProblems(ClipMediaReachability{ClipID: "missing-clip"})
	if len(warnings) != 0 {
		t.Fatalf("unreachable clip warnings = %v, want none", warnings)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "missing-clip") || !strings.Contains(problems[0], "non è reidratabile") {
		t.Fatalf("unreachable clip problems = %v", problems)
	}
}

// TestClipMediaProblemsFlagsDriveRowWithoutUsableLink keeps the honest
// degradation case: the catalog says a Drive copy exists but no usable link
// could be projected, so the operator must rehydrate it.
func TestClipMediaProblemsFlagsDriveRowWithoutUsableLink(t *testing.T) {
	problems, warnings := ClipMediaProblems(ClipMediaReachability{
		ClipID:       "drive-row-no-link",
		HasDriveFile: true,
	})
	if len(problems) != 0 {
		t.Fatalf("missing-link clip problems = %v, want none", problems)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "senza drive_link") {
		t.Fatalf("missing-link clip warnings = %v", warnings)
	}
}
