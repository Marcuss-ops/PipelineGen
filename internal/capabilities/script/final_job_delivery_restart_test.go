package script

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

const restartTestSHA = "0e4495b3a40336bebae9b0b1c4fb68be58d6b94496116f6c352dd837637cd448"

func postDeliveryRestart(t *testing.T, h *ScriptFlowHandler, jobID, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	group := engine.Group("/api/script")
	h.FinalJobDeliveryRestartRoute(group)
	req := httptest.NewRequest(http.MethodPost, "/api/script/final-jobs/"+jobID+"/delivery/restart", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestFinalJobDeliveryRestartRequiresExpectedSHA(t *testing.T) {
	t.Cleanup(func() { SetFinalJobDeliveryRestarter(nil) })
	SetFinalJobDeliveryRestarter(func(context.Context, string, string) (FinalJobDeliveryRestartResult, error) {
		t.Fatal("restarter must not be called with an invalid SHA")
		return FinalJobDeliveryRestartResult{}, nil
	})
	h := &ScriptFlowHandler{}
	rec := postDeliveryRestart(t, h, "job-1", `{"expected_sha256":"nope"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "DELIVERY_RESTART_INVALID_SHA") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestFinalJobDeliveryRestartReturnsArtifactIdentity(t *testing.T) {
	t.Cleanup(func() { SetFinalJobDeliveryRestarter(nil) })
	var gotJob, gotSHA string
	SetFinalJobDeliveryRestarter(func(_ context.Context, jobID, sha string) (FinalJobDeliveryRestartResult, error) {
		gotJob, gotSHA = jobID, sha
		return FinalJobDeliveryRestartResult{
			JobID: jobID, Status: "SUCCEEDED", DeliveryStatus: "SUCCEEDED",
			DriveFileID: "drive-file-1", SHA256: restartTestSHA,
		}, nil
	})
	h := &ScriptFlowHandler{}
	rec := postDeliveryRestart(t, h, "job-7c39", `{"expected_sha256":"`+restartTestSHA+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotJob != "job-7c39" || gotSHA != restartTestSHA {
		t.Fatalf("restarter got job=%q sha=%q", gotJob, gotSHA)
	}
	var payload struct {
		OK     bool `json:"ok"`
		Result struct {
			JobID       string `json:"job_id"`
			DriveFileID string `json:"drive_file_id"`
			SHA256      string `json:"sha256"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if !payload.OK || payload.Result.JobID != "job-7c39" || payload.Result.DriveFileID != "drive-file-1" || payload.Result.SHA256 != restartTestSHA {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestFinalJobDeliveryRestartMapsSHAMismatchTo409(t *testing.T) {
	t.Cleanup(func() { SetFinalJobDeliveryRestarter(nil) })
	SetFinalJobDeliveryRestarter(func(context.Context, string, string) (FinalJobDeliveryRestartResult, error) {
		return FinalJobDeliveryRestartResult{}, &fakeRestartErr{msg: `delivery restart refused: job x artifact SHA "deadbeef" does not match expected "` + restartTestSHA + `"`}
	})
	h := &ScriptFlowHandler{}
	rec := postDeliveryRestart(t, h, "job-1", `{"expected_sha256":"`+restartTestSHA+`"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "DELIVERY_RESTART_SHA_MISMATCH") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestFinalJobDeliveryRestartUnwiredReturns503(t *testing.T) {
	SetFinalJobDeliveryRestarter(nil)
	h := &ScriptFlowHandler{}
	rec := postDeliveryRestart(t, h, "job-1", `{"expected_sha256":"`+restartTestSHA+`"}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

type fakeRestartErr struct{ msg string }

func (e *fakeRestartErr) Error() string { return e.msg }
