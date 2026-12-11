package remotejob

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPrewarmAssetsPostsCanonicalRequest(t *testing.T) {
	var received AssetPrewarmRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/assets/prewarm" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode prewarm request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true,"request_id":"run-1-prewarm-1","worker_id":"worker-57","queued_assets":1,"certifications_queued":1,"mode":"cache_only"}`))
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	receipt, err := client.PrewarmAssets(context.Background(), AssetPrewarmRequest{
		RequestID: "run-1-prewarm-1", WorkerID: "worker-57",
		Assets: []AssetPrewarmItem{{
			SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			DriveFileID: "drive-1", SizeBytes: 1024, Kind: "video", MIMEType: "video/mp4", CertifyVideo: true,
		}},
	})
	if err != nil {
		t.Fatalf("PrewarmAssets: %v", err)
	}
	if !receipt.OK || receipt.QueuedAssets != 1 || receipt.CertificationsQueued != 1 {
		t.Fatalf("receipt = %+v", receipt)
	}
	if received.WorkerID != "worker-57" || len(received.Assets) != 1 || !received.Assets[0].CertifyVideo {
		t.Fatalf("received request = %+v", received)
	}
}

func TestPrewarmAssetsRequiresALocator(t *testing.T) {
	client := New("https://master.invalid", "test-token")
	_, err := client.PrewarmAssets(context.Background(), AssetPrewarmRequest{
		RequestID: "run-1", WorkerID: "worker-57",
		Assets: []AssetPrewarmItem{{
			SHA256:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			SizeBytes: 1, Kind: "video",
		}},
	})
	if err == nil {
		t.Fatal("prewarm accepted an asset without a locator")
	}
}

func TestPrewarmAssetsClassifiesDriveContentConflict(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"ok":false,"error":"Drive source content does not match the submitted plan; refresh its asset metadata"}`))
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	_, err := client.PrewarmAssets(context.Background(), AssetPrewarmRequest{
		RequestID: "run-1-prewarm-1", WorkerID: "worker-57",
		Assets: []AssetPrewarmItem{{
			SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			DriveFileID: "drive-1", SizeBytes: 1024, Kind: "video",
		}},
	})
	if !errors.Is(err, ErrAssetPrewarmContentConflict) {
		t.Fatalf("conflict classification = %v, want ErrAssetPrewarmContentConflict", err)
	}
	var conflict *AssetPrewarmConflictError
	if !errors.As(err, &conflict) || conflict.StatusCode != http.StatusConflict {
		t.Fatalf("conflict error = %#v", err)
	}
}

func TestPrewarmAssetsRequiresExactlyOneLocator(t *testing.T) {
	client := New("https://master.invalid", "test-token")
	_, err := client.PrewarmAssets(context.Background(), AssetPrewarmRequest{
		RequestID: "run-1", WorkerID: "worker-57",
		Assets: []AssetPrewarmItem{{
			SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			DriveFileID: "drive-1", SourceURI: "https://example.test/source.mp4", SizeBytes: 1, Kind: "video",
		}},
	})
	if err == nil {
		t.Fatal("prewarm accepted two locators for one asset")
	}
}

func TestPrewarmAssetsRequiresWorker(t *testing.T) {
	client := New("https://master.invalid", "test-token")
	_, err := client.PrewarmAssets(context.Background(), AssetPrewarmRequest{
		RequestID: "run-1",
		Assets: []AssetPrewarmItem{{
			SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			DriveFileID: "drive-1", SizeBytes: 1, Kind: "video",
		}},
	})
	if err == nil {
		t.Fatal("prewarm accepted a request without an explicit worker")
	}
}
