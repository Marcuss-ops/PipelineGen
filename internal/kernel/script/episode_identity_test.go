package script

import "testing"

// Ticket 14: episode identity helpers — revision defaults, attempt kind
// normalization and the derived idempotency key.

func TestNormalizeEpisodeRevisionDefaultsToOne(t *testing.T) {
	if got := NormalizeEpisodeRevision(""); got != "1" {
		t.Fatalf("NormalizeEpisodeRevision(\"\") = %q, want \"1\"", got)
	}
	if got := NormalizeEpisodeRevision(" 2 "); got != "2" {
		t.Fatalf("NormalizeEpisodeRevision(\" 2 \") = %q, want \"2\"", got)
	}
	if !ValidEpisodeRevision("rev-2026-12") {
		t.Fatal("a short whitespace-free revision must be valid")
	}
	if ValidEpisodeRevision("rev 1") {
		t.Fatal("a revision with whitespace must be invalid")
	}
	if ValidEpisodeRevision(string(make([]byte, 65))) {
		t.Fatal("an overlong revision must be invalid")
	}
}

func TestEpisodeIdempotencyKeyRetryVsRevision(t *testing.T) {
	const payload = "abc123"
	technical := EpisodeIdempotencyKey("proj:ep1", "1", payload, AttemptKindTechnicalRetry, 1)
	technicalAgain := EpisodeIdempotencyKey("proj:ep1", "1", payload, AttemptKindTechnicalRetry, 1)
	if technical == "" || technical != technicalAgain {
		t.Fatalf("a technical retry must derive the same key: %q vs %q", technical, technicalAgain)
	}
	editorial := EpisodeIdempotencyKey("proj:ep1", "2", payload, AttemptKindEditorialRevision, 1)
	if editorial == technical {
		t.Fatal("a new editorial revision must derive a different key")
	}
	changedPayload := EpisodeIdempotencyKey("proj:ep1", "1", "def456", AttemptKindTechnicalRetry, 1)
	if changedPayload == technical {
		t.Fatal("a changed payload digest must derive a different key")
	}
	secondAttempt := EpisodeIdempotencyKey("proj:ep1", "1", payload, AttemptKindTechnicalRetry, 2)
	if secondAttempt == technical {
		t.Fatal("a different attempt number must derive a different key")
	}
	if got := EpisodeIdempotencyKey("", "1", payload, AttemptKindTechnicalRetry, 1); got != "" {
		t.Fatalf("missing episode id must derive no key, got %q", got)
	}
	if got := EpisodeIdempotencyKey("proj:ep1", "1", "", AttemptKindTechnicalRetry, 1); got != "" {
		t.Fatalf("missing payload digest must derive no key, got %q", got)
	}
}

func TestNormalizeAttemptKindDefaults(t *testing.T) {
	if got := NormalizeAttemptKind("", "1"); got != AttemptKindTechnicalRetry {
		t.Fatalf("first revision default = %q, want technical_retry", got)
	}
	if got := NormalizeAttemptKind("", "2"); got != AttemptKindEditorialRevision {
		t.Fatalf("higher revision default = %q, want editorial_revision", got)
	}
	if got := NormalizeAttemptKind("EDITORIAL_REVISION", "1"); got != AttemptKindEditorialRevision {
		t.Fatalf("explicit kind must be kept (lowercased), got %q", got)
	}
	if got := EpisodeID("proj", "ep1"); got != "proj:ep1" {
		t.Fatalf("EpisodeID = %q, want proj:ep1", got)
	}
	if got := EpisodeID("", ""); got != "" {
		t.Fatalf("EpisodeID empty = %q, want empty", got)
	}
}

// Ticket 13: the boolean alone never authorizes an overlap override.
func TestValidateScriptOverlapAuthorization(t *testing.T) {
	full := &ScriptOverlapAuthorization{Operator: "ops", Reference: "job-1", Reason: "remake"}
	if err := ValidateScriptOverlapAuthorization(true, full); err != nil {
		t.Fatalf("complete authorization must pass: %v", err)
	}
	if err := ValidateScriptOverlapAuthorization(false, nil); err != nil {
		t.Fatalf("no override and no authorization must pass: %v", err)
	}
	if err := ValidateScriptOverlapAuthorization(true, nil); err == nil {
		t.Fatal("allow_script_overlap=true without authorization must fail")
	}
	for _, tc := range []struct {
		name string
		auth *ScriptOverlapAuthorization
	}{
		{"no operator", &ScriptOverlapAuthorization{Reference: "r", Reason: "why"}},
		{"no reference", &ScriptOverlapAuthorization{Operator: "o", Reason: "why"}},
		{"no reason", &ScriptOverlapAuthorization{Operator: "o", Reference: "r"}},
		{"blank operator", &ScriptOverlapAuthorization{Operator: " ", Reference: "r", Reason: "why"}},
		{"bad authorized_at", &ScriptOverlapAuthorization{Operator: "o", Reference: "r", Reason: "why", AuthorizedAt: "15/12/2026"}},
	} {
		if err := ValidateScriptOverlapAuthorization(true, tc.auth); err == nil {
			t.Fatalf("%s: must fail", tc.name)
		}
	}
	dated := &ScriptOverlapAuthorization{Operator: "o", Reference: "r", Reason: "why", AuthorizedAt: "2026-12-15T08:00:00Z"}
	if err := ValidateScriptOverlapAuthorization(true, dated); err != nil {
		t.Fatalf("RFC3339 authorized_at must pass: %v", err)
	}
	if err := ValidateScriptOverlapAuthorization(false, full); err == nil {
		t.Fatal("an authorization without allow_script_overlap=true must fail")
	}
}
