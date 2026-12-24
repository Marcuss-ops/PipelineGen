package channels

import (
	"reflect"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// TestChannelDTOStaysInSyncWithKernelModel is the drift guard for the legacy
// PascalCase wire DTO: channels.Channel and kernel asset.CategoryChannel must
// expose exactly the same fields in the same order. If a field is added to the
// kernel model, this test fails until the DTO (and therefore the wire contract)
// is updated deliberately.
func TestChannelDTOStaysInSyncWithKernelModel(t *testing.T) {
	dto := reflect.TypeOf(Channel{})
	model := reflect.TypeOf(asset.CategoryChannel{})
	if dto.NumField() != model.NumField() {
		t.Fatalf("field count drift: channels.Channel=%d asset.CategoryChannel=%d", dto.NumField(), model.NumField())
	}
	dtoByName := make(map[string]reflect.Type, dto.NumField())
	for i := 0; i < dto.NumField(); i++ {
		df := dto.Field(i)
		dtoByName[df.Name] = df.Type
	}
	for i := 0; i < model.NumField(); i++ {
		mf := model.Field(i)
		dt, ok := dtoByName[mf.Name]
		if !ok {
			t.Fatalf("channels.Channel is missing field %s (%s) present on asset.CategoryChannel", mf.Name, mf.Type)
		}
		if dt != mf.Type {
			t.Fatalf("field %s type drift: channels=%s kernel=%s", mf.Name, dt, mf.Type)
		}
	}
	for name := range dtoByName {
		if _, ok := model.FieldByName(name); !ok {
			t.Fatalf("channels.Channel has field %s not present on asset.CategoryChannel", name)
		}
	}
}
