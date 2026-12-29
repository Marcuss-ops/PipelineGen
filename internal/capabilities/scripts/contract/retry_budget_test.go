package contract

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// SL-05: a deferred run has a budget and a scheduled instant. Both must be
// observable on the receipt so /full can tell a budgeted wait from a masked
// failure, and neither may be fabricated when the schedule is absent.
func TestRetryBudgetFieldsAreObservableAndFailClosed(t *testing.T) {
	at := time.Date(2026, 12, 29, 11, 30, 0, 0, time.UTC)
	remaining, retryAt := RetryBudgetFields(1, 3, &at)
	if remaining != 2 || retryAt != "2026-12-29T11:30:00Z" {
		t.Fatalf("budget = %d, retry_at = %q, want 2 and the scheduled instant", remaining, retryAt)
	}
	if remaining, retryAt := RetryBudgetFields(3, 3, nil); remaining != 0 || retryAt != "" {
		t.Fatalf("exhausted budget = %d, retry_at = %q, want 0 and empty", remaining, retryAt)
	}
	if remaining, _ := RetryBudgetFields(9, 3, &at); remaining != 0 {
		t.Fatalf("overdrawn budget = %d, want clamped 0", remaining)
	}
	encoded, err := json.Marshal(RemoteFinalJobResult{RetryBudgetRemaining: remaining, RetryAt: retryAt})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"retry_budget_remaining"`) {
		t.Fatalf("receipt does not expose the retry budget: %s", encoded)
	}
}
