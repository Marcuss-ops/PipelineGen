package drive

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
)

func TestResolveOnboardCanonicalCommitterFailsFastWithoutMediaBackend(t *testing.T) {
	cases := []struct {
		name string
		root *wiring.ComposeRoot
	}{
		{name: "nil root", root: nil},
		{name: "no canonical writer and media db", root: &wiring.ComposeRoot{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			committer, err := resolveOnboardCanonicalCommitter(tc.root)
			if err == nil || committer != nil {
				t.Fatalf("got committer=%v err=%v, want fail-fast error", committer, err)
			}
			if !strings.Contains(err.Error(), "PIPELINEGEN_MEDIA_POSTGRES_ENABLED") {
				t.Fatalf("error does not name the required env variable: %v", err)
			}
		})
	}
}
