package remotejob

import (
	"context"
	"errors"
	"testing"
)

// Ticket 24: the stale-preparation window and the permanent-plan classifier
// can match the same job state. The permanent classifier must win (a plan
// defect is terminal, never an identity to rotate), and a transient error in
// the stale posture must stay pending instead of rotating a job that can still
// finish.
func TestPollClassificationPrecedence(t *testing.T) {
	const stalePosture = `"job_id":"job-x","status":"RUNNING",
		"dispatch_status":"waiting_runtime_assets",
		"finalization_status":"WAITING_PREPARATION",
		"runtime_assets_pending":true`
	cases := []struct {
		name      string
		body      string
		wantErr   error
		forbidErr error
	}{
		{
			name: "permanent structured code in stale posture is invalid plan, never stale",
			body: `{` + stalePosture + `,
				"error_code":"WINDOW_EXTRADATA_IDENTITY_MISMATCH",
				"error":"window preparation rejected: WINDOW_EXTRADATA_IDENTITY_MISMATCH"}`,
			wantErr:   ErrRemoteInvalidPlan,
			forbidErr: ErrRemoteStaleJob,
		},
		{
			name: "permanent diagnostic token in prose in stale posture is invalid plan",
			body: `{` + stalePosture + `,
				"error":"preparation failed: WINDOW_EXTRADATA_IDENTITY_MISMATCH"}`,
			wantErr:   ErrRemoteInvalidPlan,
			forbidErr: ErrRemoteStaleJob,
		},
		{
			name: "transient error text in stale posture stays pending",
			body: `{` + stalePosture + `,
				"error":"worker timed out while fetching runtime assets"}`,
			wantErr:   ErrRemotePending,
			forbidErr: ErrRemoteStaleJob,
		},
		{
			name: "generic error in stale posture remains stale",
			body: `{` + stalePosture + `,
				"error":"something went wrong on the worker"}`,
			wantErr:   ErrRemoteStaleJob,
			forbidErr: ErrRemoteInvalidPlan,
		},
		{
			name: "permanent code on a started render is not classified from preparation",
			body: `{"job_id":"job-x","status":"RUNNING","started_at":"2026-12-18T10:00:00Z",
				"error_code":"WINDOW_EXTRADATA_IDENTITY_MISMATCH",
				"error":"window preparation rejected: WINDOW_EXTRADATA_IDENTITY_MISMATCH"}`,
			wantErr:   ErrRemotePending,
			forbidErr: ErrRemoteStaleJob,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := runningMasterStub(t, tc.body)
			defer server.Close()
			client := New(server.URL, "test-token")

			_, err := client.Poll(context.Background(), "job-x")
			if err == nil {
				t.Fatal("Poll error = nil, want a classification")
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Poll error = %v, want %v", err, tc.wantErr)
			}
			if tc.forbidErr != nil && errors.Is(err, tc.forbidErr) {
				t.Fatalf("Poll error = %v must not be %v", err, tc.forbidErr)
			}
		})
	}
}
