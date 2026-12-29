// Package tui shows in the terminal what it is given. It never runs git.
package tui

import (
	"context"
	"fmt"
	"path/filepath"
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

	return m.wrap("j/k move  g/G first/last  PgUp/PgDn page  Ctrl+d/u half  q quit")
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

// boxHeights splits what the header and the footer leave between the two boxes.
func (m model) boxHeights() (list, details int) {
	height := m.height - len(m.header()) - len(m.footer())

	return height - height/2, height / 2
}

func (m model) boxes() []string {
	listHeight, detailsHeight := m.boxHeights()
	selected := m.repositories()[m.selected]

	title := fmt.Sprintf("[1] Repositories (%d)", len(m.repositories()))
	lines := m.box(title, m.list(), listHeight)

	title = "[2] Details: " + report.Escape(filepath.Base(selected.Path))
	details := fitted(m.details(), detailsHeight-2)

	return append(lines, m.box(title, details, detailsHeight)...)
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
