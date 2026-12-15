package scriptgeneration

import (
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Ticket 14: the builder derives the episode idempotency key when the caller
// supplies none, and carries revision/attempt identity onto the request.
// Ticket 13: the overlap authorization is cloned, never aliased.
func TestBuildGenerateRequest_DerivesEpisodeIdempotencyKey(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{
		Version: 3,
		Items: []scriptpkg.GenerationItemV2{{
			ID:       "ep01",
			Project:  "garlasco",
			Title:    "Garlasco ep01",
			Language: "it",
			Source:   scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "metodo garofano"},
			ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
				{ID: "s1", Topic: "apertura", SourceText: "Testo di apertura.", TargetWords: 40},
			}},
			MediaPlan: mediadomain.MediaPlanSpec{},
		}},
	}

	got, err := BuildGenerateRequest(env, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.IdempotencyKey == "" {
		t.Fatal("the builder must derive an idempotency key from the episode identity")
	}
	if got.IdempotencyKeySource != "episode" {
		t.Fatalf("IdempotencyKeySource = %q, want episode", got.IdempotencyKeySource)
	}
	if got.EpisodeID != "garlasco:ep01" {
		t.Fatalf("EpisodeID = %q, want garlasco:ep01", got.EpisodeID)
	}
	if got.EpisodeRevision != scriptpkg.DefaultEpisodeRevision {
		t.Fatalf("EpisodeRevision = %q, want default %q", got.EpisodeRevision, scriptpkg.DefaultEpisodeRevision)
	}
	if got.AttemptKind != scriptpkg.AttemptKindTechnicalRetry || got.AttemptNumber != 1 {
		t.Fatalf("attempt = %q/%d, want technical_retry/1", got.AttemptKind, got.AttemptNumber)
	}

	// Same payload, no explicit key: the derived key must be stable so a
	// technical retry replays instead of creating a second run.
	again, err := BuildGenerateRequest(env, "")
	if err != nil {
		t.Fatal(err)
	}
	if again.IdempotencyKey != got.IdempotencyKey {
		t.Fatalf("derived key not stable across retries: %q vs %q", got.IdempotencyKey, again.IdempotencyKey)
	}

	// An explicit key always wins and is recorded as such.
	explicit, err := BuildGenerateRequest(env, "caller-key-1")
	if err != nil {
		t.Fatal(err)
	}
	if explicit.IdempotencyKey != "caller-key-1" || explicit.IdempotencyKeySource != "explicit" {
		t.Fatalf("explicit key = %q source=%q, want caller-key-1/explicit", explicit.IdempotencyKey, explicit.IdempotencyKeySource)
	}
}

func TestBuildGenerateRequest_EditorialRevisionIdentity(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{
		Version: 3,
		Items: []scriptpkg.GenerationItemV2{{
			ID:              "ep01",
			Project:         "garlasco",
			EpisodeRevision: "2",
			Title:           "Garlasco ep01 revisione",
			Language:        "it",
			Source:          scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "metodo garofano"},
			ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
				{ID: "s1", Topic: "apertura", SourceText: "Testo di apertura riscritto.", TargetWords: 40},
			}},
			MediaPlan: mediadomain.MediaPlanSpec{},
		}},
	}
	got, err := BuildGenerateRequest(env, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.EpisodeRevision != "2" || got.AttemptKind != scriptpkg.AttemptKindEditorialRevision {
		t.Fatalf("revision/attempt = %q/%q, want 2/editorial_revision", got.EpisodeRevision, got.AttemptKind)
	}
}

func TestBuildGenerateRequest_ClonesOverlapAuthorization(t *testing.T) {
	auth := &scriptpkg.ScriptOverlapAuthorization{Operator: "ops", Reference: "job-1", Reason: "remake"}
	env := &scriptpkg.GenerationEnvelopeV2{
		Version:                    3,
		AllowScriptOverlap:         true,
		ScriptOverlapAuthorization: auth,
		Items: []scriptpkg.GenerationItemV2{{
			ID:       "ep01",
			Project:  "garlasco",
			Title:    "Garlasco ep01",
			Language: "it",
			Source:   scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "metodo garofano"},
			ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
				{ID: "s1", Topic: "apertura", SourceText: "Testo di apertura.", TargetWords: 40},
			}},
			MediaPlan: mediadomain.MediaPlanSpec{},
		}},
	}
	got, err := BuildGenerateRequest(env, "caller-key-1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.AllowScriptOverlap || got.ScriptOverlapAuthorization == nil || got.ScriptOverlapAuthorization.Operator != "ops" {
		t.Fatalf("authorization not carried: allow=%v auth=%+v", got.AllowScriptOverlap, got.ScriptOverlapAuthorization)
	}
	got.ScriptOverlapAuthorization.Operator = "mutated"
	if auth.Operator != "ops" {
		t.Fatal("the builder must clone the authorization, not alias the envelope value")
	}
}
