package maintenance

import (
	"strings"
	"testing"
)

func TestValidatePatchItemsRejectsStringReceipt(t *testing.T) {
	items := []patchAssetManifestItem{{
		AssetID: "a", ExpectedSHA256: "sha", Evidence: "job_result:j",
		MetadataPatch: map[string]any{"copyright_receipt": `{"profile_revision":"copyright.v1"}`},
	}}
	err := validatePatchItems(items)
	if err == nil || !strings.Contains(err.Error(), "structured object") {
		t.Fatalf("err=%v", err)
	}
}

func TestValidatePatchItemsAcceptsStructuredReceipt(t *testing.T) {
	items := []patchAssetManifestItem{{
		AssetID: "a", ExpectedSHA256: "sha", Evidence: "job_result:j",
		MetadataPatch: map[string]any{"copyright_receipt": map[string]any{"profile_revision": "copyright.v1"}},
	}}
	if err := validatePatchItems(items); err != nil {
		t.Fatal(err)
	}
}

func TestValidatePatchItemsRequiresEvidenceAndSHA(t *testing.T) {
	cases := []patchAssetManifestItem{
		{AssetID: "a", MetadataPatch: map[string]any{"x": 1}, Evidence: "e"},
		{AssetID: "a", ExpectedSHA256: "sha", MetadataPatch: map[string]any{"x": 1}},
	}
	for _, item := range cases {
		if err := validatePatchItems([]patchAssetManifestItem{item}); err == nil {
			t.Fatalf("invalid item accepted: %+v", item)
		}
	}
}

func TestNeedsReindexOnlyForSearchRelevantKeys(t *testing.T) {
	if needsReindex(map[string]any{"copyright_receipt": map[string]any{}}) {
		t.Fatal("technical receipt patch must not reindex")
	}
	if !needsReindex(map[string]any{"search_text": "new text"}) {
		t.Fatal("search text patch must reindex")
	}
}

func TestParsePatchArgsDefaultsToDryRun(t *testing.T) {
	path, apply := parsePatchArgs([]string{"--manifest", "repair.json"})
	if path != "repair.json" || apply {
		t.Fatalf("path=%q apply=%t", path, apply)
	}
	path, apply = parsePatchArgs([]string{"--manifest", "repair.json", "--apply"})
	if path != "repair.json" || !apply {
		t.Fatalf("path=%q apply=%t", path, apply)
	}
}

func TestPatchEventSuffixStable(t *testing.T) {
	a := patchEventSuffix("asset-1", []byte(`{"b":2,"a":1}`))
	b := patchEventSuffix("asset-1", []byte(`{"a":1,"b":2}`))
	if a != b {
		t.Fatalf("suffix drifted: %q vs %q", a, b)
	}
}

func TestAssetPatchFromManifestWritesCanonicalSearchProjection(t *testing.T) {
	item := patchAssetManifestItem{
		AssetID:        "image:asset-1",
		ExpectedSHA256: "sha256",
		MetadataPatch: map[string]any{
			"search_text":  "Maria De Filippi Sanremo 2009",
			"search_terms": []any{"maria de filippi", "sanremo"},
			"tags":         []any{"Maria De Filippi", "portrait"},
		},
	}
	patch, _, err := assetPatchFromManifest(item)
	if err != nil {
		t.Fatal(err)
	}
	if patch.SearchText == nil || *patch.SearchText != "Maria De Filippi Sanremo 2009" {
		t.Fatalf("SearchText=%v", patch.SearchText)
	}
	if patch.SearchTerms == nil || *patch.SearchTerms != `["maria de filippi","sanremo"]` {
		t.Fatalf("SearchTerms=%v", patch.SearchTerms)
	}
	if patch.Tags == nil || *patch.Tags != `["Maria De Filippi","portrait"]` {
		t.Fatalf("Tags=%v", patch.Tags)
	}
}

func TestAssetPatchFromManifestRejectsEmptySearchText(t *testing.T) {
	item := patchAssetManifestItem{AssetID: "image:asset-1", MetadataPatch: map[string]any{"search_text": "  "}}
	if _, _, err := assetPatchFromManifest(item); err == nil || !strings.Contains(err.Error(), "search_text") {
		t.Fatalf("err=%v, want explicit search_text validation", err)
	}
}
