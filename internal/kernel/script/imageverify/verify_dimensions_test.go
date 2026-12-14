package imageverify

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func smallPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := 0; x < width; x++ {
		for y := 0; y < height; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 64, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	return buf.Bytes()
}

// A real Wikipedia portrait (180x240) decoded fine and was reported as "not a
// valid supported image", which reads as a corrupt download. The bytes were
// fine; the size was not usable for video. The error must say so.
func TestVerifyBytesReportsUndersizedImageAsTooSmall(t *testing.T) {
	data := smallPNG(t, 180, 240)

	_, err := VerifyBytes(scriptpkg.SegmentAssetCandidate{Provider: "internet_images"}, data, "image/png", Policy{})

	if !errors.Is(err, ErrImageTooSmall) {
		t.Fatalf("error = %v, want ErrImageTooSmall", err)
	}
	// The soft-reject branches only know ErrImageInvalid; the new reason must
	// keep matching them or a caller would start treating it as fatal.
	if !errors.Is(err, ErrImageInvalid) {
		t.Fatalf("error = %v, want it to wrap ErrImageInvalid", err)
	}
}

// A corrupt payload is still a format problem, not a size problem.
func TestVerifyBytesKeepsCorruptPayloadAsInvalid(t *testing.T) {
	_, err := VerifyBytes(scriptpkg.SegmentAssetCandidate{Provider: "internet_images"}, []byte("not an image"), "image/png", Policy{})

	if !errors.Is(err, ErrImageInvalid) || errors.Is(err, ErrImageTooSmall) {
		t.Fatalf("error = %v, want ErrImageInvalid only", err)
	}
}
