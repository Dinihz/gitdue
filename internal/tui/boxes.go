package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Dinihz/gitdue/internal/report"
)

type pane int

const (
	listPane pane = iota
	detailsPane
)

// boxHeight shares what the header and the footer leave, unless one pane has it all.
func (m model) boxHeight(of pane) int {
	height := m.height - len(m.header()) - len(m.footer())

	switch {
	case m.expanded:
		return height
	case of == detailsPane:
		return height / 2
	default:
		return height - height/2
	}
}

// boxes are the panes on the screen: only the focused one when it is expanded.
func (m model) boxes() []string {
	var lines []string

	if !m.expanded || m.focus == listPane {
		title := fmt.Sprintf("[1] Repositories (%d)", len(m.repositories()))
		lines = m.box(m.marked(listPane, title), m.list(), m.boxHeight(listPane))
	}
	if !m.expanded || m.focus == detailsPane {
		selected := m.repositories()[m.selected]
		title := "[2] Details: " + report.Escape(filepath.Base(selected.Path))
		height := m.boxHeight(detailsPane)
		details := fitted(m.details()[m.detailTop:], height-2)
		lines = append(lines, m.box(m.marked(detailsPane, title), details, height)...)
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

// box frames the lines with the title, filling or leaving out lines to fit the height.
func (m model) box(title string, lines []string, height int) []string {
	inner := max(0, m.width-2)
	title = keepStart(m.method, "─ "+title+" ", inner)
	framed := []string{"┌" + title + strings.Repeat("─", inner-m.method.StringWidth(title)) + "┐"}

	for index := range max(0, height-2) {
		line := ""
		if index < len(lines) {
			line = keepStart(m.method, lines[index], inner)
		}
		framed = append(framed, "│"+line+strings.Repeat(" ", max(0, inner-m.method.StringWidth(line)))+"│")
	}

	return append(framed, "└"+strings.Repeat("─", inner)+"┘")
}
