package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

func TestCrossSigningBootstrapRequiresConfirmedAbsence(t *testing.T) {
	const bot id.UserID = "@maxbot:example.org"
	for _, tc := range []struct {
		name, body    string
		want, wantErr bool
	}{
		{"first launch", `{"device_keys":{}}`, true, false},
		{"restart", `{"device_keys":{},"master_keys":{"@maxbot:example.org":{}}}`, false, false},
		{"partial identity", `{"device_keys":{},"self_signing_keys":{"@maxbot:example.org":{}}}`, false, false},
		{"partial failure", `{"device_keys":{},"failures":{"example.org":{}}}`, false, true},
		{"empty response", `{}`, false, true},
		{"bad response", `invalid`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req mautrix.ReqQueryKeys
				if r.Method != http.MethodPost || r.URL.Path != "/_matrix/client/v3/keys/query" || json.NewDecoder(r.Body).Decode(&req) != nil || len(req.DeviceKeys) != 1 || req.DeviceKeys[bot] == nil {
					t.Error("expected a key query for the bot")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			client, err := mautrix.NewClient(server.URL, bot, "test")
			if err != nil {
				t.Fatal(err)
			}
			got, err := canBootstrapCrossSigning(t.Context(), client)
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("bootstrap = %v, error = %v", got, err)
			}
		})
	}
}

func TestReplenishBotKeys(t *testing.T) {
	for _, count := range []int{0, 47, 50, 500} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/_matrix/client/v3/keys/upload" {
					t.Error("unexpected path")
				}
				fmt.Fprintf(w, `{"one_time_key_counts":{"signed_curve25519":%d}}`, count)
			}))
			defer server.Close()
			client, err := mautrix.NewClient(server.URL, "@maxbot:example.org", "test")
			if err != nil {
				t.Fatal(err)
			}
			called := false
			err = replenishIfLow(t.Context(), client, 50, func(ctx context.Context, current int) error {
				called = true
				if current != count {
					t.Fatal("did not preserve server count")
				}
				return nil
			})
			if err != nil || called != (count < 50) {
				t.Fatalf("called=%v err=%v", called, err)
			}
		})
	}
}

func TestPortalCreatorLevel(t *testing.T) {
	const bot, owner = "@maxbot:example.test", "@alice:example.test"
	for _, version := range []id.RoomVersion{"", "11", "12"} {
		users := initialPortalUsers(version, bot, owner, 50)
		_, explicit := users[bot]
		if users[owner] != 50 || explicit != (version != "12") || (explicit && users[bot] != 100) {
			t.Fatalf("v%s: %+v", version, users)
		}
	}
}

func TestGrantPortalModerator(t *testing.T) {
	const bot, owner = "@maxbot:example.test", "@alice:example.test"
	for _, tc := range []struct {
		name       string
		version    id.RoomVersion
		creator    id.UserID
		additional []id.UserID
		users      map[id.UserID]int
		wantChange bool
	}{
		{"v12 creator", "12", bot, nil, nil, true},
		{"v12 additional creator", "12", bot, []id.UserID{owner}, nil, false},
		{"already moderator", "12", bot, nil, map[id.UserID]int{owner: 50}, false},
		{"preserve admin", "12", bot, nil, map[id.UserID]int{owner: 100}, false},
		{"v11 explicit bot", "11", bot, nil, map[id.UserID]int{bot: 100}, true},
		{"v11 no authority", "11", bot, nil, nil, false},
		{"unrelated room", "12", "@other:example.test", nil, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pl := &event.PowerLevelsEventContent{
				Users: tc.users,
				CreateEvent: &event.Event{
					Sender: tc.creator,
					Content: event.Content{Parsed: &event.CreateEventContent{
						RoomVersion:        tc.version,
						AdditionalCreators: tc.additional,
					}},
				},
			}
			original := pl.Clone()
			if grantPortalModerator(pl, bot, owner) != tc.wantChange {
				t.Fatalf("unexpected change: %v", pl.Users)
			}
			if tc.wantChange {
				original.SetUserLevel(owner, 50)
			}
			if !maps.Equal(pl.Users, original.Users) {
				t.Fatalf("got %v, want %v", pl.Users, original.Users)
			}
			if grantPortalModerator(pl, bot, owner) {
				t.Fatal("repeated update")
			}
		})
	}
}
