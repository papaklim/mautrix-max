package maxgo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)



func (c *Client) SendPhotoMessage(chatID int64, photoToken string, text string) (int64, error) {
	return c.SendPhotoMessageFull(chatID, photoToken, text, nil, 0, 0)
}

// SendPhotoMessageFull отправляет фото с photoToken, previewData ([]byte или string) и размерами.
func (c *Client) SendPhotoMessageFull(chatID int64, photoToken string, text string, previewData interface{}, width, height int) (int64, error) {
	return c.SendPhotoMessageFullWithReply(chatID, photoToken, text, previewData, width, height, 0)
}

// SendPhotoMessageFullWithReply отправляет фото с возможностью цитирования существующего сообщения (REPLY).
func (c *Client) SendPhotoMessageFullWithReply(chatID int64, photoToken string, text string, previewData interface{}, width, height int, replyToMaxMsgID int64) (int64, error) {
	return c.SendPhotoMessageFullWithReplyCID(chatID, 0, photoToken, text, previewData, width, height, replyToMaxMsgID)
}

// SendPhotoMessageFullWithReplyCID отправляет фото с заранее выделенным CID и возможностью ответа.
func (c *Client) SendPhotoMessageFullWithReplyCID(chatID int64, cid int64, photoToken string, text string, previewData interface{}, width, height int, replyToMaxMsgID int64) (int64, error) {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return 0, fmt.Errorf("ensure ready before send failed: %w", err)
	}

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	if cid == 0 {
		cid = c.NextCID()
	}
	attach := map[string]interface{}{
		"_type":      "PHOTO",
		"photoToken": photoToken,
	}
	if previewData != nil && previewData != "" {
		attach["previewData"] = previewData
	}
	if width > 0 {
		attach["width"] = width
	}
	if height > 0 {
		attach["height"] = height
	}
	msgBody := MessageBody{
		Text:     text,
		CID:      NewMaxID(cid),
		Attaches: []map[string]interface{}{attach},
	}
	if replyToMaxMsgID != 0 {
		msgBody.Link = map[string]interface{}{
			"messageId": NewMaxID(replyToMaxMsgID),
			"type":      "REPLY",
		}
	}
	payload := SendMessagePayload{
		ChatID:  chatID,
		Message: msgBody,
	}
	return cid, c.SendPacket(0, OpcodeSendMessage, payload)
}

func (c *Client) removeReadyWaiter(fileID int64, target chan struct{}) {
	c.readyFilesMu.Lock()
	defer c.readyFilesMu.Unlock()
	list := c.readyWaiters[fileID]
	for i, ch := range list {
		if ch == target {
			list = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(c.readyWaiters, fileID)
	} else {
		c.readyWaiters[fileID] = list
	}
}

func (c *Client) WaitForFileReady(ctx context.Context, fileID int64, timeout time.Duration) {
	if fileID == 0 {
		return
	}
	now := time.Now()
	c.readyFilesMu.Lock()
	c.pruneReadyFilesLocked(now)
	if ts, ok := c.readyFiles[fileID]; ok && now.Sub(ts) <= 5*time.Minute {
		c.readyFilesMu.Unlock()
		log.Printf(" [MAX Event-Driven File Ready] Buffered Opcode 136 hit for fileID=%d", fileID)
		return
	}
	waitCh := make(chan struct{}, 1)
	c.readyWaiters[fileID] = append(c.readyWaiters[fileID], waitCh)
	c.readyFilesMu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-waitCh:
		log.Printf(" [MAX Event-Driven File Ready] Received Opcode 136 for fileID=%d", fileID)
	case <-timer.C:
		c.removeReadyWaiter(fileID, waitCh)
		log.Printf(" [MAX File Ready Fallback] Timeout after %v for fileID=%d", timeout, fileID)
	case <-ctx.Done():
		c.removeReadyWaiter(fileID, waitCh)
	}
}

