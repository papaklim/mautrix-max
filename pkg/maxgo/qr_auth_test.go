package maxgo

import (
	"context"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestQRAuthFlowWith2FA(t *testing.T) {
	polls := 0
	srv := newMockMaxWSServer(t, nil)
	srv.handler = func(conn *websocket.Conn, p *Packet) {
		switch p.Opcode {
		case OpcodeInit:
			_ = srv.sendPacket(conn, 1, p.Seq, p.Opcode, map[string]any{"ok": true})
		case OpcodeQRAuthRequest:
			_ = srv.sendPacket(conn, 1, p.Seq, p.Opcode, map[string]any{
				"trackId":         "qr-track-1",
				"qrLink":          "https://max.ru/qr/test-link",
				"ttl":             int64(60000),
				"pollingInterval": int64(1000),
			})
		case OpcodeQRAuthPoll:
			polls++
			_ = srv.sendPacket(conn, 1, p.Seq, p.Opcode, map[string]any{
				"status": map[string]any{"loginAvailable": polls >= 2},
			})
		case OpcodeQRAuthLogin:
			_ = srv.sendPacket(conn, 1, p.Seq, p.Opcode, map[string]any{
				"passwordChallenge": map[string]any{
					"trackId": "pwd-track-1",
					"hint":    "my-hint",
				},
			})
		case OpcodeCheckPassword:
			payload, _ := p.Payload.(map[string]any)
			if payload["trackId"] != "pwd-track-1" || payload["password"] != "secret-2fa" {
				t.Errorf("unexpected password payload: %+v", payload)
			}
			_ = srv.sendPacket(conn, 1, p.Seq, p.Opcode, map[string]any{
				"tokenAttrs": map[string]any{
					"LOGIN": map[string]any{"token": "final-max-token"},
				},
			})
		}
	}

	client := NewClient(srv.wsURL, "")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	qr, err := client.RequestQR(ctx)
	if err != nil || qr.TrackID != "qr-track-1" || qr.Link != "https://max.ru/qr/test-link" {
		t.Fatalf("RequestQR: qr=%+v err=%v", qr, err)
	}
	approved, err := client.CheckQR(ctx, qr)
	if err != nil || approved {
		t.Fatalf("first CheckQR: approved=%v err=%v", approved, err)
	}
	approved, err = client.CheckQR(ctx, qr)
	if err != nil || !approved {
		t.Fatalf("second CheckQR: approved=%v err=%v", approved, err)
	}
	res, err := client.FinishQR(ctx, qr)
	if err != nil || res.PasswordID != "pwd-track-1" || res.PasswordHint != "my-hint" {
		t.Fatalf("FinishQR: res=%+v err=%v", res, err)
	}
	finalRes, err := client.CheckPassword(ctx, res.PasswordID, "secret-2fa")
	if err != nil || finalRes.Token != "final-max-token" {
		t.Fatalf("CheckPassword: res=%+v err=%v", finalRes, err)
	}
}
