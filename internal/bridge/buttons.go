package bridge

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/papaklim/mautrix-max/internal/cache"
	"github.com/papaklim/mautrix-max/pkg/maxgo"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

type rawButton struct {
	Text       string
	Type       string
	URL        string
	callbackID string
	payload    string
}

type menuKey struct {
	room  id.RoomID
	event id.EventID
}

type botMenu struct {
	owner   id.UserID
	viewer  int64
	chat    int64
	message int64
	buttons []rawButton
}

// Keep callback tokens strictly in memory with a TTL; never persist them to DB or logs.
var botMenus = cache.NewTTLCache[menuKey, *botMenu](2048, 24*time.Hour)
var activePresses = cache.NewTTLCache[menuKey, bool](256, 20*time.Second)
var menuChips = cache.NewTTLCache[menuKey, []id.EventID](2048, 24*time.Hour)

// Functional keycap reactions used as clickable Matrix reaction chips for inline bot menus.
var keycaps = []string{"1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣", "6️⃣", "7️⃣", "8️⃣", "9️⃣", "🔟"}

func inlineButtons(att map[string]any) []rawButton {
	kb, _ := att["keyboard"].(map[string]any)
	rows, _ := kb["buttons"].([]any)
	callback, _ := att["callbackId"].(string)
	var result []rawButton
	for _, row := range rows {
		buttons, _ := row.([]any)
		for _, item := range buttons {
			data, _ := item.(map[string]any)
			label, _ := data["text"].(string)
			typ, _ := data["type"].(string)
			link, _ := data["url"].(string)
			b := rawButton{
				Text: strings.Join(strings.Fields(label), " "),
				Type: strings.ToUpper(typ),
				URL:  strings.TrimSpace(link),
			}
			if payload, ok := data["payload"].(string); ok && b.Type == "CALLBACK" && callback != "" {
				b.callbackID = callback
				b.payload = payload
			}
			if b.Text != "" || b.URL != "" {
				result = append(result, b)
			}
		}
	}
	return result
}

func (u *User) buttonMenu(cid, mid, sender int64, forwarded bool) *botMenu {
	if u == nil || forwarded || cid == 0 || mid == 0 || sender == MaxSystemBotUserID {
		return nil
	}
	u.mu.RLock()
	defer u.mu.RUnlock()
	if !u.IsAuthed || u.MaxViewerID <= 0 || sender == u.MaxViewerID || u.PortalIgnored[cid] || u.PortalRooms[cid] == "" {
		return nil
	}
	kind := u.PortalChatTypes[cid]
	if kind == "CHANNEL" || kind == "BROADCAST" {
		return nil
	}
	return &botMenu{
		owner:   u.MXID,
		viewer:  u.MaxViewerID,
		chat:    cid,
		message: mid,
	}
}

func renderButtons(buttons []rawButton, menu *botMenu, chatID, msgID int64) string {
	var maxOpenURL string
	if chatID != 0 {
		if msgID != 0 {
			maxOpenURL = fmt.Sprintf("https://web.max.ru/%d/%d", chatID, msgID)
		} else {
			maxOpenURL = fmt.Sprintf("https://web.max.ru/%d", chatID)
		}
	}

	var lines []string
	for _, b := range buttons {
		label := html.EscapeString(b.Text)
		switch {
		case b.callbackID != "" && menu != nil && label != "":
			menu.buttons = append(menu.buttons, b)
			n := len(menu.buttons)
			lines = append(lines, fmt.Sprintf("%d. <b>%s</b>", n, label))
		case b.URL != "" && (b.Type == "LINK" || b.Type == ""):
			link := b.URL
			if !strings.Contains(link, ":") {
				link = "https://" + link
			}
			parsed, err := url.Parse(link)
			if err == nil && parsed.Hostname() != "" && (parsed.Scheme == "http" || parsed.Scheme == "https") {
				if label == "" {
					label = html.EscapeString(link)
				}
				lines = append(lines, fmt.Sprintf(`<a href="%s"><b>%s</b></a>`, html.EscapeString(link), label))
			} else if label != "" {
				lines = append(lines, label)
			}
		case label != "":
			if maxOpenURL != "" {
				lines = append(lines, fmt.Sprintf(`<i>[%s · <a href="%s">открыть в MAX</a>]</i>`, label, maxOpenURL))
			} else {
				lines = append(lines, "<i>["+label+" · открыть в MAX]</i>")
			}
		}
	}
	if menu != nil && len(menu.buttons) > 0 {
		lines = append(lines, "<i>Нажмите цифру в реакциях или ответьте на сообщение командой</i> <code>!кнопка 1</code>")
	}
	return strings.Join(lines, "<br/>")
}

