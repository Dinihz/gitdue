package report

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Escape makes text safe for a terminal: a folder name may hold line breaks or
// escape codes that would fake a row. Accented letters stay readable.
func Escape(text string) string {
	var safe strings.Builder

	for len(text) > 0 {
		character, size := utf8.DecodeRuneInString(text)
		switch {
		case character == utf8.RuneError && size == 1:
			fmt.Fprintf(&safe, `\x%02x`, text[0])
		case strconv.IsPrint(character):
			safe.WriteRune(character)
		default:
			safe.WriteString(strings.Trim(strconv.QuoteRune(character), "'"))
		}

		text = text[size:]
	}

	return safe.String()
}

func escapeAll(texts []string) []string {
	safe := make([]string, 0, len(texts))
	for _, text := range texts {
		safe = append(safe, Escape(text))
	}

	return safe
}
