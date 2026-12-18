package renderinggen

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseInventoryDocumentAcceptsLegacyCapabilityArray(t *testing.T) {
	doc, err := ParseInventoryDocument([]byte(`["overlay.effect.vignette","gpu"]`))
	if err != nil {
		t.Fatalf("legacy array rejected: %v", err)
	}
	if doc.ContractVersion != 0 {
		t.Fatalf("legacy array contract_version = %d, want 0", doc.ContractVersion)
	}
	if len(doc.Capabilities) != 2 || doc.Capabilities[0] != "overlay.effect.vignette" {
		t.Fatalf("legacy capabilities = %v, want the advertised pair", doc.Capabilities)
	}
	if doc.CopyOnly || doc.TTLSeconds != 0 || doc.MasterRevision != "" {
		t.Fatalf("legacy document invented fields it did not receive: %+v", doc)
	}
}

func TestParseInventoryDocumentAcceptsVersionedObject(t *testing.T) {
	raw := `{"contract_version":1,"master_revision":"master-abc","worker_revision":"worker-def",` +
		`"issued_at":"2026-12-18T10:00:00Z","ttl_seconds":30,"codecs":["h264","hevc"],` +
		`"copy_only":true,"capabilities":["overlay.effect.vignette"]}`
	doc, err := ParseInventoryDocument([]byte(raw))
	if err != nil {
		t.Fatalf("versioned document rejected: %v", err)
	}
	if doc.ContractVersion != 1 || doc.MasterRevision != "master-abc" || doc.WorkerRevision != "worker-def" {
		t.Fatalf("revisions lost: %+v", doc)
	}
	if doc.TTLSeconds != 30 || !doc.CopyOnly || len(doc.Codecs) != 2 {
		t.Fatalf("contract fields lost: %+v", doc)
	}
	if doc.Expired(time.Time{}.Add(time.Hour)) {
		t.Fatalf("document issued 2026-12-18 reported expired against a zero now")
	}
}

func TestParseInventoryDocumentRejectsObjectWithoutCapabilities(t *testing.T) {
	var invErr *InventoryError
	_, err := ParseInventoryDocument([]byte(`{"contract_version":1}`))
	if !errors.As(err, &invErr) || invErr.Code != InventoryCodeMalformed || invErr.Retryable {
		t.Fatalf("object without capabilities error = %v, want deterministic INVENTORY_MALFORMED", err)
	}
	_, err = ParseInventoryDocument([]byte(`{not json`))
	if !errors.As(err, &invErr) || invErr.Code != InventoryCodeMalformed {
		t.Fatalf("malformed json error = %v, want INVENTORY_MALFORMED", err)
	}
}

func TestParseInventoryDocumentKeepsEmptyArrayAsRealAnswer(t *testing.T) {
	doc, err := ParseInventoryDocument([]byte(`[]`))
	if err != nil {
		t.Fatalf("empty array rejected: %v", err)
	}
	if doc.Capabilities == nil || len(doc.Capabilities) != 0 {
		t.Fatalf("empty inventory must stay an empty list, got %v", doc.Capabilities)
	}
}

func inventoryTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func TestInventoryReadsVersionedDocument(t *testing.T) {
	server := inventoryTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/capabilities" {
			t.Errorf("inventory must read /capabilities, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"contract_version":1,"ttl_seconds":30,"copy_only":true,"capabilities":["gpu"]}`))
	})
	client := New(server.URL)
	doc, err := client.Inventory(context.Background())
	if err != nil {
		t.Fatalf("inventory read failed: %v", err)
	}
	if doc.ContractVersion != 1 || !doc.CopyOnly || len(doc.Capabilities) != 1 {
		t.Fatalf("document = %+v, want the served contract", doc)
	}
}

func TestInventoryFallsBackToLegacyArray(t *testing.T) {
	server := inventoryTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`["overlay.effect.vignette"]`))
	})
	doc, err := New(server.URL).Inventory(context.Background())
	if err != nil {
		t.Fatalf("legacy inventory read failed: %v", err)
	}
	if doc.ContractVersion != 0 || len(doc.Capabilities) != 1 {
		t.Fatalf("legacy document = %+v", doc)
	}
}

