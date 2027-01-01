package maxgo

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestPressCallback(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response map[string]any
		wantErr  error
		wantAny  bool
	}{
		{name: "confirmed", response: map[string]any{"success": true, "message": map[string]any{"id": NewMaxID(10)}}},
		{name: "rejected", response: map[string]any{"success": false}, wantErr: ErrCallbackRejected},
		{name: "missing_confirmation", response: map[string]any{}, wantAny: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newMockMaxWSServer(t, nil)
			srv.handler = func(conn *websocket.Conn, p *Packet) {
				switch p.Opcode {
				case OpcodeInit, OpcodeLoginToken:
					_ = srv.sendPacket(conn, 1, p.Seq, p.Opcode, map[string]any{"ok": true})
				case OpcodeSendCallback:
					payload, _ := p.Payload.(map[string]any)
					if payload["callbackId"] != "cb-1" || payload["type"] != "CALLBACK" || payload["payload"] != "opt-1" {
						t.Errorf("unexpected callback payload: %+v", payload)
					}
					_ = srv.sendPacket(conn, 1, p.Seq, OpcodeSendCallback, tc.response)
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

			res, err := client.PressCallback(ctx, "cb-1", "opt-1")
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if tc.wantAny {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil || res["success"] != true {
				t.Fatalf("res=%+v err=%v", res, err)
			}
		})
	}
}
