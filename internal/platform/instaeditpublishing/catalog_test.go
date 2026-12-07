package instaeditpublishing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// catalogServer serves one fixed catalog document. The resolver is a pure read,
// so the only thing worth varying is the document itself.
func catalogServer(t *testing.T, channels []map[string]any) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/publishing/targets" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("authorization = %q", got)
		}
		writeJSON(t, w, http.StatusOK, map[string]any{"workspace_id": 5, "channels": channels})
	}))
	t.Cleanup(server.Close)
	return server
}

func channelRow(name, status string, publishable bool, externalDestinationID string) map[string]any {
	row := map[string]any{
		"type":                "channel",
		"platform_account_id": 9,
		"channel_id":          "UC-" + name,
		"channel_name":        name,
		"status":              status,
		"account_state":       "valid",
		"is_publishable":      publishable,
		"enabled":             true,
	}
	if externalDestinationID != "" {
		row["external_destination_id"] = externalDestinationID
	}
	return row
}

func TestResolveDestinationIDReturnsTheOpaqueVeloxDestination(t *testing.T) {
	server := catalogServer(t, []map[string]any{
		channelRow("Storie Italiane", "active", true, "extdst_storie"),
	})
	client := testClient(t, server)

	got, err := client.ResolveDestinationID(context.Background(), 5, "youtube", " storie italiane ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "extdst_storie" {
		t.Fatalf("destination = %q, want the catalog's opaque id", got)
	}
}

func TestResolveDestinationIDRefusesToGuess(t *testing.T) {
	cases := map[string]struct {
		channels []map[string]any
		platform string
		name     string
		want     string
	}{
		"unknown channel": {
			channels: []map[string]any{channelRow("Storie Italiane", "active", true, "extdst_storie")},
			name:     "Canale inesistente",
			want:     "not in the publishing catalog",
		},
		"ambiguous name": {
			channels: []map[string]any{
				channelRow("Storie Italiane", "active", true, "extdst_one"),
				channelRow("Storie Italiane", "active", true, "extdst_two"),
			},
			name: "Storie Italiane",
			want: "matches 2 accounts",
		},
		"inactive account": {
			channels: []map[string]any{channelRow("Storie Italiane", "revoked", true, "extdst_storie")},
			name:     "Storie Italiane",
			want:     "not active",
		},
		"not publishable": {
			channels: []map[string]any{channelRow("Storie Italiane", "active", false, "extdst_storie")},
			name:     "Storie Italiane",
			want:     "not publishable",
		},
		"no velox destination": {
			channels: []map[string]any{channelRow("Storie Italiane", "active", true, "")},
			name:     "Storie Italiane",
			want:     "no Velox external destination",
		},
		"unsupported platform": {
			channels: []map[string]any{channelRow("Storie Italiane", "active", true, "extdst_storie")},
			platform: "tiktok",
			name:     "Storie Italiane",
			want:     "does not serve platform",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			server := catalogServer(t, tc.channels)
			client := testClient(t, server)
			_, err := client.ResolveDestinationID(context.Background(), 5, tc.platform, tc.name)
			if err == nil {
				t.Fatalf("want an error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestResolveDestinationIDRequiresTheConfiguredWorkspace(t *testing.T) {
	server := catalogServer(t, []map[string]any{channelRow("Storie Italiane", "active", true, "extdst_storie")})
	client := testClient(t, server)

	if _, err := client.ResolveDestinationID(context.Background(), 6, "youtube", "Storie Italiane"); err == nil {
		t.Fatal("a foreign workspace must be rejected: the API key is workspace-scoped")
	}
	if _, err := client.ResolveDestinationID(context.Background(), 0, "youtube", "Storie Italiane"); err == nil {
		t.Fatal("a missing workspace must be rejected")
	}
	if _, err := client.ResolveDestinationID(context.Background(), 5, "youtube", "  "); err == nil {
		t.Fatal("a missing channel name must be rejected")
	}
}

func TestMasterCatalogClientUsesMasterWorkspaceProjection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/social/channels" || r.URL.Query().Get("workspace_id") != "5" || r.URL.Query().Get("platform") != "youtube" {
			t.Errorf("unexpected Master catalog request: %s", r.URL.String())
		}
		if got := r.Header.Get("Authorization"); got != "Bearer master-key" {
			t.Errorf("authorization = %q", got)
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"workspace_id": 5,
			"channels":     []map[string]any{{"destination_id": "extdst_master", "channel_name": "Storie Italiane", "platform": "youtube", "status": "active", "can_publish": true}},
		})
	}))
	defer server.Close()
	client, err := NewMasterCatalogClient(server.URL, "master-key")
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.ResolveDestinationID(context.Background(), 5, "youtube", " storie italiane ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "extdst_master" {
		t.Fatalf("destination = %q, want Master catalog destination", got)
	}
}

func TestMasterCatalogClientRejectsAmbiguousAndUnpublishableChannels(t *testing.T) {
	cases := []struct {
		name     string
		channels []map[string]any
		want     string
	}{
		{name: "ambiguous", channels: []map[string]any{
			{"destination_id": "a", "channel_name": "Same", "platform": "youtube", "status": "active", "can_publish": true},
			{"destination_id": "b", "channel_name": "Same", "platform": "youtube", "status": "active", "can_publish": true},
		}, want: "matches 2"},
		{name: "blocked", channels: []map[string]any{
			{"destination_id": "a", "channel_name": "Same", "platform": "youtube", "status": "active", "can_publish": false},
		}, want: "not publishable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, http.StatusOK, map[string]any{"workspace_id": 5, "channels": tc.channels})
			}))
			defer server.Close()
			client, err := NewMasterCatalogClient(server.URL, "master-key")
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.ResolveDestinationID(context.Background(), 5, "youtube", "Same")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
