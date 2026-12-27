package finaljob

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// TestFinalJobRenderArtifactRefUsesTheCertifiedObjectStore pins DEMOL-03 step
// 1: the hand-off payload names the certified object-store locator, never a
// Drive identity, even when the artifact still carries one from a legacy
// producer. The master must be able to consume a rendered overlay without any
// Drive lookup or upload having happened first.
func TestFinalJobRenderArtifactRefUsesTheCertifiedObjectStore(t *testing.T) {
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	t.Setenv("OBJECTSTORE_SIGNING_SECRET", strings.Repeat("s", 32))

	sha := strings.Repeat("a", 64)
	// The certificate is not proof of existence: the handoff must revalidate
	// before signing, so the fake store has to answer the HEAD.
	var heads atomic.Int32
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/objects/"+sha {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		heads.Add(1)
		w.Header().Set("Content-Length", "4096")
		w.WriteHeader(http.StatusOK)
	}))
	defer store.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", store.URL)

	artifact := &contract.RenderArtifact{
		ID: "overlay-1", DriveFileID: "legacy-drive-id",
		SHA256: sha, StorageKey: sha, SizeBytes: 4096,
		URL:        "https://objects.example/objects/" + sha,
		DurationUS: 2_000_000, FrameCount: 48, Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
	}

	ref, err := finalJobRenderArtifactRef(context.Background(), artifact)
	if err != nil {
		t.Fatalf("finalJobRenderArtifactRef: %v", err)
	}
	if heads.Load() != 1 {
		t.Fatalf("availability HEAD count = %d, want 1", heads.Load())
	}
	if _, ok := ref["drive_file_id"]; ok {
		t.Fatalf("hand-off ref exposes drive_file_id %v; the master consumes the object store", ref["drive_file_id"])
	}
	if ref["sha256"] != sha || ref["size_bytes"] != int64(4096) {
		t.Fatalf("certified locator = %+v, want the object-store digest and size", ref)
	}
	uri, _ := ref["source_uri"].(string)
	if !strings.HasPrefix(uri, "https://objects.example/objects/") || !strings.Contains(uri, "sig=") {
		t.Fatalf("source_uri = %q, want the signed object-store locator", uri)
	}
}

// TestFinalJobRenderArtifactRefRefusesAReclaimedObject pins the fix for
// job_1796805092921884083_5c3ed2fc: a cached overlay whose bytes the sweeper
// removed must fail here, naming the object, instead of dying mid-assembly with
// "asset not found (source=master_asset_bridge)".
func TestFinalJobRenderArtifactRefRefusesAReclaimedObject(t *testing.T) {
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	t.Setenv("OBJECTSTORE_SIGNING_SECRET", strings.Repeat("s", 32))

	sha := strings.Repeat("c", 64)
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer store.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", store.URL)

	artifact := &contract.RenderArtifact{
		ID: "overlay-reclaimed", SHA256: sha, StorageKey: sha, SizeBytes: 4096,
		DurationUS: 2_000_000, FrameCount: 48, FPSNum: 24, FPSDen: 1,
	}
	if _, err := finalJobRenderArtifactRef(context.Background(), artifact); err == nil {
		t.Fatal("reclaimed object was signed without revalidation")
	} else if !strings.Contains(err.Error(), "no longer available") || !strings.Contains(err.Error(), sha) {
		t.Fatalf("error = %v, want a fail-closed reclaim message naming the object", err)
	}
}

// signedExpiry returns the expires timestamp of a signed source_uri.
func signedExpiry(t *testing.T, ref map[string]any) int64 {
	t.Helper()
	raw, _ := ref["source_uri"].(string)
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse source_uri: %v", err)
	}
	expires, err := strconv.ParseInt(parsed.Query().Get("expires"), 10, 64)
	if err != nil {
		t.Fatalf("expires = %q: %v", parsed.Query().Get("expires"), err)
	}
	return expires
}

