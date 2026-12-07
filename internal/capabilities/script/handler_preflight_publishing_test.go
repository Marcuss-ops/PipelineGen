package script

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// fakePublishingReader answers one catalog lookup per named target and records
// the selections it was asked about, so the tests can prove a target that
// carries destination_id is never looked up.
type fakePublishingReader struct {
	facts map[string]PublishingTargetPreflightFact
	errs  map[string]error
	calls []string
}

func (f *fakePublishingReader) PreflightPublishingTarget(_ context.Context, workspaceID int64, platform, channelName string) (PublishingTargetPreflightFact, error) {
	f.calls = append(f.calls, fmt.Sprintf("%d/%s/%s", workspaceID, platform, channelName))
	if err := f.errs[channelName]; err != nil {
		return PublishingTargetPreflightFact{}, err
	}
	return f.facts[channelName], nil
}

func publishingPreflightPayload(targets string) string {
	return `{
  "version": 3,
  "final_job": true,
  "publishing_targets": [` + targets + `],
  "items": [{
    "id": "item-1",
    "language": "it",
    "title": "Preflight social",
    "source": {"type": "text", "topic": "preflight", "source_text": "testo di prova"},
    "script_params": {"target_words": 150},
    "output": {"render": {"enabled": true}}
  }]
}`
}

func postPreflightWithPublishing(t *testing.T, publishing PublishingTargetPreflightReader, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetPublishingPreflight(publishing)
	r := gin.New()
	r.POST("/api/script/preflight", h.Preflight)
	req := httptest.NewRequest(http.MethodPost, "/api/script/preflight", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// A channel the Master blocks still resolves: the preflight names the exact
// destination and the block reason as a warning, because the block is a state
// an operator can lift before delivery.
func TestScriptPreflightWarnsWhenTheMasterBlocksTheDestination(t *testing.T) {
	reader := &fakePublishingReader{facts: map[string]PublishingTargetPreflightFact{
		"Storie Italiane": {
			DestinationID: "instaedit_extdst_storie",
			Publishable:   false,
			BlockReason:   "quota exhausted",
		},
	}}
	body := publishingPreflightPayload(`{"workspace_id": 5, "platform": "youtube", "channel_name": "Storie Italiane"}`)
	rec := postPreflightWithPublishing(t, reader, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("a blocked destination is a warning, not a refusal: %s", rec.Body.String())
	}
	for _, want := range []string{"non pubblicabile", "quota exhausted", "instaedit_extdst_storie"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body = %s, want %q in the warning", rec.Body.String(), want)
		}
	}
	if len(reader.calls) != 1 || reader.calls[0] != "5/youtube/Storie Italiane" {
		t.Fatalf("lookups = %v, want exactly the payload's selection", reader.calls)
	}
}

func TestScriptPreflightIsQuietForAPublishableChannel(t *testing.T) {
	reader := &fakePublishingReader{facts: map[string]PublishingTargetPreflightFact{
		"Storie Italiane": {DestinationID: "instaedit_extdst_storie", Publishable: true},
	}}
	body := publishingPreflightPayload(`{"workspace_id": 5, "channel_name": "Storie Italiane"}`)
	rec := postPreflightWithPublishing(t, reader, body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "non pubblicabile") {
		t.Fatalf("body = %s, want no publishing warning", rec.Body.String())
	}
}

// A name the catalog cannot resolve is the failure the handoff will hit
// whatever happens before delivery, so it fails Stage 0 with the same sentence.
func TestScriptPreflightFailsAnUnresolvableChannelName(t *testing.T) {
	reader := &fakePublishingReader{errs: map[string]error{
		"Storie Italiane": errors.New(`channel "Storie Italiane" is not in the Master social catalog of workspace 5`),
	}}
	body := publishingPreflightPayload(`{"workspace_id": 5, "channel_name": "Storie Italiane"}`)
	rec := postPreflightWithPublishing(t, reader, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "is not in the Master social catalog") {
		t.Fatalf("body = %s, want the handoff's sentence", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ok":false`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

// Without a wired catalog a payload that relies on name resolution is
// unverified, never a green destination. The status is 422 all the same: the
// report carries a hard error, and `unverified` explains the missing checks, it
// does not turn that error into a 200 a client could read as accepted.
func TestScriptPreflightReportsNamedTargetsAsUnverifiedWithoutACatalog(t *testing.T) {
	body := publishingPreflightPayload(`{"workspace_id": 5, "channel_name": "Storie Italiane"}`)
	rec := postPreflightWithPublishing(t, nil, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 for a hard error on an unverified instance", rec.Code, rec.Body.String())
	}
	for _, want := range []string{`"ok":false`, `"unverified":true`, "catalogo social non collegato"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body = %s, want %q", rec.Body.String(), want)
		}
	}
}

// destination_id is the opaque identity the Master's planner hydrates: a target
// that already carries it is authoritative and must never trigger a lookup that
// could disagree.
func TestScriptPreflightDoesNotResolveExplicitDestinationIDs(t *testing.T) {
	reader := &fakePublishingReader{}
	body := publishingPreflightPayload(`{"destination_id": "instaedit_extdst_storie"}`)
	rec := postPreflightWithPublishing(t, reader, body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(reader.calls) != 0 {
		t.Fatalf("lookups = %v, an explicit destination_id must not be resolved", reader.calls)
	}
}
