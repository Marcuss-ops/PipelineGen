package media

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// certificationSnapshot is the previous row state read inside the same
// transaction as the UPSERT. Only certification-bearing fields are captured;
// everything else keeps the existing UPSERT semantics.
type certificationSnapshot struct {
	SHA                 string
	FolderID            string
	FolderPath          string
	RawMetadataJSON     string
	Receipt             *kernelmedia.TransformReceipt
	ReceiptInvalidShape bool
}

type certificationMergeResult struct {
	Decision        string // receipt_kept, receipt_replaced, receipt_dropped
	Reason          string // same_sha, new_bytes, new_receipt, invalid_shape, conflict
	Receipt         *kernelmedia.TransformReceipt
	DropMeasureKeys []string
}

// byteIdentityMeasureKeys are certifications that describe physical bytes.
// They MUST NOT survive a content_hash change: keeping them would make the
// catalog claim that new bytes have the old duration/frame grid.
var byteIdentityMeasureKeys = []string{
	"duration_us",
	"measured_duration_us",
	"frame_count",
	"fps",
	"indexed_content_hash",
	"indexed_at",
}

func newCertificationSnapshot(sha, folderID, folderPath, rawMetadata string) certificationSnapshot {
	snap := certificationSnapshot{
		SHA:             strings.ToLower(strings.TrimSpace(sha)),
		FolderID:        strings.TrimSpace(folderID),
		FolderPath:      strings.TrimSpace(folderPath),
		RawMetadataJSON: rawMetadata,
	}
	if strings.TrimSpace(rawMetadata) == "" {
		return snap
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(rawMetadata), &doc); err != nil {
		snap.ReceiptInvalidShape = true
		return snap
	}
	raw, exists := doc["copyright_receipt"]
	if !exists || raw == nil {
		return snap
	}
	receipt, ok := transformReceiptFromValue(raw)
	if !ok {
		snap.ReceiptInvalidShape = true
		return snap
	}
	snap.Receipt = receipt
	return snap
}

// transformReceiptFromValue accepts only structured representations. A string
// containing JSON is deliberately rejected: the canonical contract requires
// metadata.copyright_receipt to be an object.
func transformReceiptFromValue(value any) (*kernelmedia.TransformReceipt, bool) {
	switch v := value.(type) {
	case *kernelmedia.TransformReceipt:
		return v, v != nil
	case kernelmedia.TransformReceipt:
		return &v, true
	case json.RawMessage:
		var receipt kernelmedia.TransformReceipt
		if err := json.Unmarshal(v, &receipt); err != nil {
			return nil, false
		}
		return &receipt, true
	case map[string]any:
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, false
		}
		var receipt kernelmedia.TransformReceipt
		if err := json.Unmarshal(raw, &receipt); err != nil {
			return nil, false
		}
		return &receipt, true
	default:
		return nil, false
	}
}

// mergeCanonicalCertification applies SHA-scoped certification rules to the
// metadata map BEFORE json.Marshal. It is a pure function so every rule can be
// unit-tested without a live PostgreSQL instance.
func mergeCanonicalCertification(prev certificationSnapshot, incoming map[string]any, incomingSHA string) (certificationMergeResult, error) {
	return mergeCanonicalCertificationWithPolicy(prev, incoming, incomingSHA, false)
}

// mergeCanonicalCertificationWithPolicy is the policy-aware variant. A caller
// that declares RequireCertification must present a valid receipt whenever the
// bytes are new; partial metadata is not enough to certify them.
func mergeCanonicalCertificationWithPolicy(prev certificationSnapshot, incoming map[string]any, incomingSHA string, requireReceipt bool) (certificationMergeResult, error) {
	incomingSHA = strings.ToLower(strings.TrimSpace(incomingSHA))
	if incoming == nil {
		incoming = map[string]any{}
	}
	incomingReceipt, hasIncoming := transformReceiptFromValue(incoming["copyright_receipt"])
	if hasIncoming && incomingReceipt != nil {
		incomingReceipt.OutputSHA256 = strings.ToLower(strings.TrimSpace(incomingReceipt.OutputSHA256))
	}
	sameSHA := prev.SHA != "" && prev.SHA == incomingSHA
	if requireReceipt && !sameSHA && (!hasIncoming || incomingReceipt == nil) {
		return certificationMergeResult{}, asset.ErrCertificationWithoutReceipt
	}

	switch {
	case sameSHA && prev.Receipt != nil && hasIncoming && incomingReceipt != nil:
		if !reflect.DeepEqual(normalizeReceipt(prev.Receipt), normalizeReceipt(incomingReceipt)) {
			return certificationMergeResult{}, asset.ErrCertificationConflict
		}
		incoming["copyright_receipt"] = prev.Receipt
		return certificationMergeResult{Decision: "receipt_kept", Reason: "same_sha", Receipt: prev.Receipt}, nil

	case sameSHA && prev.Receipt != nil && !hasIncoming:
		// A partial replay after job_deferred must not erase a certification
		// that was already written for these exact bytes.
		incoming["copyright_receipt"] = prev.Receipt
		return certificationMergeResult{Decision: "receipt_kept", Reason: "same_sha", Receipt: prev.Receipt}, nil

	case sameSHA && prev.ReceiptInvalidShape && hasIncoming && incomingReceipt != nil:
		incoming["copyright_receipt"] = incomingReceipt
		return certificationMergeResult{Decision: "receipt_replaced", Reason: "invalid_shape", Receipt: incomingReceipt}, nil

	case hasIncoming && incomingReceipt != nil:
		// New asset, or new bytes with a fresh executor receipt.
		incoming["copyright_receipt"] = incomingReceipt
		result := certificationMergeResult{Decision: "receipt_replaced", Reason: "new_receipt", Receipt: incomingReceipt}
		if prev.SHA != "" && !sameSHA {
			result.Reason = "new_bytes"
			result.DropMeasureKeys = append([]string(nil), byteIdentityMeasureKeys...)
			for _, key := range result.DropMeasureKeys {
				delete(incoming, key)
			}
		}
		return result, nil

	case prev.SHA != "" && !sameSHA && prev.Receipt != nil:
		delete(incoming, "copyright_receipt")
		for _, key := range byteIdentityMeasureKeys {
			delete(incoming, key)
		}
		return certificationMergeResult{
			Decision:        "receipt_dropped",
			Reason:          "new_bytes",
			DropMeasureKeys: append([]string(nil), byteIdentityMeasureKeys...),
		}, nil

	case prev.SHA != "" && !sameSHA && prev.ReceiptInvalidShape:
		delete(incoming, "copyright_receipt")
		for _, key := range byteIdentityMeasureKeys {
			delete(incoming, key)
		}
		return certificationMergeResult{
			Decision:        "receipt_dropped",
			Reason:          "invalid_shape",
			DropMeasureKeys: append([]string(nil), byteIdentityMeasureKeys...),
		}, nil

	default:
		delete(incoming, "copyright_receipt")
		return certificationMergeResult{Decision: "receipt_dropped", Reason: "no_receipt"}, nil
	}
}

func normalizeReceipt(r *kernelmedia.TransformReceipt) kernelmedia.TransformReceipt {
	copyReceipt := *r
	copyReceipt.OutputSHA256 = strings.ToLower(strings.TrimSpace(copyReceipt.OutputSHA256))
	copyReceipt.ProfileRevision = strings.TrimSpace(copyReceipt.ProfileRevision)
	copyReceipt.AudioStatus = strings.TrimSpace(copyReceipt.AudioStatus)
	return copyReceipt
}
