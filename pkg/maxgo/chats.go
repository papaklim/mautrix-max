package maxgo

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

// CreateDialog создает новый 1-on-1 диалог с пользователем на сервере MAX через Opcode 64 (CONTROL event: "new").
func (c *Client) CreateDialog(targetUserID int64) (int64, error) {
	return c.CreateDialogCID(targetUserID, 0)
}

func (c *Client) CreateDialogCID(targetUserID int64, cid int64) (int64, error) {
	readyCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	err := c.EnsureReady(readyCtx)
	cancel()
	if err != nil {
		return 0, fmt.Errorf("ensure ready before create dialog failed: %w", err)
	}

	if cid == 0 {
		cid = c.NextCID()
	}
	payload := map[string]interface{}{
		"message": map[string]interface{}{
			"cid": NewMaxID(cid),
			"attaches": []map[string]interface{}{
				{
					"_type":    "CONTROL",
					"event":    "new",
					"chatType": "DIALOG",
					"userIds":  []int64{targetUserID},
				},
			},
		},
		"notify": true,
	}
	log.Printf(" [MAX CreateDialog] Creating 1-on-1 dialog with UserID=%d via Opcode 64 (CID=%d)...", targetUserID, cid)
	return cid, c.SendPacket(0, OpcodeSendMessage, payload)
}

func (c *Client) GetChats(count int) error {
	return c.GetChatsWithIDs(count, nil)
}

// GetChatsWithIDs запрашивает список чатов с указанием конкретных chatID.
// При передаче пустого списка сервер MAX возвращает contacts:[] (пустой список).
// Передача конкретных chatID может вернуть профили пользователей.
func (c *Client) GetChatsWithIDs(count int, chatIDs []int64) error {
	if count <= 0 {
		count = 50
	}
	payload := GetChatsPayload{
		Count:      count,
		ContactIDs: chatIDs,
	}
	return c.SendPacket(0, OpcodeGetChats, payload)
}

func (c *Client) FocusChat(chatID int64) error {
	if !c.IsConnected() || chatID == 0 {
		return nil
	}
	payload := map[string]interface{}{
		"chatId":      NewMaxID(chatID),
		"forward":     0,
		"backward":    1,
		"getMessages": true,
	}
	return c.SendPacket(0, OpcodeGetChat, payload)
}

// SubscribeToChat оставлен для обратной совместимости.
func (c *Client) SubscribeToChat(chatID int64) error {
	return nil
}

// ResolveLink запрашивает информацию о ссылке-приглашении (Opcode 89).
func (c *Client) ResolveLink(ctx context.Context, link string) (map[string]interface{}, error) {
	link = strings.TrimSpace(link)
	if !strings.HasPrefix(link, "http") && !strings.HasPrefix(link, "join/") {
		link = "join/" + link
	}
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeResolveLink, map[string]interface{}{"link": link})
	if err != nil {
		return nil, err
	}
	if m, ok := pkt.Payload.(map[string]interface{}); ok {
		return m, nil
	}
	return nil, fmt.Errorf("unexpected payload format")
}

// JoinChatByLink присоединяет аккаунт к чату по ссылке-приглашению (Opcode 57).
func (c *Client) JoinChatByLink(ctx context.Context, link string) (map[string]interface{}, error) {
	link = strings.TrimSpace(link)
	if !strings.HasPrefix(link, "http") && !strings.HasPrefix(link, "join/") {
		link = "join/" + link
	}
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeJoinChatByLink, map[string]interface{}{"link": link})
	if err != nil {
		return nil, err
	}
	if m, ok := pkt.Payload.(map[string]interface{}); ok {
		return m, nil
	}
	return nil, fmt.Errorf("unexpected payload format")
}

// LeaveChat выходит из группового чата или канала в MAX (Opcode 58).
func (c *Client) LeaveChat(ctx context.Context, chatID int64) error {
	log.Printf(" [MAX LeaveChat] Sending Opcode 58 for ChatID=%d", chatID)
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeLeaveChat, map[string]interface{}{
		"chatId": NewMaxID(chatID),
	})
	if err != nil {
		log.Printf(" [MAX LeaveChat] Error for ChatID=%d: %v", chatID, err)
		return err
	}
	log.Printf(" [MAX LeaveChat] Successfully left ChatID=%d: %+v", chatID, pkt.Payload)
	return nil
}

// DeleteChat полностью удаляет чат/диалог в MAX (Opcode 52).
func (c *Client) DeleteChat(ctx context.Context, chatID int64) error {
	log.Printf("[MAX DeleteChat] Sending Opcode 52 for ChatID=%d", chatID)
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeDeleteChat, map[string]interface{}{
		"chatId": NewMaxID(chatID),
	})
	if err != nil {
		log.Printf(" [MAX DeleteChat] Error for ChatID=%d: %v", chatID, err)
		return err
	}
	log.Printf(" [MAX DeleteChat] Successfully deleted ChatID=%d: %+v", chatID, pkt.Payload)
	return nil
}

// ClearChat очищает сообщения чата в MAX (Opcode 54).
func (c *Client) ClearChat(ctx context.Context, chatID int64) error {
	log.Printf(" [MAX ClearChat] Sending Opcode 54 for ChatID=%d", chatID)
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeClearChat, map[string]interface{}{
		"chatId": NewMaxID(chatID),
	})
	if err != nil {
		log.Printf(" [MAX ClearChat] Error for ChatID=%d: %v", chatID, err)
		return err
	}
	log.Printf(" [MAX ClearChat] Successfully cleared ChatID=%d: %+v", chatID, pkt.Payload)
	return nil
}

