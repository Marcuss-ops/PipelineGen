package veloxsocial

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func catalogServer(t *testing.T, body string) (*httptest.Server, *http.Request) {
	t.Helper()
	var seen http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = *r
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server, &seen
}

func TestResolveDestinationIDReadsTheMasterCatalog(t *testing.T) {
	server, seen := catalogServer(t, `{"workspace_id":5,"platform":"youtube","channels":[
		{"destination_id":"instaedit_extdst_storie","platform_account_id":11,"channel_name":"Storie Italiane","platform":"youtube","status":"active","can_publish":true},
		{"destination_id":"instaedit_extdst_doc","platform_account_id":12,"channel_name":"Documentari Italia","platform":"youtube","status":"active","can_publish":true}
	],"groups":[]}`)
	client, err := NewClient(server.URL, "m2m-token")
	if err != nil {
		t.Fatal(err)
	}

	got, err := client.ResolveDestinationID(context.Background(), 5, " youtube ", "  storie italiane ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "instaedit_extdst_storie" {
		t.Fatalf("destination = %q, want the Master's prefixed destination id", got)
	}
	if seen.Method != http.MethodGet || seen.URL.Path != "/api/v1/social/channels" {
		t.Fatalf("request = %s %s, want GET /api/v1/social/channels", seen.Method, seen.URL.Path)
	}
	if got := seen.URL.Query().Get("workspace_id"); got != "5" {
		t.Fatalf("workspace_id = %q", got)
	}
	if got := seen.URL.Query().Get("platform"); got != "youtube" {
		t.Fatalf("platform = %q", got)
	}
	if got := seen.Header.Get("Authorization"); got != "Bearer m2m-token" {
		t.Fatalf("authorization = %q", got)
	}
}

