package tui

import "github.com/Dinihz/gitdue/internal/status"

// repositories is what the list shows: the ones in the scope that match the filter.
func (m model) repositories() []status.Repository {
	if m.result == nil {
		return nil
	}

	return m.filter.matching(m.allRepositories(), m.result.Root)
}

func (m model) allRepositories() []status.Repository {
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
	for index := m.top; index < min(m.top+m.listRows(), len(rows)); index++ {
		cursor := "  "
		if index == m.selected {
			cursor = "> "
		}
		prefix := cursor + pad(markOf(repositories[index]), markWidth) + " "
		lines = append(lines, table.line(prefix, rows[index]))
	}

	return lines
}

// listRows leaves out the two borders of the list and the column titles.
func (m model) listRows() int {
	return max(1, m.boxHeight(listPane)-3)
}

// detailRows leaves out the two borders of the details.
func (m model) detailRows() int {
	return max(1, m.boxHeight(detailsPane)-2)
}

// move scrolls the details or changes the selection, whichever has the focus.
func (m model) move(key string) model {
	if m.focus == detailsPane {
		// A page is one line short: the notice of missing lines takes the last row.
		m.detailTop += stepOf(key, max(1, m.detailRows()-1), len(m.details()))
		return m
	}

	count := len(m.repositories())
	selected := max(0, min(m.selected+stepOf(key, m.listRows(), count), count-1))
	if selected != m.selected {
		m.selected, m.detailTop = selected, 0
	}

	return m
}

// stepOf is how many lines the key moves, or zero for a key that does not move.
func stepOf(key string, page, all int) int {
	half := max(1, page/2)
	steps := map[string]int{
		"up": -1, "k": -1, "down": 1, "j": 1,
		"pgup": -page, "pgdown": page, "ctrl+u": -half, "ctrl+d": half,
		"home": -all, "g": -all, "end": all, "G": all,
	}

	return steps[key]
}

// scrolled keeps the selection on the screen and the details inside their ends.
func (m model) scrolled() model {
	count := len(m.repositories())
	if count == 0 {
		m.selected, m.top, m.detailTop = 0, 0, 0
		m.focus = listPane
		return m
	}

	page := m.listRows()
	m.selected = max(0, min(m.selected, count-1))
	m.top = max(min(m.top, m.selected), m.selected-page+1)
	m.top = max(0, min(m.top, count-page))
	m.detailTop = max(0, min(m.detailTop, len(m.details())-m.detailRows()))

	return m
}
