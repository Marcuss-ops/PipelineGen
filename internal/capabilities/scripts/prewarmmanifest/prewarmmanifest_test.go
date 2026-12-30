package prewarmmanifest

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

func TestBuildDeduplicatesBySHAAndFiltersEmpty(t *testing.T) {
	input := []finaljob.RuntimeAssetV1{
		{AssetID: "fg-1", Kind: "video", Role: "foreground", SHA256: "aaa111bbb222ccc333ddd444eee555fff666777888999000000000000001", SizeBytes: 1024},
		{AssetID: "bgm-1", Kind: "audio", Role: "bgm", SHA256: "bbb222ccc333ddd444eee555fff66677788899900000000000000111111111122", SizeBytes: 256},
		{AssetID: "fg-dup", Kind: "video", Role: "foreground", SHA256: "aaa111bbb222ccc333ddd444eee555fff666777888999000000000000001", SizeBytes: 2048},
		{AssetID: "skip", Kind: "video", Role: "overlay", SHA256: "", SizeBytes: 0},
	}
	manifest := Build(input, "worker-a")
	if len(manifest) != 2 {
		t.Fatalf("manifest = %d, want 2", len(manifest))
	}
	if manifest[0].SHA256 != "aaa111bbb222ccc333ddd444eee555fff666777888999000000000000001" {
		t.Fatalf("first = %s, want fg-1 SHA", manifest[0].SHA256)
	}
	if manifest[1].Kind != "audio" {
		t.Fatalf("second kind = %s, want audio", manifest[1].Kind)
	}
	if manifest[0].Priority > manifest[1].Priority {
		t.Fatal("assets out of priority order")
	}
}

func TestBuildIncludesPreparedClipFragmentsForVideoCertification(t *testing.T) {
	const sha = "230c7607be097acfcc84a1e29a5bcfdea402e2870fe06e3ef2d237bceacd7ba6"
	const source = "https://objects.example/final-fragment.mp4?sig=redacted"
	manifest := Build([]finaljob.RuntimeAssetV1{{
		AssetID: "final-fragment", Kind: "video", Role: "clip",
		SHA256: sha, SizeBytes: 134662, SourceURI: source,
	}}, "")
	if len(manifest) != 1 {
		t.Fatalf("manifest = %d assets, want prepared clip fragment", len(manifest))
	}
	got := manifest[0]
	if got.SHA256 != sha || got.SizeBytes != 134662 {
		t.Fatalf("identity = (%s, %d), want (%s, 134662)", got.SHA256, got.SizeBytes, sha)
	}
	if got.SourceURI != source || got.DriveFileID != "" {
		t.Fatalf("locator = (source_uri %q, drive_file_id %q), want HTTPS source only", got.SourceURI, got.DriveFileID)
	}
	if got.Kind != "video" || !got.CertifyVideo || got.Priority != 0 {
		t.Fatalf("video prewarm policy = kind %q certify %t priority %d, want video/true/0", got.Kind, got.CertifyVideo, got.Priority)
	}
}

func TestToPrewarmItemsChunksAndPreservesOrder(t *testing.T) {
	input := make([]finaljob.RuntimeAssetV1, 7)
	for i := range input {
		input[i] = finaljob.RuntimeAssetV1{
			AssetID: "asset", Kind: "video", Role: "foreground",
			SHA256: formatSHA(i), SizeBytes: 100,
		}
	}
	m := Build(input, "w1")
	batches := m.ToPrewarmItems("req-1", "w1", 3)
	if got := len(batches); got != 3 {
		t.Fatalf("batches = %d, want 3", got)
	}
	expectedSizes := []int{3, 3, 1}
	for i, exp := range expectedSizes {
		if len(batches[i]) != exp {
			t.Fatalf("batch[%d] size = %d, want %d", i, len(batches[i]), exp)
		}
	}
	for _, batch := range batches {
		prevPri := -1
		for _, a := range batch {
			if a.Priority < prevPri {
				t.Fatalf("priority not ascending in batch: %d < %d", a.Priority, prevPri)
			}
			prevPri = a.Priority
		}
	}
}

func TestEmptyManifestYieldsNilBatches(t *testing.T) {
	m := Build(nil, "w1")
	if m.ToPrewarmItems("r1", "w1", 3) != nil {
		t.Fatal("empty manifest batches should be nil")
	}
}

func TestInferredAudioKindForBgmBedSilence(t *testing.T) {
	input := []finaljob.RuntimeAssetV1{
		{Role: "bgm", SHA256: "ababababababababababababababababababababababababababababab", SizeBytes: 100},
		{Role: "bed", SHA256: "bdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbd", SizeBytes: 200},
		{Role: "silence", SHA256: "cec0cec0cec0cec0cec0cec0cec0cec0cec0cec0cec0cec0cec0cec0c0c0", SizeBytes: 50},
	}
	m := Build(input, "w1")
	count := 0
	for _, a := range m {
		if a.Kind == "audio" {
			count++
		}
	}
	if count == 0 {
		t.Fatal("expected at least one audio asset for bgm/bed/silence")
	}
}

func TestSortIsStableAndDeterministic(t *testing.T) {
	s1 := make([]finaljob.RuntimeAssetV1, 10)
	s2 := make([]finaljob.RuntimeAssetV1, 10)
	for i := range 10 {
		h := formatSHA(i)
		s1[i] = finaljob.RuntimeAssetV1{Kind: "video", Role: "foreground", SHA256: h, SizeBytes: int64((i + 1) * 100)}
		s2[9-i] = s1[i]
	}
	m1 := Build(s1, "w1")
	m2 := Build(s2, "w1")
	if len(m1) != len(m2) {
		t.Fatalf("sort lengths differ: %d vs %d", len(m1), len(m2))
	}
	for i := range m1 {
		if m1[i].SHA256 != m2[i].SHA256 {
			t.Fatalf("sort order differs at %d: %s vs %s", i, m1[i].SHA256, m2[i].SHA256)
		}
	}
}

func formatSHA(n int) string {
	var s [64]byte
	for i := 0; i < 64; i++ {
		val := byte('0' + (n+i)%16)
		if val > '9' {
			val += 7
		}
		s[i] = val
	}
	return string(s[:])
}
