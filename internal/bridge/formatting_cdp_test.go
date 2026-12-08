package bridge

import (
	"context"
	"strings"
	"sync"
	"testing"

	"maunium.net/go/mautrix/id"
)

func TestFormatMaxTextElementsAndUTF16(t *testing.T) {
	plain, htmlOut := formatMaxText("Привет мир", []interface{}{
		map[string]interface{}{
			"type":   "STRONG",
			"from":   int64(0),
			"length": int64(6),
		},
		map[string]interface{}{
			"type":   "LINK",
			"from":   int64(7),
			"length": int64(3),
			"attributes": map[string]interface{}{
				"url": "https://example.com",
			},
		},
	})
	if plain != "Привет мир" {
		t.Fatalf("unexpected plain text: %q", plain)
	}
	if !strings.Contains(htmlOut, "<b>Привет</b>") {
		t.Fatalf("expected bold tag in html: %q", htmlOut)
	}
	if !strings.Contains(htmlOut, `<a href="https://example.com">мир</a>`) {
		t.Fatalf("expected link tag in html: %q", htmlOut)
	}

	// Multiline text without elements must escape HTML and convert newlines to <br/>.
	_, multiHTML := formatMaxText("<b>line1</b>\nline2", nil)
	if multiHTML != "&lt;b&gt;line1&lt;/b&gt;<br/>line2" {
		t.Fatalf("unexpected multiline html: %q", multiHTML)
	}
}

func TestCDPLoginSessionsIsolatedPerUser(t *testing.T) {
	alice := id.UserID("@alice:example.com")
	bob := id.UserID("@bob:example.com")

	_, cancelAlice := context.WithCancel(context.Background())
	_, cancelBob := context.WithCancel(context.Background())

	sessAlice := startCDPSession(alice, cancelAlice)
	sessBob := startCDPSession(bob, cancelBob)
	defer finishCDPSession(alice, sessAlice)
	defer finishCDPSession(bob, sessBob)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		SetPendingSMSCode(alice, "111111")
		SetPending2FAPassword(alice, "alice-pwd")
		SetPendingRegistrationName(alice, "Alice Smith")
	}()
	go func() {
		defer wg.Done()
		SetPendingSMSCode(bob, "222222")
		SetPending2FAPassword(bob, "bob-pwd")
		SetPendingRegistrationName(bob, "Bob Jones")
	}()
	wg.Wait()

	sessAlice.mu.Lock()
	aCode, aPwd, aFirst, aLast := sessAlice.smsCode, sessAlice.twoFAPassword, sessAlice.firstName, sessAlice.lastName
	sessAlice.mu.Unlock()

	sessBob.mu.Lock()
	bCode, bPwd, bFirst, bLast := sessBob.smsCode, sessBob.twoFAPassword, sessBob.firstName, sessBob.lastName
	sessBob.mu.Unlock()

	if aCode != "111111" || aPwd != "alice-pwd" || aFirst != "Alice" || aLast != "Smith" {
		t.Fatalf("alice session corrupted: code=%q pwd=%q name=%q %q", aCode, aPwd, aFirst, aLast)
	}
	if bCode != "222222" || bPwd != "bob-pwd" || bFirst != "Bob" || bLast != "Jones" {
		t.Fatalf("bob session corrupted: code=%q pwd=%q name=%q %q", bCode, bPwd, bFirst, bLast)
	}

	if !CancelLogin(alice) {
		t.Fatalf("expected CancelLogin(alice) to return true")
	}
	if getCDPSession(alice) != nil {
		t.Fatalf("expected alice session to be removed after cancel")
	}
	if getCDPSession(bob) == nil {
		t.Fatalf("expected bob session to remain active after cancelling alice")
	}
}
