package scriptgeneration

import (
	"testing"
	"time"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

func TestDecideRetryTruthTable(t *testing.T) {
	future := time.Now().UTC().Add(10 * time.Second)
	retryable := job.FailureProvider
	permanent := job.FailureDeterministic

	cases := []struct {
		name      string
		run       *GenerationRun
		class     job.FailureClass
		wantRetry bool
		wantTerm  bool
	}{
		{"retryable with budget and schedule waits", &GenerationRun{Status: RunStatusFailed, AttemptCount: 1, NextRetryAt: &future}, retryable, true, false},
		{"permanent is terminal even with schedule", &GenerationRun{Status: RunStatusFailed, AttemptCount: 1, NextRetryAt: &future}, permanent, false, true},
		{"exhausted budget terminal", &GenerationRun{Status: RunStatusFailed, AttemptCount: MaxRetries, NextRetryAt: &future}, retryable, false, true},
		{"no schedule terminal", &GenerationRun{Status: RunStatusFailed, AttemptCount: 1}, retryable, false, true},
		{"completed is not a wait", &GenerationRun{Status: RunStatusCompleted, AttemptCount: 1, NextRetryAt: &future}, retryable, false, true},
		{"nil run terminal", nil, retryable, false, true},
	}
	for _, tc := range cases {
		decision := DecideRetry(tc.run, tc.class)
		if decision.Retry != tc.wantRetry || decision.Terminal != tc.wantTerm {
			t.Fatalf("%s: decision=%+v want retry=%v terminal=%v", tc.name, decision, tc.wantRetry, tc.wantTerm)
		}
		if decision.Retry && decision.Delay < 0 {
			t.Fatalf("%s: negative delay %v", tc.name, decision.Delay)
		}
	}
}
