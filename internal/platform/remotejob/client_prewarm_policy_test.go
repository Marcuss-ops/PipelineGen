package remotejob

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrewarmClassifiesMissingSourcePolicyWithoutLeakingLocators(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad_request","reason":"source policy is not configured","code":"source_uri_rejected","index":2,"source_uri":"https://secret.example/signed?token=TOPSECRET"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	_, err := client.PrewarmAssets(context.Background(), AssetPrewarmRequest{
		RequestID: "req-1", WorkerID: "worker-1",
		Assets: []AssetPrewarmItem{{SHA256: strings.Repeat("a", 64), SizeBytes: 10, DriveFileID: "drive-1", Kind: "video"}},
	})
	if !errors.Is(err, ErrAssetPrewarmPolicyMissing) {
		t.Fatalf("missing policy must be typed: %v", err)
	}
	if strings.Contains(err.Error(), "TOPSECRET") || strings.Contains(err.Error(), "source_uri=") {
		t.Fatalf("typed error leaked the signed locator: %v", err)
	}
	var policyErr *AssetPrewarmPolicyError
	if !errors.As(err, &policyErr) || policyErr.Index != 2 || policyErr.Host == "" {
		t.Fatalf("typed detail missing: %+v", policyErr)
	}
}

func TestPrewarmOtherBadRequestIsNotPolicyMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad_request","reason":"sha mismatch","code":"invalid_asset"}`))
	}))
	defer server.Close()
	client := New(server.URL, "test-token")
	_, err := client.PrewarmAssets(context.Background(), AssetPrewarmRequest{
		RequestID: "req-1", WorkerID: "worker-1",
		Assets: []AssetPrewarmItem{{SHA256: strings.Repeat("a", 64), SizeBytes: 10, DriveFileID: "drive-1", Kind: "video"}},
	})
	if err == nil || errors.Is(err, ErrAssetPrewarmPolicyMissing) {
		t.Fatalf("generic refusal must stay generic: %v", err)
	}
}
