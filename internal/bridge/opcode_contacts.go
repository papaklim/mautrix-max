package bridge

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	maxgo "github.com/papaklim/mautrix-max/pkg/maxgo"
	"maunium.net/go/mautrix/id"
)

// extractContactDisplayName извлекает наиболее полное отображаемое имя контакта из структуры MAX
// с обязательным учетом фамилии (firstName + " " + lastName), если она есть.
func extractContactDisplayName(cMap map[string]interface{}) string {
	if cMap == nil {
		return ""
	}

	buildFullName := func(nMap map[string]interface{}) string {
		first, _ := nMap["firstName"].(string)
		last, _ := nMap["lastName"].(string)
		nm, _ := nMap["name"].(string)
		first = strings.TrimSpace(first)
		last = strings.TrimSpace(last)
		nm = strings.TrimSpace(nm)

		if first != "" && last != "" {
			return first + " " + last
		}
		if nm != "" {
			if last != "" {
				words := strings.Fields(nm)
				hasLast := false
				for _, w := range words {
					if w == last {
						hasLast = true
						break
					}
				}
				if !hasLast {
					return nm + " " + last
				}
			}
			return nm
		}
		if first != "" {
			return first
		}
		return last
	}

	// 1. Приоритет списка names (CUSTOM -> ONEME -> PHONE -> любой другой)
	if namesList, ok := cMap["names"].([]interface{}); ok && len(namesList) > 0 {
		var customName, onemeName, phoneName, fallbackName string
		for _, n := range namesList {
			if nameMap, ok := n.(map[string]interface{}); ok {
				fullName := buildFullName(nameMap)
				if fullName == "" {
					continue
				}
				t, _ := nameMap["type"].(string)
				switch t {
				case "CUSTOM":
					if customName == "" {
						customName = fullName
					}
				case "ONEME":
					if onemeName == "" {
						onemeName = fullName
					}
				case "PHONE":
					if phoneName == "" {
						phoneName = fullName
					}
				default:
					if fallbackName == "" {
						fallbackName = fullName
					}
				}
			}
		}
		if customName != "" {
			return customName
		}
		if onemeName != "" {
			return onemeName
		}
		if phoneName != "" {
			return phoneName
		}
		if fallbackName != "" {
			return fallbackName
		}
	}

	// 2. Верхнеуровневые поля в cMap
	first, _ := cMap["firstName"].(string)
	last, _ := cMap["lastName"].(string)
	n, _ := cMap["name"].(string)
	first = strings.TrimSpace(first)
	last = strings.TrimSpace(last)
	n = strings.TrimSpace(n)

	if first != "" && last != "" {
		return first + " " + last
	}
	if n != "" {
		if last != "" {
			words := strings.Fields(n)
			hasLast := false
			for _, w := range words {
				if w == last {
					hasLast = true
					break
				}
			}
			if !hasLast {
				return n + " " + last
			}
		}
		return n
	}
	if first != "" {
		return first
	}
	if last != "" {
		return last
	}
	if desc, _ := cMap["description"].(string); strings.TrimSpace(desc) != "" {
		return strings.TrimSpace(desc)
	}
	return ""
}

