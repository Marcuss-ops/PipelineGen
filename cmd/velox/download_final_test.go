package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func finalArtifactTestServer(t *testing.T, payload []byte, receiptSHA string) (*httptest.Server, *atomic.Value) {
	t.Helper()
	var srv *httptest.Server
	var auth atomic.Value
	mux := http.NewServeMux()
	mux.HandleFunc("/api/jobs/job_parent/full", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer admin-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = fmt.Fprintf(w, `{"status":"SUCCEEDED","result":{"result":{"remote_final_job":{"job_id":"remote_1","status":"SUCCEEDED","artifact_url":"%s/artifact/final","sha256":"%s"}}}}`, srv.URL, receiptSHA)
	})
	mux.HandleFunc("/artifact/final", func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &auth
}

func setFinalDownloadEnv(t *testing.T, srv *httptest.Server) {
	t.Helper()
	t.Setenv("VELOX_BASE_URL", srv.URL)
	t.Setenv("VELOX_ADMIN_TOKEN", "admin-token")
	t.Setenv("VELOX_MASTER_ADMIN_TOKEN", "artifact-token")
	t.Setenv("VELOX_ARTIFACT_TOKEN", "")
	t.Setenv("VELOX_MASTER_TOKEN_FILE", "")
	t.Setenv("VELOX_FINAL_JOB_CREDENTIALS_FILE", "")
	t.Setenv("VELOX_HOME", t.TempDir())
}