// TestSignedObjectURLTTL pins the short-lived link contract: 6h by default,
// configurable, and clamped so a typo cannot mint a week-long capability.
func TestSignedObjectURLTTL(t *testing.T) {
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	t.Setenv("OBJECTSTORE_SIGNING_SECRET", strings.Repeat("s", 32))
	sha := strings.Repeat("b", 64)

	cases := []struct {
		raw  string
		want time.Duration
	}{
		{"", 6 * time.Hour},
		{"1h30m", 90 * time.Minute},
		{"1m", 30 * time.Minute},
		{"100h", 48 * time.Hour},
		{"not-a-duration", 6 * time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			t.Setenv("VELOX_OBJECTSTORE_URL_TTL", tc.raw)
			ref, err := signStoredFinalJobObject("", sha, sha, 1024)
			if err != nil {
				t.Fatalf("signStoredFinalJobObject: %v", err)
			}
			got := time.Until(time.Unix(signedExpiry(t, ref), 0))
			if delta := got - tc.want; delta > time.Minute || delta < -time.Minute {
				t.Fatalf("ttl = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestDeleteFinalJobObjectIsBestEffort proves the post-job release never fails a
// finished job: 204, 404 and an unreachable store all return nil, while a
// malformed address (a programming error) is reported.
func TestDeleteFinalJobObjectIsBestEffort(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	seen := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Clone(context.Background())
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Setenv("RENDERINGGEN_STORE_URL", server.URL)
	t.Setenv("OBJECTSTORE_TOKEN", "token")
	if err := DeleteFinalJobObject(context.Background(), sha); err != nil {
		t.Fatalf("DeleteFinalJobObject: %v", err)
	}
	req := <-seen
	if req.Method != http.MethodDelete || req.URL.Path != "/objects/"+sha {
		t.Fatalf("request = %s %s, want DELETE /objects/%s", req.Method, req.URL.Path, sha)
	}
	if req.Header.Get("Authorization") != "Bearer token" {
		t.Fatalf("authorization = %q", req.Header.Get("Authorization"))
	}

	missing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Setenv("RENDERINGGEN_STORE_URL", missing.URL)
	if err := DeleteFinalJobObject(context.Background(), sha); err != nil {
		t.Fatalf("a 404 must be a no-op, got %v", err)
	}
	missing.Close()

	// Connection refused (the store restarted or is down) is also a no-op.
	if err := DeleteFinalJobObject(context.Background(), sha); err != nil {
		t.Fatalf("an unreachable store must be a no-op, got %v", err)
	}

	if err := DeleteFinalJobObject(context.Background(), "not-a-sha"); err == nil {
		t.Fatal("a malformed content address must be reported")
	}
	server.Close()
}

// TestVerifyFinalJobRuntimeAssetAvailabilityChecksDirectSources pins the
// pre-FINALIZE gate: a cached render can still name a content address the TTL
// sweeper already removed. The handoff must fail with the asset identity
// instead of signing a dead link. Stock stays on the Master's Drive path, and
// several plan segments sharing one fragment cost one HEAD.
func TestVerifyFinalJobRuntimeAssetAvailabilityChecksDirectSources(t *testing.T) {
	const (
		clipSHA  = "1111111111111111111111111111111111111111111111111111111111111111"
		stockSHA = "2222222222222222222222222222222222222222222222222222222222222222"
	)
	present := map[string]bool{clipSHA: true}
	var heads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("method = %s, want HEAD", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		heads.Add(1)
		sha := strings.TrimPrefix(r.URL.Path, "/objects/")
		if !present[sha] {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", "10")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", server.URL)
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	t.Setenv("OBJECTSTORE_TOKEN", "")

	assets := []finaljob.RuntimeAssetV1{
		{AssetID: "clip-1", Role: "clip", SHA256: clipSHA, SizeBytes: 10},
		{AssetID: "clip-1-alias", Role: "clip", SHA256: clipSHA, SizeBytes: 10},
		{AssetID: "stock-1", Role: "stock", SHA256: stockSHA, SizeBytes: 20},
	}
	if err := VerifyFinalJobRuntimeAssetAvailability(context.Background(), assets); err != nil {
		t.Fatalf("VerifyFinalJobRuntimeAssetAvailability: %v", err)
	}
	if got := heads.Load(); got != 1 {
		t.Fatalf("HEADs = %d, want 1 (deduplicated SHA, stock skipped)", got)
	}

	present[clipSHA] = false
	err := VerifyFinalJobRuntimeAssetAvailability(context.Background(), assets)
	if err == nil || !strings.Contains(err.Error(), `"clip-1"`) || !strings.Contains(err.Error(), "HEAD returned 404") {
		t.Fatalf("missing object error = %v, want the asset identity and the 404", err)
	}
}

func TestExposeFinalJobTypedSourceURLsMirrorsSignedLocatorIntoLegacyURL(t *testing.T) {
	source := "https://objects.example/objects/sha256?expires=123&sig=abc"
	assets := []finaljob.RuntimeAssetV1{{
		AssetID: "prepared-fragment", URL: "velox-asset://prepared-fragment", SourceURI: source,
	}}
	exposeFinalJobTypedSourceURLs(assets)
	if assets[0].URL != source {
		t.Fatalf("legacy URL = %q, want the signed HTTPS source URI", assets[0].URL)
	}
}

// SL-17: a probe that 404s through the bridge URI must be rejected before
// PREPARE, not discovered mid-assembly on the Master.
func TestVerifyRuntimeAssetSourceURIRejectsBridge404(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	if err := verifyRuntimeAssetSourceURI(context.Background(), server.URL+"/fragment"); err == nil {
		t.Fatal("bridge 404 accepted as reachable")
	}
}

// Regression for 2026-12-26: signed ObjectStore URLs bind HMAC signatures to
// GET, so probing with HEAD returned HTTP 401 on valid objects. The probe must
// use a 1-byte ranged GET and accept 206 Partial Content.
func TestVerifyRuntimeAssetSourceURIUsesRangedGET(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Range") != "bytes=0-0" {
			t.Errorf("Range = %q, want bytes=0-0", r.Header.Get("Range"))
		}
		w.Header().Set("Content-Range", "bytes 0-0/10")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("x"))
	}))
	defer server.Close()
	if err := verifyRuntimeAssetSourceURI(context.Background(), server.URL+"/objects/sha?expires=1&sig=abc"); err != nil {
		t.Fatalf("ranged GET probe failed: %v", err)
	}
}

func TestVerifyRuntimeAssetSourceURIRejectsEmptyAndMalformedRanges(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		cr      string
		body    string
		wantErr string
	}{
		{"204 no content", http.StatusNoContent, "", "", "HTTP 204"},
		{"206 empty body", http.StatusPartialContent, "bytes 0-0/10", "", "empty or unreadable"},
		{"206 malformed range", http.StatusPartialContent, "bytes 5-9/10", "x", "invalid Content-Range"},
		{"206 unknown total", http.StatusPartialContent, "bytes 0-0/*", "x", "invalid Content-Range"},
		{"200 empty body", http.StatusOK, "", "", "empty or unreadable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.cr != "" {
					w.Header().Set("Content-Range", tc.cr)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			err := verifyRuntimeAssetSourceURI(context.Background(), server.URL+"/objects/sha?expires=1&sig=SECRET")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), "SECRET") {
				t.Fatalf("error leaked the signature: %v", err)
			}
		})
	}
}

func TestVerifyRuntimeAssetSourceURIAcceptsFullBodyAndRefusesRedirect(t *testing.T) {
	full := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer full.Close()
	if err := verifyRuntimeAssetSourceURI(context.Background(), full.URL+"/objects/sha?sig=SECRET"); err != nil {
		t.Fatalf("full 200 body should be usable: %v", err)
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, full.URL+"/objects/sha?sig=SECRET", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	err := verifyRuntimeAssetSourceURI(context.Background(), redirect.URL+"/objects/sha?sig=SECRET")
	if err == nil || !strings.Contains(err.Error(), "redirect refused") {
		t.Fatalf("redirect should be refused: %v", err)
	}
}