func TestResolveDestinationIDDefaultsOmittedPlatformToYouTube(t *testing.T) {
	server, seen := catalogServer(t, `{"workspace_id":5,"channels":[{"destination_id":"instaedit_extdst","channel_name":"Storie Italiane","status":"active"}]}`)
	client, err := NewClient(server.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ResolveDestinationID(context.Background(), 5, "", "Storie Italiane"); err != nil {
		t.Fatal(err)
	}
	if got := seen.URL.Query().Get("platform"); got != "youtube" {
		t.Fatalf("platform = %q, want the default youtube", got)
	}
}

// A Master that predates can_publish must not make every channel unusable: the
// status is then the only signal, and an omitted flag is not a rejection.
func TestResolveDestinationIDAcceptsARowWithoutCanPublish(t *testing.T) {
	server, _ := catalogServer(t, `{"workspace_id":5,"channels":[{"destination_id":"instaedit_extdst","channel_name":"Storie Italiane","status":"active"}]}`)
	client, err := NewClient(server.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ResolveDestinationID(context.Background(), 5, "youtube", "Storie Italiane"); err != nil {
		t.Fatal(err)
	}
}

// A bare external id is normalized to the local destination id the Master's
// planner hydrates; without the prefix the plan row exists but cannot route.
func TestResolveDestinationIDNormalizesABareExternalDestination(t *testing.T) {
	server, _ := catalogServer(t, `{"workspace_id":5,"channels":[{"destination_id":"extdst_storie","channel_name":"Storie Italiane","status":"active"}]}`)
	client, err := NewClient(server.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.ResolveDestinationID(context.Background(), 5, "youtube", "Storie Italiane")
	if err != nil {
		t.Fatal(err)
	}
	if got != "instaedit_extdst_storie" {
		t.Fatalf("destination = %q, want the prefixed destination id", got)
	}
}

func TestResolveDestinationIDRefusesToGuess(t *testing.T) {
	cases := map[string]struct {
		body     string
		platform string
		name     string
		want     string
	}{
		"unknown": {
			body: `{"workspace_id":5,"channels":[{"destination_id":"instaedit_a","channel_name":"Altro","status":"active"}]}`,
			name: "Storie Italiane", want: "not in the Master social catalog",
		},
		"ambiguous": {
			body: `{"workspace_id":5,"channels":[
				{"destination_id":"instaedit_a","channel_name":"Storie Italiane","status":"active"},
				{"destination_id":"instaedit_b","channel_name":"Storie Italiane","status":"active"}]}`,
			name: "Storie Italiane", want: "matches 2 accounts",
		},
		"inactive": {
			body: `{"workspace_id":5,"channels":[{"destination_id":"instaedit_a","channel_name":"Storie Italiane","status":"reauth_required"}]}`,
			name: "Storie Italiane", want: "not active",
		},
		"blocked": {
			body: `{"workspace_id":5,"channels":[{"destination_id":"instaedit_a","channel_name":"Storie Italiane","status":"active","can_publish":false,"block_reason":"quota exhausted"}]}`,
			name: "Storie Italiane", want: "cannot publish: quota exhausted",
		},
		"no destination": {
			body: `{"workspace_id":5,"channels":[{"channel_name":"Storie Italiane","status":"active"}]}`,
			name: "Storie Italiane", want: "has no destination",
		},
		"wrong workspace": {
			body: `{"workspace_id":9,"channels":[{"destination_id":"instaedit_a","channel_name":"Storie Italiane","status":"active"}]}`,
			name: "Storie Italiane", want: "answered for workspace 9",
		},
		"unsupported platform": {
			body:     `{"workspace_id":5,"channels":[]}`,
			platform: "tiktok", name: "Storie Italiane", want: "does not serve platform",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			server, _ := catalogServer(t, tc.body)
			client, err := NewClient(server.URL, "tok")
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.ResolveDestinationID(context.Background(), 5, tc.platform, tc.name)
			if err == nil {
				t.Fatal("expected the resolution to fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

// A blocked channel still resolves to a destination: the preflight has to name
// the destination it reports on without pretending the name was unknown, while
// the handoff keeps refusing it (ResolveDestinationID).
func TestResolveChannelReportsABlockWithoutFailing(t *testing.T) {
	cases := map[string]struct {
		body      string
		wantBlock string
	}{
		"blocked with a reason": {
			body:      `{"workspace_id":5,"channels":[{"destination_id":"instaedit_a","channel_name":"Storie Italiane","status":"active","can_publish":false,"block_reason":"quota exhausted"}]}`,
			wantBlock: "quota exhausted",
		},
		"inactive account": {
			body:      `{"workspace_id":5,"channels":[{"destination_id":"instaedit_a","channel_name":"Storie Italiane","status":"reauth_required"}]}`,
			wantBlock: "status=reauth_required",
		},
		"no destination": {
			body:      `{"workspace_id":5,"channels":[{"channel_name":"Storie Italiane","status":"active"}]}`,
			wantBlock: "no destination in the Master social catalog",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			server, _ := catalogServer(t, tc.body)
			client, err := NewClient(server.URL, "tok")
			if err != nil {
				t.Fatal(err)
			}
			channel, err := client.ResolveChannel(context.Background(), 5, "youtube", "Storie Italiane")
			if err != nil {
				t.Fatalf("a resolvable row must not fail: %v", err)
			}
			if channel.Publishable {
				t.Fatal("a blocked row must not be reported as publishable")
			}
			if channel.BlockReason != tc.wantBlock {
				t.Fatalf("block reason = %q, want %q", channel.BlockReason, tc.wantBlock)
			}
		})
	}
}

func TestResolveChannelReportsAPublishableDestination(t *testing.T) {
	server, _ := catalogServer(t, `{"workspace_id":5,"channels":[
		{"destination_id":"instaedit_extdst","channel_name":"Storie Italiane","status":"active","can_publish":true}]}`)
	client, err := NewClient(server.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	channel, err := client.ResolveChannel(context.Background(), 5, "", "Storie Italiane")
	if err != nil {
		t.Fatal(err)
	}
	if !channel.Publishable || channel.BlockReason != "" {
		t.Fatalf("channel = %+v, want a publishable destination with no block", channel)
	}
	if channel.DestinationID != "instaedit_extdst" {
		t.Fatalf("destination = %q, want the Master's prefixed id", channel.DestinationID)
	}
}

// Publishability is a fact here, but a selection that names no row still fails:
// the preflight must not turn an unknown channel into a "blocked" one.
func TestResolveChannelRefusesAnUnknownOrAmbiguousName(t *testing.T) {
	cases := map[string]struct {
		body string
		want string
	}{
		"unknown": {
			body: `{"workspace_id":5,"channels":[{"destination_id":"instaedit_a","channel_name":"Altro","status":"active"}]}`,
			want: "not in the Master social catalog",
		},
		"ambiguous": {
			body: `{"workspace_id":5,"channels":[
				{"destination_id":"instaedit_a","channel_name":"Storie Italiane","status":"active"},
				{"destination_id":"instaedit_b","channel_name":"Storie Italiane","status":"active"}]}`,
			want: "matches 2 accounts",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			server, _ := catalogServer(t, tc.body)
			client, err := NewClient(server.URL, "tok")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := client.ResolveChannel(context.Background(), 5, "youtube", "Storie Italiane"); err == nil {
				t.Fatal("expected the selection to fail")
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestResolveDestinationIDRequiresAWorkspaceAndAChannelName(t *testing.T) {
	server, _ := catalogServer(t, `{"workspace_id":5,"channels":[]}`)
	client, err := NewClient(server.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ResolveDestinationID(context.Background(), 0, "youtube", "Storie Italiane"); err == nil {
		t.Fatal("a missing workspace must fail")
	}
	if _, err := client.ResolveDestinationID(context.Background(), 5, "youtube", "  "); err == nil {
		t.Fatal("a missing channel name must fail")
	}
}

// A credential without the catalog scope must say so: the operator's fix is a
// scope grant, not a code change.
func TestResolveDestinationIDNamesTheMissingScope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"ok":false,"error":"m2m_scope_rejected"}`))
	}))
	t.Cleanup(server.Close)
	client, err := NewClient(server.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.ResolveDestinationID(context.Background(), 5, "youtube", "Storie Italiane")
	if err == nil {
		t.Fatal("expected a 403 to fail the resolution")
	}
	if !strings.Contains(err.Error(), catalogScope) {
		t.Fatalf("error = %v, want the required scope named", err)
	}
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusForbidden {
		t.Fatalf("error = %v, want an HTTP 403 classification", err)
	}
}

func TestNewClientRejectsAnUnusableEndpoint(t *testing.T) {
	if _, err := NewClient("", "tok"); err == nil {
		t.Fatal("a missing base URL must fail")
	}
	if _, err := NewClient("https://master.example", " "); err == nil {
		t.Fatal("a missing token must fail")
	}
	if _, err := NewClient("master.example", "tok"); err == nil {
		t.Fatal("a URL without a scheme must fail")
	}
}
