package maxgo

import (
	"context"
	"errors"
	"time"
)

// OpcodeSendCallback sends an inline bot callback button press to MAX.
const OpcodeSendCallback = 118

// ErrCallbackRejected is returned when MAX explicitly rejects a callback button press.
var ErrCallbackRejected = errors.New("MAX rejected the button press")

// PressCallback triggers a MAX inline keyboard callback button (Opcode 118).
// Opaque callback tokens are never logged and timeouts are not retried automatically.
func (c *Client) PressCallback(ctx context.Context, callbackID, payload string) (map[string]any, error) {
	if callbackID == "" || !c.IsConnected() {
		return nil, errors.New("callback unavailable")
	}
	pkt, err := c.SendPacketExclusive(ctx, 0, OpcodeSendCallback, map[string]any{
		"callbackId": callbackID,
		"type":       "CALLBACK",
		"payload":    payload,
		"timestamp":  time.Now().UnixMilli(),
	})
	if err != nil {
		return nil, err
	}
	data, _ := pkt.Payload.(map[string]any)
	if pkt.Opcode != OpcodeSendCallback || data["success"] != true {
		if data["success"] == false {
			return nil, ErrCallbackRejected
		}
		return nil, errors.New("missing callback confirmation")
	}
	return data, nil
}