func setBotMenu(ctx context.Context, key menuKey, menu *botMenu, live bool) {
	if key.event == "" {
		return
	}
	count := 0
	if menu == nil || len(menu.buttons) == 0 {
		botMenus.Delete(key)
	} else {
		botMenus.Store(key, menu)
		count = min(len(menu.buttons), len(keycaps))
	}
	if !live || as == nil {
		return
	}
	old, _ := menuChips.LoadAndDelete(key)
	chips := make([]id.EventID, count)
	copy(chips, old)
	for i := count; i < len(old); i++ {
		if old[i] != "" {
			_, _ = as.BotIntent().RedactEvent(ctx, key.room, old[i])
		}
	}
	for i, chip := range chips {
		if ctx.Err() != nil {
			break
		}
		if chip == "" {
			chips[i] = sendGhostE2EEReaction(ctx, key.room, key.event, keycaps[i], as.BotIntent(), 0)
		}
	}
	if count > 0 {
		menuChips.Store(key, chips)
	}
}

func keycapIndex(s string) int {
	for i, k := range keycaps {
		if s == k || s == strings.ReplaceAll(k, "\ufe0f", "") {
			return i + 1
		}
	}
	return 0
}

func handleButtonCommand(ctx context.Context, u *User, evt *event.Event, cid int64, body string) bool {
	clean := cleanMatrixReplyBody(strings.TrimSpace(body))
	fields := strings.Fields(clean)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "!кнопка") {
		return false
	}
	msg := evt.Content.AsMessage()
	var target id.EventID
	if msg != nil && msg.RelatesTo != nil && msg.RelatesTo.InReplyTo != nil {
		target = msg.RelatesTo.InReplyTo.EventID
	}
	if len(fields) != 2 || target == "" || msg == nil || msg.MsgType != event.MsgText || msg.NewContent != nil {
		sendEncryptedNotice(ctx, evt.RoomID, "Ответьте на сообщение с кнопками командой <code>!кнопка 1</code>.")
		return true
	}
	n, _ := strconv.Atoi(fields[1])
	go pressMenu(context.Background(), u, evt, cid, menuKey{evt.RoomID, target}, n)
	return true
}

func handleButtonReaction(ctx context.Context, u *User, evt *event.Event, cid int64, target id.EventID, emoji string) bool {
	n := keycapIndex(emoji)
	if n == 0 || target == "" {
		return false
	}
	key := menuKey{evt.RoomID, target}
	if _, ok := botMenus.Load(key); !ok && (u == nil || u.GetPortalChatType(cid) != "BOT") {
		return false
	}
	go pressMenu(context.Background(), u, evt, cid, key, n)
	return true
}

func (u *User) menuClient(key menuKey, cid int64, menu *botMenu) *maxgo.Client {
	u.mu.RLock()
	defer u.mu.RUnlock()
	if menu.owner != u.MXID || menu.viewer != u.MaxViewerID || !u.IsAuthed || menu.chat != cid || u.PortalRooms[cid] != key.room || u.PortalIgnored[cid] {
		return nil
	}
	return u.MaxClient
}

func pressMenu(ctx context.Context, u *User, evt *event.Event, cid int64, key menuKey, n int) {
	if u == nil || evt == nil || evt.Sender != u.MXID || evt.RoomID != key.room || !HasPermission(evt.Sender, PermissionUser) {
		return
	}
	if u.GetPortalRoom(cid) != key.room {
		return
	}
	menu, ok := botMenus.Load(key)
	if !ok || getEventIDForMaxMsgID(menu.message, key.room) != key.event {
		sendEncryptedNotice(ctx, key.room, "Меню устарело. Запросите у бота новое сообщение с кнопками.")
		return
	}
	if n < 1 || n > len(menu.buttons) {
		sendEncryptedNotice(ctx, key.room, "Такой кнопки в этом меню нет.")
		return
	}
	client := u.menuClient(key, cid, menu)
	if client == nil || !client.IsConnected() {
		sendEncryptedNotice(ctx, key.room, "Меню недоступно. Запросите его заново после подключения к MAX.")
		return
	}
	if current, _ := botMenus.Load(key); current != menu {
		return
	}
	if _, busy := activePresses.LoadOrStore(key, true); busy {
		return
	}
	defer activePresses.Delete(key)

	button := menu.buttons[n-1]
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result, err := client.PressCallback(callCtx, button.callbackID, button.payload)
	if u.menuClient(key, cid, menu) != client {
		return
	}
	if errors.Is(err, maxgo.ErrCallbackRejected) {
		sendEncryptedNotice(ctx, key.room, "MAX отклонил нажатие. Запросите новое меню.")
		return
	}
	if err != nil {
		sendEncryptedNotice(ctx, key.room, "MAX не подтвердил нажатие. Проверьте ответ бота перед повтором.")
		return
	}
	if msg, ok := result["message"].(map[string]any); ok && parseMaxInt64(msg["id"]) != 0 {
		chat, _ := result["chat"].(map[string]any)
		msgChatID, chatID := parseMaxInt64(msg["chatId"]), parseMaxInt64(chat["id"])
		if (msgChatID == 0 || msgChatID == cid) && (chatID == 0 || chatID == cid) {
			unlock := lockUserChat(u, cid)
			defer unlock()
			handleOpcodeMessage(ctx, u, &maxgo.Packet{
				Opcode:  maxgo.OpcodeRecvMessage,
				Payload: map[string]any{"chatId": cid, "message": msg},
			})
			return
		}
	}
	sendEncryptedNotice(ctx, key.room, fmt.Sprintf("Кнопка %d нажата.", n))
}
