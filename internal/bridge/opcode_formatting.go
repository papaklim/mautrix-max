package bridge

import "github.com/papaklim/mautrix-max/internal/formatting"

// formatMaxText delegates MAX markup conversion to internal/formatting.
func formatMaxText(rawText string, elements []interface{}) (plainText, htmlText string) {
	return formatting.FormatMaxText(rawText, elements)
}
