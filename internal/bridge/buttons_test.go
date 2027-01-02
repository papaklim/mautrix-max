package bridge

import (
	"strings"
	"testing"
)

func TestInlineButtonsParseAndRender(t *testing.T) {
	att := map[string]any{
		"callbackId": "cb-42",
		"keyboard": map[string]any{
			"buttons": []any{
				[]any{
					map[string]any{"text": "  Confirm  ", "type": "CALLBACK", "payload": "yes"},
					map[string]any{"text": "Open site", "type": "LINK", "url": "https://example.org/test"},
					map[string]any{"text": "MiniApp", "type": "OPEN_APP"},
				},
			},
		},
	}
	btns := inlineButtons(att)
	if len(btns) != 3 {
		t.Fatalf("got %d buttons, want 3", len(btns))
	}
	if btns[0].callbackID != "cb-42" || btns[0].payload != "yes" || btns[0].Text != "Confirm" {
		t.Fatalf("unexpected callback button: %+v", btns[0])
	}

	menu := &botMenu{owner: "@alice:example.test", viewer: 10, chat: 55, message: 100}
	rendered := renderButtons(btns, menu, 55, 100)
	if len(menu.buttons) != 1 {
		t.Fatalf("menu registered %d callback buttons, want 1", len(menu.buttons))
	}
	for _, want := range []string{`1. <b>Confirm</b>`, `href="https://example.org/test"`, `<i>[MiniApp · <a href="https://web.max.ru/55/100">открыть в MAX</a>]</i>`, `!кнопка 1`} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered HTML missing %q:\n%s", want, rendered)
		}
	}

	// Without chatID, fallback remains plain italic text.
	plainRendered := renderButtons([]rawButton{{Text: "Copy code", Type: "OPEN_APP"}}, nil, 0, 0)
	if plainRendered != "<i>[Copy code · открыть в MAX]</i>" {
		t.Errorf("unexpected fallback without chatID: %q", plainRendered)
	}
}

func TestKeycapIndex(t *testing.T) {
	for i, tc := range []struct {
		emoji string
		want  int
	}{
		{"1️⃣", 1},
		{"1⃣", 1},
		{"5️⃣", 5},
		{"🔟", 10},
		{"👍", 0},
		{"", 0},
	} {
		if got := keycapIndex(tc.emoji); got != tc.want {
			t.Errorf("case %d: keycapIndex(%q) = %d, want %d", i, tc.emoji, got, tc.want)
		}
	}
}

func TestButtonMenuScope(t *testing.T) {
	u := NewUser(&DBUser{MXID: "@alice:example.test", MaxViewerID: 10, IsAuthed: true}, nil)
	u.PortalRooms[55] = "!dm:example.test"
	u.PortalChatTypes[55] = "BOT"
	u.PortalRooms[-77] = "!group:example.test"
	u.PortalChatTypes[-77] = "GROUP"
	u.PortalRooms[-88] = "!chan:example.test"
	u.PortalChatTypes[-88] = "CHANNEL"

	if u.buttonMenu(55, 100, 999, false) == nil {
		t.Fatal("expected bot DM menu to be enabled")
	}
	if u.buttonMenu(-77, 100, 999, false) == nil {
		t.Fatal("expected group menu to be enabled")
	}
	if u.buttonMenu(-88, 100, 999, false) != nil {
		t.Fatal("channel menu must be disabled")
	}
	if u.buttonMenu(55, 100, 999, true) != nil {
		t.Fatal("forwarded message menu must be disabled")
	}
	if u.buttonMenu(55, 100, 10, false) != nil {
		t.Fatal("self-sent message menu must be disabled")
	}
}
