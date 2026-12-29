// Package tui shows in the terminal what it is given. It never runs git.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/report"
	"github.com/Dinihz/gitdue/internal/status"
)

const spinnerInterval = 100 * time.Millisecond

var spinnerFrames = []string{"|", "/", "-", `\`}

// Result is what was read under the folder. Err means the folder was not searched.
type Result struct {
	Repositories []status.Repository
	Unopened     []string
	Err          error
}

// Run shows the screen until the user quits or ctx ends. It calls read outside
// the loop of the screen and does not wait for it: that is up to the caller.
func Run(ctx context.Context, folder string, read func() Result) error {
	program := tea.NewProgram(model{folder: folder, read: read},
		// Signals belong to the caller: Bubble Tea alone leaves some uncaught.
		tea.WithContext(ctx), tea.WithoutSignalHandler())

	if _, err := program.Run(); err != nil {
		return fmt.Errorf("show the terminal UI: %w", err)
	}

	return nil
}

type model struct {
	folder string
	read   func() Result
	// result is nil while reading.
	result *Result
	frame  int
	width  int
	height int
	// method is how the renderer measures text: cells would not align otherwise.
	method ansi.Method
	// selected and top are positions in the list of repositories.
	selected int
	top      int
	focus    pane
	// expanded gives the focused pane the height of both.
	expanded bool
	// detailTop is the first line of the details on the screen.
	detailTop int
}

// press changes the focus or the size of the panes, and leaves the rest to move.
func (m model) press(key string) model {
	if len(m.repositories()) == 0 {
		return m
	}

	switch key {
	case "tab", "enter":
		m.focus = detailsPane - m.focus
	case "h", "esc":
		m.focus = listPane
	case "l":
		m.focus = detailsPane
	case "+":
		m.expanded = !m.expanded
	default:
		return m.move(key)
	}

	return m
}

type spinnerTick struct{}

func tick() tea.Cmd {
	return tea.Tick(spinnerInterval, func(time.Time) tea.Msg { return spinnerTick{} })
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tick(), func() tea.Msg { return m.read() })
}

func (m model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.KeyPressMsg:
		if key := message.String(); key == "q" || key == "ctrl+c" {
			return m, tea.Quit
		}
		m = m.press(message.String())
	case tea.WindowSizeMsg:
		m.width, m.height = message.Width, message.Height
	case tea.ModeReportMsg:
		// The renderer changes its measure on this same answer of the terminal.
		if message.Mode == ansi.ModeUnicodeCore && (message.Value.IsReset() || message.Value.IsSet() || message.Value.IsPermanentlySet()) {
			m.method = ansi.GraphemeWidth
		}
	case Result:
		m.result = &message
	case spinnerTick:
		if m.result == nil {
			m.frame = (m.frame + 1) % len(spinnerFrames)
			return m, tick()
		}
	}

	return m.scrolled(), nil
}

func (m model) View() tea.View {
	view := tea.NewView(strings.Join(m.screen(), "\n"))
	view.AltScreen = true

	return view
}

func (m model) screen() []string {
	if len(m.repositories()) == 0 {
		return append(m.message(), m.footer()...)
	}
	// The boxes need the size of the terminal, which arrives right after the start.
	if m.width == 0 {
		return m.header()
	}

	lines := append(m.header(), m.boxes()...)

	return append(lines, m.footer()...)
}

// message is the screen when there is no repository to list.
func (m model) message() []string {
	title := "gitdue " + report.Escape(m.folder)

	switch {
	case m.result == nil:
		return m.wrap(title + "\n\n" + spinnerFrames[m.frame] + " Reading...\n")
	case m.result.Err != nil:
		return m.wrap(title + "\n\nSearch failed: " + report.Escape(m.result.Err.Error()) + "\n")
	}

	return append(m.header(), m.wrap("\nNo git repositories found\n")...)
}

func (m model) footer() []string {
	if len(m.repositories()) == 0 {
		return m.wrap("q quit")
	}

	return m.wrap("j/k move  g/G ends  PgUp/PgDn page  Ctrl+d/u half  Tab/h/l pane  + full  q quit")
}

// The totals must never be cut: they take their own line when one is not enough.
func (m model) header() []string {
	const name, separator = "gitdue ", " | "

	folder, summary := report.Escape(m.folder), totals(*m.result)
	if m.width == 0 {
		return []string{name + folder + separator + summary}
	}

	room := m.width - len(name) - len(separator) - len(summary)
	line := name + keepEnd(m.method, folder, room) + separator + summary
	if m.method.StringWidth(line) <= m.width {
		return []string{line}
	}

	title := name + keepEnd(m.method, folder, m.width-len(name))

	return append([]string{title}, m.wrap(summary)...)
}

// The screen cuts long lines, which would hide the end of an error or a total.
func (m model) wrap(text string) []string {
	if m.width > 0 {
		text = m.method.Hardwrap(text, m.width, true)
	}

	return strings.Split(text, "\n")
}

// A repository may be both pending and partly read, so it counts in both.
func totals(result Result) string {
	var pending, partial, unread, clean int
	for _, repository := range result.Repositories {
		if repository.Err != nil {
			unread++
			continue
		}

		isPartial := repository.Status.Warning != ""
		if repository.Pending() {
			pending++
		}
		if isPartial {
			partial++
		}
		if !repository.Pending() && !isPartial {
			clean++
		}
	}

	summary := fmt.Sprintf("%d pending, %d partial, %d error, %d clean", pending, partial, unread, clean)
	if len(result.Unopened) > 0 {
		summary += fmt.Sprintf(" | ! %d unopened", len(result.Unopened))
	}

	return summary
}