func (c *Client) SendFileMessage(chatID int64, fileID int64, fileToken string, fileName string) (int64, error) {
	return c.SendFileMessageWithReply(chatID, fileID, fileToken, fileName, 0)
}

// SendFileMessageWithReply отправляет файл (документ, аудио, видео) с возможностью ответа на сообщение (REPLY).
func (c *Client) SendFileMessageWithReply(chatID int64, fileID int64, fileToken string, fileName string, replyToMaxMsgID int64) (int64, error) {
	return c.SendFileMessageWithReplyCID(chatID, 0, fileID, fileToken, fileName, replyToMaxMsgID)
}

// SendFileMessageWithReplyCID отправляет файл с заранее выделенным CID.
func (c *Client) SendFileMessageWithReplyCID(chatID int64, cid int64, fileID int64, fileToken string, fileName string, replyToMaxMsgID int64) (int64, error) {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return 0, fmt.Errorf("ensure ready before send failed: %w", err)
	}

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	// Ждем событийный пакет Opcode 136 от сервера MAX (с учетом уже полученных ранних уведомлений)
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	c.WaitForFileReady(waitCtx, fileID, 2*time.Second)
	waitCancel()

	if cid == 0 {
		cid = c.NextCID()
	}
	ext := strings.ToLower(filepath.Ext(fileName))
	attachType := "FILE"
	switch ext {
	case ".mp4", ".mov", ".avi", ".mkv", ".webm", ".3gp":
		attachType = "VIDEO"
	case ".ogg", ".opus", ".m4a", ".mp3", ".wav", ".aac":
		attachType = "AUDIO"
	}

	attach := map[string]interface{}{
		"_type": attachType,
		"name":  fileName,
	}
	if attachType == "VIDEO" {
		if fileID != 0 {
			attach["videoId"] = NewMaxID(fileID)
		}
		if fileToken != "" {
			attach["token"] = fileToken
		}
	} else if attachType == "AUDIO" {
		if fileID != 0 {
			attach["audioId"] = NewMaxID(fileID)
			attach["fileId"] = NewMaxID(fileID)
		}
		if fileToken != "" {
			attach["token"] = fileToken
		}
	} else {
		if fileID != 0 {
			attach["fileId"] = NewMaxID(fileID)
		}
		if fileToken != "" {
			attach["token"] = fileToken
		}
	}

	msgBody := MessageBody{
		Text:     "",
		CID:      NewMaxID(cid),
		Attaches: []map[string]interface{}{attach},
	}
	if replyToMaxMsgID != 0 {
		msgBody.Link = map[string]interface{}{
			"messageId": NewMaxID(replyToMaxMsgID),
			"type":      "REPLY",
		}
	}

	payload := SendMessagePayload{
		ChatID:  chatID,
		Message: msgBody,
	}
	return cid, c.SendPacket(0, OpcodeSendMessage, payload)
}


func ensureTimeoutCtx(ctx context.Context, fallback time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, fallback)
}

func (c *Client) RequestUploadURL(ctx context.Context, chatID int64, mediaType int) (string, error) {
	if mediaType <= 0 {
		mediaType = 3
	}
	reqCtx, cancel := ensureTimeoutCtx(ctx, 10*time.Second)
	defer cancel()

	payload := map[string]interface{}{
		"count": 1,
	}
	pkt, err := c.SendPacketExclusive(reqCtx, 0, OpcodeGetUploadURL, payload)
	if err != nil {
		return "", fmt.Errorf("failed to request upload URL (Opcode 80): %w", err)
	}
	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("unexpected Opcode 80 response payload: %T", pkt.Payload)
	}
	if u, ok := payloadMap["url"].(string); ok && u != "" {
		return u, nil
	}
	if errMsg, ok := payloadMap["localizedMessage"].(string); ok && errMsg != "" {
		return "", fmt.Errorf("MAX server upload URL error: %s", errMsg)
	}
	return "", fmt.Errorf("upload URL missing in Opcode 80 response")
}