// AddChatMembers добавляет пользователей в групповой чат или канал в MAX (Opcode 77 с operation "add").
func (c *Client) AddChatMembers(ctx context.Context, chatID int64, userIDs []int64) error {
	uids := make([]*MaxExtValue, len(userIDs))
	for i, id := range userIDs {
		uids[i] = NewMaxID(id)
	}
	payload := map[string]interface{}{
		"chatId":      NewMaxID(chatID),
		"userIds":     uids,
		"operation":   "add",
		"showHistory": true,
	}
	log.Printf("[MAX AddChatMembers] Adding %d users to ChatID=%d (Opcode %d)", len(userIDs), chatID, OpcodeChatAction)
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeChatAction, payload)
	if err != nil {
		log.Printf("[MAX AddChatMembers] Error for ChatID=%d: %v", chatID, err)
		return err
	}
	log.Printf("[MAX AddChatMembers] Successfully added users to ChatID=%d: %+v", chatID, pkt.Payload)
	return nil
}

// RemoveChatMember удаляет пользователя из группового чата или канала в MAX (Opcode 77 с operation "remove").
func (c *Client) RemoveChatMember(ctx context.Context, chatID int64, userID int64) error {
	payload := map[string]interface{}{
		"chatId":    NewMaxID(chatID),
		"userIds":   []*MaxExtValue{NewMaxID(userID)},
		"operation": "remove",
	}
	log.Printf("[MAX RemoveChatMember] Removing UserID=%d from ChatID=%d (Opcode %d)", userID, chatID, OpcodeChatAction)
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeChatAction, payload)
	if err != nil {
		log.Printf("[MAX RemoveChatMember] Error for ChatID=%d: %v", chatID, err)
		return err
	}
	log.Printf("[MAX RemoveChatMember] Successfully removed UserID=%d from ChatID=%d: %+v", userID, chatID, pkt.Payload)
	return nil
}

// GetChat запрашивает детальную информацию о чате через Opcode 49 (GetChat).
func (c *Client) GetChat(ctx context.Context, chatID int64) (map[string]interface{}, error) {
	payload := map[string]interface{}{
		"chatId":      NewMaxID(chatID),
		"forward":     0,
		"backward":    1,
		"getMessages": true,
	}
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeGetChat, payload)
	if err != nil {
		return nil, err
	}
	m, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected payload type: %T", pkt.Payload)
	}
	if chatRaw, ok := m["chat"].(map[string]interface{}); ok {
		return chatRaw, nil
	}
	return m, nil
}

// GetChatInviteLink возвращает ссылку-приглашение в чат (Opcode 49 / chat link).
func (c *Client) GetChatInviteLink(ctx context.Context, chatID int64) (string, error) {
	chatRaw, err := c.GetChat(ctx, chatID)
	if err != nil {
		return "", err
	}
	link := parseExtString(chatRaw["link"])
	if link == "" {
		link = parseExtString(chatRaw["chatLink"])
	}
	if link == "" {
		if shortName := parseExtString(chatRaw["shortName"]); shortName != "" {
			link = "https://max.ru/" + strings.TrimPrefix(shortName, "@")
		}
	}
	return link, nil
}

// CreateChatOrChannel создает новый групповой чат или канал в MAX (Opcode 64 с CONTROL-вложением).
func (c *Client) CreateChatOrChannel(ctx context.Context, title string, chatType string, userIDs []int64) (*GlobalSearchChat, error) {
	if chatType == "" {
		chatType = "CHAT"
	}
	cid := time.Now().UnixNano()
	uids := make([]*MaxExtValue, len(userIDs))
	for i, id := range userIDs {
		uids[i] = NewMaxID(id)
	}

	attach := map[string]interface{}{
		"_type":    "CONTROL",
		"event":    "new",
		"chatType": chatType,
		"title":    title,
		"userIds":  uids,
	}

	payload := map[string]interface{}{
		"message": map[string]interface{}{
			"cid":      NewMaxID(cid),
			"attaches": []interface{}{attach},
		},
		"notify": true,
	}

	log.Printf("[MAX CreateChat] Creating %s title=%q with %d users (cid=%d)", chatType, title, len(userIDs), cid)
	pkt, err := c.SendPacketWithResponse(ctx, 0, OpcodeSendMessage, payload)
	if err != nil {
		return nil, fmt.Errorf("create %s failed: %w", chatType, err)
	}

	m, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected payload from create chat: %T", pkt.Payload)
	}
	chatRaw, ok := m["chat"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("no chat field in create response: %+v", m)
	}

	chatID := parseExtInt64(chatRaw["id"])
	if chatID == 0 {
		chatID = parseExtInt64(chatRaw["chatId"])
	}

	link := parseExtString(chatRaw["link"])
	if link == "" {
		link = parseExtString(chatRaw["chatLink"])
	}

	return &GlobalSearchChat{
		ID:          chatID,
		Title:       parseExtString(chatRaw["title"]),
		Type:        parseExtString(chatRaw["type"]),
		Description: parseExtString(chatRaw["description"]),
		Link:        link,
		Access:      parseExtString(chatRaw["access"]),
	}, nil
}