// handleOpcodeContacts обрабатывает список контактов/чатов (Opcode 32 — GetChats).
func handleOpcodeContacts(ctx context.Context, u *User, pkt *maxgo.Packet) {
	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return
	}

	log.Printf("[Opcode 32] Payload keys: %v", func() []string {
		keys := make([]string, 0, len(payloadMap))
		for k := range payloadMap {
			keys = append(keys, k)
		}
		return keys
	}())

	if chatsList, ok := payloadMap["chats"].([]interface{}); ok {
		log.Printf("[Opcode 32] Found %d chats", len(chatsList))

		var replyRoom id.RoomID
		if u != nil {
			u.mu.Lock()
			replyRoom = u.ListChatsReplyRoom
			u.ListChatsReplyRoom = ""
			u.mu.Unlock()
		}

		if replyRoom != "" {
			var sb strings.Builder
			sb.WriteString("Список недавних чатов:\n\n")
			for i, item := range chatsList {
				if i >= 30 {
					break
				}
				cMap, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				var cID int64
				if extVal, ok := cMap["id"].(*maxgo.MaxExtValue); ok && extVal != nil {
					cID = extVal.Value
				} else if idVal, ok := cMap["id"].(int64); ok {
					cID = idVal
				}

				var title string
				if titleVal, ok := cMap["title"].(string); ok {
					title = titleVal
				} else {
					title = "Без названия"
				}

				chatType, _ := cMap["type"].(string)
				sb.WriteString(fmt.Sprintf("- `%d`: <b>%s</b> (%s)\n", cID, title, chatType))
			}
			sb.WriteString("\nСоздать портал: `bridge-chat <ID>`")
			sendEncryptedNotice(ctx, replyRoom, sb.String())
		}
	}

	contactList, _ := payloadMap["contacts"].([]interface{})
	log.Printf("[MAX Sync] Received %d contacts from Opcode 32", len(contactList))
	for _, item := range contactList {
		cMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		var cID int64
		if extVal, ok := cMap["id"].(*maxgo.MaxExtValue); ok && extVal != nil {
			cID = extVal.Value
		} else if idVal, ok := cMap["id"].(int64); ok {
			cID = idVal
		}
		if cID == 0 {
			continue
		}
		displayName := extractContactDisplayName(cMap)
		avatarURL := extractContactAvatarURL(cMap)

		isBot := false
		if opts, ok := cMap["options"].([]interface{}); ok {
			for _, o := range opts {
				if oStr, ok := o.(string); ok && (oStr == "BOT" || oStr == "OFFICIAL") {
					isBot = true
					break
				}
			}
		}

		if displayName != "" {
			contactNames.Store(cID, displayName)
			if globalDB != nil {
				_ = globalDB.SaveContact(cID, displayName, avatarURL)
			}
		}
		if avatarURL != "" {
			ghostAvatars.Store(cID, avatarURL)
		}
		if displayName != "" || avatarURL != "" {
			unresolvedContacts.Delete(cID)
		}
		if u != nil {
			u.mu.Lock()
			if avatarURL != "" {
				u.PortalAvatars[cID] = avatarURL
			}
			if isBot {
				u.PortalChatTypes[cID] = "BOT"
			} else if cID < 0 {
				u.PortalChatTypes[cID] = "GROUP"
			} else if u.PortalChatTypes[cID] == "" {
				u.PortalChatTypes[cID] = "DIALOG"
			}
			u.mu.Unlock()
			u.SavePortal(cID)
		}

		go func(userID int64, name, avURL string, contactIsBot bool) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			ghost := getGhostIntent(bgCtx, userID)
			if ghost != nil {
				syncGhostProfile(bgCtx, ghost, userID, name, avURL)
			}

			if name != "" {
				contactNames.Store(userID, name)
				if globalDB != nil {
					_ = globalDB.SaveContact(userID, name, avURL)
				}
				if u != nil {
					var updatedCIDs []int64
					u.mu.Lock()
					for cid, t := range u.PortalTitles {
						if strings.Contains(t, strconv.FormatInt(userID, 10)) {
							newTitle := strings.ReplaceAll(t, fmt.Sprintf("Пользователь %d", userID), name)
							u.PortalTitles[cid] = newTitle
							updatedCIDs = append(updatedCIDs, cid)
							contactNames.Store(cid, newTitle)
						}
					}
					u.mu.Unlock()
					for _, cid := range updatedCIDs {
						u.SavePortal(cid)
					}
				}
			}

			chatRange := func(fn func(dialogCID, mappedUID int64)) {
				if u != nil {
					u.ChatToUserID.Range(func(key, val interface{}) bool {
						fn(key.(int64), val.(int64))
						return true
					})
				} else {
					chatToUserID.Range(func(key, val interface{}) bool {
						fn(key.(int64), val.(int64))
						return true
					})
				}
			}

			chatRange(func(dialogCID, mappedUID int64) {
				if dialogCID > 0 && mappedUID == userID {
					if u != nil {
						u.mu.RLock()
						_, hasTitle := u.PortalTitles[dialogCID]
						rID, hasRoom := u.PortalRooms[dialogCID]
						_, hasType := u.PortalChatTypes[dialogCID]
						u.mu.RUnlock()
						// Чат принадлежит пользователю u, если он уже есть в его порталах (по названию, комнате или типу),
						// либо если по формуле XOR диалог связывает пользователя u и данный userID.
						isUserDialog := hasTitle || (hasRoom && rID != "") || hasType
						if !isUserDialog && u.MaxViewerID != 0 {
							isUserDialog = (u.MaxViewerID ^ userID) == dialogCID
						}
						if !isUserDialog {
							return
						}
					}
					log.Printf("[Opcode 32 Debug] Found 1-on-1 match: dialogCID=%d, mappedUID=%d, name=%q avURL=%q isBot=%v", dialogCID, mappedUID, name, avURL, contactIsBot)

					if u != nil {
						u.mu.Lock()
						if name != "" && !strings.HasPrefix(name, "Пользователь ") {
							u.PortalTitles[dialogCID] = name
						}
						if avURL != "" {
							u.PortalAvatars[dialogCID] = avURL
						}
						if contactIsBot {
							u.PortalChatTypes[dialogCID] = "BOT"
						} else if u.PortalChatTypes[dialogCID] == "" {
							u.PortalChatTypes[dialogCID] = "DIALOG"
						}
						u.mu.Unlock()
						u.SavePortal(dialogCID)
					}

					var roomID id.RoomID
					if u != nil {
						roomID = u.GetPortalRoom(dialogCID)
					}
					if roomID == "" && globalDB != nil {
						if p, err := globalDB.GetPortalByChatID(dialogCID); err == nil && p != nil {
							roomID = id.RoomID(p.RoomID)
						}
					}

					log.Printf("[Opcode 32 Debug] roomID=%q for dialogCID=%d, CreateDMs=%v", roomID, dialogCID, AppConfig.Sync.CreateDMs)

					if roomID != "" {
						if AppConfig.Bridge.AvatarBadge && avURL != "" {
							checkAndUpdatePortalAvatar(ctx, as, u, dialogCID, userID, name, roomID)
						} else {
							setRoomTitleAvatarAndTopic(ctx, roomID, name, avURL, "")
						}
					} else if AppConfig.Sync.CreateDMs {
						log.Printf("[Opcode 32] Creating deferred portal for dialog chatID=%d partnerID=%d title=%q", dialogCID, userID, name)
						newRoom := getOrCreatePortalRoom(ctx, as, u, dialogCID, name, "DIALOG", "")
						if newRoom != "" {
							setRoomTitleAvatarAndTopic(ctx, newRoom, name, avURL, "")
						}
					}
				}
			})
		}(cID, displayName, avatarURL, isBot)
	}
}

