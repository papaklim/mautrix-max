package maxgo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// VoiceUpload holds the server-assigned audio ID and upload token for a voice note.
type VoiceUpload struct {
	AudioID int64
	Token   string
}

// UploadVoice allocates a dedicated audio upload slot (Opcode 82 with type=2, uploaderType=1)
// and uploads a raw Ogg Opus voice stream using a Content-Range POST request.
func (c *Client) UploadVoice(ctx context.Context, ogg []byte) (VoiceUpload, error) {
	if len(ogg) == 0 {
		return VoiceUpload{}, errors.New("voice upload data is empty")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	audioID, token, uploadURL, err := c.requestUploadItem(ctx, OpcodeGetVideoUploadURL, "videoId", "voice", map[string]interface{}{
		"count":        1,
		"type":         2,
		"uploaderType": 1,
	})
	if err != nil {
		return VoiceUpload{}, fmt.Errorf("request voice upload slot: %w", err)
	}
	if (audioID == 0 && token == "") || uploadURL == "" {
		return VoiceUpload{}, errors.New("voice upload slot unavailable")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, bytes.NewReader(ogg))
	if err != nil {
		return VoiceUpload{}, errors.New("invalid voice upload URL")
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Disposition", "attachment; filename=voice.ogg")
	req.Header.Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(ogg)-1, len(ogg)))
	req.Header.Set("User-Agent", DefaultUA)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// Avoid surfacing signed upload URLs contained in net/url errors.
		return VoiceUpload{}, errors.New("voice upload request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VoiceUpload{}, fmt.Errorf("voice upload HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024+1))
	if err != nil || len(data) > 64*1024 {
		return VoiceUpload{}, errors.New("invalid voice upload response")
	}
	if err = checkVoiceUploadResponse(bytes.TrimSpace(data)); err != nil {
		return VoiceUpload{}, err
	}
	return VoiceUpload{AudioID: audioID, Token: token}, nil
}

func checkVoiceUploadResponse(data []byte) error {
	if len(data) == 0 || bytes.Equal(data, []byte("OK")) {
		return nil
	}
	var result map[string]any
	if json.Unmarshal(data, &result) != nil || result == nil {
		return errors.New("invalid voice upload response")
	}
	for _, field := range []string{"error_data", "error_code", "errorCode", "error"} {
		switch result[field] {
		case nil, "", "0", float64(0), false:
		case "AUDIO_VALIDATION_FAILED":
			return errors.New("MAX rejected voice format (AUDIO_VALIDATION_FAILED)")
		default:
			return fmt.Errorf("MAX rejected voice upload (%s)", field)
		}
	}
	return nil
}

// SendVoiceWithReplyCID sends an uploaded voice note and waits for server acknowledgement.
// It retries once after WaitForFileReady only when MAX explicitly responds with *.not.ready.
func (c *Client) SendVoiceWithReplyCID(ctx context.Context, chatID, cid int64, upload VoiceUpload, durationMS int, wave []byte, replyTo int64) error {
	c.mu.Lock()
	if chatID == c.viewerID {
		chatID = 0
	}
	c.mu.Unlock()

	attach := map[string]any{
		"_type":    "AUDIO",
		"duration": max(1000, durationMS),
		"wave":     wave,
	}
	if upload.AudioID != 0 {
		attach["audioId"] = NewMaxID(upload.AudioID)
	}
	if upload.Token != "" {
		attach["token"] = upload.Token
	}
	msg := MessageBody{
		CID:      NewMaxID(cid),
		Attaches: []map[string]any{attach},
	}
	if replyTo != 0 {
		msg.Link = map[string]interface{}{
			"messageId": NewMaxID(replyTo),
			"type":      "REPLY",
		}
	}
	payload := SendMessagePayload{ChatID: chatID, Message: msg}
	send := func() error {
		sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		_, err := c.SendPacketWithResponse(sendCtx, 0, OpcodeSendMessage, payload)
		return err
	}
	err := send()
	var rejection *serverError
	if errors.As(err, &rejection) && strings.HasSuffix(rejection.code, ".not.ready") {
		c.WaitForFileReady(ctx, upload.AudioID, 5*time.Second)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = send()
	}
	return err
}
