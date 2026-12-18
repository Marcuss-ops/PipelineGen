package observability

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRunReportSchemaVersionDefaultsAndRejectsFuture(t *testing.T) {
	// Zero value is marshalled as the current schema version.
	raw, err := json.Marshal(RunReport{RunID: "run-legacy"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"schema_version":1`) {
		t.Fatalf("schema_version missing from %s", raw)
	}

	// Pre-versioned persisted report (no schema_version key) decodes as v1 and
	// keeps its stage labels comparable with newer reports.
	legacy := []byte(`{"run_id":"run-old","stages":[{"name":"voiceover","duration_ms":25000},{"name":"localized_render","duration_ms":1800000,"independent":true}]}`)
	var decoded RunReport
	if err := json.Unmarshal(legacy, &decoded); err != nil {
		t.Fatalf("legacy decode: %v", err)
	}
	if decoded.SchemaVersion != RunReportSchemaVersion {
		t.Fatalf("legacy schema_version = %d, want %d", decoded.SchemaVersion, RunReportSchemaVersion)
	}
	if len(decoded.Stages) != 2 || decoded.Stages[1].Name != string(StageLocalizedRender) || !decoded.Stages[1].Independent {
		t.Fatalf("legacy stages not preserved: %+v", decoded.Stages)
	}

	// A future schema must fail closed so readers never misinterpret labels.
	future := []byte(`{"schema_version":99,"run_id":"run-future"}`)
	if err := json.Unmarshal(future, &decoded); err == nil {
		t.Fatal("future schema version must be rejected")
	}
}
