package bridge

import (
	"context"
	"time"

	"maunium.net/go/mautrix/id"
	maxgo "github.com/papaklim/mautrix-max/pkg/maxgo"
)

// handleOpcodeTyping обрабатывает уведомления о наборе текста из MAX (Opcode 65 / Opcode 129 — NOTIF_TYPING).
// Когда собеседник набирает текст в MAX, ghost-пользователь показывает «печатает...» в Matrix.
func handleOpcodeTyping(ctx context.Context, u *User, pkt *maxgo.Packet) {
	if u == nil {
		return
	}
	if pkt.Cmd == 1 {
		return
	}
	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return
	}

	chatID := parseMaxInt64(payloadMap["chatId"])
	if chatID == 0 {
		chatID = parseMaxInt64(payloadMap["cid"])
	}
	userID := parseMaxInt64(payloadMap["userId"])
	if userID == 0 {
		userID = parseMaxInt64(payloadMap["sender"])
	}
	if userID == 0 {
		userID = parseMaxInt64(payloadMap["senderId"])
	}
	if userID == 0 {
		userID = chatID
	}
	myViewerID := int64(0)
	if u != nil && u.MaxViewerID != 0 {
		myViewerID = u.MaxViewerID
	}

	if chatID == 0 || (myViewerID != 0 && userID == myViewerID) {
		return
	}

	var roomID id.RoomID
	if u != nil {
		roomID = u.GetPortalRoom(chatID)
	}

	if roomID == "" {
		return
	}

	// 1. Попробуем найти реальный userID собеседника по chatID через u.ChatToUserID / XOR / chatToUserID (для 1-on-1 диалогов)
	var targetUID int64
	if u != nil {
		if mappedUID, ok := u.ChatToUserID.Load(chatID); ok {
			if uid, okUID := mappedUID.(int64); okUID && uid != 0 {
				targetUID = uid
			}
		}
		if targetUID == 0 && u.MaxViewerID != 0 && chatID > 0 {
			partnerID := u.MaxViewerID ^ chatID
			if partnerID != 0 {
				targetUID = partnerID
			}
		}
	}
	if targetUID == 0 {
		if mappedUID, ok := chatToUserID.Load(chatID); ok {
			if uid, ok := mappedUID.(int64); ok && uid != 0 {
				targetUID = uid
			}
		}
	}
	if targetUID == 0 && userID != 0 {
		targetUID = userID
	}
	if targetUID == 0 {
		targetUID = chatID
	}

	if targetUID == 0 {
		return
	}

	if targetUID > 0 {
		recordContactActivity(targetUID)
	}

	var ghostMXID id.UserID
	if targetUID < 0 {
		ghostMXID = getChannelGhostMXID(targetUID)
	} else {
		ghostMXID = getGhostMXID(targetUID)
	}

	// Отправляем typing только если ghost уже состоит в комнате Matrix.
	// Не инвайтим ghost'а в комнату ради одного лишь события набора текста
	// и не регистрируем/не опрашиваем профиль для тех, кто не в комнате.
	if !isUserInRoom(ctx, ghostMXID, roomID) {
		return
	}

	ghost := getGhostIntent(ctx, targetUID)
	if ghost != nil {
		_, err := ghost.UserTyping(ctx, roomID, true, 5*time.Second)
		if err != nil {
			debugLog("[MAX -> Matrix Typing ERROR] UserID=%d ChatID=%d Room=%s: %v", userID, chatID, roomID, err)
		} else {
			debugLog("[MAX -> Matrix Typing SUCCESS] UserID=%d is typing in ChatID=%d (room %s)", userID, chatID, roomID)
		}
	}
}

