package bridge

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"maunium.net/go/mautrix/id"
)

type chatEntry struct {
	id       int64
	title    string
	roomID   id.RoomID
	chatType string
}

func getSortedChatEntries(u *User) (groups, direct, bots []chatEntry) {
	if u == nil {
		return
	}
	u.mu.RLock()
	viewerID := u.MaxViewerID
	portalTitles := make(map[int64]string, len(u.PortalTitles))
	for cid, title := range u.PortalTitles {
		portalTitles[cid] = title
	}
	portalRooms := make(map[int64]id.RoomID, len(u.PortalRooms))
	for cid, rid := range u.PortalRooms {
		portalRooms[cid] = rid
	}
	portalTypes := make(map[int64]string, len(u.PortalChatTypes))
	for cid, ct := range u.PortalChatTypes {
		portalTypes[cid] = ct
	}
	u.mu.RUnlock()

	for cid, title := range portalTitles {
		if isSavedMessagesChatIDForUser(u, cid) {
			title = SavedMessagesTitle
		} else {
			// Вычисляем идентификатор собеседника для 1-on-1 диалога
			var partnerID int64
			if viewerID != 0 && cid > 0 {
				partnerID = viewerID ^ cid
			}
			if partnerID == 0 && cid > 0 {
				if mappedUID, ok := u.ChatToUserID.Load(cid); ok {
					partnerID = mappedUID.(int64)
				}
			}

			if partnerID != 0 {
				if cName, ok := contactNames.Load(partnerID); ok && cName.(string) != "" {
					title = cName.(string)
				} else if globalDB != nil {
					if name, _, err := globalDB.GetContact(partnerID); err == nil && name != "" {
						title = name
						contactNames.Store(partnerID, title)
					}
				}
			}

			if title == "" {
				if name, ok := getKnownContactTitleForUser(u, cid); ok && name != "" {
					title = name
				}
			}

			if title == "" && cid > 0 {
				if partnerID != 0 {
					title = fmt.Sprintf("Пользователь %d", partnerID)
				} else {
					title = fmt.Sprintf("Диалог %d", cid)
				}
			}
		}

		if title == "" {
			if cid < 0 {
				title = fmt.Sprintf("Группа %d", -cid)
			} else {
				title = fmt.Sprintf("Чат %d", cid)
			}
		}

		roomID := portalRooms[cid]
		cType := portalTypes[cid]
		entry := chatEntry{id: cid, title: title, roomID: roomID, chatType: cType}

		if cType == "BOT" || isMaxSystemBotChatIDForUser(u, cid) {
			bots = append(bots, entry)
		} else if cid < 0 || cType == "GROUP" {
			groups = append(groups, entry)
		} else {
			direct = append(direct, entry)
		}
	}

	sortChats := func(list []chatEntry) {
		sort.Slice(list, func(i, j int) bool {
			if isSavedMessagesChatIDForUser(u, list[i].id) {
				return true
			}
			if isSavedMessagesChatIDForUser(u, list[j].id) {
				return false
			}
			return list[i].title < list[j].title
		})
	}
	sortChats(groups)
	sortChats(direct)
	sortChats(bots)
	return groups, direct, bots
}

func getChatByListIndex(u *User, idx int) int64 {
	if u != nil {
		return u.GetChatByListIndex(idx)
	}
	return 0
}

func parseChatTargets(u *User, arg string) []int64 {
	arg = strings.TrimSpace(arg)
	arg = strings.Trim(arg, "\"'`")
	if arg == "" || u == nil {
		return nil
	}

	var targets []int64
	seen := make(map[int64]bool)

	addID := func(idVal int64) {
		if idVal != 0 && !seen[idVal] {
			seen[idVal] = true
			targets = append(targets, idVal)
		}
	}

	// 1. Диапазоны вида "1-5" или "1 - 5" (не держим u.mu во избежание рекурсивной блокировки в RebuildChatListIndex)
	if strings.Contains(arg, "-") && !strings.HasPrefix(arg, "-") {
		parts := strings.SplitN(arg, "-", 2)
		startStr := strings.TrimSpace(parts[0])
		endStr := strings.TrimSpace(parts[1])
		start, err1 := strconv.Atoi(startStr)
		end, err2 := strconv.Atoi(endStr)
		if err1 == nil && err2 == nil && start > 0 && end >= start {
			for i := start; i <= end; i++ {
				if cid := getChatByListIndex(u, i); cid != 0 {
					addID(cid)
				}
			}
			if len(targets) > 0 {
				return targets
			}
		}
	}

	// 2. Списки через запятую или пробел (например "1, 3, 5" или "1 3 5")
	normalized := strings.ReplaceAll(arg, ",", " ")
	tokens := strings.Fields(normalized)
	allTokensNumeric := len(tokens) > 0
	for _, tok := range tokens {
		if _, err := strconv.Atoi(tok); err != nil {
			allTokensNumeric = false
			break
		}
	}

	if allTokensNumeric {
		for _, tok := range tokens {
			num, _ := strconv.Atoi(tok)
			if cid := getChatByListIndex(u, num); cid != 0 {
				addID(cid)
			}
		}
		if len(targets) > 0 {
			return targets
		}
	}

	u.mu.RLock()
	defer u.mu.RUnlock()

	// 3. Прямой ChatID (положительный или отрицательный)
	if cid, err := strconv.ParseInt(arg, 10, 64); err == nil {
		if _, exists := u.PortalTitles[cid]; exists {
			addID(cid)
			return targets
		}
		if _, exists := u.PortalTitles[-cid]; exists {
			addID(-cid)
			return targets
		}
	}

	// 4. Matrix RoomID (!xxx)
	if strings.HasPrefix(arg, "!") {
		rid := id.RoomID(arg)
		if cid := GetChatIDForRoom(rid); cid != 0 {
			addID(cid)
			return targets
		}
		for cid, r := range u.PortalRooms {
			if r == rid {
				addID(cid)
				return targets
			}
		}
	}

	// 5. Поиск по части названия (case-insensitive)
	argLower := strings.ToLower(arg)
	for cid, title := range u.PortalTitles {
		if strings.ToLower(title) == argLower {
			addID(cid)
			return targets
		}
	}
	for cid, title := range u.PortalTitles {
		if strings.Contains(strings.ToLower(title), argLower) {
			addID(cid)
		}
	}

	return targets
}

// splitArgsRespectingQuotes делит строку на аргументы с учетом кавычек "..." и '...'
func splitArgsRespectingQuotes(s string) []string {
	var args []string
	var current strings.Builder
	inQuotes := false
	quoteChar := rune(0)

	for _, r := range s {
		if inQuotes {
			if r == quoteChar {
				inQuotes = false
			} else {
				current.WriteRune(r)
			}
		} else {
			if r == '"' || r == '\'' {
				inQuotes = true
				quoteChar = r
			} else if r == ' ' || r == '\t' {
				if current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
				}
			} else {
				current.WriteRune(r)
			}
		}
	}
	if current.Len() > 0 {
		args = append(args, current.String())
	}
	return args
}


