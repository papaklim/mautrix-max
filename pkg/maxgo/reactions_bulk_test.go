package maxgo

import (
	"context"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestGetReactionsBulk(t *testing.T) {
	srv := newMockMaxWSServer(t, nil)
	srv.handler = func(conn *websocket.Conn, p *Packet) {
		switch p.Opcode {
		case OpcodeInit, OpcodeLoginToken:
			_ = srv.sendPacket(conn, 1, p.Seq, p.Opcode, map[string]any{"ok": true})
		case OpcodeGetReactionsBulk:
			payload, _ := p.Payload.(map[string]any)
			if parseExtInt64(payload["chatId"]) != -55 {
				t.Errorf("unexpected chatId: %+v", payload["chatId"])
			}
			ids, _ := payload["messageIds"].([]any)
			if len(ids) != 2 {
				t.Errorf("expected 2 messageIds, got %d", len(ids))
			}
			_ = srv.sendPacket(conn, 1, p.Seq, OpcodeGetReactionsBulk, map[string]any{
				"messagesReactions": map[string]any{
					"101": map[string]any{
						"totalCount": int64(2),
						"counters": []any{
							map[string]any{"reaction": "🔥", "count": int64(2)},
						},
					},
				},
			})
		}
	}

	client := NewClient(srv.wsURL, "")
	client.SetAuth("tok", 10)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	res, err := client.GetReactionsBulk(ctx, -55, []int64{101, 102})
	if err != nil {
		t.Fatalf("GetReactionsBulk failed: %v", err)
	}
	if len(res) != 1 || res[101] == nil {
		t.Fatalf("unexpected bulk reactions result: %+v", res)
	}
	counters, _ := res[101]["counters"].([]any)
	if len(counters) != 1 {
		t.Fatalf("expected 1 counter for msg 101, got %+v", res[101])
	}
}
