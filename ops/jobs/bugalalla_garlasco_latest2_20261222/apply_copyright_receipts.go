// One-off operator helper for the Malanga 2026-12-22 batch.
// Applies structured copyright.v1 receipts through the canonical media writer
// (PostgreSQL SSOT), because bin/admin's legacy GetMediaClip path cannot see
// assets that only exist in media_assets.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"go.uber.org/zap"
)

type manifestItem struct {
	ClipID   string         `json:"clip_id"`
	Metadata map[string]any `json:"metadata"`
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: apply_copyright_receipts MANIFEST.json")
		os.Exit(2)
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var items []manifestItem
	if err := json.Unmarshal(raw, &items); err != nil {
		panic(err)
	}
	cfg, err := config.Get()
	if err != nil {
		panic(err)
	}
	log := zap.NewNop()
	root, _, cleanup, err := wiring.InitComposition(cfg, log)
	if err != nil {
		panic(err)
	}
	defer cleanup()
	mutator, ok := root.CanonicalAssetWriter.(persistence.AssetMutator)
	if !ok || mutator == nil {
		panic("canonical asset writer unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	for i, item := range items {
		receipt, ok := item.Metadata["copyright_receipt"]
		if !ok {
			panic(fmt.Sprintf("item %d has no copyright_receipt", i))
		}
		patchJSON, err := json.Marshal(map[string]any{"copyright_receipt": receipt})
		if err != nil {
			panic(err)
		}
		if err := mutator.PatchAsset(ctx, persistence.AssetPatch{
			AssetID:           item.ClipID,
			MetadataPatchJSON: ptr(string(patchJSON)),
		}); err != nil {
			panic(fmt.Sprintf("patch %s: %v", item.ClipID, err))
		}
		if (i+1)%50 == 0 || i+1 == len(items) {
			fmt.Printf("patched %d/%d\n", i+1, len(items))
		}
	}
	fmt.Printf("copyright receipts applied: %d\n", len(items))
}

func ptr(s string) *string { return &s }
