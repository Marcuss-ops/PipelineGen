package finaljob

import (
	"fmt"
	"strings"
)

// The four-state asset correlation answers ONE question an "asset not found"
// error cannot: which component lost the artifact? A final-job handoff can
// fail at any of four boundaries — the Producer receipt, the Master asset
// registry, the object store, or the worker download. The evidence may be
// collected by an operator, by a diagnostic endpoint, or by a test; this
// function only correlates facts and never guesses.
const (
	AssetStatePresent      = "PRESENT"
	AssetStateMissing      = "MISSING"
	AssetStateMismatch     = "SHA_MISMATCH"
	AssetStateExpired      = "URL_EXPIRED"
	AssetStateError        = "ERROR"
	AssetStateUnverified   = "UNVERIFIED"
	AssetStateNotRequested = "NOT_REQUESTED"
)

const (
	AssetComponentProducer = "producer_receipt"
	AssetComponentRegistry = "master_registry"
	AssetComponentStore    = "object_store"
	AssetComponentWorker   = "worker"
)

// AssetCorrelationReceipt is the Producer FINALIZE runtime-asset row.
type AssetCorrelationReceipt struct {
	Found      bool   `json:"found"`
	JobID      string `json:"job_id,omitempty"`
	AssetID    string `json:"asset_id,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	SizeBytes  int64  `json:"size_bytes,omitempty"`
	StorageKey string `json:"storage_key,omitempty"`
	URL        string `json:"url,omitempty"`
}

// AssetCorrelationRegistry is the Master registry lookup by asset id and SHA.
type AssetCorrelationRegistry struct {
	LookedUp        bool   `json:"looked_up"`
	ByIDFound       bool   `json:"by_id_found,omitempty"`
	BySHAFound      bool   `json:"by_sha_found,omitempty"`
	RegistryAssetID string `json:"registry_asset_id,omitempty"`
	RegistrySHA256  string `json:"registry_sha256,omitempty"`
}

// AssetCorrelationObjectStore is the result of HEAD /objects/<sha>.
type AssetCorrelationObjectStore struct {
	Checked    bool   `json:"checked"`
	HTTPStatus int    `json:"http_status,omitempty"`
	SizeBytes  int64  `json:"size_bytes,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	URLExpired bool   `json:"url_expired,omitempty"`
	Error      string `json:"error,omitempty"`
}

// AssetCorrelationWorker is the worker-side download evidence.
type AssetCorrelationWorker struct {
	DownloadRequested bool   `json:"download_requested,omitempty"`
	URL               string `json:"url,omitempty"`
	StorageKey        string `json:"storage_key,omitempty"`
	SignedURLExpired  bool   `json:"signed_url_expired,omitempty"`
	Error             string `json:"error,omitempty"`
}

// AssetCorrelationInput carries the evidence collected from the four states.
type AssetCorrelationInput struct {
	JobID       string                       `json:"job_id"`
	AssetID     string                       `json:"asset_id,omitempty"`
	SHA256      string                       `json:"sha256,omitempty"`
	Receipt     *AssetCorrelationReceipt     `json:"receipt,omitempty"`
	Registry    *AssetCorrelationRegistry    `json:"registry,omitempty"`
	ObjectStore *AssetCorrelationObjectStore `json:"object_store,omitempty"`
	Worker      *AssetCorrelationWorker      `json:"worker,omitempty"`
}

// AssetCorrelationState is one component's normalised state.
type AssetCorrelationState struct {
	Component string `json:"component"`
	Status    string `json:"status"`
	Detail    string `json:"detail,omitempty"`
}

// AssetCorrelationReport is the verdict: the four states, the responsible
// component and the recovery path. An empty ResponsibleComponent means no
// contradiction was proven (all present, or evidence missing).
type AssetCorrelationReport struct {
	JobID                string                  `json:"job_id"`
	AssetID              string                  `json:"asset_id,omitempty"`
	SHA256               string                  `json:"sha256,omitempty"`
	States               []AssetCorrelationState `json:"states"`
	Verdict              string                  `json:"verdict"`
	ResponsibleComponent string                  `json:"responsible_component,omitempty"`
	Remedy               string                  `json:"remedy,omitempty"`
}

