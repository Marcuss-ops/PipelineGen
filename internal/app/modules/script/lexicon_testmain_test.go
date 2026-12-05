package script

import (
	"os"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/linguistics"
)

// The test process installs the same Rust-generated lexicon snapshot the
// composition root uses; no test-only word lists are allowed. Segment-budget
// validation resolves the stop-word projection once per run, so a segmented
// test with a positive target needs the real registry installed.
func TestMain(m *testing.M) {
	profiles, err := linguistics.NewProfiles()
	if err != nil {
		panic(err)
	}
	if err := linguistics.SetDefaultProfiles(profiles); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
