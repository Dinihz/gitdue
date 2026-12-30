package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/report"
	"github.com/Dinihz/gitdue/internal/status"
)

const (
	columnRepository = iota
	columnBranch
	columnChanged
	columnAheadBehind
	columnUnpushed
	columnStashes
	columnLastCommit
	columnLastFetch
	columnCount
)

const (
	// The cursor, the mark and the space after it.
	prefixWidth = 5
	markWidth   = 2
	ellipsis    = "..."
	unknown     = "-"
	// From this width the dates show even when names must be cut.
	datesWidth = 120
	// What names keep before a column leaves to make room.
	roomyRepository, roomyBranch = 16, 10
)

type row [columnCount]string

var titles = row{"REPOSITORY", "BRANCH", "CHG", "A/B", "UNPUSHED", "STASHES", "LAST COMMIT", "LAST FETCH"}

// An unread repository has no values: showing its empty fields would look clean.
func rowOf(repository status.Repository) row {
	name := report.Escape(repository.Path)
	if repository.Err != nil {
		return row{name, unknown, unknown, unknown, "could not read", unknown, unknown, unknown}
	}

	return row{
		name,
		report.BranchName(repository),
		report.ChangedFiles(repository),
		aheadBehind(repository),
		report.Unpushed(repository),
		strconv.Itoa(repository.Activity.Stashes),
		report.Day(repository.Activity.LastCommit),
		report.Day(repository.Activity.LastFetch),
	}
}

func aheadBehind(repository status.Repository) string {
	divergence := repository.Status.Divergence
	if divergence == nil {
		return unknown
	}

	ahead, behind := "0", "0"
	if divergence.Ahead > 0 {
		ahead = fmt.Sprintf("+%d", divergence.Ahead)
	}
	if divergence.Behind > 0 {
		behind = fmt.Sprintf("-%d", divergence.Behind)
	}

	return ahead + "/" + behind
}

func markOf(repository status.Repository) string {
	switch {
	case repository.Err != nil:
		return "!"
	case repository.Pending() && repository.Status.Warning != "":
		return "*~"
	case repository.Pending():
		return "*"
	case repository.Status.Warning != "":
		return "~"
	default:
		return "."
	}
}

type table struct {
	method ansi.Method
	// screen is the width inside the box of the list, or zero while unknown.
	screen int
	widths [columnCount]int
	hidden [columnCount]bool
	gap    int
}

// newTable chooses the columns for the width inside the box, and may add the
// stashes to the reasons in rows.
func newTable(method ansi.Method, screen int, rows []row) table {
	result := table{method: method, gap: 2}
	result.hidden[columnLastCommit], result.hidden[columnLastFetch] = true, true
	result.measure(rows)
	if screen <= 0 {
		return result
	}

	result.screen = screen
	// The borders of the box are the difference to the width of the terminal.
	terminal := screen + 2
	switch {
	case terminal < fullWidth:
		result.narrow(rows)
	case terminal > fullWidth:
		result.widen(terminal)
	}
	result.shrink()

	return result
}

func (t *table) measure(rows []row) {
	t.widths = [columnCount]int{}
	for _, cells := range append([]row{titles}, rows...) {
		for column, cell := range cells {
			t.widths[column] = max(t.widths[column], t.method.StringWidth(cell))
		}
	}
}

// narrow drops A/B first, as UNPUSHED tells what is ahead, and then STASHES.
func (t *table) narrow(rows []row) {
	if t.fits() {
		return
	}
	t.hidden[columnAheadBehind] = true
	if t.fits() {
		return
	}

	t.hidden[columnStashes] = true
	for index := range rows {
		rows[index][columnUnpushed] = withStashes(rows[index][columnUnpushed], rows[index][columnStashes])
	}
	t.measure(rows)
}

func (t table) fits() bool {
	t.gap = 1
	names := min(t.widths[columnRepository], roomyRepository) + min(t.widths[columnBranch], roomyBranch)

	return t.room()-t.widths[columnUnpushed] >= names
}

// A stash alone makes a repository pending: without its column it is still a reason.
func withStashes(reasons, count string) string {
	stashes, err := strconv.Atoi(count)
	if err != nil || stashes == 0 {
		return reasons
	}

	text := report.Counted(stashes, "stash", "stashes")
	if reasons == "0" {
		return text
	}

	return reasons + ", " + text
}

// widen adds the dates when they cut no name and no reason, or there is width to spare.
func (t *table) widen(terminal int) {
	t.hidden[columnLastCommit], t.hidden[columnLastFetch] = false, false
	names := t.widths[columnRepository] + t.widths[columnBranch]
	if terminal < datesWidth && t.room()-t.widths[columnUnpushed] < names {
		t.hidden[columnLastCommit], t.hidden[columnLastFetch] = true, true
	}
}

// The names give up room first: UNPUSHED holds reasons for a repository to be pending.
func (t *table) shrink() {
	smallestNames := len(titles[columnRepository]) + len(titles[columnBranch])
	if t.widths[columnUnpushed] > t.room()-smallestNames {
		t.gap = 1
	}

	room := t.room()
	t.widths[columnUnpushed] = min(t.widths[columnUnpushed], max(room-smallestNames, len(titles[columnUnpushed])))

	names := room - t.widths[columnUnpushed]
	branch := min(t.widths[columnBranch], max(names/3, names-t.widths[columnRepository], len(titles[columnBranch])))
	t.widths[columnBranch] = branch
	t.widths[columnRepository] = min(t.widths[columnRepository], max(names-branch, len(titles[columnRepository])))
}

// room is what is left for the names and UNPUSHED.
func (t *table) room() int {
	room := t.screen - prefixWidth + t.gap
	for column, width := range t.widths {
		if t.hidden[column] {
			continue
		}

		room -= t.gap
		if column != columnRepository && column != columnBranch && column != columnUnpushed {
			room -= width
		}
	}

	return room
}

func (t table) line(prefix string, cells row) string {
	var parts []string
	for column, cell := range cells {
		if t.hidden[column] {
			continue
		}

		text := t.fit(column, cell)
		parts = append(parts, text+strings.Repeat(" ", max(0, t.widths[column]-t.method.StringWidth(text))))
	}
	// The last column needs no padding.
	parts[len(parts)-1] = strings.TrimRight(parts[len(parts)-1], " ")

	line := prefix + strings.Join(parts, strings.Repeat(" ", t.gap))
	if t.screen > 0 {
		return t.method.Truncate(line, t.screen, ellipsis)
	}

	return line
}

// A name keeps its end, which tells one repository from another.
func (t table) fit(column int, text string) string {
	width := t.widths[column]
	if column != columnRepository && column != columnBranch {
		return t.method.Truncate(text, width, ellipsis)
	}

	return keepEnd(t.method, text, width)
}

// keepStart cuts the end of a text that does not fit. One cut may not be enough:
// x/ansi measures some emoji differently while cutting.
func keepStart(method ansi.Method, text string, width int) string {
	kept := method.Truncate(text, width, ellipsis)
	for limit := width - 1; method.StringWidth(kept) > width; limit-- {
		kept = method.Truncate(text, limit, ellipsis)
	}

	return kept
}

// keepEnd cuts the start of a text that does not fit.
func keepEnd(method ansi.Method, text string, width int) string {
	if width < len(ellipsis) {
		return ellipsis
	}

	kept := text
	// A wide character on the edge is kept whole, so one cut may not be enough.
	for cut := method.StringWidth(text) - width + len(ellipsis); method.StringWidth(kept) > width; cut++ {
		kept = method.TruncateLeft(text, cut, ellipsis)
	}

	return kept
}

func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-len(text)))
}
