package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

var gitOrange = ansi.RGBColor{R: 0xF0, G: 0x50, B: 0x32}

// styles go on text already measured and cut. The zero value leaves it as it is.
type styles struct {
	focus, name, selected ansi.Style
}

// stylesFor takes any non-empty NO_COLOR: Bubble Tea only honors values such as 1 or true.
func stylesFor(noColor string) styles {
	if noColor != "" {
		return styles{}
	}

	orange := ansi.Style{}.ForegroundColor(gitOrange)

	// Reverse video is readable in light and dark themes.
	return styles{focus: orange, name: orange.Bold(), selected: ansi.Style{}.Reverse(true)}
}

// paintName styles the program name that starts the header.
func (m model) paintName(lines []string) {
	name := strings.TrimSpace(headerName)
	if len(lines) == 0 {
		return
	}
	if rest, found := strings.CutPrefix(lines[0], name); found {
		lines[0] = m.styles.name.Styled(name) + rest
	}
}
