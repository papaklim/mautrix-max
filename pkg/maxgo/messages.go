package maxgo

import (
	"context"
	"fmt"
	"log"
	"time"
)

func (c *Client) SendUploadNotification(chatID int64, attachType string) error {
	payload := map[string]interface{}{
		"chatId": NewMaxID(chatID),
		"type":   attachType,
	}
	return c.SendPacket(0, OpcodeUploadTyping, payload)
}

func (c *Client) SendTypingNotification(chatID int64) error {
	return c.SendUploadNotification(chatID, "TEXT")
}

func (c *Client) SendMessage(chatID int64, text string) (int64, error) {
	return c.SendMessageWithAttaches(chatID, text, nil)
}

func (c *Client) SendMessageCID(chatID int64, cid int64, text string) (int64, error) {
	return c.SendMessageWithAttachesCID(chatID, cid, text, nil)
}

func (c *Client) SendMessageWithAttaches(chatID int64, text string, attaches []map[string]interface{}) (int64, error) {
	return c.SendMessageWithAttachesCID(chatID, 0, text, attaches)
}

func (c *Client) SendMessageWithAttachesCID(chatID int64, cid int64, text string, attaches []map[string]interface{}) (int64, error) {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return 0, fmt.Errorf("ensure ready before send failed: %w", err)
	}

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	// Для Избранного (Saved Messages) протокол MAX WS требует chatID = 0
	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	if cid == 0 {
		cid = c.NextCID()
	}
	payload := SendMessagePayload{
		ChatID: chatID,
		Message: MessageBody{
			Text:     text,
			CID:      NewMaxID(cid),
			Attaches: attaches,
		},
	}
	return cid, c.SendPacket(0, OpcodeSendMessage, payload)
}

// SendMessageWithReply отправляет ответ на существующее сообщение в MAX (Opcode 64 с объектом link).
func (c *Client) SendMessageWithReply(chatID int64, text string, replyToMaxMsgID int64) (int64, error) {
	return c.SendMessageWithReplyCID(chatID, 0, text, replyToMaxMsgID)
}

// SendMessageWithReplyCID отправляет ответ с заранее выделенным CID.
func (c *Client) SendMessageWithReplyCID(chatID int64, cid int64, text string, replyToMaxMsgID int64) (int64, error) {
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
	payload := map[string]interface{}{
		"chatId": chatID,
		"message": map[string]interface{}{
			"text": text,
			"cid":  NewMaxID(cid),
			"link": map[string]interface{}{
				"messageId": NewMaxID(replyToMaxMsgID),
				"type":      "REPLY",
			},
		},
	}
	return cid, c.SendPacket(0, OpcodeSendMessage, payload)
}

// EditMessage отправляет редактирование существующего сообщения в MAX (Opcode 67).
func (c *Client) EditMessage(chatID int64, maxMsgID int64, text string) (int64, error) {
	return c.EditMessageCID(chatID, 0, maxMsgID, text)
}

// EditMessageCID отправляет редактирование с заранее выделенным CID.
func (c *Client) EditMessageCID(chatID int64, cid int64, maxMsgID int64, text string) (int64, error) {
	if !c.IsConnected() {
		return 0, fmt.Errorf("client offline")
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
	payload := map[string]interface{}{
		"chatId":    chatID,
		"messageId": NewMaxID(maxMsgID),
		"text":      text,
	}
	return cid, c.SendPacket(0, OpcodeEditMessage, payload)
}

// GetMessages запрашивает историю сообщений для диалога (Opcode 49 / 33).
// count=1 достаточно чтобы узнать реальный userID собеседника из поля message.sender.
func (c *Client) GetMessages(chatID int64, fromMsgID int64, count int) error {
	return c.GetMessagesEx(chatID, fromMsgID, 0, count)
}

// GetMessagesEx запрашивает историю сообщений с гибкой настройкой forward/backward.
func (c *Client) GetMessagesEx(chatID int64, fromMsgID int64, forward, backward int) error {
	_, err := c.GetMessagesExSeq(chatID, fromMsgID, forward, backward)
	return err
}

func (c *Client) buildGetMessagesPayload(chatID int64, fromMsgID int64, forward, backward int) GetMessagesPayload {
	payload := GetMessagesPayload{
		ChatID:      NewMaxID(chatID),
		Forward:     forward,
		Backward:    backward,
		GetMessages: true,
	}
	if fromMsgID != 0 {
		payload.From = NewMaxID(fromMsgID)
	} else if backward > 0 {
		// В протоколе MAX для выборки назад во времени (backward) требуется опорная временная метка.
		// Если fromMsgID не задан, отсчитываем назад от текущего момента времени в миллисекундах.
		payload.From = NewMaxID(time.Now().UnixMilli())
	}
	return payload
}

// GetMessagesExSeq запрашивает историю сообщений и возвращает порядковый номер пакета (seq).
func (c *Client) GetMessagesExSeq(chatID int64, fromMsgID int64, forward, backward int) (int16, error) {
	payload := c.buildGetMessagesPayload(chatID, fromMsgID, forward, backward)
	return c.SendPacketGetSeq(0, OpcodeGetMessages, payload)
}

// GetMessagesSync синхронно запрашивает историю сообщений с эксклюзивной доставкой ответа по Seq.
func (c *Client) GetMessagesSync(ctx context.Context, chatID int64, fromMsgID int64, forward, backward int) (*Packet, error) {
	payload := c.buildGetMessagesPayload(chatID, fromMsgID, forward, backward)
	return c.SendPacketExclusive(ctx, 0, OpcodeGetMessages, payload)
}

// FocusChat отправляет запрос фокуса на чат (Opcode 49), регистрируя сессию для получения typing-уведомлений (Opcode 129)
// и обновляя объект чата (включая закрепленные сообщения).

func (c *Client) ReadMessage(chatID int64, messageID int64) error {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("ensure ready before read message failed: %w", err)
	}

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	payload := map[string]interface{}{
		"type":      "READ_MESSAGE",
		"chatId":    NewMaxID(chatID),
		"messageId": NewMaxID(messageID),
		"mark":      NewMaxID(time.Now().UnixMilli()),
	}
	log.Printf(" [MAX ReadMessage] ChatID=%d MsgID=%d", chatID, messageID)
	return c.SendPacket(0, OpcodeReadMessage, payload)
}

