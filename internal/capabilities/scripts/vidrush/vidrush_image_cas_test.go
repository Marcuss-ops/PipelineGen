package vidrush

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestIsCASContentAddressPathShardedLayout(t *testing.T) {
	sha := "ab" + "cd" + strings.Repeat("ef", 30)
	valid := filepath.Join("cas", sha[:2], sha[2:4], sha)
	if !isCASContentAddressPath(valid) {
		t.Fatalf("canonical CAS path %q rejected", valid)
	}
	inverted := filepath.Join("cas", sha[2:4], sha[:2], sha)
	if isCASContentAddressPath(inverted) {
		t.Fatalf("inverted CAS path %q accepted", inverted)
	}
	malformed := filepath.Join("cas", sha[:2], sha[2:4], sha[:63])
	if isCASContentAddressPath(malformed) {
		t.Fatal("63-hex path accepted")
	}
	nonHex := filepath.Join("cas", sha[:2], sha[2:4], strings.Repeat("g", 64))
	if isCASContentAddressPath(nonHex) {
		t.Fatal("non-hex path accepted")
	}
	outsideRoot := filepath.Join(os.TempDir(), sha)
	if isCASContentAddressPath(outsideRoot) {
		t.Fatal("unsharded path accepted")
	}
}

func TestVerifyVidRushImageFileDoesNotMutateCAS(t *testing.T) {
	path, source := writeCASJPEG(t)
	beforeSHA, beforeSize, err := digest.SHA256File(path)
	if err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyVidRushImageFile(scriptpkg.SegmentAssetCandidate{
		AssetID: "cas-object", Provider: scriptpkg.VidRushProviderInternetImages,
		RightsStatus: "verified",
	}, path, DefaultVidRushImagePolicy())
	if err != nil {
		t.Fatal(err)
	}
	if verified.LocalPath != path {
		verifiedPath := verified.LocalPath
		defer func() { _ = os.Remove(verifiedPath) }()
	}
	afterSHA, afterSize, err := digest.SHA256File(path)
	if err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if beforeSHA != afterSHA || beforeSize != afterSize {
		t.Fatalf("CAS object bytes changed during verification: %s/%d -> %s/%d", beforeSHA, beforeSize, afterSHA, afterSize)
	}
	if !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
		t.Fatalf("CAS object mtime changed during verification: %v -> %v", beforeInfo.ModTime(), afterInfo.ModTime())
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(source, after) {
		t.Fatal("CAS object contents are not the original bytes")
	}
}

func TestCanonicalizeVidRushImageFileRefusesCAS(t *testing.T) {
	path, source := writeCASJPEG(t)
	if err := CanonicalizeVidRushImageFile(path, DefaultVidRushImagePolicy()); err == nil {
		t.Fatal("CanonicalizeVidRushImageFile must refuse an immutable CAS object")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(source, after) {
		t.Fatal("refused CAS canonicalization still changed the source bytes")
	}
}

func writeCASJPEG(t *testing.T) (string, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	for y := 0; y < 360; y++ {
		for x := 0; x < 640; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 120, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	sum := digest.SHA256Bytes(encoded.Bytes())
	root := t.TempDir()
	path := filepath.Join(root, sum[:2], sum[2:4], sum)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, encoded.Bytes()
}
