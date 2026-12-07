package bridge

import (
	"context"
	"log"

	maxgo "github.com/papaklim/mautrix-max/pkg/maxgo"
	"maunium.net/go/mautrix/id"
)

// handleOpcodeReadReceipt обрабатывает уведомления о прочтении из MAX (Opcode 130).
func handleOpcodeReadReceipt(ctx context.Context, u *User, pkt *maxgo.Packet) {
	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return
	}

	chatID := parseMaxInt64(payloadMap["chatId"])
	userID := parseMaxInt64(payloadMap["userId"])
	setAsUnread, _ := payloadMap["setAsUnread"].(bool)

	log.Printf("[Opcode 130 DEBUG] chatId type=%T, userId type=%T", payloadMap["chatId"], payloadMap["userId"])
	log.Printf("[Opcode 130 DEBUG] parsed chatID=%d, userID=%d, setAsUnread=%v", chatID, userID, setAsUnread)

	if chatID != 0 && userID != 0 && !setAsUnread {
		var roomID id.RoomID
		var lastEventID id.EventID
		var lastMsgID int64
		if u != nil {
			u.mu.RLock()
			roomID = u.PortalRooms[chatID]
			lastEventID = u.PortalLastEvent[chatID]
			lastMsgID = u.PortalLastMsgID[chatID]
			u.mu.RUnlock()
		}

		if lastEventID == "" && lastMsgID != 0 && roomID != "" {
			lastEventID = getEventIDForMaxMsgID(lastMsgID, roomID)
		}

		myViewerID := int64(0)
		if u != nil && u.MaxViewerID != 0 {
			myViewerID = u.MaxViewerID
		}

		if myViewerID != 0 && userID == myViewerID {
			// Это отметка о прочтении самим пользователем (например, в официальном клиенте MAX).
			// Пользователь уже в комнате под своим основным аккаунтом (u.MXID).
			// Ни в коем случае не создаем и не приглашаем ghost-пользователя самого себя!
			if u != nil && u.MXID != "" && roomID != "" && lastEventID != "" {
				userIntent := as.Intent(u.MXID)
				_ = userIntent.MarkRead(ctx, roomID, lastEventID)
				log.Printf("[MAX -> Matrix Read Receipt] User %s marked %s as read in %s", u.MXID, lastEventID, roomID)
			}
			return
		}

		if userID > 0 {
			recordContactActivity(userID)
		}

		if roomID != "" && lastEventID != "" {
			ghost := getGhostIntent(ctx, userID)
			if ghost != nil {
				ensureGhostInRoom(ctx, ghost, roomID)
				err := ghost.MarkRead(ctx, roomID, lastEventID)
				if err != nil {
					log.Printf("[MAX -> Matrix Read Receipt] Failed to mark read for %d in %s (event %s): %v", userID, roomID, lastEventID, err)
				} else {
					log.Printf("[MAX -> Matrix Read Receipt] Marked %s as read by %d in %s", lastEventID, userID, roomID)
				}
			}
		} else {
			log.Printf("[MAX -> Matrix Read Receipt WARNING] Could not find event to mark read for chatID=%d (roomID=%s, lastEventID=%s, lastMsgID=%d)", chatID, roomID, lastEventID, lastMsgID)
		}
	}
}
