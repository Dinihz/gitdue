package tui

import (
	"fmt"
	"strings"

	"github.com/Dinihz/gitdue/internal/report"
)

type overlayKind int

const (
	noOverlay overlayKind = iota
	helpOverlay
	unopenedOverlay
)

// overlay is a screen over the panes, which stay as they were under it.
type overlay struct {
	kind overlayKind
	// top is the first of its lines on the screen.
	top int
}

var overlayKeys = map[string]overlayKind{"?": helpOverlay, "u": unopenedOverlay}

const overlayFooter = "j/k scroll  Esc close  q quit"

// keyHelp must say what press, move and edit do.
const keyHelp = `Move
 j/k, Down/Up     move in the list, or scroll the details or this screen
 PgUp/PgDn        one page
 Ctrl+d/Ctrl+u    half a page
 g/G, Home/End    top or bottom
Panes
 Tab, Enter       switch between the list and the details
 h / l            go to the list / to the details
 +                give the focused pane the whole height, or give it back
List
 /                filter by path or branch
 f                scope: all, pending and problems, only problems
Screen
 r                reload, without fetching
 u                folders that could not be opened
 ?                this list of keys
 Esc              close this screen; else go to the list, or clear the filter
 q, Ctrl+C        quit
While typing the filter
 letters, paste   add to the filter: no letter is a shortcut
 Backspace        delete the last character
 Enter            keep the filter
 Esc              clear the filter
 Ctrl+C           quit`

// pressOverlay opens, closes or scrolls: no other key reaches what is under it.
func (m model) pressOverlay(key string) model {
	kind, opens := overlayKeys[key]

	switch {
	case key == "esc" || opens && kind == m.overlay.kind:
		m.overlay = overlay{}
	case opens:
		m.overlay = overlay{kind: kind}
	default:
		m.overlay.top += stepOf(key, max(1, m.overlayRows()-1), len(m.overlayLines()))
	}

	return m
}

// overlayScrolled keeps the overlay inside its ends.
func (m model) overlayScrolled() model {
	if m.overlay.kind != noOverlay {
		m.overlay.top = max(0, min(m.overlay.top, len(m.overlayLines())-m.overlayRows()))
	}

	return m
}

// overlayHeader has no totals while there is no search that they could be of.
func (m model) overlayHeader() []string {
	if m.result != nil && m.result.Err == nil {
		return m.header()
	}

	lines := m.wrap(m.heading())
	if m.reload.running {
		lines = append(lines, "Reloading...")
	}

	return lines
}

// overlayRows leaves out the header, the footer and the two borders.
func (m model) overlayRows() int {
	return max(1, m.height-len(m.overlayHeader())-len(m.wrap(overlayFooter))-2)
}

func (m model) overlayScreen() []string {
	title := "Keys"
	if m.overlay.kind == unopenedOverlay {
		title = "Unopened folders"
		if m.result != nil && m.result.Err == nil {
			title = fmt.Sprintf("Unopened folders (%d)", len(m.result.Unopened))
		}
	}

	rows := m.overlayRows()
	shown := fitted(m.overlayLines()[m.overlay.top:], rows)
	// The overlay takes the keys, so it has the focus.
	lines := append(m.overlayHeader(), m.box(boxContent{title: title, lines: shown, height: rows + 2, focused: true})...)

	return append(lines, m.wrap(overlayFooter)...)
}

// overlayLines is every line of the overlay, wrapped so none is cut.
func (m model) overlayLines() []string {
	text, indent := strings.Split(keyHelp, "\n"), ""
	if m.overlay.kind == unopenedOverlay {
		// The rest of a long path is set in, so it does not pass for another folder.
		text, indent = m.unopenedText(), "  "
	}

	var lines []string
	for _, line := range text {
		// A space before the line and the two borders.
		for index, part := range wrapped(m.method, line, max(2, m.width-3-len(indent))) {
			if index > 0 {
				part = indent + part
			}
			lines = append(lines, " "+part)
		}
	}

	return lines
}

func (m model) unopenedText() []string {
	switch {
	case m.result == nil:
		return []string{"Still searching the folder"}
	case m.result.Err != nil:
		return []string{"The folder was not searched"}
	case len(m.result.Unopened) == 0:
		return []string{"No unopened folders"}
	}

	folders := make([]string, len(m.result.Unopened))
	for index, folder := range m.result.Unopened {
		folders[index] = report.Escape(folder)
	}

	return folders
}
