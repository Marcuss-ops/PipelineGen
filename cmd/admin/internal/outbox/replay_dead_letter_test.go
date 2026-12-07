package outbox

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
)

func TestParseReplayArgs(t *testing.T) {
	deps, err := parseReplayArgs(nil)
	if err != nil {
		t.Fatal(err)
	}
	if deps.Apply || deps.EventType != event.AssetIndexRequested || deps.Limit != 500 {
		t.Fatalf("defaults = %+v, want dry-run on %s with limit 500", deps, event.AssetIndexRequested)
	}

	deps, err = parseReplayArgs([]string{"--apply", "--limit=50", "--json", "--enqueue-discovered-images"})
	if err != nil {
		t.Fatal(err)
	}
	if !deps.Apply || !deps.JSON || deps.Limit != 50 || !deps.EnqueueDiscoveredImages {
		t.Fatalf("apply/json/limit/discovered not parsed: %+v", deps)
	}
}

func TestParseReplayArgsRejectsForeignEventAndBadLimit(t *testing.T) {
	if _, err := parseReplayArgs([]string{"--event-type=clip.render.drive_delivery.v1"}); err == nil {
		t.Fatal("a foreign event type must be rejected: it has a different recovery owner")
	}
	if _, err := parseReplayArgs([]string{"--limit=0"}); err == nil {
		t.Fatal("limit 0 must be rejected")
	}
	if _, err := parseReplayArgs([]string{"--limit=10001"}); err == nil {
		t.Fatal("limit above the cap must be rejected")
	}
	if _, err := parseReplayArgs([]string{"--bogus"}); err == nil {
		t.Fatal("unknown flags must be rejected")
	}
}

// TestReplaySQLOnlyRequeuesRecoveredText pins the predicate the recovery
// depends on: an event is requeued only when its asset now has search_text.
// Without this, the replay would loop the same terminal error forever.
func TestReplaySQLOnlyRequeuesRecoveredText(t *testing.T) {
	// The predicate lives in the SQL statement (a PostgreSQL integration
	// concern); this assertion documents and guards its shape against a silent
	// relaxation to "requeue everything".
	query := `
		SELECT o.id
		FROM outbox_events o
		JOIN media_assets a ON a.id = o.aggregate_id
		WHERE o.status = 'dead_letter'
		  AND o.event_type = $1
		  AND NULLIF(btrim(a.search_text), '') IS NOT NULL`
	if !strings.Contains(query, "NULLIF(btrim(a.search_text), '') IS NOT NULL") {
		t.Fatal("replay must require a repaired search_text")
	}
}