func (c *Client) UploadPhoto(ctx context.Context, chatID int64, imgBytes []byte, fileName string) (string, error) {
	uploadURL, err := c.RequestUploadURL(ctx, chatID, 1) // 1 = PHOTO (тип медиа — фото)
	if err != nil {
		return "", fmt.Errorf("failed to get upload URL: %w", err)
	}

	_ = c.SendUploadNotification(chatID, "PHOTO")

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if fileName == "" {
		fileName = "image.jpg"
	}
	// Определяем MIME-тип по расширению — MAX сервер использует Content-Type
	// для распознавания формата и генерации previewData thumbnail.
	// CreateFormFile ставит application/octet-stream, что приводит к previewData: null.
	mimeType := "image/jpeg"
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".png":
		mimeType = "image/png"
	case ".gif":
		mimeType = "image/gif"
	case ".webp":
		mimeType = "image/webp"
	case ".jpg", ".jpeg":
		mimeType = "image/jpeg"
	}
	// Используем magic bytes для более надёжного определения формата
	if len(imgBytes) >= 4 {
		switch {
		case imgBytes[0] == 0x89 && imgBytes[1] == 0x50: // PNG
			mimeType = "image/png"
			if filepath.Ext(fileName) == "" {
				fileName += ".png"
			}
		case imgBytes[0] == 0xFF && imgBytes[1] == 0xD8: // JPEG
			mimeType = "image/jpeg"
		case string(imgBytes[0:4]) == "RIFF" && len(imgBytes) >= 12 && string(imgBytes[8:12]) == "WEBP": // WebP
			mimeType = "image/webp"
		case imgBytes[0] == 'G' && imgBytes[1] == 'I' && imgBytes[2] == 'F': // GIF
			mimeType = "image/gif"
		}
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, fileName))
	h.Set("Content-Type", mimeType)
	part, err := writer.CreatePart(h)
	if err != nil {
		return "", fmt.Errorf("failed to create form file part: %w", err)
	}
	if _, err := part.Write(imgBytes); err != nil {
		return "", fmt.Errorf("failed to write image bytes: %w", err)
	}
	_ = writer.Close()


	req, err := http.NewRequestWithContext(ctx, "POST", uploadURL, body)
	if err != nil {
		return "", fmt.Errorf("failed to create HTTP request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("User-Agent", DefaultUA)
	req.Header.Set("Origin", "https://web.max.ru")
	req.Header.Set("Referer", "https://web.max.ru/")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to POST image to upload URL: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read upload response: %w", err)
	}

	log.Printf("UPLOAD RESPONSE (HTTP %d): %s", resp.StatusCode, string(respBytes))
	var res struct {
		Photos map[string]struct {
			Token string `json:"token"`
		} `json:"photos"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(respBytes, &res); err != nil {
		return "", fmt.Errorf("failed to parse upload JSON (%s): %w", string(respBytes), err)
	}

	targetPhotoID := ""
	if u, parseErr := url.Parse(uploadURL); parseErr == nil {
		targetPhotoID = u.Query().Get("photoIds")
	}

	if len(res.Photos) > 0 {
		if targetPhotoID != "" {
			if p, ok := res.Photos[targetPhotoID]; ok && p.Token != "" {
				log.Printf(" [UploadPhoto MATCH] Matched target photoID '%s' -> Token: %s", targetPhotoID, p.Token)
				return p.Token, nil
			}
		}
		if p, ok := res.Photos["0"]; ok && p.Token != "" {
			log.Printf(" [UploadPhoto MATCH] Matched index '0' -> Token: %s", p.Token)
			return p.Token, nil
		}
		for k, p := range res.Photos {
			if p.Token != "" {
				log.Printf(" [UploadPhoto MATCH] Fallback to key '%s' -> Token: %s", k, p.Token)
				return p.Token, nil
			}
		}
	}

	if res.Token != "" {
		return res.Token, nil
	}

	return "", fmt.Errorf("no photo token returned in upload response: %s", string(respBytes))
}

func (c *Client) RequestFileDownloadURL(ctx context.Context, fileID int64, chatID int64, messageID int64, itemType string, token string) (string, error) {
	reqCtx, cancel := ensureTimeoutCtx(ctx, 10*time.Second)
	defer cancel()

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	if itemType == "" || itemType == "VIDEO" {
		itemType = "REGULAR"
	}
	payload := map[string]interface{}{
		"fileId":    NewMaxID(fileID),
		"chatId":    NewMaxID(chatID),
		"messageId": NewMaxID(messageID),
		"itemType":  itemType,
	}
	if token != "" {
		payload["token"] = token
	}

	pkt, err := c.SendPacketExclusive(reqCtx, 0, OpcodeGetFileDownloadURL, payload)
	if err != nil {
		return "", fmt.Errorf("failed to request file download URL (Opcode 88): %w", err)
	}
	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("unexpected Opcode 88 response payload: %T", pkt.Payload)
	}
	if u, ok := payloadMap["url"].(string); ok && u != "" {
		return u, nil
	}
	if errMsg, ok := payloadMap["localizedMessage"].(string); ok && errMsg != "" {
		return "", fmt.Errorf("MAX server file access error: %s", errMsg)
	}
	return "", fmt.Errorf("file download URL missing in Opcode 88 response")
}

func (c *Client) RequestVideoDownloadURL(ctx context.Context, videoID int64, chatID int64, messageID int64, token string) (string, error) {
	reqCtx, cancel := ensureTimeoutCtx(ctx, 10*time.Second)
	defer cancel()

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	payload := map[string]interface{}{
		"videoId":   NewMaxID(videoID),
		"chatId":    NewMaxID(chatID),
		"messageId": NewMaxID(messageID),
		"token":     token,
	}
	pkt, err := c.SendPacketExclusive(reqCtx, 0, 83, payload)
	if err != nil {
		return "", fmt.Errorf("failed to request video download URL (Opcode 83): %w", err)
	}
	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("unexpected Opcode 83 response payload: %T", pkt.Payload)
	}
	for _, k := range []string{"MP4_1080", "MP4_720", "MP4_480", "MP4_360", "MP4_240", "MP4_144", "HLS", "url", "EXTERNAL"} {
		if u, ok := payloadMap[k].(string); ok && u != "" {
			return u, nil
		}
	}
	if errMsg, ok := payloadMap["localizedMessage"].(string); ok && errMsg != "" {
		return "", fmt.Errorf("MAX server video access error: %s", errMsg)
	}
	return "", fmt.Errorf("video download URL missing in Opcode 83 response")
}

func (c *Client) requestUploadItem(ctx context.Context, opcode int16, idField string, label string) (int64, string, string, error) {
	reqCtx, cancel := ensureTimeoutCtx(ctx, 10*time.Second)
	defer cancel()

	payload := map[string]interface{}{"count": 1}
	pkt, err := c.SendPacketExclusive(reqCtx, 0, opcode, payload)
	if err != nil {
		return 0, "", "", fmt.Errorf("failed to request %s upload URL (Opcode %d): %w", label, opcode, err)
	}
	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return 0, "", "", fmt.Errorf("unexpected Opcode %d response payload: %T", opcode, pkt.Payload)
	}
	infoList, ok := payloadMap["info"].([]interface{})
	if ok && len(infoList) > 0 {
		if item, ok := infoList[0].(map[string]interface{}); ok {
			u, _ := item["url"].(string)
			t, _ := item["token"].(string)
			return parseExtInt64(item[idField]), t, u, nil
		}
	}
	if errMsg, ok := payloadMap["localizedMessage"].(string); ok && errMsg != "" {
		return 0, "", "", fmt.Errorf("MAX server %s upload URL error: %s", label, errMsg)
	}
	return 0, "", "", fmt.Errorf("missing upload info in Opcode %d response", opcode)
}

func (c *Client) RequestVideoUploadURL(ctx context.Context) (int64, string, string, error) {
	return c.requestUploadItem(ctx, OpcodeGetVideoUploadURL, "videoId", "video")
}

func (c *Client) RequestFileUploadURL(ctx context.Context) (int64, string, string, error) {
	return c.requestUploadItem(ctx, OpcodeGetFileUploadURL, "fileId", "file")
}





func (c *Client) UploadFile(ctx context.Context, fileBytes []byte, fileName string) (int64, string, error) {
	ext := strings.ToLower(filepath.Ext(fileName))
	var resFileID int64
	var resToken string
	var uploadURL string
	var err error

	switch ext {
	case ".mp4", ".mov", ".avi", ".mkv", ".webm", ".3gp":
		resFileID, resToken, uploadURL, err = c.RequestVideoUploadURL(ctx) // Opcode 82
	default:
		resFileID, resToken, uploadURL, err = c.RequestFileUploadURL(ctx) // Opcode 87
	}
	if err != nil {
		return 0, "", fmt.Errorf("failed to get upload URL for %s: %w", fileName, err)
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if fileName == "" {
		fileName = "file.dat"
	}
	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		return 0, "", fmt.Errorf("failed to create form file: %w", err)
	}
	if _, err := part.Write(fileBytes); err != nil {
		return 0, "", fmt.Errorf("failed to write file bytes: %w", err)
	}
	_ = writer.Close()

	req, err := http.NewRequestWithContext(ctx, "POST", uploadURL, body)
	if err != nil {
		return 0, "", fmt.Errorf("failed to create HTTP request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("User-Agent", DefaultUA)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("failed to POST file to upload URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBytes, _ := io.ReadAll(resp.Body)
		return 0, "", fmt.Errorf("file upload POST returned status %d: %s", resp.StatusCode, string(respBytes))
	}

	return resFileID, resToken, nil
}

func (c *Client) SendReaction(chatID int64, messageID int64, emoji string) error {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("ensure ready before send failed: %w", err)
	}

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	emoji = normalizeMaxReactionEmoji(emoji)

	if emoji != "" {
		payload := map[string]interface{}{
			"chatId":    NewMaxID(chatID),
			"messageId": NewMaxID(messageID),
			"reaction": map[string]interface{}{
				"reactionType": "EMOJI",
				"id":           emoji,
			},
		}
		log.Printf(" [MAX SendReaction] ChatID=%d MsgID=%d Emoji=%s", chatID, messageID, emoji)
		return c.SendPacket(0, 178, payload)
	} else {
		payload := map[string]interface{}{
			"chatId":    NewMaxID(chatID),
			"messageId": NewMaxID(messageID),
		}
		log.Printf("[MAX RemoveReaction] ChatID=%d MsgID=%d", chatID, messageID)
		return c.SendPacket(0, 179, payload)
	}
}

// normalizeMaxReactionEmoji приводит Unicode-символы реакций к стандарту сервера MAX:
// - Для U+2764 гарантирует наличие селектора \ufe0f.
// - Для SMP-символов (U+1F000+, таких как U+1F44D, U+1F44E, U+1F44C, U+1F525, U+1F602) убирает суффикс \ufe0f,
//   который добавляет Element, но который не распознается бэкендом MAX.
func normalizeMaxReactionEmoji(emoji string) string {
	emoji = strings.TrimSpace(emoji)
	if emoji == "" {
		return ""
	}
	if emoji == "\u2764" {
		return "\u2764\ufe0f"
	}
	runes := []rune(emoji)
	if len(runes) == 2 && runes[1] == '\ufe0f' && runes[0] >= 0x10000 {
		return string(runes[0])
	}
	return emoji
}



