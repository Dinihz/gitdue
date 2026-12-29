package tui

import "github.com/Dinihz/gitdue/internal/status"

func (m model) repositories() []status.Repository {
	if m.result == nil || m.result.Err != nil {
		return nil
	}

	return m.result.Repositories
}

// list is the titles and the rows that fit, with the selected one among them.
func (m model) list() []string {
	repositories := m.repositories()
	rows := make([]row, len(repositories))
	for index, repository := range repositories {
		rows[index] = rowOf(repository)
	}

	table := newTable(m.method, m.width-2, rows)
	lines := []string{table.line("  ST ", titles)}
	for index := m.top; index < min(m.top+m.pageSize(), len(rows)); index++ {
		cursor := "  "
		if index == m.selected {
			cursor = "> "
		}
		prefix := cursor + pad(markOf(repositories[index]), markWidth) + " "
		lines = append(lines, table.line(prefix, rows[index]))
	}

	return lines
}

// pageSize leaves out the two borders of the list and the column titles.
func (m model) pageSize() int {
	height, _ := m.boxHeights()

	return max(1, height-3)
}

func (m model) move(key string) model {
	if len(m.repositories()) == 0 {
		return m
	}

	page, all := m.pageSize(), len(m.repositories())
	half := max(1, page/2)
	steps := map[string]int{
		"up": -1, "k": -1, "down": 1, "j": 1,
		"pgup": -page, "pgdown": page, "ctrl+u": -half, "ctrl+d": half,
		"home": -all, "g": -all, "end": all, "G": all,
	}
	m.selected += steps[key]

	return m
}

// scrolled keeps the selection inside the list and on the screen.
func (m model) scrolled() model {
	count := len(m.repositories())
	if count == 0 {
		m.selected, m.top = 0, 0
		return m
	}

	page := m.pageSize()
	m.selected = max(0, min(m.selected, count-1))
	m.top = max(min(m.top, m.selected), m.selected-page+1)
	m.top = max(0, min(m.top, count-page))

	return m
}