// handleOpcodeContactUpdate обрабатывает пуш-уведомление об изменении профиля контакта (Opcode 131).
// Сервер MAX отправляет этот пакет, когда контакт меняет имя или аватарку.
// Пакет содержит объект contact с полями: id, names[], baseUrl, baseRawUrl, photoId.
func handleOpcodeContactUpdate(ctx context.Context, u *User, pkt *maxgo.Packet) {
	if pkt.Cmd != 0 {
		return // Обрабатываем только push (cmd=0)
	}

	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return
	}

	contactMap, ok := payloadMap["contact"].(map[string]interface{})
	if !ok {
		log.Printf("[Opcode 131] No 'contact' key in payload")
		return
	}

	var contactID int64
	if extVal, ok := contactMap["id"].(*maxgo.MaxExtValue); ok && extVal != nil {
		contactID = extVal.Value
	} else if idVal, ok := contactMap["id"].(int64); ok {
		contactID = idVal
	}
	if contactID == 0 {
		return
	}

	// Извлекаем отображаемое имя контакта с учетом фамилии
	displayName := extractContactDisplayName(contactMap)

	// Извлекаем URL аватарки (предпочитаем baseRawUrl — без кропа)
	avatarURL := extractContactAvatarURL(contactMap)

	log.Printf(" [Opcode 131 ContactUpdate] ID=%d name=%q avatar=%q", contactID, displayName, avatarURL)

	// Обновляем кэш имени и базу данных
	if displayName != "" {
		contactNames.Store(contactID, displayName)
		if globalDB != nil {
			_ = globalDB.SaveContact(contactID, displayName, avatarURL)
		}
	}
	if avatarURL != "" {
		ghostAvatars.Store(contactID, avatarURL)
	}
	if displayName != "" || avatarURL != "" {
		unresolvedContacts.Delete(contactID)
	}

	// Обновляем ghost-профиль (аватарка ghost-пользователя @max_<id>:...)
	go func(userID int64, name, avURL string) {
		bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		ghost := getGhostIntent(bgCtx, userID)
		if ghost != nil {
			syncGhostProfile(bgCtx, ghost, userID, name, avURL)
		}

		// Находим все 1-on-1 комнаты, привязанные к этому контакту, и обновляем их
		viewerID := int64(0)
		if u != nil && u.MaxViewerID != 0 {
			viewerID = u.MaxViewerID
		}
		if viewerID == 0 {
			return
		}

		// Прямой расчёт DialogID = ViewerID ^ ContactID
		dialogCID := viewerID ^ userID

		// Обновляем состояние пользователя
		if u != nil {
			u.mu.Lock()
			if name != "" {
				contactNames.Store(dialogCID, name)
				u.PortalTitles[dialogCID] = name
			}
			if avURL != "" {
				u.PortalAvatars[dialogCID] = avURL
			}
			u.mu.Unlock()
			u.SavePortal(dialogCID)
		}

		// Обновляем комнату Matrix (название + брендированная аватарка)
		roomID := u.GetPortalRoom(dialogCID)
		if roomID == "" && globalDB != nil {
			if p, err := globalDB.GetPortalByChatID(dialogCID); err == nil && p != nil {
				roomID = id.RoomID(p.RoomID)
			}
		}

		if roomID != "" {
			log.Printf("[Opcode 131] Updating room %s for contact %d (dialog %d)", roomID, userID, dialogCID)
			if AppConfig.Bridge.AvatarBadge && avURL != "" {
				checkAndUpdatePortalAvatar(ctx, as, u, dialogCID, userID, name, roomID)
			} else {
				setRoomTitleAvatarAndTopic(ctx, roomID, name, avURL, "")
			}
		}

		// Также ищем по chatToUserID на случай нестандартного маппинга
		chatToUserID.Range(func(key, val interface{}) bool {
			dCID := key.(int64)
			mappedUID := val.(int64)
			if dCID > 0 && mappedUID == userID && dCID != dialogCID {
				rID := u.GetPortalRoom(dCID)
				if rID == "" && globalDB != nil {
					if p, err := globalDB.GetPortalByChatID(dCID); err == nil && p != nil {
						rID = id.RoomID(p.RoomID)
					}
				}
				if rID != "" {
					log.Printf("[Opcode 131] Also updating room %s for alt dialog %d", rID, dCID)
					if AppConfig.Bridge.AvatarBadge && avURL != "" {
						checkAndUpdatePortalAvatar(ctx, as, u, dCID, userID, name, rID)
					} else {
						setRoomTitleAvatarAndTopic(ctx, rID, name, avURL, "")
					}
				}
			}
			return true
		})
	}(contactID, displayName, avatarURL)
}