func (c *Client) DeleteMessage(chatID int64, messageID int64) error {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("ensure ready before delete failed: %w", err)
	}

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	payload := map[string]interface{}{
		"chatId":     NewMaxID(chatID),
		"messageId":  NewMaxID(messageID),
		"messageIds": []interface{}{NewMaxID(messageID)},
		"forMe":      false,
	}
	log.Printf("[MAX DeleteMessage] ChatID=%d MsgID=%d", chatID, messageID)
	return c.SendPacket(0, OpcodeDeleteMessage, payload)
}

func (c *Client) PinMessage(chatID int64, messageID int64, notify bool) error {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("ensure ready before pin failed: %w", err)
	}

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	payload := map[string]interface{}{
		"chatId":       NewMaxID(chatID),
		"notifyPin":    notify,
		"pinMessageId": NewMaxID(messageID),
	}
	log.Printf("[MAX PinMessage] ChatID=%d MsgID=%d notify=%v", chatID, messageID, notify)
	return c.SendPacket(0, OpcodePinMessage, payload)
}

type PollQueryItem struct {
	PollID    int64 `json:"pollId"`
	MessageID int64 `json:"messageId"`
}

// GetPollUpdates запрашивает актуальное состояние результатов опросов (Opcode 306).
func (c *Client) GetPollUpdates(chatID int64, polls []PollQueryItem) error {
	pollsSlice := make([]map[string]interface{}, 0, len(polls))
	for _, p := range polls {
		pollsSlice = append(pollsSlice, map[string]interface{}{
			"pollId":    NewMaxID(p.PollID),
			"messageId": NewMaxID(p.MessageID),
		})
	}
	payload := map[string]interface{}{
		"chatId": NewMaxID(chatID),
		"polls":  pollsSlice,
	}
	log.Printf(" [MAX GetPollUpdates] Querying %d polls in ChatID=%d (Opcode %d)", len(polls), chatID, OpcodeGetPollUpdates)
	return c.SendPacket(0, OpcodeGetPollUpdates, payload)
}

// VotePoll голосует или отзывает голос в опросе (Opcode 304).
func (c *Client) VotePoll(chatID, messageID, pollID int64, answerIDs []int64) error {
	answersExt := make([]interface{}, 0, len(answerIDs))
	for _, a := range answerIDs {
		answersExt = append(answersExt, a)
	}
	payload := map[string]interface{}{
		"chatId":     NewMaxID(chatID),
		"messageId":  NewMaxID(messageID),
		"pollId":     NewMaxID(pollID),
		"answersIds": answersExt,
	}
	log.Printf("[MAX VotePoll] Voting in ChatID=%d, MsgID=%d, PollID=%d, Answers=%v", chatID, messageID, pollID, answerIDs)
	return c.SendPacket(0, OpcodeVotePoll, payload)
}

// ForwardMessages пересылает одно или несколько сообщений в целевой чат (Opcode 70).
func (c *Client) ForwardMessages(chatID int64, messageIDs []int64) error {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("ensure ready before forward failed: %w", err)
	}

	c.mu.Lock()
	vID := c.viewerID
	c.mu.Unlock()

	if (vID != 0 && chatID == vID) || chatID == 0 {
		chatID = 0
	}

	msgIDsExt := make([]interface{}, 0, len(messageIDs))
	for _, m := range messageIDs {
		msgIDsExt = append(msgIDsExt, NewMaxID(m))
	}

	payload := map[string]interface{}{
		"chatId":     NewMaxID(chatID),
		"messageIds": msgIDsExt,
	}
	log.Printf("[MAX ForwardMessage] Forwarding %d messages to ChatID=%d (Opcode %d)", len(messageIDs), chatID, OpcodeForwardMessage)
	return c.SendPacket(0, OpcodeForwardMessage, payload)
}
