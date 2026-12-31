// Package tui shows in the terminal what it is given. It never runs git.
package tui

import (
	"context"
	"fmt"
	"os"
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
	// Root is the folder that the repository paths start with.
	Root         string
	Repositories []status.Repository
	Unopened     []string
	Err          error
	// Unread is how many repositories are still being read.
	Unread int
}

// Run shows the screen until the user quits or ctx ends. It calls read outside
// the loop of the screen and does not wait for it: that is up to the caller.
// read may give show what it has so far, any number of times.
func Run(ctx context.Context, folder string, read func(show func(Result)) Result) error {
	var program *tea.Program
	// Send returns at once after the program ended, so a late reading never blocks.
	show := func(result Result) { program.Send(result) }

	screen := model{folder: folder, read: func() Result { return read(show) },
		again:  reloadCommand(read, func(message tea.Msg) { program.Send(message) }),
		styles: stylesFor(os.Getenv("NO_COLOR"))}
	program = tea.NewProgram(screen,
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
	// again reads once more, for a reload.
	again tea.Cmd
	// result is nil until the first one arrives.
	result  *Result
	reload  reload
	overlay overlay
	frame   int
	width   int
	height  int
	// method is how the renderer measures text: cells would not align otherwise.
	method ansi.Method
	styles styles
	// selected and top are positions in the list of repositories.
	selected int
	top      int
	// chosen means the user moved to a row or read its details: until then the first is selected.
	chosen bool
	focus  pane
	// expanded gives the focused pane the height of both.
	expanded bool
	// detailTop is the first line of the details on the screen.
	detailTop int
	filter    filter
}

// press runs a shortcut, of which only the reload has something to wait for.
func (m model) press(key string) (model, tea.Cmd) {
	switch {
	case key == "r":
		return m.startReload()
	case m.overlay.kind != noOverlay || overlayKeys[key] != noOverlay:
		return m.pressOverlay(key), nil
	}

	return m.pressInList(key), nil
}

// pressInList runs a shortcut of the filter, of the panes or of the movement.
func (m model) pressInList(key string) model {
	if len(m.allRepositories()) == 0 {
		return m
	}

	switch key {
	case "/":
		m.filter.typing, m.focus = true, listPane
		return m
	case "f":
		next := m.filter
		next.scope = (next.scope + 1) % scopeCount
		return m.filteredBy(next)
	case "esc":
		return m.back()
	}

	if len(m.repositories()) == 0 {
		return m
	}

	return m.pressInPanes(key)
}

// back leaves the details first, and only then clears the filter.
func (m model) back() model {
	if m.focus == detailsPane {
		m.focus = listPane
		return m
	}

	return m.searching("")
}

// pressInPanes changes the focus or the size of the panes, and leaves the rest to move.
func (m model) pressInPanes(key string) model {
	switch key {
	case "tab", "enter":
		m.focus = detailsPane - m.focus
	case "h":
		m.focus = listPane
	case "l":
		m.focus = detailsPane
	case "+":
		m.expanded = !m.expanded
	default:
		next := m.move(key)
		next.chosen = next.chosen || next.selected != m.selected

		return next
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
	var command tea.Cmd

	switch message := message.(type) {
	case tea.KeyPressMsg:
		m, command = m.keyed(message)
	case tea.PasteMsg:
		if m.filter.typing && !m.tooSmall() {
			m = m.insert(message.Content)
		}
	case tea.WindowSizeMsg:
		m.width, m.height = message.Width, message.Height
	case tea.ModeReportMsg:
		// The renderer changes its measure on this same answer of the terminal.
		if message.Mode == ansi.ModeUnicodeCore && (message.Value.IsReset() || message.Value.IsSet() || message.Value.IsPermanentlySet()) {
			m.method = ansi.GraphemeWidth
		}
	case Result:
		m = m.received(message)
	case reloadProgress:
		m = m.progressed(message)
	case reloadDone:
		m = m.reloaded(Result(message))
	case spinnerTick:
		if m.result == nil {
			m.frame = (m.frame + 1) % len(spinnerFrames)
			return m, tick()
		}
	}

	// Details must not change while they are being read.
	m.chosen = m.chosen || m.focus == detailsPane
	// Nothing moves while hidden, so it all comes back as it was.
	if m.tooSmall() {
		return m, command
	}

	return m.scrolled().overlayScrolled(), command
}

// keyed lets only the quit keys work while the window is too small to show anything.
func (m model) keyed(message tea.KeyPressMsg) (model, tea.Cmd) {
	key := message.String()

	switch {
	case key == "ctrl+c" || key == "q" && (!m.filter.typing || m.tooSmall()):
		return m, tea.Quit
	case m.tooSmall():
		return m, nil
	case m.filter.typing:
		return m.edit(message), nil
	}

	return m.press(key)
}

// received takes what was read so far, which may move every row.
func (m model) received(result Result) model {
	previous := m.selectedPath()
	m.result = &result

	return m.reselected(previous, m.chosen)
}

func (m model) View() tea.View {
	lines := m.screen()
	m.paintName(lines)

	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true

	return view
}

func (m model) screen() []string {
	if m.tooSmall() {
		return m.tooSmallScreen()
	}
	// The boxes need the size of the terminal, which arrives right after the start.
	if m.overlay.kind != noOverlay && m.width > 0 {
		return m.overlayScreen()
	}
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
	title := m.heading()

	switch {
	case m.result == nil:
		return m.wrap(title + "\n\n" + spinnerFrames[m.frame] + " Reading...\n")
	case m.result.Err != nil:
		if m.reload.running {
			title += "\n\nReloading..."
		}
		return m.searchFailure(title)
	case len(m.result.Repositories) > 0 || m.result.Unread > 0:
		return append(m.header(), m.wrap("\n"+m.emptyMessage()+"\n")...)
	}

	return append(m.header(), m.wrap("\nNo git repositories found\n")...)
}

// heading names the folder. A small window has one line for it.
func (m model) heading() string {
	folder := report.Escape(m.folder)
	if m.small() {
		folder = keepEnd(m.method, folder, m.width-len(headerName))
	}

	return headerName + folder
}

func (m model) searchFailure(title string) []string {
	lines := m.wrap(title + "\n")
	failure := m.wrap("Search failed: " + report.Escape(m.result.Err.Error()))
	if m.small() {
		// The blank line after the error and the footer stay.
		failure = fitted(failure, m.height-len(lines)-2)
	}

	return append(append(lines, failure...), "")
}

const headerName, headerSeparator, tagGap = "gitdue ", " | ", "  "

// header is the totals and, after a failed reload, why they are old.
func (m model) header() []string {
	return append(m.totalLines(), m.failureLines()...)
}

// The totals must never be cut: they take their own line when one is not enough.
func (m model) totalLines() []string {
	mark, counts := m.mark(), totals(*m.result)
	folder, summary, tag := report.Escape(m.folder), mark+counts, m.filter.tag()
	if m.width == 0 {
		return []string{headerName + folder + headerSeparator + summary + tagGap + tag}
	}

	room := m.width - len(headerName+headerSeparator+summary+tagGap) - m.method.StringWidth(tag)
	line := headerName + keepEnd(m.method, folder, room) + headerSeparator + summary
	if padding := m.width - m.method.StringWidth(line+tag); padding >= len(tagGap) {
		return []string{line + strings.Repeat(" ", padding) + tag}
	}

	return append([]string{m.title(folder, tag)}, m.summaryLines(mark, counts)...)
}

// summaryLines gives the mark its own line before it would split a total in two.
// Totals still too long break at a separator, which keeps "! N unopened" whole.
func (m model) summaryLines(mark, counts string) []string {
	if m.method.StringWidth(mark+counts) <= m.width {
		return m.wrap(mark + counts)
	}

	if m.method.StringWidth(counts) > m.width {
		counts = strings.ReplaceAll(counts, " | ", "\n")
	}
	if mark != "" {
		counts = strings.TrimSuffix(mark, " | ") + "\n" + counts
	}

	return m.wrap(counts)
}

// title is the first line of a header too long for one: a long filter is cut, not wrapped.
func (m model) title(folder, tag string) string {
	room := m.width - len(headerName+tagGap)
	// A long filter leaves the folder up to a third of the line.
	tag = keepStart(m.method, tag, room-min(m.method.StringWidth(folder), room/3))

	return headerName + keepEnd(m.method, folder, room-m.method.StringWidth(tag)) + tagGap + tag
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
	var pending, partial, failed, clean int
	for _, repository := range result.Repositories {
		if repository.Err != nil {
			failed++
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

	summary := fmt.Sprintf("%d pending, %d partial, %d error, %d clean", pending, partial, failed, clean)
	if len(result.Unopened) > 0 {
		summary += fmt.Sprintf(" | ! %d unopened", len(result.Unopened))
	}
	if result.Unread > 0 {
		read := len(result.Repositories)
		summary = fmt.Sprintf("reading %d of %d | ", read, read+result.Unread) + summary
	}

	return summary
}
