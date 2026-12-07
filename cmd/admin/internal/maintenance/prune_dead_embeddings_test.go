package maintenance

import "testing"

func TestParsePruneEmbeddingsArgs(t *testing.T) {
	deps, err := parsePruneEmbeddingsArgs(nil)
	if err != nil {
		t.Fatal(err)
	}
	if deps.Apply || deps.Batch != 5000 {
		t.Fatalf("defaults = %+v, want dry-run with batch 5000", deps)
	}

	deps, err = parsePruneEmbeddingsArgs([]string{"--apply", "--batch=250", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	if !deps.Apply || !deps.JSON || deps.Batch != 250 {
		t.Fatalf("apply/json/batch not parsed: %+v", deps)
	}
}

func TestParsePruneEmbeddingsArgsRejectsBadBatch(t *testing.T) {
	if _, err := parsePruneEmbeddingsArgs([]string{"--batch=0"}); err == nil {
		t.Fatal("batch 0 must be rejected")
	}
	if _, err := parsePruneEmbeddingsArgs([]string{"--batch=50001"}); err == nil {
		t.Fatal("batch above the cap must be rejected")
	}
	if _, err := parsePruneEmbeddingsArgs([]string{"--bogus"}); err == nil {
		t.Fatal("unknown flags must be rejected")
	}
}