// DiagnoseFinalJobAsset correlates the four states and names the responsible
// component. It never mutates the evidence and never recommends substituting
// editorial content: recovery republishes or regenerates the same artifact.
func DiagnoseFinalJobAsset(in AssetCorrelationInput) AssetCorrelationReport {
	assetID := strings.TrimSpace(in.AssetID)
	sha := strings.ToLower(strings.TrimSpace(in.SHA256))
	report := AssetCorrelationReport{JobID: strings.TrimSpace(in.JobID), AssetID: assetID, SHA256: sha}

	receiptPresent := in.Receipt != nil && in.Receipt.Found
	receiptSHA := ""
	if in.Receipt != nil {
		receiptSHA = strings.ToLower(strings.TrimSpace(in.Receipt.SHA256))
		if assetID == "" {
			assetID = strings.TrimSpace(in.Receipt.AssetID)
		}
		if sha == "" {
			sha = receiptSHA
		}
		report.AssetID, report.SHA256 = assetID, sha
	}

	// 1. Producer receipt.
	if !receiptPresent {
		report.States = append(report.States, AssetCorrelationState{Component: AssetComponentProducer, Status: AssetStateMissing, Detail: "the FINALIZE runtime_assets receipt does not carry this asset"})
	} else if sha != "" && receiptSHA != "" && receiptSHA != sha {
		report.States = append(report.States, AssetCorrelationState{Component: AssetComponentProducer, Status: AssetStateMismatch, Detail: fmt.Sprintf("receipt sha256 %s differs from requested %s", receiptSHA, sha)})
	} else {
		report.States = append(report.States, AssetCorrelationState{Component: AssetComponentProducer, Status: AssetStatePresent, Detail: "finalize receipt carries the asset"})
	}

	// 2. Master asset registry.
	registryPresent := false
	if in.Registry == nil || !in.Registry.LookedUp {
		report.States = append(report.States, AssetCorrelationState{Component: AssetComponentRegistry, Status: AssetStateUnverified, Detail: "registry lookup was not performed"})
	} else {
		registryPresent = in.Registry.ByIDFound || in.Registry.BySHAFound
		status := AssetStateMissing
		if registryPresent {
			status = AssetStatePresent
		}
		detail := "absent by asset_id and sha256"
		if registryPresent {
			detail = "present in the asset registry"
		}
		report.States = append(report.States, AssetCorrelationState{Component: AssetComponentRegistry, Status: status, Detail: detail})
	}

	// 3. Object store HEAD.
	storeStatus := AssetStateUnverified
	storeDetail := "object store check was not performed"
	storePresent := false
	if in.ObjectStore != nil && in.ObjectStore.Checked {
		obs := in.ObjectStore
		switch {
		case obs.URLExpired:
			storeStatus = AssetStateExpired
			storeDetail = "signed URL expired before the download"
		case obs.HTTPStatus == 404:
			storeStatus = AssetStateMissing
			storeDetail = "HEAD /objects/<sha> returned 404"
		case obs.Error != "":
			storeStatus = AssetStateError
			storeDetail = obs.Error
		case obs.HTTPStatus >= 200 && obs.HTTPStatus < 300:
			obsSHA := strings.ToLower(strings.TrimSpace(obs.SHA256))
			if sha != "" && obsSHA != "" && obsSHA != sha {
				storeStatus = AssetStateMismatch
				storeDetail = fmt.Sprintf("stored sha256 %s differs from the receipt %s", obsSHA, sha)
			} else {
				storeStatus = AssetStatePresent
				storePresent = true
				storeDetail = "HEAD /objects/<sha> returned 200"
			}
		default:
			storeStatus = AssetStateError
			storeDetail = fmt.Sprintf("HEAD /objects/<sha> returned status %d", obs.HTTPStatus)
		}
	}
	report.States = append(report.States, AssetCorrelationState{Component: AssetComponentStore, Status: storeStatus, Detail: storeDetail})

	// 4. Worker download.
	workerStatus := AssetStateUnverified
	workerDetail := "worker log evidence was not supplied"
	if in.Worker != nil {
		switch {
		case !in.Worker.DownloadRequested && in.Worker.Error == "" && !in.Worker.SignedURLExpired:
			workerStatus = AssetStateNotRequested
			workerDetail = "the worker never requested this asset"
		case in.Worker.SignedURLExpired:
			workerStatus = AssetStateExpired
			workerDetail = "worker rejected a signed URL as expired"
		case in.Worker.Error != "":
			workerStatus = AssetStateError
			workerDetail = in.Worker.Error
		default:
			workerStatus = AssetStatePresent
			workerDetail = "worker downloaded the asset without error"
		}
	}
	report.States = append(report.States, AssetCorrelationState{Component: AssetComponentWorker, Status: workerStatus, Detail: workerDetail})

	// Verdict: name the first component whose evidence proves a defect.
	switch {
	case !receiptPresent:
		report.Verdict = "receipt_missing"
		report.ResponsibleComponent = AssetComponentProducer
		report.Remedy = "the finalize receipt never carried the asset; restore the receipt from the Producer run and republish the same SHA"
	case receiptSHA != "" && sha != "" && receiptSHA != sha:
		report.Verdict = "receipt_sha_mismatch"
		report.ResponsibleComponent = AssetComponentProducer
		report.Remedy = "the requested SHA differs from the receipt; re-issue the request with the certified SHA"
	case in.Registry != nil && in.Registry.LookedUp && !registryPresent:
		report.Verdict = "receipt_present_registry_missing"
		report.ResponsibleComponent = AssetComponentRegistry
		report.Remedy = "register the receipt asset in the Master asset registry, then resume the same job"
	case storeStatus == AssetStateMissing:
		report.Verdict = "registry_present_objectstore_404"
		report.ResponsibleComponent = AssetComponentStore
		report.Remedy = "republish the same bytes to /objects/<sha> (local file, Drive or catalog) and resume; do not substitute clips"
	case storeStatus == AssetStateMismatch:
		report.Verdict = "objectstore_sha_mismatch"
		report.ResponsibleComponent = AssetComponentStore
		report.Remedy = "restore the object whose bytes hash to the receipt SHA; never change the plan"
	case storeStatus == AssetStateExpired || workerStatus == AssetStateExpired:
		report.Verdict = "signed_url_expired"
		report.ResponsibleComponent = AssetComponentStore
		report.Remedy = "regenerate the signed URL at handoff with a sufficient TTL; this is not a missing asset"
	case workerStatus == AssetStateError && storePresent:
		report.Verdict = "worker_download_error"
		report.ResponsibleComponent = AssetComponentWorker
		report.Remedy = "retry the worker download against the verified object; keep the same plan and asset identity"
	case workerStatus == AssetStateNotRequested:
		report.Verdict = "worker_never_requested_asset"
		report.ResponsibleComponent = AssetComponentWorker
		report.Remedy = "inspect the worker's compiled plan binding; the asset is present but was not consumed"
	case receiptPresent && registryPresent && storePresent && (workerStatus == AssetStatePresent || workerStatus == AssetStateUnverified):
		report.Verdict = "available"
	default:
		report.Verdict = "unverified"
	}
	return report
}
