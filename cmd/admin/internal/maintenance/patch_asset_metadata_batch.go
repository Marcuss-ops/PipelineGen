package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

type patchAssetManifest struct {
	SchemaVersion int                      `json:"schema_version"`
	BatchID       string                   `json:"batch_id"`
	Reason        string                   `json:"reason"`
	Items         []patchAssetManifestItem `json:"items"`
}

type patchAssetManifestItem struct {
	AssetID        string         `json:"asset_id"`
	ExpectedSHA256 string         `json:"expected_sha256"`
	MetadataPatch  map[string]any `json:"metadata_patch"`
	FolderMove     *folderMove    `json:"folder_move,omitempty"`
	Evidence       string         `json:"evidence"`
}

type folderMove struct {
	FolderID   string `json:"folder_id"`
	FolderPath string `json:"folder_path"`
}

var searchRelevantPatchKeys = map[string]bool{
	"search_text": true, "title": true, "summary": true,
	"description": true, "tags": true, "topics": true,
	"mentioned_people": true, "speakers": true, "search_terms": true,
}

// RunPatchAssetMetadataBatch applies structured metadata patches through the
// canonical PostgreSQL writer. Dry-run is the default; --apply is mandatory
// for writes. The legacy apply-asset-metadata-batch command stays available
// but is not used by this path.
func RunPatchAssetMetadataBatch(args []string) error {
	manifestPath, apply := parsePatchArgs(args)
	if manifestPath == "" {
		return errors.New("usage: patch-asset-metadata-batch --manifest file.json [--apply]")
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read patch manifest: %w", err)
	}
	var manifest patchAssetManifest
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&manifest); err != nil {
		return fmt.Errorf("decode patch manifest: %w", err)
	}
	if manifest.SchemaVersion != 1 {
		return fmt.Errorf("unsupported manifest schema_version=%d", manifest.SchemaVersion)
	}
	if len(manifest.Items) == 0 {
		return errors.New("patch manifest has no items")
	}
	if err := validatePatchItems(manifest.Items); err != nil {
		return err
	}

	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
	if err := cli.RequireMediaPostgres(cfg); err != nil {
		return err
	}
	root, _, rootCleanup, err := wiring.InitComposition(cfg, log)
	if err != nil {
		return fmt.Errorf("initialize composition: %w", err)
	}
	defer rootCleanup()

	mutator, ok := root.CanonicalAssetWriter.(persistence.AssetMutator)
	if !ok || mutator == nil {
		return errors.New("canonical asset writer unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	applied, skipped, conflicts := 0, 0, 0
	for _, item := range manifest.Items {
		needsIndex := needsReindex(item.MetadataPatch)
		patch, patchJSON, err := assetPatchFromManifest(item)
		if err != nil {
			return err
		}
		if item.FolderMove != nil {
			patch.FolderID = ptrTo(item.FolderMove.FolderID)
			patch.FolderPath = ptrTo(item.FolderMove.FolderPath)
		}
		if needsIndex {
			patch.RequestIndex = true
			patch.EventKeySuffix = patchEventSuffix(item.AssetID, patchJSON)
		}
		if !apply {
			fmt.Printf("DRY-RUN asset=%s sha=%s index=%t evidence=%s\n",
				item.AssetID, item.ExpectedSHA256, needsIndex, item.Evidence)
			skipped++
			continue
		}
		if err := mutator.PatchAsset(ctx, patch); err != nil {
			if errors.Is(err, asset.ErrCertificationStale) {
				conflicts++
				fmt.Printf("CONFLICT asset=%s: %v\n", item.AssetID, err)
				continue
			}
			return fmt.Errorf("patch asset %s: %w", item.AssetID, err)
		}
		applied++
		fmt.Printf("PATCHED asset=%s sha=%s index=%t\n", item.AssetID, item.ExpectedSHA256, needsIndex)
	}
	fmt.Printf("patch-asset-metadata: manifest=%s batch=%s applied=%d skipped=%d conflicts=%d apply=%t\n",
		manifestPath, manifest.BatchID, applied, skipped, conflicts, apply)
	if conflicts > 0 {
		return fmt.Errorf("patch manifest had %d SHA conflicts", conflicts)
	}
	return nil
}

func assetPatchFromManifest(item patchAssetManifestItem) (persistence.AssetPatch, []byte, error) {
	patchJSON, err := json.Marshal(item.MetadataPatch)
	if err != nil {
		return persistence.AssetPatch{}, nil, fmt.Errorf("asset %s: encode metadata patch: %w", item.AssetID, err)
	}
	patch := persistence.AssetPatch{
		AssetID:           item.AssetID,
		MetadataPatchJSON: ptrTo(string(patchJSON)),
		ExpectedSHA256:    ptrTo(item.ExpectedSHA256),
	}
	// Search metadata lives in both metadata_json (the descriptive projection)
	// and the canonical columns the media index reads. Patching only
	// metadata_json and emitting an index event leaves search_text empty, which
	// terminally dead-letters embedding.
	if raw, ok := item.MetadataPatch["search_text"]; ok {
		value, ok := raw.(string)
		if !ok || strings.TrimSpace(value) == "" {
			return persistence.AssetPatch{}, nil, fmt.Errorf("asset %s: search_text must be a non-empty string", item.AssetID)
		}
		patch.SearchText = ptrTo(value)
	}
	if raw, ok := item.MetadataPatch["search_terms"]; ok {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return persistence.AssetPatch{}, nil, fmt.Errorf("asset %s: encode search_terms: %w", item.AssetID, err)
		}
		patch.SearchTerms = ptrTo(string(encoded))
	}
	if raw, ok := item.MetadataPatch["tags"]; ok {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return persistence.AssetPatch{}, nil, fmt.Errorf("asset %s: encode tags: %w", item.AssetID, err)
		}
		patch.Tags = ptrTo(string(encoded))
	}
	return patch, patchJSON, nil
}

