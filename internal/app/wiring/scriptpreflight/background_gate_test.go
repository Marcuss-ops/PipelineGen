package scriptpreflight

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

type backgroundMetaStub struct {
	meta *drive.FileMeta
	err  error
}

func (s backgroundMetaStub) GetFileMeta(context.Context, string) (*drive.FileMeta, error) {
	return s.meta, s.err
}

func TestBackgroundGateAcceptsDriveMetadata(t *testing.T) {
	gate := NewBackgroundAvailabilityGate(backgroundMetaStub{meta: &drive.FileMeta{MimeType: "video/mp4"}}, "")
	ok, reason, err := gate.BackgroundAvailable(context.Background(), "drive-background-04")
	if err != nil || !ok {
		t.Fatalf("available = %v (%s), err=%v", ok, reason, err)
	}
}

func TestBackgroundGateRejects404(t *testing.T) {
	gate := NewBackgroundAvailabilityGate(backgroundMetaStub{err: errors.New("HTTP 404")}, "")
	ok, reason, err := gate.BackgroundAvailable(context.Background(), "drive-background-04")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok || !strings.Contains(reason, "404") {
		t.Fatalf("available = %v (%s), want a 404 refusal", ok, reason)
	}
}

func TestBackgroundGateRejectsTrashedAndNonVideo(t *testing.T) {
	for name, meta := range map[string]*drive.FileMeta{
		"trashed": {MimeType: "video/mp4", Trashed: true},
		"audio":   {MimeType: "audio/mpeg"},
	} {
		gate := NewBackgroundAvailabilityGate(backgroundMetaStub{meta: meta}, "")
		if ok, reason, _ := gate.BackgroundAvailable(context.Background(), "drive-background-04"); ok {
			t.Fatalf("%s plate accepted (%s)", name, reason)
		}
	}
}

func TestBackgroundGateAcceptsVerifiedCASCopy(t *testing.T) {
	plate, ok := mediaregistry.LookupEditorialBackground("drive-background-01")
	if !ok {
		t.Fatal("fixture plate missing")
	}
	root := t.TempDir()
	path := filepath.Join(root, plate.SHA256[:2], plate.SHA256+".mp4")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not really the plate"), 0o644); err != nil {
		t.Fatal(err)
	}
	gate := NewBackgroundAvailabilityGate(backgroundMetaStub{meta: &drive.FileMeta{MimeType: "video/mp4"}}, root)
	if ok, _, _ := gate.BackgroundAvailable(context.Background(), plate.ID); !ok {
		t.Fatal("gate rejected a reachable Drive identity because the local CAS copy has the wrong hash")
	}
	if computed, _, err := digest.SHA256File(path); err != nil || computed == plate.SHA256 {
		t.Fatal("fixture unexpectedly matches the certified hash")
	}
}

func TestBackgroundGateRejectsUnknownPlate(t *testing.T) {
	gate := NewBackgroundAvailabilityGate(nil, "")
	if ok, _, _ := gate.BackgroundAvailable(context.Background(), "drive-background-99"); ok {
		t.Fatal("unknown plate accepted")
	}
}
