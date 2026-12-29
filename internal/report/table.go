package report

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Dinihz/gitdue/internal/status"
)

// unknown stands for a value that does not exist or could not be read, never zero.
const unknown = "-"

var header = []string{
	"REPOSITORY", "BRANCH", "CHANGED", "AHEAD", "BEHIND", "UNPUSHED", "STASHES", "LAST COMMIT", "LAST FETCH",
}

func writeTable(output io.Writer, repositories []status.Repository) error {
	// An unread repository has no values: showing its empty fields would look clean.
	read := slices.DeleteFunc(slices.Clone(repositories), func(repository status.Repository) bool {
		return repository.Err != nil
	})
	if len(read) == 0 {
		return nil
	}

	table := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, strings.Join(header, "\t"))
	for _, repository := range read {
		fmt.Fprintln(table, strings.Join(cells(repository), "\t"))
	}

	return table.Flush()
}

func cells(repository status.Repository) []string {
	ahead, behind := unknown, unknown
	if divergence := repository.Status.Divergence; divergence != nil {
		ahead, behind = strconv.Itoa(divergence.Ahead), strconv.Itoa(divergence.Behind)
	}

	return []string{
		Escape(repository.Path),
		BranchName(repository),
		ChangedFiles(repository),
		ahead,
		behind,
		Unpushed(repository),
		strconv.Itoa(repository.Activity.Stashes),
		day(repository.Activity.LastCommit),
		day(repository.Activity.LastFetch),
	}
}

// BranchName, ChangedFiles and Unpushed are exported so the screen shows the same values.
func BranchName(repository status.Repository) string {
	if repository.Status.Detached {
		return "(detached)"
	}

	return Escape(repository.Status.Branch)
}

func ChangedFiles(repository status.Repository) string {
	files := repository.Status.Files
	count := files.Changed + files.Renamed + files.Conflicted + files.Untracked
	if repository.Status.Warning == "" {
		return strconv.Itoa(count)
	}
	if count == 0 {
		return unknown
	}

	// Some files were not read, so this is only the least there are.
	return strconv.Itoa(count) + "+"
}

// Unpushed also tells the reasons to be pending that have no column of their own.
func Unpushed(repository status.Repository) string {
	var reasons []string

	if repository.Unpushed.NoRemote {
		reasons = append(reasons, "no remote")
	}
	reasons = addCount(reasons, len(repository.Unpushed.Branches), "branch", "branches")
	reasons = addCount(reasons, repository.Unpushed.DetachedCommits, "detached commit", "detached commits")

	if len(reasons) == 0 {
		return "0"
	}

	return strings.Join(reasons, ", ")
}

func addCount(reasons []string, count int, one, many string) []string {
	switch {
	case count == 1:
		return append(reasons, "1 "+one)
	case count > 1:
		return append(reasons, fmt.Sprintf("%d %s", count, many))
	}

	return reasons
}

func day(date *time.Time) string {
	if date == nil {
		return unknown
	}

	return date.Format(time.DateOnly)
}
