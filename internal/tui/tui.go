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
		m = m.move(message.String())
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
	lines := m.above()
	lines = append(lines, m.list()...)
	lines = append(lines, m.footer()...)

	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true

	return view
}

// above is what comes before the list.
func (m model) above() []string {
	return m.wrap(strings.Join([]string{"gitdue " + report.Escape(m.folder), "", m.body(), ""}, "\n"))
}

func (m model) footer() []string {
	if len(m.repositories()) == 0 {
		return m.wrap("q quit")
	}

	return m.wrap("j/k move  g/G first/last  PgUp/PgDn page  Ctrl+d/u half  q quit")
}

// The screen cuts long lines, which would hide the end of an error or a total.
func (m model) wrap(text string) []string {
	if m.width > 0 {
		text = m.method.Hardwrap(text, m.width, true)
	}

	return strings.Split(text, "\n")
}

func (m model) body() string {
	switch {
	case m.result == nil:
		return spinnerFrames[m.frame] + " Reading..."
	case m.result.Err != nil:
		return "Search failed: " + report.Escape(m.result.Err.Error())
	}

	summary := totals(*m.result)
	if len(m.result.Repositories) == 0 {
		return "No git repositories found\n" + summary
	}

	return summary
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

	return fmt.Sprintf("%d pending, %d partly read, %d unread, %d clean\nFolders not opened: %d",
		pending, partial, unread, clean, len(result.Unopened))
}
