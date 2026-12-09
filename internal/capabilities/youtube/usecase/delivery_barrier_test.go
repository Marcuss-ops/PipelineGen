package usecase

import (
	"context"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

type barrierAssetReader struct {
	assets map[string]*asset.Details
}

func (b *barrierAssetReader) Get(_ context.Context, id string) (*asset.Details, error) {
	return b.assets[id], nil
}

func TestDeliverySnapshot_DriveAndIndex(t *testing.T) {
	done := &asset.Asset{ID: "done", Metadata: asset.Metadata{}}
	done.SetDriveFileID("drive-1")
	done.SetMetadataString("index_state", "INDEXED")
	pending := &asset.Asset{ID: "pending", Metadata: asset.Metadata{}}
	pending.SetMetadataString("index_state", "EMBEDDED")

	svc := &Service{assetReader: &barrierAssetReader{assets: map[string]*asset.Details{
		"done":    {Asset: done},
		"pending": {Asset: pending},
	}}}
	summary, err := svc.deliverySnapshot(context.Background(), []string{"done", "pending"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Drive.Uploaded != 1 || summary.Drive.Pending != 1 {
		t.Fatalf("drive = %+v", summary.Drive)
	}
	if summary.Index.Indexed != 1 || summary.Index.Pending != 1 {
		t.Fatalf("index = %+v", summary.Index)
	}
	if summary.Terminal {
		t.Fatal("pending assets must keep terminal=false")
	}
}

func TestDeliverySnapshot_LocalOnlyHasNoDriveObligation(t *testing.T) {
	a := &asset.Asset{ID: "local", Metadata: asset.Metadata{}}
	a.SetMetadataString("index_state", string(asset.StateNotIndexable))
	svc := &Service{assetReader: &barrierAssetReader{assets: map[string]*asset.Details{
		"local": {Asset: a},
	}}}
	summary, err := svc.deliverySnapshot(context.Background(), []string{"local"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Drive.Required || summary.Drive.Pending != 0 {
		t.Fatalf("local-only drive = %+v", summary.Drive)
	}
	if !summary.Terminal {
		t.Fatal("local-only with NOT_INDEXABLE should be terminal")
	}
	if summary.Index.Indexed != 1 {
		t.Fatalf("index = %+v", summary.Index)
	}
}
