package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/Dinihz/gitdue/internal/report"
)

// reload is the reading again, asked for while the last one stays on the screen.
type reload struct {
	running     bool
	read, total int
	// failure is why the last one failed: what is shown is older than that.
	failure error
}

// The first reading sends Result: these keep a new one apart from it.
type (
	reloadProgress Result
	reloadDone     Result
)

// reloadCommand reads again, and only counts what arrives until all of it did.
func reloadCommand(read func(show func(Result)) Result, send func(tea.Msg)) tea.Cmd {
	return func() tea.Msg {
		return reloadDone(read(func(result Result) { send(reloadProgress(result)) }))
	}
}

// startReload waits for the first reading, and never runs two at once.
func (m model) startReload() (model, tea.Cmd) {
	if m.reload.running || m.result == nil || m.result.Unread > 0 {
		return m, nil
	}

	m.reload.running, m.reload.read, m.reload.total = true, 0, 0

	return m, m.again
}

func (m model) progressed(progress reloadProgress) model {
	m.reload.read = len(progress.Repositories)
	m.reload.total = m.reload.read + progress.Unread

	return m
}

// reloaded replaces the data, unless the search failed and there is older data to keep.
func (m model) reloaded(result Result) model {
	m.reload = reload{}
	if result.Err != nil && m.result.Err == nil {
		m.reload.failure = result.Err
		return m
	}

	previous := m.selectedPath()
	m.result = &result

	return m.reselected(previous, true)
}

// mark goes before the totals, so old data never passes for new.
func (m model) mark() string {
	var mark string
	if m.reload.failure != nil {
		mark = "OLD DATA | "
	}

	switch {
	case !m.reload.running:
		return mark
	case m.reload.total == 0:
		return mark + "reloading | "
	}

	return mark + fmt.Sprintf("reloading %d of %d | ", m.reload.read, m.reload.total)
}

// failureLines leaves most of the screen to the data, and says what it left out.
func (m model) failureLines() []string {
	if m.reload.failure == nil {
		return nil
	}

	lines := m.wrap("Reload failed: " + report.Escape(m.reload.failure.Error()))
	if m.height == 0 {
		return lines
	}

	return fitted(lines, max(2, m.height/3))
}
