package bridge

import "github.com/papaklim/mautrix-max/internal/formatting"

// formatMaxText делегирует форматирование MAX-разметки в пакет internal/formatting.
func formatMaxText(rawText string, elements []interface{}) (plainText, htmlText string) {
	return formatting.FormatMaxText(rawText, elements)
}
