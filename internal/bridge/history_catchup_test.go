package bridge

import (
	"testing"

	"github.com/papaklim/mautrix-max/pkg/maxgo"
)

func TestSessionRejectedClassification(t *testing.T) {
	for _, tc := range []struct {
		name string
		pkt  *maxgo.Packet
		want bool
	}{
		{
			name: "auth.token-invalid on any opcode",
			pkt:  &maxgo.Packet{Cmd: 3, Opcode: maxgo.OpcodeSendMessage, Payload: map[string]interface{}{"error": "auth.token-invalid"}},
			want: true,
		},
		{
			name: "login.token on OpcodeLoginToken",
			pkt:  &maxgo.Packet{Cmd: 3, Opcode: maxgo.OpcodeLoginToken, Payload: map[string]interface{}{"error": "login.token"}},
			want: true,
		},
		{
			name: "FAIL_LOGIN_TOKEN on OpcodeAuth",
			pkt:  &maxgo.Packet{Cmd: 3, Opcode: maxgo.OpcodeAuth, Payload: map[string]interface{}{"message": "FAIL_LOGIN_TOKEN: expired"}},
			want: true,
		},
		{
			name: "login.token on unrelated opcode must not wipe session",
			pkt:  &maxgo.Packet{Cmd: 3, Opcode: maxgo.OpcodeGetMessages, Payload: map[string]interface{}{"error": "login.token"}},
			want: false,
		},
		{
			name: "proto.state is transient",
			pkt:  &maxgo.Packet{Cmd: 3, Opcode: maxgo.OpcodeLoginToken, Payload: map[string]interface{}{"error": "proto.state"}},
			want: false,
		},
		{
			name: "Cmd=1 is not an error",
			pkt:  &maxgo.Packet{Cmd: 1, Opcode: maxgo.OpcodeLoginToken, Payload: map[string]interface{}{"error": "auth.token-invalid"}},
			want: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sessionRejected(tc.pkt); got != tc.want {
				t.Fatalf("sessionRejected() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestExpireSessionPreservesIdentity(t *testing.T) {
	db := initTestDB(t)
	u := NewUser(&DBUser{
		MXID:        "@alice:example.test",
		Phone:       "+79990001122",
		Token:       "secret-token",
		MaxViewerID: 12345,
		IsAuthed:    true,
	}, db)
	if err := u.SaveToDB(); err != nil {
		t.Fatal(err)
	}

	u.ExpireSession()
	if u.Token != "" || u.IsAuthed {
		t.Fatalf("expected cleared token/auth, got token=%q authed=%v", u.Token, u.IsAuthed)
	}
	if u.MaxViewerID != 12345 || u.Phone != "+79990001122" {
		t.Fatalf("expected viewer/phone preserved, got viewer=%d phone=%q", u.MaxViewerID, u.Phone)
	}
}

func TestFilterMissedHistoryMessages(t *testing.T) {
	payload := map[string]interface{}{
		"messages": []interface{}{
			map[string]interface{}{"id": int64(105), "time": int64(3000), "text": "third"},
			map[string]interface{}{"id": int64(100), "time": int64(1000), "text": "old"},
			map[string]interface{}{"id": int64(102), "time": int64(2000), "text": "second"},
			map[string]interface{}{"id": int64(102), "time": int64(2000), "text": "duplicate"},
			map[string]interface{}{"id": int64(99), "time": int64(900), "text": "older"},
		},
	}

	missed := filterMissedHistoryMessages(payload, 100, "!room:example.test")
	if len(missed) != 2 {
		t.Fatalf("got %d missed messages, want 2", len(missed))
	}
	if missed[0].id != 102 || missed[1].id != 105 {
		t.Fatalf("unexpected order/ids: %+v", missed)
	}
}
