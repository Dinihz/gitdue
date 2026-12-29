package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/report"
	"github.com/Dinihz/gitdue/internal/status"
)

// labelWidth is the width of the longest label and the space after it.
const labelWidth = 10

// field is one labeled part of the details, with a line for each value.
type field struct {
	label  string
	values []string
}

// details is every line about the selected repository, wrapped so none is cut.
func (m model) details() []string {
	// A space before the labels and the two borders.
	width := max(2, m.width-3-labelWidth)

	var lines []string
	for _, part := range fieldsOf(m.repositories()[m.selected]) {
		label := part.label + ":"
		for _, value := range part.values {
			for _, line := range wrapped(m.method, value, width) {
				lines = append(lines, " "+pad(label, labelWidth)+line)
				label = ""
			}
		}
	}

	return lines
}

// Some terminals draw emoji such as keycaps wider than the program counts, and
// Hardwrap can too: narrow the limit until each line fits by both measures.
func wrapped(method ansi.Method, text string, width int) []string {
	for limit := width; ; limit-- {
		lines := strings.Split(method.Hardwrap(text, limit, true), "\n")
		tooWide := func(line string) bool { return max(ansi.StringWidthWc(line), ansi.StringWidth(line)) > width }
		if limit <= 1 || !slices.ContainsFunc(lines, tooWide) {
			return lines
		}
	}
}

// fitted says how many lines are left out instead of dropping them in silence.
func fitted(lines []string, room int) []string {
	if len(lines) <= room {
		return lines
	}

	shown := max(0, room-1)
	notice := fmt.Sprintf(" ... %d more lines", len(lines)-shown)

	return append(lines[:shown:shown], notice)
}

// An unread repository has only its path and why it could not be read.
func fieldsOf(repository status.Repository) []field {
	path := field{"Path", []string{report.Escape(repository.Path)}}
	if repository.Err != nil {
		return []field{path, {"Error", []string{report.Escape(repository.Err.Error())}}}
	}

	return []field{
		path,
		{"Branch", []string{branchLine(repository)}},
		{"Files", []string{filesLine(repository)}},
		{"Unpushed", unpushedLines(repository.Unpushed)},
		{"Activity", []string{activityLine(repository.Activity)}},
		{"Warnings", warningLines(repository.Status.Warning)},
	}
}

func branchLine(repository status.Repository) string {
	branch, upstream := report.BranchName(repository), repository.Status.Upstream
	// A detached HEAD has no branch that could have an upstream.
	if repository.Status.Detached {
		return branch
	}
	if upstream == "" {
		return branch + " (no upstream)"
	}

	ahead, behind := unknown, unknown
	if divergence := repository.Status.Divergence; divergence != nil {
		ahead, behind = strconv.Itoa(divergence.Ahead), strconv.Itoa(divergence.Behind)
		if divergence.Ahead > 0 {
			ahead = "+" + ahead
		}
	}

	return fmt.Sprintf("%s -> %s (%s ahead, %s behind)", branch, report.Escape(upstream), ahead, behind)
}

// After a partial reading a zero may be wrong, so it shows as unknown.
func filesLine(repository status.Repository) string {
	count := func(number int) string {
		if number == 0 && repository.Status.Warning != "" {
			return unknown
		}

		return strconv.Itoa(number)
	}
	files := repository.Status.Files

	return fmt.Sprintf("%s total (%s changed, %s renamed, %s conflicted, %s untracked)",
		report.ChangedFiles(repository), count(files.Changed), count(files.Renamed),
		count(files.Conflicted), count(files.Untracked))
}

func unpushedLines(unpushed git.Unpushed) []string {
	var lines []string

	if unpushed.NoRemote {
		lines = append(lines, report.NoRemote)
	}
	for _, branch := range unpushed.Branches {
		lines = append(lines, fmt.Sprintf("%s (%s)", report.Escape(branch.Name), reasonOf(branch)))
	}
	if count := unpushed.DetachedCommits; count > 0 {
		lines = append(lines, report.Counted(count, "detached commit", "detached commits"))
	}

	if len(lines) == 0 {
		return []string{"none"}
	}

	return lines
}

func reasonOf(branch git.UnpushedBranch) string {
	switch branch.Reason {
	case git.NoUpstream:
		return "no upstream"
	case git.UpstreamGone:
		return "upstream gone"
	default:
		return fmt.Sprintf("+%d ahead", branch.Ahead)
	}
}

func activityLine(activity git.Activity) string {
	return fmt.Sprintf("%s | last commit %s | last fetch %s",
		report.Counted(activity.Stashes, "stash", "stashes"),
		report.Day(activity.LastCommit), report.Day(activity.LastFetch))
}

func warningLines(warning string) []string {
	if warning == "" {
		return []string{"none"}
	}

	var lines []string
	for line := range strings.SplitSeq(warning, "\n") {
		lines = append(lines, report.Escape(line))
	}

	return lines
}
