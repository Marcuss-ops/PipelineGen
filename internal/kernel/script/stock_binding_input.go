package script

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

// StockBindingInput is the caller-facing direct stock contract.
//
// Index is a POSITION, SegmentID/SceneID are IDENTITIES. A binding that names
// an identity must be resolved by it; Index is kept for legacy payloads and
// for the streaming body-ordinal contract. IndexSet records whether the JSON
// actually carried "index", so a binding that only names a segment is not
// mistaken for an explicit index 0 (2026-12-06, ticket 02).
type StockBindingInput struct {
	Index      int     `json:"index"`
	IndexSet   bool    `json:"-"`
	SceneID    string  `json:"scene_id,omitempty"`
	SegmentID  string  `json:"segment_id,omitempty"`
	AssetID    string  `json:"asset_id,omitempty"`
	Name       string  `json:"name,omitempty"`
	Source     string  `json:"source,omitempty"`
	DriveLink  string  `json:"drive_link,omitempty"`
	FolderID   string  `json:"folder_id,omitempty"`
	FolderLink string  `json:"folder_link,omitempty"`
	Score      float64 `json:"score,omitempty"`
	Fallback   bool    `json:"fallback"`
	PoolSlot   bool    `json:"stock_pool_slot,omitempty"`
	StartMs    int64   `json:"start_ms,omitempty"`
	EndMs      int64   `json:"end_ms,omitempty"`
}

// IsPool reports whether this binding is a stock-pool placement (the Producer
// names a Drive folder and the Master picks the file) rather than one concrete
// source. A folder-only binding is a pool by construction: a Drive directory is
// never a concrete visual, so requiring the caller to repeat
// `stock_pool_slot: true` only produced payloads that passed preflight and were
// then rejected by the final job as "a folder used as a clip". The explicit flag
// still wins; it remains the way to mark a pool that carries extra metadata.
func (s StockBindingInput) IsPool() bool {
	if s.PoolSlot {
		return true
	}
	// A binding that names a concrete asset or file is never a pool, even if a
	// folder id rides along as provenance.
	if strings.TrimSpace(s.AssetID) != "" || strings.TrimSpace(s.DriveLink) != "" {
		return false
	}
	return strings.TrimSpace(s.FolderID) != "" || strings.TrimSpace(s.FolderLink) != ""
}

// UnmarshalJSON records whether the payload declared "index". A zero value is
// a legal index, so decoding alone cannot tell an omitted field from index 0;
// the stock resolver needs that distinction to validate a binding that names a
// segment identity against its position without rejecting every legacy
// segment-only binding.
// MarshalJSON keeps "index" absent for a binding that never declared it.
// Encoding the plain struct always emitted "index":0 (the field has no
// omitempty, so a legal explicit zero survives), and the next decode then set
// IndexSet=true. A durable round trip therefore turned an identity-only binding
// into "explicit position 0", which the stock resolver rejected against the
// scene position (2026-12-06 validation run). IndexSet, or a non-zero index set
// programmatically, is the evidence that the position is real.
func (s StockBindingInput) MarshalJSON() ([]byte, error) {
	type plain StockBindingInput
	if s.IndexSet || s.Index != 0 {
		return json.Marshal(plain(s))
	}
	shadow := struct {
		*plain
		Index *int `json:"index,omitempty"`
	}{plain: (*plain)(&s)}
	return json.Marshal(shadow)
}

func (s *StockBindingInput) UnmarshalJSON(data []byte) error {
	type plain StockBindingInput
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if err := json.Unmarshal(data, (*plain)(s)); err != nil {
		return err
	}
	_, s.IndexSet = fields["index"]
	return nil
}

// ExpandSegmentStockFolders materializes the public per-segment Drive-folder
// shorthand into the internal stock binding shape. Explicit stock_bindings
// remain authoritative for backwards compatibility; when they are absent,
// every segment with a folder is bound to the scene at the same index.
func ExpandSegmentStockFolders(item *GenerationItemV2) error {
	if item == nil || len(item.ScriptParams.Segments) == 0 || len(item.Output.StockBindings) > 0 {
		return nil
	}

	bindings := make([]StockBindingInput, 0, len(item.ScriptParams.Segments))
	for index, segment := range item.ScriptParams.Segments {
		folderID := strings.TrimSpace(segment.StockFolderID)
		folderLink := strings.TrimSpace(segment.StockFolderLink)
		if folderID == "" && folderLink == "" {
			continue
		}
		if folderID == "" {
			folderID = urlutil.FolderIDFromDriveLink(folderLink)
		}
		if folderID == "" {
			return stockFolderError(item, index, "stock_folder_link must be a Google Drive folder URL")
		}
		if folderLink == "" {
			folderLink = "https://drive.google.com/drive/folders/" + folderID
		}
		if parsedID := urlutil.FolderIDFromDriveLink(folderLink); parsedID != folderID {
			return stockFolderError(item, index, "stock_folder_link does not match stock_folder_id")
		}

		segmentID := strings.TrimSpace(segment.ID)
		if segmentID == "" {
			segmentID = fmt.Sprintf("segment-%d", index+1)
		}
		bindings = append(bindings, StockBindingInput{
			Index:      index,
			SceneID:    fmt.Sprintf("scene-%d", index),
			SegmentID:  segmentID,
			FolderID:   folderID,
			FolderLink: folderLink,
			Source:     "drive",
			StartMs:    0,
			EndMs:      5000,
		})
	}

	if len(bindings) > 0 {
		item.Output.StockBindings = bindings
		item.Output.StockEnabled = ToggleEnabled
	}
	return nil
}

func stockFolderError(item *GenerationItemV2, index int, message string) error {
	return &PayloadValidationError{
		Code:      "INVALID_STOCK_FOLDER",
		Message:   fmt.Sprintf("%s: script_params.segments[%d]: %s", item.ID, index, message),
		Stage:     "request.validation",
		Retryable: false,
	}
}
