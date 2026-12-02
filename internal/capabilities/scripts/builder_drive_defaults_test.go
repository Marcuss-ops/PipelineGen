package scriptgeneration

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func boolPtr(value bool) *bool { return &value }

// TestScriptJSONDrivePublicationDefaultsToLocal is Ticket 03: script.json is
// local unless the caller opts in. Historically the flag was an opt-out bool,
// so every payload that said nothing published it.
func TestScriptJSONDrivePublicationDefaultsToLocal(t *testing.T) {
	skip := resolveScriptJSONDrivePublication(scriptpkg.OutputSpec{})
	if skip == nil || !*skip {
		t.Fatalf("skip = %v, want true (local-only default)", skip)
	}
}

// TestScriptJSONDrivePublicationOptIn publishes again on explicit request.
func TestScriptJSONDrivePublicationOptIn(t *testing.T) {
	skip := resolveScriptJSONDrivePublication(scriptpkg.OutputSpec{PublishScriptJSONToDrive: true})
	if skip == nil || *skip {
		t.Fatalf("skip = %v, want false (explicit upload)", skip)
	}
}

// TestScriptJSONDrivePublicationLegacyFieldWins pins backward compatibility:
// an old payload that wrote skip_script_json_drive_publication:false keeps
// publishing, and one that wrote true keeps skipping, regardless of the new
// opt-in field.
func TestScriptJSONDrivePublicationLegacyFieldWins(t *testing.T) {
	cases := []struct {
		name     string
		output   scriptpkg.OutputSpec
		wantSkip bool
	}{
		{"legacy false publishes", scriptpkg.OutputSpec{SkipScriptJSONDrivePublication: boolPtr(false)}, false},
		{"legacy true stays local", scriptpkg.OutputSpec{SkipScriptJSONDrivePublication: boolPtr(true)}, true},
		{"legacy false beats new opt-in", scriptpkg.OutputSpec{SkipScriptJSONDrivePublication: boolPtr(false), PublishScriptJSONToDrive: true}, false},
		{"legacy true beats new opt-in", scriptpkg.OutputSpec{SkipScriptJSONDrivePublication: boolPtr(true), PublishScriptJSONToDrive: true}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			skip := resolveScriptJSONDrivePublication(tc.output)
			if skip == nil || *skip != tc.wantSkip {
				t.Fatalf("skip = %v, want %v", skip, tc.wantSkip)
			}
		})
	}
}
