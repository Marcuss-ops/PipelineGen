package script

import (
	"encoding/json"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestAttachFinalJobDriveSourcesKeepsSignedHTTPSForPreparedAssets(t *testing.T) {
	source := "https://objects.example/objects/abc?expires=123&sig=signature"
	finalize := scriptgen.FinalJobFinalizeV1{
		RuntimeAssets: []scriptgen.FinalJobRuntimeAssetV1{{
			AssetID: "abc", SHA256: "abc", Kind: "video", Role: "clip",
			URL: "velox-asset://abc", SourceURI: source,
		}},
	}

	if err := attachFinalJobDriveSourcesV1(&finalize); err != nil {
		t.Fatalf("attachFinalJobDriveSourcesV1: %v", err)
	}
	asset := finalize.RuntimeAssets[0]
	if asset.URL != source || asset.SourceURI != source {
		t.Fatalf("prepared asset locators = url %q, source_uri %q; want signed HTTPS locator in both", asset.URL, asset.SourceURI)
	}
	var wire map[string]any
	raw, err := json.Marshal(asset)
	if err != nil {
		t.Fatalf("marshal prepared asset: %v", err)
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatalf("unmarshal prepared asset: %v", err)
	}
	if wire["uri"] != source {
		t.Fatalf("prepared asset uri = %v, want signed HTTPS locator", wire["uri"])
	}
}
