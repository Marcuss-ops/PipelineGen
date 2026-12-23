package script

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

// TestRestartDeliveryBySHAVerifiesArtifactIdentity pins the delivery-only
// restart boundary: a mismatched SHA must never attach (and therefore never
// redeliver) a different render.
func TestRestartDeliveryBySHAVerifiesArtifactIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method %s", r.Method)
		}
		_, _ = w.Write([]byte(`{"job_id":"job-1","status":"SUCCEEDED","delivery_status":"BLOCKED_AUTH","artifact_url":"https://master/artifact","artifact_size_bytes":10,"sha256":"` + strings.Repeat("b", 64) + `"}`))
	}))
	defer server.Close()

	adapter := &RemoteFinalJobAdapter{client: remotejob.New(server.URL, "test-token")}
	_, err := adapter.RestartDeliveryBySHA(context.Background(), "job-1", strings.Repeat("a", 64), scriptgen.GenerateRequest{})
	if err == nil || !strings.Contains(err.Error(), "does not match expected") {
		t.Fatalf("mismatched SHA must be refused, got %v", err)
	}
}