func parsePatchArgs(args []string) (string, bool) {
	manifest, apply := "", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--manifest":
			if i+1 < len(args) {
				manifest = args[i+1]
				i++
			}
		case "--apply":
			apply = true
		}
	}
	return manifest, apply
}

func validatePatchItems(items []patchAssetManifestItem) error {
	for i, item := range items {
		if strings.TrimSpace(item.AssetID) == "" {
			return fmt.Errorf("item %d: asset_id is required", i)
		}
		if strings.TrimSpace(item.ExpectedSHA256) == "" {
			return fmt.Errorf("item %d %s: expected_sha256 is required", i, item.AssetID)
		}
		if strings.TrimSpace(item.Evidence) == "" {
			return fmt.Errorf("item %d %s: evidence is required", i, item.AssetID)
		}
		if len(item.MetadataPatch) == 0 {
			return fmt.Errorf("item %d %s: metadata_patch is empty", i, item.AssetID)
		}
		if receipt, exists := item.MetadataPatch["copyright_receipt"]; exists {
			if _, ok := receipt.(map[string]any); !ok {
				return fmt.Errorf("item %d %s: copyright_receipt must be a structured object", i, item.AssetID)
			}
		}
		for key, value := range item.MetadataPatch {
			if value == nil {
				return fmt.Errorf("item %d %s: metadata key %q cannot be null", i, item.AssetID, key)
			}
		}
	}
	return nil
}

func needsReindex(patch map[string]any) bool {
	for key := range patch {
		if searchRelevantPatchKeys[key] {
			return true
		}
	}
	return false
}

func patchEventSuffix(assetID string, patchJSON []byte) string {
	keys := make([]string, 0, len(patchJSON))
	var doc map[string]any
	_ = json.Unmarshal(patchJSON, &doc)
	for key := range doc {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return ":patch:" + digest.SHA256String(assetID + "|" + strings.Join(keys, ","))[:16]
}

func ptrTo(value string) *string { return &value }
