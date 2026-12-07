package formatting

import (
	"strings"
	"testing"
)

func TestFormatMaxTextElementsAndMultiline(t *testing.T) {
	plain, htmlOut := FormatMaxText("Привет мир", []interface{}{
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

	_, multiHTML := FormatMaxText("<b>line1</b>\nline2", nil)
	if multiHTML != "&lt;b&gt;line1&lt;/b&gt;<br/>line2" {
		t.Fatalf("unexpected multiline html: %q", multiHTML)
	}
}
