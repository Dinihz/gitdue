package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/report"
)

type pane int

const (
	listPane pane = iota
	detailsPane
)

// Below the first size there is one pane at a time, and below the second nothing.
const (
	fullWidth, fullHeight   = 80, 24
	leastWidth, leastHeight = 40, 10
)

// small is false while the size is unknown, as tooSmall is.
func (m model) small() bool {
	return m.width > 0 && (m.width < fullWidth || m.height < fullHeight)
}

func (m model) tooSmall() bool {
	return m.width > 0 && (m.width < leastWidth || m.height < leastHeight)
}

func (m model) tooSmallScreen() []string {
	lines := m.wrap(fmt.Sprintf("Terminal too small (%dx%d, min %dx%d)", m.width, m.height, leastWidth, leastHeight))

	return lines[:max(0, min(len(lines), m.height))]
}

// single means that the focused pane is the only one on the screen.
func (m model) single() bool {
	return m.expanded || m.small()
}

// boxHeight shares what the header and the footer leave, unless one pane has it all.
func (m model) boxHeight(of pane) int {
	height := m.height - len(m.header()) - len(m.footer())

	switch {
	case m.single():
		return height
	case of == detailsPane:
		return height / 2
	default:
		return height - height/2
	}
}

// boxes are the panes on the screen: the focused one alone, or both.
func (m model) boxes() []string {
	var lines []string

	if !m.single() || m.focus == listPane {
		title := fmt.Sprintf("[1] Repositories (%d)", len(m.repositories()))
		lines = m.box(boxContent{title: m.marked(listPane, title), lines: m.list(), height: m.boxHeight(listPane),
			focused: m.focus == listPane, highlighted: m.selected - m.top + 1})
	}
	if !m.single() || m.focus == detailsPane {
		selected := m.repositories()[m.selected]
		title := "[2] Details: " + report.Escape(filepath.Base(selected.Path))
		height := m.boxHeight(detailsPane)
		details := fitted(m.details()[m.detailTop:], height-2)
		lines = append(lines, m.box(boxContent{title: m.marked(detailsPane, title), lines: details, height: height,
			focused: m.focus == detailsPane})...)
	}

	return lines
}

// marked shows the focus without depending on color.
func (m model) marked(of pane, title string) string {
	if m.focus == of {
		return "*" + title
	}

	return title
}

// boxContent is what a box shows.
type boxContent struct {
	title   string
	lines   []string
	height  int
	focused bool
	// highlighted is the line of the selected row. Zero means none.
	highlighted int
}

// box frames the lines with the title, filling or leaving out lines to fit the height.
func (m model) box(content boxContent) []string {
	var border ansi.Style
	if content.focused {
		border = m.styles.focus
	}

	inner := max(0, m.width-2)
	title := keepStart(m.method, "─ "+content.title+" ", inner)
	framed := []string{border.Styled("┌" + title + strings.Repeat("─", inner-m.method.StringWidth(title)) + "┐")}
	side := border.Styled("│")

	for index := range max(0, content.height-2) {
		line := ""
		if index < len(content.lines) {
			line = keepStart(m.method, content.lines[index], inner)
		}
		line += strings.Repeat(" ", max(0, inner-m.method.StringWidth(line)))
		if content.highlighted > 0 && index == content.highlighted {
			line = m.styles.selected.Styled(line)
		}
		framed = append(framed, side+line+side)
	}

	return append(framed, border.Styled("└"+strings.Repeat("─", inner)+"┘"))
}
