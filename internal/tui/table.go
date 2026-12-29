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
	columnCount
)

const (
	// The cursor, the mark and the space after it.
	prefixWidth = 5
	markWidth   = 2
	ellipsis    = "..."
	unknown     = "-"
)

type row [columnCount]string

var titles = row{"REPOSITORY", "BRANCH", "CHG", "A/B", "UNPUSHED", "STASHES"}

// An unread repository has no values: showing its empty fields would look clean.
func rowOf(repository status.Repository) row {
	name := report.Escape(repository.Path)
	if repository.Err != nil {
		return row{name, unknown, unknown, unknown, "could not read", unknown}
	}

	return row{
		name,
		report.BranchName(repository),
		report.ChangedFiles(repository),
		aheadBehind(repository),
		report.Unpushed(repository),
		strconv.Itoa(repository.Activity.Stashes),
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
	// screen is the width of the terminal, or zero while unknown.
	screen int
	widths [columnCount]int
	gap    int
}

func newTable(method ansi.Method, screen int, rows []row) table {
	result := table{method: method, screen: screen, gap: 2}
	for _, cells := range append([]row{titles}, rows...) {
		for column, cell := range cells {
			result.widths[column] = max(result.widths[column], method.StringWidth(cell))
		}
	}

	if screen > 0 {
		result.shrink()
	}

	return result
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
	fixed := t.widths[columnChanged] + t.widths[columnAheadBehind] + t.widths[columnStashes]

	return t.screen - prefixWidth - t.gap*(columnCount-1) - fixed
}

func (t table) line(prefix string, cells row) string {
	parts := make([]string, columnCount)
	for column, cell := range cells {
		parts[column] = t.fit(column, cell)
		if column < columnCount-1 {
			parts[column] += strings.Repeat(" ", max(0, t.widths[column]-t.method.StringWidth(parts[column])))
		}
	}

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