// processChatUpdate извлекает метаданные чата из chatMap (приходящего в Opcode 135 или Opcode 128)
// и обновляет состояние портала в памяти моста и базе данных PostgreSQL.
func processChatUpdate(ctx context.Context, u *User, chatMap map[string]interface{}) int64 {
	if chatMap == nil {
		return 0
	}

	var chatID int64
	if extVal, ok := chatMap["id"].(*maxgo.MaxExtValue); ok && extVal != nil {
		chatID = extVal.Value
	} else if idVal, ok := chatMap["id"].(int64); ok {
		chatID = idVal
	} else if cidVal := parseMaxInt64(chatMap["cid"]); cidVal != 0 {
		chatID = cidVal
	}
	if chatID == 0 {
		return 0
	}

	rawChatType, _ := chatMap["type"].(string)
	title, _ := chatMap["title"].(string)
	description, _ := chatMap["description"].(string)
	status, _ := chatMap["status"].(string)

	if chatID < 0 || rawChatType == "GROUP" || rawChatType == "CHANNEL" || rawChatType == "CHAT" {
		if chatID > 0 {
			chatID = -chatID
		}
	}

	if status == "CLOSED" || status == "DELETED" || status == "LEFT" {
		log.Printf("[Chat %s] ChatID=%d is %s in MAX. Purging from portals and Matrix...", status, chatID, status)
		var rID id.RoomID
		if u != nil {
			rID = u.GetPortalRoom(chatID)
			if rID == "" {
				rID = u.GetPortalRoom(-chatID)
			}
			u.DeletePortal(chatID)
			if chatID < 0 {
				u.DeletePortal(-chatID)
			}
		}

		if rID != "" {
			go cleanSinglePortalRoom(context.Background(), rID, chatID, true)
		}
		return chatID
	}

	baseIconUrl, _ := chatMap["baseIconUrl"].(string)
	if baseIconUrl == "" {
		baseIconUrl, _ = chatMap["baseRawIconUrl"].(string)
	}

	hasBots, _ := chatMap["hasBots"].(bool)
	var isServiceChat bool
	if optsMap, ok := chatMap["options"].(map[string]interface{}); ok && optsMap != nil {
		if sChat, ok := optsMap["SERVICE_CHAT"].(bool); ok && sChat {
			isServiceChat = true
		}
	}

	cType := "DIALOG"
	if isServiceChat || hasBots || isMaxSystemBotChatIDForUser(u, chatID) {
		cType = "BOT"
	} else if chatID < 0 || rawChatType == "GROUP" || rawChatType == "CHANNEL" || rawChatType == "CHAT" {
		cType = "GROUP"
	}

	// Если это 1-on-1 диалог (DIALOG), извлекаем ID собеседника из participants
	myViewerID := int64(0)
	if u != nil && u.MaxViewerID != 0 {
		myViewerID = u.MaxViewerID
	}
	var partnerID int64
	if partsMap, ok := chatMap["participants"].(map[string]interface{}); ok && partsMap != nil {
		for uidStr := range partsMap {
			if uid, err := strconv.ParseInt(uidStr, 10, 64); err == nil && uid > 0 && uid != myViewerID {
				partnerID = uid
				chatToUserID.Store(chatID, partnerID)
				if u != nil {
					u.ChatToUserID.Store(chatID, partnerID)
				}
				break
			}
		}
	}

	var savedTitle string
	var roomID id.RoomID
	if u != nil {
		u.mu.Lock()
		u.PortalChatTypes[chatID] = cType
		if title != "" {
			u.PortalTitles[chatID] = title
			contactNames.Store(chatID, title)
		}
		if baseIconUrl != "" {
			u.PortalAvatars[chatID] = baseIconUrl
		}
		if description != "" {
			u.PortalTopics[chatID] = description
		}
		savedTitle = u.PortalTitles[chatID]
		roomID = u.PortalRooms[chatID]
		u.mu.Unlock()
		u.SavePortal(chatID)
	}

	chatLink := parseMaxString(chatMap["link"])
	if chatLink == "" {
		chatLink = parseMaxString(chatMap["chatLink"])
	}
	if chatLink == "" {
		if sName := parseMaxString(chatMap["shortName"]); sName != "" {
			chatLink = "https://max.ru/" + strings.TrimPrefix(sName, "@")
		}
	}
	if u != nil && chatLink != "" {
		u.SetPortalLink(chatID, chatLink)
	}

	log.Printf("[ChatUpdate Processed] ChatID=%d (type=%s, partnerID=%d) title=%q icon=%q",
		chatID, cType, partnerID, savedTitle, baseIconUrl)

	// Если имя контакта еще не известно, сразу же запрашиваем профиль через Opcode 32 без задержек
	if (savedTitle == "" || strings.HasPrefix(savedTitle, "Пользователь ")) && partnerID != 0 {
		go func(pID int64, usr *User) {
			var client *maxgo.Client
			if usr != nil && usr.MaxClient != nil && usr.MaxClient.IsConnected() {
				client = usr.MaxClient
			}
			if client != nil && client.IsConnected() {
				log.Printf("[ChatUpdate] Triggering instant profile lookup for partnerID=%d in ChatID=%d (Opcode 32)", pID, chatID)
				_ = client.GetChatsWithIDs(1, []int64{pID})
			}
		}(partnerID, u)
	}

	if roomID != "" && savedTitle != "" {
		go setRoomTitleAvatarAndTopic(ctx, roomID, savedTitle, baseIconUrl, description)
	}
	if roomID != "" {
		go syncChatPinnedMessage(ctx, u, chatID, roomID, chatMap)
	}

	lastReactedMsgID := parseMaxInt64(chatMap["lastReactedMessageId"])
	lastReaction, _ := chatMap["lastReaction"].(string)
	if lastReactedMsgID != 0 && lastReaction != "" && roomID != "" {
		targetEvtID := getEventIDForMaxMsgID(lastReactedMsgID, roomID)
		if targetEvtID != "" {
			ghostID := chatID
			if partnerID != 0 {
				ghostID = partnerID
			}
			rxnIntent := getGhostIntent(ctx, ghostID)
			if rxnIntent == nil {
				rxnIntent = as.BotIntent()
			}
			go syncReactionWithMatrix(ctx, roomID, targetEvtID, lastReactedMsgID, chatID, lastReaction, rxnIntent, false)
		}
	}

	return chatID
}

// handleOpcodeChatUpdate обрабатывает пуш-уведомление об изменении чата или создании нового диалога (Opcode 135).
// Сервер MAX отправляет этот пакет, когда меняется название, иконка, описание или появляется новый диалог.
func handleOpcodeChatUpdate(ctx context.Context, u *User, pkt *maxgo.Packet) {
	if pkt.Cmd != 0 {
		return
	}

	payloadMap, ok := pkt.Payload.(map[string]interface{})
	if !ok {
		return
	}

	chatMap, ok := payloadMap["chat"].(map[string]interface{})
	if !ok {
		log.Printf("[Opcode 135] No 'chat' key in payload")
		return
	}

	processChatUpdate(ctx, u, chatMap)
}

