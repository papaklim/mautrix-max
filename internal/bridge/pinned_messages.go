package bridge

import (
	"context"
	"log"
	"time"

	"github.com/papaklim/mautrix-max/internal/cache"
	maxgo "github.com/papaklim/mautrix-max/pkg/maxgo"
	"maunium.net/go/mautrix/appservice"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

var lastChatPinnedMsgID = cache.NewTTLCache[int64, int64](5000, 24*time.Hour)
var lastChatPinnedMsgMap = cache.NewTTLCache[int64, map[string]interface{}](5000, 24*time.Hour)

// ensureUserModeratorInRoom проверяет и при необходимости устанавливает уровень прав пользователя 50 (Moderator).
// Это позволяет закреплять сообщения и модерировать чат, но блокирует звонки (требующие PL 100).
func ensureUserModeratorInRoom(ctx context.Context, as *appservice.AppService, roomID id.RoomID, userMXID id.UserID) {
	if roomID == "" || userMXID == "" || as == nil {
		return
	}
	var pl event.PowerLevelsEventContent
	err := as.BotIntent().StateEvent(ctx, roomID, event.StatePowerLevels, "", &pl)
	if err != nil {
		log.Printf("[PowerLevels Error] Failed to get power levels for room %s: %v", roomID, err)
		return
	}
	if pl.Users == nil {
		pl.Users = make(map[id.UserID]int)
	}
	needsUpdate := false
	if pl.Users[as.BotMXID()] != 100 {
		pl.Users[as.BotMXID()] = 100
		needsUpdate = true
	}
	if pl.Users[userMXID] < 50 {
		pl.Users[userMXID] = 50
		needsUpdate = true
	}
	if needsUpdate {
		_, err = as.BotIntent().SendStateEvent(ctx, roomID, event.StatePowerLevels, "", &pl)
		if err != nil {
			log.Printf("[PowerLevels Error] Failed to update power levels for room %s: %v", roomID, err)
		} else {
			log.Printf("[PowerLevels Updated] User %s granted PL 50, Bot PL 100 in room %s", userMXID, roomID)
		}
	}
}

// setRoomPinnedEvent устанавливает закрепленное сообщение в комнате Matrix.
func setRoomPinnedEvent(ctx context.Context, roomID id.RoomID, eventID id.EventID) {
	if roomID == "" || eventID == "" || as == nil {
		return
	}
	var curPinned event.PinnedEventsEventContent
	_ = as.BotIntent().StateEvent(ctx, roomID, event.StatePinnedEvents, "", &curPinned)
	if len(curPinned.Pinned) == 1 && curPinned.Pinned[0] == eventID {
		return
	}
	content := &event.PinnedEventsEventContent{
		Pinned: []id.EventID{eventID},
	}
	_, err := as.BotIntent().SendStateEvent(ctx, roomID, event.StatePinnedEvents, "", content)
	if err != nil {
		log.Printf("[Pinned Events Error] Failed to set pinned event %s in room %s: %v", eventID, roomID, err)
	} else {
		log.Printf("[Pinned Events Success] Set pinned event %s in room %s", eventID, roomID)
	}
}

// clearRoomPinnedEvents очищает список закрепленных сообщений в комнате Matrix.
func clearRoomPinnedEvents(ctx context.Context, roomID id.RoomID) {
	if roomID == "" || as == nil {
		return
	}
	var curPinned event.PinnedEventsEventContent
	_ = as.BotIntent().StateEvent(ctx, roomID, event.StatePinnedEvents, "", &curPinned)
	if len(curPinned.Pinned) == 0 {
		return
	}
	content := &event.PinnedEventsEventContent{
		Pinned: []id.EventID{},
	}
	_, err := as.BotIntent().SendStateEvent(ctx, roomID, event.StatePinnedEvents, "", content)
	if err != nil {
		log.Printf("[Pinned Events Error] Failed to clear pinned events in room %s: %v", roomID, err)
	} else {
		log.Printf("[Pinned Events Success] Cleared pinned events in room %s", roomID)
	}
}

// bridgeSingleMaxMessage пересылает одиночное сообщение из MAX в Matrix, чтобы получить его EventID.
func bridgeSingleMaxMessage(ctx context.Context, u *User, chatID int64, roomID id.RoomID, msgMap map[string]interface{}) id.EventID {
	if roomID == "" || msgMap == nil {
		return ""
	}
	msgID := parseMaxInt64(msgMap["id"])
	if msgID == 0 {
		return ""
	}
	if ev, _ := msgMap["event"].(string); ev == "pin" {
		return ""
	}
	pkt := &maxgo.Packet{
		Cmd:    0,
		Opcode: 128,
		Payload: map[string]interface{}{
			"chatId":  chatID,
			"message": msgMap,
		},
	}
	handleOpcodeMessage(ctx, u, pkt)
	return getEventIDForMaxMsgID(msgID, roomID)
}

// syncChatPinnedMessage извлекает информацию о закрепленном сообщении из объекта чата MAX
// и транслирует её в комнату Matrix через событие m.room.pinned_events.
func syncChatPinnedMessage(ctx context.Context, u *User, chatID int64, roomID id.RoomID, chatMap map[string]interface{}) {
	if roomID == "" {
		return
	}
	var pinnedMsgID int64
	var pinnedMsgMap map[string]interface{}
	if chatMap != nil {
		if pm, ok := chatMap["pinnedMessage"].(map[string]interface{}); ok && pm != nil {
			pinnedMsgMap = pm
			pinnedMsgID = parseMaxInt64(pm["id"])
		}
		if pinnedMsgID == 0 {
			pinnedMsgID = parseMaxInt64(chatMap["pinnedMessageId"])
		}

		if hide, _ := chatMap["hidePinnedMessage"].(bool); hide {
			lastChatPinnedMsgID.Delete(chatID)
			lastChatPinnedMsgMap.Delete(chatID)
			clearRoomPinnedEvents(ctx, roomID)
			return
		}
	}

	if pinnedMsgMap == nil {
		if pm, ok := lastChatPinnedMsgMap.Load(chatID); ok && pm != nil {
			pinnedMsgMap = pm
			if pinnedMsgID == 0 {
				pinnedMsgID = parseMaxInt64(pm["id"])
			}
		}
	}

	if pinnedMsgID == 0 {
		if pVal, ok := lastChatPinnedMsgID.Load(chatID); ok {
			pinnedMsgID = pVal
		}
	}

	if pinnedMsgID == 0 {
		clearRoomPinnedEvents(ctx, roomID)
		return
	}

	lastChatPinnedMsgID.Store(chatID, pinnedMsgID)
	if pinnedMsgMap != nil {
		lastChatPinnedMsgMap.Store(chatID, pinnedMsgMap)
	}

	eventID := getEventIDForMaxMsgID(pinnedMsgID, roomID)
	if eventID == "" && pinnedMsgMap != nil {
		log.Printf("[Pinned Message] Pinned message %d in chat %d not in Matrix yet, bridging now...", pinnedMsgID, chatID)
		eventID = bridgeSingleMaxMessage(ctx, u, chatID, roomID, pinnedMsgMap)
	}

	if eventID != "" {
		setRoomPinnedEvent(ctx, roomID, eventID)
	} else {
		// Сообщение закрепа еще не выгружено в Matrix — запрашиваем его у сервера MAX
		if u != nil {
			go func(targetUser *User, cID, pMsgID int64, targetRoom id.RoomID) {
				if getEventIDForMaxMsgID(pMsgID, targetRoom) == "" {
					log.Printf("[Pinned Message] Requesting pinned message %d from MAX for ChatID=%d", pMsgID, cID)
					bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					_ = targetUser.RequestChatHistory(bgCtx, cID, pMsgID, 1, 1, "")
				}
			}(u, chatID, pinnedMsgID, roomID)
		}
	}
}

// handleOutgoingMatrixPinnedEvents обрабатывает закрепление/открепление сообщений пользователем в Element
// и транслирует изменение в мессенджер MAX через Opcode 55 (PinMessage).
func handleOutgoingMatrixPinnedEvents(ctx context.Context, user *User, evt *event.Event, targetChatID int64) {
	if user == nil || user.MaxClient == nil || !user.MaxClient.IsConnected() || targetChatID == 0 {
		return
	}
	client := user.MaxClient
	var pinnedIDs []id.EventID
	if evt.Content.Parsed != nil {
		if pc, ok := evt.Content.Parsed.(*event.PinnedEventsEventContent); ok && pc != nil {
			pinnedIDs = pc.Pinned
		}
	}
	if len(pinnedIDs) == 0 && evt.Content.Raw != nil {
		if rawPinned, ok := evt.Content.Raw["pinned"].([]interface{}); ok {
			for _, item := range rawPinned {
				if idStr, ok := item.(string); ok && idStr != "" {
					pinnedIDs = append(pinnedIDs, id.EventID(idStr))
				}
			}
		}
	}

	var isDialog bool
	if user != nil {
		user.mu.RLock()
		cType := user.PortalChatTypes[targetChatID]
		if cType == "DIALOG" || (targetChatID > 0 && cType != "GROUP" && cType != "CHANNEL") {
			isDialog = true
		}
		user.mu.RUnlock()
	} else if targetChatID > 0 {
		isDialog = true
	}

	if isDialog {
		if len(pinnedIDs) > 0 {
			log.Printf("[Matrix Pin] ChatID=%d is a 1-on-1 dialog. MAX supports pins in groups and channels only. Retained locally in Matrix.", targetChatID)
			sendEncryptedNotice(ctx, evt.RoomID, "В мессенджере MAX закрепление поддерживается только в групповых чатах и каналах. В личном диалоге сообщение закреплено локально в Matrix.")
		}
		return
	}

	if len(pinnedIDs) > 0 {
		targetEventID := pinnedIDs[len(pinnedIDs)-1]
		targetMaxMsgID := getMaxMsgIDForEventID(targetEventID)
		if targetMaxMsgID == 0 {
			log.Printf("[Matrix Pin] Target EventID %s not found in mapping for ChatID=%d", targetEventID, targetChatID)
			return
		}
		log.Printf("[Matrix Pin] Pinning message in MAX: ChatID=%d MsgID=%d (EventID=%s)", targetChatID, targetMaxMsgID, targetEventID)
		err := client.PinMessage(targetChatID, targetMaxMsgID, true)
		if err != nil {
			log.Printf("[Matrix Pin Error] Failed to pin message %d in MAX: %v", targetMaxMsgID, err)
		}
	} else {
		log.Printf("[Matrix Unpin] Unpinning message in MAX: ChatID=%d", targetChatID)
		err := client.PinMessage(targetChatID, 0, false)
		if err != nil {
			log.Printf("[Matrix Unpin Error] Failed to unpin message in MAX: %v", err)
		}
	}
}
