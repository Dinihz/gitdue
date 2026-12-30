package tui

import "strings"

const footerGap = "  "

func (m model) footer() []string {
	if m.filter.typing {
		return []string{m.prompt()}
	}

	items, last := m.footerItems(), "? help"+footerGap+"q quit"
	line := strings.Join(append(items, last), footerGap)
	if !m.small() {
		return m.wrap(line)
	}

	// A small window has one line: whole items leave, never the help and quit keys.
	for len(items) > 0 && m.method.StringWidth(line) > m.width {
		items = items[:len(items)-1]
		line = strings.Join(append(items, last), footerGap)
	}

	return []string{line}
}

// footerItems are the keys that work now, the most needed first.
func (m model) footerItems() []string {
	var items []string

	switch {
	case len(m.allRepositories()) == 0:
	case len(m.repositories()) > 0:
		items = m.listKeys()
	case m.filter.query != "":
		items = []string{"/ filter", "f scope", "Esc clear"}
	default:
		items = []string{"/ filter", "f scope"}
	}

	return append(items, "u dirs", "r reload")
}

func (m model) listKeys() []string {
	if !m.small() {
		return []string{"j/k move", "Tab pane", "/ filter", "f scope", "+ full"}
	}

	change := "Enter details"
	if m.focus == detailsPane {
		change = "Esc list"
	}

	return []string{change, "j/k move", "/ filter", "f scope"}
}
