package renderinggen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// TestEnsureBundledFontObjectsUploadsMissingFonts pins ticket 27's code-level
// fix: when retention has evicted shared font objects, the producer re-uploads
// them from the bundled asset root instead of failing every render with
// "workspace: resolve <sha>: object not found".
func TestEnsureBundledFontObjectsUploadsMissingFonts(t *testing.T) {
	var mu sync.Mutex
	heads := 0
	puts := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodHead:
			heads++
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			puts[r.URL.Path]++
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	if err := ensureBundledFontObjects(context.Background(), server.URL); err != nil {
		t.Fatalf("ensureBundledFontObjects: %v", err)
	}
	if len(puts) != len(canonicalFonts) {
		t.Fatalf("uploaded %d font objects, want all %d canonical fonts", len(puts), len(canonicalFonts))
	}
	if heads != len(canonicalFonts) {
		t.Fatalf("HEAD probes = %d, want one per canonical font (%d)", heads, len(canonicalFonts))
	}

	// A second job on the same process must not repeat the fleet scan: font
	// bytes are immutable and content-addressed, so one successful heal is
	// final until the process restarts.
	if err := ensureBundledFontObjects(context.Background(), server.URL); err != nil {
		t.Fatalf("second ensureBundledFontObjects: %v", err)
	}
	if heads != len(canonicalFonts) {
		t.Fatalf("HEAD probes after the healed fleet = %d, want the memoized %d", heads, len(canonicalFonts))
	}
}

// TestEnsureBundledFontObjectsSkipsPresentFonts certifies the precise upload
// surface: only the objects the store no longer holds are written.
func TestEnsureBundledFontObjectsSkipsPresentFonts(t *testing.T) {
	font, err := ResolveFontAsset(FontInter)
	if err != nil {
		t.Fatalf("ResolveFontAsset(%s): %v", FontInter, err)
	}
	var mu sync.Mutex
	puts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodHead:
			if r.URL.Path == "/objects/"+font.Hash {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			puts++
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	if err := ensureBundledFontObjects(context.Background(), server.URL); err != nil {
		t.Fatalf("ensureBundledFontObjects: %v", err)
	}
	if puts != len(canonicalFonts)-1 {
		t.Fatalf("uploads = %d, want %d (the present font must be skipped)", puts, len(canonicalFonts)-1)
	}
}