func TestInventoryClassifiesHTTPStatus(t *testing.T) {
	retryable := inventoryTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "overloaded", http.StatusServiceUnavailable)
	})
	_, err := New(retryable.URL).Inventory(context.Background())
	var invErr *InventoryError
	if !errors.As(err, &invErr) || invErr.Code != InventoryCodeHTTPRetryable || !invErr.Retryable || invErr.Status != 503 {
		t.Fatalf("503 error = %v, want retryable INVENTORY_HTTP_RETRYABLE with status 503", err)
	}

	deterministic := inventoryTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	})
	_, err = New(deterministic.URL).Inventory(context.Background())
	if !errors.As(err, &invErr) || invErr.Code != InventoryCodeHTTPDeterministic || invErr.Retryable || invErr.Status != 403 {
		t.Fatalf("403 error = %v, want deterministic INVENTORY_HTTP_DETERMINISTIC with status 403", err)
	}
}

func TestInventoryClassifiesUnreachableEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close() // nothing is listening any more: connection refused
	_, err := New(url).Inventory(context.Background())
	var invErr *InventoryError
	if !errors.As(err, &invErr) || invErr.Code != InventoryCodeUnreachable || !invErr.Retryable {
		t.Fatalf("closed endpoint error = %v, want retryable INVENTORY_UNREACHABLE", err)
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Fatalf("unreachable error must keep the transport cause, got %v", err)
	}
}

func TestInventoryClassifiesTimeout(t *testing.T) {
	previous := inventoryReadTimeout
	inventoryReadTimeout = 50 * time.Millisecond
	inventoryHTTPClient = &http.Client{Timeout: inventoryReadTimeout}
	t.Cleanup(func() {
		inventoryReadTimeout = previous
		inventoryHTTPClient = &http.Client{Timeout: inventoryReadTimeout}
	})
	server := inventoryTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		_, _ = w.Write([]byte(`[]`))
	})
	_, err := New(server.URL).Inventory(context.Background())
	var invErr *InventoryError
	if !errors.As(err, &invErr) || invErr.Code != InventoryCodeTimeout || !invErr.Retryable {
		t.Fatalf("hung endpoint error = %v, want retryable INVENTORY_TIMEOUT", err)
	}
	if !InventoryErrRetryable(err) {
		t.Fatalf("InventoryErrRetryable must confirm a timeout is retryable")
	}
	if InventoryErrRetryable(nil) {
		t.Fatalf("InventoryErrRetryable(nil) = true, want false")
	}
}

func TestInventoryClassifiesMalformedBody(t *testing.T) {
	server := inventoryTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"capabilities": null}`))
	})
	_, err := New(server.URL).Inventory(context.Background())
	var invErr *InventoryError
	if !errors.As(err, &invErr) || invErr.Code != InventoryCodeMalformed || invErr.Retryable {
		t.Fatalf("malformed body error = %v, want deterministic INVENTORY_MALFORMED", err)
	}
	if !strings.Contains(err.Error(), "INVENTORY_MALFORMED (retryable=false)") {
		t.Fatalf("error text must lead with the machine-readable code, got %q", err.Error())
	}
}

func TestInventoryNilClientFailsClosed(t *testing.T) {
	var client *Client
	_, err := client.Inventory(context.Background())
	var invErr *InventoryError
	if !errors.As(err, &invErr) || invErr.Retryable {
		t.Fatalf("nil client error = %v, want a fail-closed inventory error", err)
	}
}

// TestParseInventoryDocumentMatchesTheSharedContractFixture pins the shared
// contract fixture (testdata/inventory_contract_v1.json) — the same file the
// RenderingGen queue server test asserts its GET /capabilities answer against.
// One file, two repos: a producer-side parse change that breaks the queue's
// emitted shape fails here before a deploy can.
func TestParseInventoryDocumentMatchesTheSharedContractFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "inventory_contract_v1.json"))
	if err != nil {
		t.Fatalf("read shared contract fixture: %v", err)
	}
	doc, err := ParseInventoryDocument(raw)
	if err != nil {
		t.Fatalf("parse shared contract fixture: %v", err)
	}
	if doc.ContractVersion != InventoryContractVersion {
		t.Fatalf("contract_version = %d, want %d", doc.ContractVersion, InventoryContractVersion)
	}
	if doc.MasterRevision != "queue-sha-test" || doc.WorkerRevision != "0.1.2" {
		t.Fatalf("revisions = (%q, %q), want the fixture's issuing revisions", doc.MasterRevision, doc.WorkerRevision)
	}
	if doc.TTLSeconds != 90 || !doc.CopyOnly || len(doc.Codecs) != 2 || len(doc.Capabilities) != 4 {
		t.Fatalf("document %+v does not match the pinned contract values", doc)
	}
	probe, err := time.Parse(time.RFC3339, "2026-12-18T11:02:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Expired(probe) {
		t.Fatalf("fixture issued 11:00 with ttl 90 must be expired at 11:02")
	}
}
