package maxgo

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// QRLogin represents a pending MAX QR-code authentication challenge.
type QRLogin struct {
	TrackID  string
	Link     string
	Expires  time.Time
	Interval time.Duration
}

// QRAuthResult holds either a completed login token or a 2FA cloud password challenge.
type QRAuthResult struct {
	Token        string
	PasswordID   string
	PasswordHint string
}

// RequestQR requests a new QR login challenge from MAX (Opcode 288).
func (c *Client) RequestQR(ctx context.Context) (*QRLogin, error) {
	reqCtx, cancel := ensureTimeoutCtx(ctx, 15*time.Second)
	defer cancel()
	pkt, err := c.SendPacketExclusive(reqCtx, 0, OpcodeQRAuthRequest, map[string]any{})
	if err != nil {
		return nil, fmt.Errorf("request QR auth (Opcode %d): %w", OpcodeQRAuthRequest, err)
	}
	resp, ok := pkt.Payload.(map[string]any)
	if !ok {
		return nil, errors.New("unexpected QR request response")
	}
	trackID, _ := resp["trackId"].(string)
	link, _ := resp["qrLink"].(string)
	if trackID == "" || link == "" {
		return nil, errors.New("missing trackId or qrLink in QR response")
	}
	ttlMs := parseExtInt64(resp["ttl"])
	if ttlMs <= 0 {
		ttlMs = 120_000
	}
	intervalMs := parseExtInt64(resp["pollingInterval"])
	if intervalMs < 1000 {
		intervalMs = 2000
	}
	return &QRLogin{
		TrackID:  trackID,
		Link:     link,
		Expires:  time.Now().Add(time.Duration(ttlMs) * time.Millisecond),
		Interval: time.Duration(intervalMs) * time.Millisecond,
	}, nil
}

// CheckQR polls MAX to check whether the user approved the QR login in the mobile app (Opcode 289).
func (c *Client) CheckQR(ctx context.Context, qr *QRLogin) (bool, error) {
	if qr == nil || qr.TrackID == "" {
		return false, errors.New("missing QR trackId")
	}
	reqCtx, cancel := ensureTimeoutCtx(ctx, 10*time.Second)
	defer cancel()
	pkt, err := c.SendPacketExclusive(reqCtx, 0, OpcodeQRAuthPoll, map[string]any{
		"trackId": qr.TrackID,
	})
	if err != nil {
		return false, fmt.Errorf("poll QR status (Opcode %d): %w", OpcodeQRAuthPoll, err)
	}
	resp, _ := pkt.Payload.(map[string]any)
	status, _ := resp["status"].(map[string]any)
	approved, _ := status["loginAvailable"].(bool)
	return approved, nil
}

func parseQRAuthResult(resp map[string]any) (*QRAuthResult, error) {
	if resp == nil {
		return nil, errors.New("empty auth response")
	}
	tokenAttrs, _ := resp["tokenAttrs"].(map[string]any)
	loginAttr, _ := tokenAttrs["LOGIN"].(map[string]any)
	token, _ := loginAttr["token"].(string)

	challenge, _ := resp["passwordChallenge"].(map[string]any)
	pwdID, _ := challenge["trackId"].(string)
	pwdHint, _ := challenge["hint"].(string)

	if token == "" && pwdID == "" {
		return nil, errors.New("neither login token nor password challenge returned")
	}
	return &QRAuthResult{
		Token:        token,
		PasswordID:   pwdID,
		PasswordHint: pwdHint,
	}, nil
}

// FinishQR exchanges an approved QR trackId for a login token or 2FA password challenge (Opcode 291).
func (c *Client) FinishQR(ctx context.Context, qr *QRLogin) (*QRAuthResult, error) {
	if qr == nil || qr.TrackID == "" {
		return nil, errors.New("missing QR trackId")
	}
	reqCtx, cancel := ensureTimeoutCtx(ctx, 15*time.Second)
	defer cancel()
	pkt, err := c.SendPacketExclusive(reqCtx, 0, OpcodeQRAuthLogin, map[string]any{
		"trackId": qr.TrackID,
	})
	if err != nil {
		return nil, fmt.Errorf("finish QR auth (Opcode %d): %w", OpcodeQRAuthLogin, err)
	}
	resp, _ := pkt.Payload.(map[string]any)
	return parseQRAuthResult(resp)
}

// CheckPassword submits the 2FA cloud password for a pending challenge trackId (Opcode 115).
func (c *Client) CheckPassword(ctx context.Context, trackID, password string) (*QRAuthResult, error) {
	if trackID == "" || password == "" {
		return nil, errors.New("trackId and password are required")
	}
	reqCtx, cancel := ensureTimeoutCtx(ctx, 15*time.Second)
	defer cancel()
	pkt, err := c.SendPacketExclusive(reqCtx, 0, OpcodeCheckPassword, map[string]any{
		"trackId":  trackID,
		"password": password,
	})
	if err != nil {
		return nil, fmt.Errorf("check 2FA password (Opcode %d): %w", OpcodeCheckPassword, err)
	}
	resp, _ := pkt.Payload.(map[string]any)
	if errCode, _ := resp["error"].(string); errCode != "" {
		return nil, &serverError{code: errCode, message: errCode}
	}
	return parseQRAuthResult(resp)
}