func TestDownloadFinalUsesReceiptAndVerifiesSHA(t *testing.T) {
	payload := []byte("final-video-bytes")
	sum := sha256.Sum256(payload)
	srv, auth := finalArtifactTestServer(t, payload, fmt.Sprintf("%x", sum))
	setFinalDownloadEnv(t, srv)

	out := filepath.Join(t.TempDir(), "final.mp4")
	code, stdout, stderr := capture(t, func() int {
		return run([]string{"download-final", "job_parent", "-o", out})
	})
	if code != exitOK {
		t.Fatalf("download-final exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got, _ := auth.Load().(string); got != "Bearer artifact-token" {
		t.Fatalf("artifact bearer=%q, want Bearer artifact-token", got)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read downloaded final: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("downloaded bytes=%q, want %q", got, payload)
	}
	if !strings.Contains(stdout, "sha256") || !strings.Contains(stdout, "remote") {
		t.Fatalf("download output lacks receipt identity: %q", stdout)
	}
}

type finalDownloadRoundTripper func(*http.Request) (*http.Response, error)

func (f finalDownloadRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestFinalArtifactRequestURL(t *testing.T) {
	const direct = "https://drive.usercontent.google.com/download?id=abc_-123&export=download&confirm=t"
	cases := []struct {
		raw   string
		want  string
		drive bool
	}{
		{"https://drive.google.com/file/d/abc_-123/view?usp=drivesdk", direct, true},
		{"https://drive.google.com/open?id=abc_-123", direct, true},
		{"https://www.drive.google.com/uc?id=abc_-123&export=download", direct, true},
		{"https://drive.google.com/file/d//view", "https://drive.google.com/file/d//view", false},
		{"https://drive.google.com/file/d/abc/def/view", "https://drive.google.com/file/d/abc/def/view", false},
		{"https://drive.usercontent.google.com/download?id=abc_-123&export=download&confirm=t", direct, false},
		{"https://example.com/artifact/final", "https://example.com/artifact/final", false},
	}
	for _, tc := range cases {
		got, drive := finalArtifactRequestURL(tc.raw)
		if got != tc.want || drive != tc.drive {
			t.Errorf("finalArtifactRequestURL(%q) = %q, drive=%v; want %q, drive=%v", tc.raw, got, drive, tc.want, tc.drive)
		}
	}
}

// TestDownloadFinalUsesDirectDriveDownload pins ticket 25: a Drive "view"
// receipt is rewritten to the direct download, the Master bearer is not sent to
// Drive, and the verified bytes are published.
func TestDownloadFinalUsesDirectDriveDownload(t *testing.T) {
	payload := []byte("final-video-bytes")
	sum := sha256.Sum256(payload)
	var gotURL, gotAuth atomic.Value
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	mux.HandleFunc("/api/jobs/job_parent/full", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"status":"SUCCEEDED","result":{"result":{"remote_final_job":{"job_id":"remote_1","status":"SUCCEEDED","artifact_url":"https://drive.google.com/file/d/drive-file-123/view","sha256":"%x"}}}}`, sum)
	})
	mux.HandleFunc("/drive-download", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	})

	oldClient := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = oldClient })
	http.DefaultClient = &http.Client{Transport: finalDownloadRoundTripper(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "drive.usercontent.google.com" {
			gotURL.Store(req.URL.String())
			gotAuth.Store(req.Header.Get("Authorization"))
			req.URL.Scheme = "http"
			req.URL.Host = strings.TrimPrefix(srv.URL, "http://")
			req.URL.Path = "/drive-download"
		}
		return http.DefaultTransport.RoundTrip(req)
	})}
	setFinalDownloadEnv(t, srv)

	out := filepath.Join(t.TempDir(), "final.mp4")
	code, stdout, stderr := capture(t, func() int {
		return run([]string{"download-final", "job_parent", "-o", out})
	})
	if code != exitOK {
		t.Fatalf("download-final exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	const wantURL = "https://drive.usercontent.google.com/download?id=drive-file-123&export=download&confirm=t"
	if got, _ := gotURL.Load().(string); got != wantURL {
		t.Fatalf("Drive request URL = %q, want %q", got, wantURL)
	}
	if got, _ := gotAuth.Load().(string); got != "" {
		t.Fatalf("Drive request carried Authorization %q; the Master bearer must not be sent to Drive", got)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("downloaded bytes = %q (err=%v), want %q", got, err, payload)
	}
}

// TestDownloadFinalRejectsHTMLPage pins the second half of ticket 25: an HTML
// body must be reported as a download error, not as a SHA mismatch.
func TestDownloadFinalRejectsHTMLPage(t *testing.T) {
	page := []byte("<!DOCTYPE html><html><body>Sign in</body></html>")
	sum := sha256.Sum256(page)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/api/jobs/job_parent/full", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"status":"SUCCEEDED","result":{"result":{"remote_final_job":{"job_id":"remote_1","status":"SUCCEEDED","artifact_url":"%s/artifact/html","sha256":"%x"}}}}`, srv.URL, sum)
	})
	mux.HandleFunc("/artifact/html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	setFinalDownloadEnv(t, srv)

	out := filepath.Join(t.TempDir(), "final.mp4")
	code, _, stderr := capture(t, func() int {
		return run([]string{"download-final", "job_parent", "-o", out})
	})
	if code != exitFailure {
		t.Fatalf("download-final exit=%d, want %d (stderr=%q)", code, exitFailure, stderr)
	}
	if !strings.Contains(stderr, "HTML page") {
		t.Fatalf("stderr does not identify the HTML page: %q", stderr)
	}
	if strings.Contains(stderr, "sha256 mismatch") {
		t.Fatalf("HTML body must not be reported as a SHA mismatch: %q", stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a rejected HTML body must not publish the output, stat err=%v", err)
	}
}

func TestDownloadFinalRejectsSHA256Mismatch(t *testing.T) {
	payload := []byte("tampered-bytes")
	expected := sha256.Sum256([]byte("expected-bytes"))
	srv, _ := finalArtifactTestServer(t, payload, fmt.Sprintf("%x", expected))
	setFinalDownloadEnv(t, srv)

	out := filepath.Join(t.TempDir(), "final.mp4")
	code, _, stderr := capture(t, func() int {
		return run([]string{"download-final", "job_parent", "-o", out})
	})
	if code != exitFailure {
		t.Fatalf("download-final exit=%d, want %d (stderr=%q)", code, exitFailure, stderr)
	}
	if !strings.Contains(stderr, "sha256 mismatch") {
		t.Fatalf("stderr does not explain the hash failure: %q", stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a failed hash verification must not publish the output, stat err=%v", err)
	}
}
