package stock

import (
	"reflect"
	"strings"
	"testing"

	stockpipeline "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline"
)

// TestStockRunWireShapesStayInSync pins the three JSON surfaces that describe
// the same stock run: the HTTP /run body (runRequest), the HTTP /search-and-run
// body (StockSearchAndRunRequest) and the media.stock jobs payload
// (StockRunPayload). AGENTS.md Pattern 0 keeps wire shapes separate from the
// domain DTO, so they are not merged into one struct; this guard makes drift
// loud instead: a field added to one surface without the others fails here
// rather than silently disappearing at a boundary.
func TestStockRunWireShapesStayInSync(t *testing.T) {
	run := wireJSONFields(reflect.TypeOf(runRequest{}))
	job := wireJSONFields(reflect.TypeOf(stockpipeline.StockRunPayload{}))
	search := wireJSONFields(reflect.TypeOf(stockpipeline.StockSearchAndRunRequest{}))

	// Every /run field must be carriable by the jobs payload. A field the
	// payload cannot carry is a field the worker silently loses.
	for name, typ := range run {
		jobType, ok := job[name]
		if !ok {
			t.Errorf("/run accepts %q but StockRunPayload cannot carry it", name)
			continue
		}
		if jobType != typ {
			t.Errorf("field %q is %s on /run but %s on the jobs payload", name, typ, jobType)
		}
	}

	// The two HTTP bodies must agree on every shared field. /search-and-run
	// intentionally spells its query list differently (`queries` with per-query
	// limits instead of `search_queries`), so that one name is exempt.
	for name, typ := range run {
		if name == "search_queries" {
			continue
		}
		searchType, ok := search[name]
		if !ok {
			t.Errorf("/run accepts %q but search-and-run does not", name)
			continue
		}
		if searchType != typ {
			t.Errorf("field %q is %s on /run but %s on search-and-run", name, typ, searchType)
		}
	}
}

// wireJSONFields maps each JSON property name to its Go type string, so a
// renamed tag and a widened/narrowed type are both caught.
func wireJSONFields(t reflect.Type) map[string]string {
	fields := make(map[string]string, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "" || name == "-" {
			continue
		}
		fields[name] = t.Field(i).Type.String()
	}
	return fields
}
