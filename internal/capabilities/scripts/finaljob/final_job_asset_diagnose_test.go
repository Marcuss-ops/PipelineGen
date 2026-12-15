package finaljob

import (
	"strings"
	"testing"
)

func TestDiagnoseFinalJobAssetNamesTheResponsibleComponent(t *testing.T) {
	sha := strings.Repeat("a", 64)
	other := strings.Repeat("b", 64)
	receiptFound := &AssetCorrelationReceipt{Found: true, JobID: "job-1", AssetID: "asset-1", SHA256: sha, SizeBytes: 10}
	cases := []struct {
		name      string
		input     AssetCorrelationInput
		verdict   string
		component string
	}{
		{
			name:      "receipt missing",
			input:     AssetCorrelationInput{JobID: "job-1", AssetID: "asset-1", SHA256: sha, Receipt: &AssetCorrelationReceipt{Found: false}},
			verdict:   "receipt_missing",
			component: AssetComponentProducer,
		},
		{
			name: "receipt present registry missing",
			input: AssetCorrelationInput{
				JobID: "job-1", AssetID: "asset-1", SHA256: sha, Receipt: receiptFound,
				Registry: &AssetCorrelationRegistry{LookedUp: true},
			},
			verdict:   "receipt_present_registry_missing",
			component: AssetComponentRegistry,
		},
		{
			name: "registry present objectstore 404",
			input: AssetCorrelationInput{
				JobID: "job-1", AssetID: "asset-1", SHA256: sha, Receipt: receiptFound,
				Registry:    &AssetCorrelationRegistry{LookedUp: true, ByIDFound: true},
				ObjectStore: &AssetCorrelationObjectStore{Checked: true, HTTPStatus: 404},
			},
			verdict:   "registry_present_objectstore_404",
			component: AssetComponentStore,
		},
		{
			name: "objectstore sha mismatch",
			input: AssetCorrelationInput{
				JobID: "job-1", AssetID: "asset-1", SHA256: sha, Receipt: receiptFound,
				Registry:    &AssetCorrelationRegistry{LookedUp: true, ByIDFound: true},
				ObjectStore: &AssetCorrelationObjectStore{Checked: true, HTTPStatus: 200, SHA256: other},
			},
			verdict:   "objectstore_sha_mismatch",
			component: AssetComponentStore,
		},
		{
			name: "signed url expired",
			input: AssetCorrelationInput{
				JobID: "job-1", AssetID: "asset-1", SHA256: sha, Receipt: receiptFound,
				Registry:    &AssetCorrelationRegistry{LookedUp: true, ByIDFound: true},
				ObjectStore: &AssetCorrelationObjectStore{Checked: true, HTTPStatus: 200, SHA256: sha},
				Worker:      &AssetCorrelationWorker{DownloadRequested: true, SignedURLExpired: true},
			},
			verdict:   "signed_url_expired",
			component: AssetComponentStore,
		},
		{
			name: "worker download error",
			input: AssetCorrelationInput{
				JobID: "job-1", AssetID: "asset-1", SHA256: sha, Receipt: receiptFound,
				Registry:    &AssetCorrelationRegistry{LookedUp: true, ByIDFound: true},
				ObjectStore: &AssetCorrelationObjectStore{Checked: true, HTTPStatus: 200, SHA256: sha},
				Worker:      &AssetCorrelationWorker{DownloadRequested: true, Error: "connection reset"},
			},
			verdict:   "worker_download_error",
			component: AssetComponentWorker,
		},
		{
			name: "receipt sha differs from requested",
			input: AssetCorrelationInput{
				JobID: "job-1", AssetID: "asset-1", SHA256: other, Receipt: receiptFound,
			},
			verdict:   "receipt_sha_mismatch",
			component: AssetComponentProducer,
		},
		{
			name: "all four present",
			input: AssetCorrelationInput{
				JobID: "job-1", AssetID: "asset-1", SHA256: sha, Receipt: receiptFound,
				Registry:    &AssetCorrelationRegistry{LookedUp: true, ByIDFound: true},
				ObjectStore: &AssetCorrelationObjectStore{Checked: true, HTTPStatus: 200, SHA256: sha},
				Worker:      &AssetCorrelationWorker{DownloadRequested: true},
			},
			verdict: "available",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := DiagnoseFinalJobAsset(tc.input)
			if report.Verdict != tc.verdict {
				t.Fatalf("verdict = %q, want %q", report.Verdict, tc.verdict)
			}
			if report.ResponsibleComponent != tc.component {
				t.Fatalf("responsible = %q, want %q", report.ResponsibleComponent, tc.component)
			}
			if len(report.States) != 4 {
				t.Fatalf("states = %+v, want exactly four", report.States)
			}
			if tc.component != "" && strings.TrimSpace(report.Remedy) == "" {
				t.Fatalf("defect verdict %q has no remedy", report.Verdict)
			}
		})
	}
}
