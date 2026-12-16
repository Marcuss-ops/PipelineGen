package finaljob

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func reclaimedObjectStore(t *testing.T) (*httptest.Server, *sync.Map) {
	t.Helper()
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	t.Setenv("OBJECTSTORE_SIGNING_SECRET", strings.Repeat("s", 32))
	objects := &sync.Map{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/objects/")
		switch r.Method {
		case http.MethodHead:
			value, ok := objects.Load(key)
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", stringLen(value.([]byte)))
			w.WriteHeader(http.StatusOK)
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			sum := sha256.Sum256(body)
			objects.Store(hex.EncodeToString(sum[:]), body)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("RENDERINGGEN_STORE_URL", server.URL)
	return server, objects
}

func stringLen(b []byte) string {
	return strings.TrimSpace(strings.Join([]string{strconvItoa(len(b))}, ""))
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// A reclaimed object is republished from verified local bytes through the
// publisher that owns the local file (RenderArtifact no longer carries a
// producer-local path; see ticket postmortem-sessione-20261215/07 Fase B.2).
func TestFinalJobLocalObjectRepublishesReclaimedObjectFromLocalBytes(t *testing.T) {
	_, objects := reclaimedObjectStore(t)
	contents := []byte("certified fragment bytes")
	sum := sha256.Sum256(contents)
	sha := hex.EncodeToString(sum[:])
	localPath := filepath.Join(t.TempDir(), "fragment.mp4")
	if err := os.WriteFile(localPath, contents, 0o600); err != nil {
		t.Fatalf("write local artifact: %v", err)
	}
	if err := publishFinalJobLocalObject(context.Background(), localPath, sha, int64(len(contents))); err != nil {
		t.Fatalf("reclaimed object with local bytes was not republished: %v", err)
	}
	if _, ok := objects.Load(sha); !ok {
		t.Fatalf("object %s was not republished to the object store", sha)
	}
}

func TestFinalJobRenderArtifactRefReclaimedObjectWithoutLocalCopyNamesRemedy(t *testing.T) {
	_, _ = reclaimedObjectStore(t)
	sha := strings.Repeat("d", 64)
	artifact := &contract.RenderArtifact{
		ID: "fragment-gone", SHA256: sha, StorageKey: sha, SizeBytes: 4096,
		DurationUS: 2_000_000, FrameCount: 48, FPSNum: 24, FPSDen: 1,
	}
	_, err := finalJobRenderArtifactRef(context.Background(), artifact)
	if err == nil {
		t.Fatal("missing local copy and missing object were signed")
	}
	for _, want := range []string{sha, "component=objectstore", "re-render the artifact or restore the object", "remedy"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
}
