package formatting

import (
	"fmt"
	"html"
	"strings"
	"unicode"
	"unicode/utf16"

	maxgo "github.com/papaklim/mautrix-max/pkg/maxgo"
)

type maxElement struct {
	Type       string
	From       int
	Length     int
	URL        string
	EntityName string
}

func parseInt64(v interface{}) int64 {
	if v == nil {
		return 0
	}
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case float64:
		return int64(val)
	case uint64:
		return int64(val)
	case string:
		var n int64
		fmt.Sscanf(val, "%d", &n)
		return n
	case *maxgo.MaxExtValue:
		if val != nil {
			return val.Value
		}
	case maxgo.MaxExtValue:
		return val.Value
	case map[string]interface{}:
		if innerVal, ok := val["Value"]; ok {
			return parseInt64(innerVal)
		}
	default:
		var n int64
		fmt.Sscanf(fmt.Sprintf("%v", v), "%d", &n)
		return n
	}
	return 0
}

// FormatMaxText преобразует сырой текст MAX с массивом elements (в кодовых единицах UTF-16)
// в plainText и HTML для Matrix.
func FormatMaxText(rawText string, elements []interface{}) (plainText, htmlText string) {
	plainText = rawText
	if len(rawText) == 0 {
		return "", ""
	}

	if len(elements) == 0 {
		if strings.Contains(rawText, "\n") {
			escaped := html.EscapeString(rawText)
			return rawText, strings.ReplaceAll(escaped, "\n", "<br/>")
		}
		return rawText, ""
	}

	var parsedElements []maxElement
	for _, el := range elements {
		elMap, ok := el.(map[string]interface{})
		if !ok {
			continue
		}
		eType, _ := elMap["type"].(string)
		if eType == "" {
			continue
		}
		from := int(parseInt64(elMap["from"]))
		length := int(parseInt64(elMap["length"]))
		if length <= 0 {
			continue
		}

		var linkURL string
		if attrs, ok := elMap["attributes"].(map[string]interface{}); ok {
			if u, ok := attrs["url"].(string); ok && u != "" {
				linkURL = u
			}
		}
		if linkURL == "" {
			if u, ok := elMap["url"].(string); ok && u != "" {
				linkURL = u
			}
		}
		eName, _ := elMap["entityName"].(string)

		parsedElements = append(parsedElements, maxElement{
			Type:       eType,
			From:       from,
			Length:     length,
			URL:        linkURL,
			EntityName: eName,
		})
	}

	if len(parsedElements) == 0 {
		if strings.Contains(rawText, "\n") {
			escaped := html.EscapeString(rawText)
			return rawText, strings.ReplaceAll(escaped, "\n", "<br/>")
		}
		return rawText, ""
	}

	// MAX передает from/length в UTF-16 code units (спецификация JavaScript web-клиента).
	u16 := utf16.Encode([]rune(rawText))
	totalLen := len(u16)

	openTags := make(map[int][]string)
	closeTags := make(map[int][]string)

	for _, el := range parsedElements {
		start := el.From
		end := el.From + el.Length
		if start < 0 {
			start = 0
		}
		if start >= totalLen {
			continue
		}
		if end > totalLen {
			end = totalLen
		}
		if start >= end {
			continue
		}

		var openTag, closeTag string
		switch el.Type {
		case "LINK":
			u := el.URL
			if u != "" {
				if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "mailto:") {
					u = "https://" + u
				}
				openTag = fmt.Sprintf("<a href=\"%s\">", html.EscapeString(u))
				closeTag = "</a>"
			}
		case "STRONG":
			openTag = "<b>"
			closeTag = "</b>"
		case "EMPHASIZED", "ITALIC":
			openTag = "<i>"
			closeTag = "</i>"
		case "UNDERLINE":
			openTag = "<u>"
			closeTag = "</u>"
		case "STRIKETHROUGH":
			openTag = "<s>"
			closeTag = "</s>"
		case "CODE":
			openTag = "<code>"
			closeTag = "</code>"
		case "USER_MENTION":
			if el.EntityName != "" {
				openTag = fmt.Sprintf("<a href=\"https://max.ru/%s\">", html.EscapeString(el.EntityName))
				closeTag = "</a>"
			}
		}

		if openTag != "" {
			openTags[start] = append(openTags[start], openTag)
			closeTags[end] = append([]string{closeTag}, closeTags[end]...)
		}
	}

	var sb strings.Builder
	for i := 0; i <= totalLen; i++ {
		if tags, ok := closeTags[i]; ok {
			for _, t := range tags {
				sb.WriteString(t)
			}
		}
		if tags, ok := openTags[i]; ok {
			for _, t := range tags {
				sb.WriteString(t)
			}
		}
		if i < totalLen {
			if utf16.IsSurrogate(rune(u16[i])) && i+1 < totalLen {
				r := utf16.DecodeRune(rune(u16[i]), rune(u16[i+1]))
				if r != unicode.ReplacementChar {
					sb.WriteString(html.EscapeString(string(r)))
					i++
					continue
				}
			}
			r := utf16.Decode([]uint16{u16[i]})
			if len(r) > 0 {
				ch := string(r)
				if ch == "\n" {
					sb.WriteString("<br/>")
				} else {
					sb.WriteString(html.EscapeString(ch))
				}
			}
		}
	}

	return plainText, sb.String()
}
