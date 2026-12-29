package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/status"
)

// detailsOf is the text inside the second box of a screen tall enough for all of it.
func detailsOf(t *testing.T, repositories ...status.Repository) string {
	t.Helper()

	lines := screenAt(80, Result{Repositories: repositories}, tea.WindowSizeMsg{Width: 80, Height: 60})
	_, details, found := strings.Cut(strings.Join(lines, "\n"), "[2] Details: ")
	if !found {
		t.Fatalf("no details in:\n%s", strings.Join(lines, "\n"))
	}

	var text []string
	for _, line := range strings.Split(details, "\n")[1:] {
		if inside, isRow := strings.CutPrefix(line, "│"); isRow {
			text = append(text, strings.TrimRight(inside, " │"))
		}
	}

	return strings.TrimRight(strings.Join(text, "\n"), "\n")
}

func TestTheDetailsShowAllThatIsPending(t *testing.T) {
	t.Parallel()

	day := time.Date(2030, time.March, 4, 12, 0, 0, 0, time.Local)
	got := detailsOf(t, status.Repository{
		Path: "orchard/kiln",
		Status: git.Status{
			Branch:     "main",
			Upstream:   "origin/main",
			Divergence: &git.Divergence{Ahead: 2, Behind: 1},
			Files:      git.FileCounts{Changed: 1, Renamed: 2, Conflicted: 3, Untracked: 4},
		},
		Unpushed: git.Unpushed{
			NoRemote: true,
			Branches: []git.UnpushedBranch{
				{Name: "main", Reason: git.Ahead, Ahead: 2},
				{Name: "glaze", Reason: git.NoUpstream},
				{Name: "clay", Reason: git.UpstreamGone},
			},
			DetachedCommits: 5,
		},
		Activity: git.Activity{Stashes: 1, LastCommit: &day},
	})

	want := ` Path:     orchard/kiln
 Branch:   main -> origin/main (+2 ahead, 1 behind)
 Files:    10 total (1 changed, 2 renamed, 3 conflicted, 4 untracked)
 Unpushed: no remote
           main (+2 ahead)
           glaze (no upstream)
           clay (upstream gone)
           5 detached commits
 Activity: 1 stash | last commit 2030-03-04 | last fetch -
 Warnings: none`
	if got != want {
		t.Errorf("details =\n%s\nwant\n%s", got, want)
	}
}

func TestAfterAPartialReadingNoFileCountShowsAsZero(t *testing.T) {
	t.Parallel()

	got := detailsOf(t, status.Repository{
		Path:   "loom",
		Status: git.Status{Branch: "main", Warning: "could not open 'a'\ncould not open 'b'"},
	})

	for _, want := range []string{
		"Files:    - total (- changed, - renamed, - conflicted, - untracked)",
		"Warnings: could not open 'a'\n           could not open 'b'",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("details =\n%s\nwant %q", got, want)
		}
	}
}

func TestTheDetailsFollowTheSelectionAndShowTheWholeError(t *testing.T) {
	t.Parallel()

	message := "read anvil: " + strings.Repeat("very ", 30) + "slow"
	repositories := []status.Repository{{Path: "kiln"}, {Path: "anvil", Err: errors.New(message)}}
	lines := screenAt(80, Result{Repositories: repositories}, tea.KeyPressMsg{Code: tea.KeyDown})

	lineWith(t, lines, "[2] Details: anvil")
	got := detailsOf(t, repositories[1])
	// Spaces at the wrap points cannot be told from the padding of the box.
	squeeze := func(text string) string { return strings.Join(strings.Fields(text), "") }
	if squeeze(got) != squeeze("Path: anvil Error: "+message) {
		t.Errorf("details =\n%s\nwant only the path and the whole error", got)
	}
}

func TestTheDetailsEscapeTextFromTheRepository(t *testing.T) {
	t.Parallel()

	got := detailsOf(t, status.Repository{
		Path:     "kiln\x1b",
		Status:   git.Status{Branch: "b\x07", Upstream: "up\x1b[2J", Warning: "warn\r"},
		Unpushed: git.Unpushed{Branches: []git.UnpushedBranch{{Name: "new\x9b", Reason: git.NoUpstream}}},
	}) + detailsOf(t, status.Repository{Path: "anvil", Err: errors.New("bad\x1b]0;title")})

	for _, want := range []string{`kiln\x1b`, `b\a`, `up\x1b[2J`, `warn\r`, `new\x9b`, `bad\x1b]0;title`} {
		if !strings.Contains(got, want) {
			t.Errorf("details =\n%s\nwant %q", got, want)
		}
	}
}

func TestDetailsThatDoNotFitSayHowManyLinesAreMissing(t *testing.T) {
	t.Parallel()

	// The details have 9 lines at 80x24 and this repository needs 29.
	lines := screenAt(80, crowded(20))

	// The path and the branch take two lines each.
	lineWith(t, lines, "│ ... 21 more lines ")
}

func TestTheBoxesFillTheWindow(t *testing.T) {
	t.Parallel()

	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 170, Height: 40}} {
		lines := screenAt(size.Width, crowded(2), size)

		if len(lines) != size.Height {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, line := range lines[1 : len(lines)-1] {
			if got := ansi.StringWidthWc(line); got != size.Width {
				t.Errorf("%v: line is %d columns wide: %q", size, got, line)
			}
		}
	}
}

// x/ansi measures these emoji one way to cut and another way to count.
func TestAnEmojiAtTheCutKeepsTheBoxInsideTheWindow(t *testing.T) {
	t.Parallel()

	grapheme := tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset}
	cases := []struct {
		method   ansi.Method
		name     string
		messages []tea.Msg
	}{
		{ansi.WcWidth, strings.Repeat("a", 60) + "\U0001F44D\U0001F3FD", nil},
		{ansi.GraphemeWidth, "1\uFE0F\u20E3" + strings.Repeat("a", 61), []tea.Msg{grapheme}},
	}

	for _, test := range cases {
		lines := screenAt(80, Result{Repositories: []status.Repository{{Path: test.name}}}, test.messages...)

		title := lineWith(t, lines, "[2] Details: ")
		if got := test.method.StringWidth(title); got != 80 {
			t.Errorf("method %d: title is %d columns wide: %q", test.method, got, title)
		}
	}
}

func TestLargeTotalsAreNeverCut(t *testing.T) {
	t.Parallel()

	result := Result{Unopened: make([]string, 1000)}
	stashed := git.Activity{Stashes: 1}
	partial := git.Status{Warning: "could not open a folder"}
	for number := range 1000 {
		name := fmt.Sprint(number)
		result.Repositories = append(result.Repositories,
			status.Repository{Path: name, Activity: stashed},
			status.Repository{Path: name, Status: partial},
			status.Repository{Path: name, Err: errors.New("broken")},
			status.Repository{Path: name})
	}
	lines := screenAt(80, result)

	lineWith(t, lines, "1000 pending, 1000 partial, 1000 error, 1000 clean | ! 1000 unopened")
	for _, line := range lines {
		if width := ansi.StringWidthWc(line); width > 80 {
			t.Errorf("line is %d columns wide: %q", width, line)
		}
	}
	if len(lines) != 24 {
		t.Errorf("%d lines on a screen of 24", len(lines))
	}
}

func TestADetachedHeadShowsNoUpstreamText(t *testing.T) {
	t.Parallel()

	got := detailsOf(t, status.Repository{Path: "kiln", Status: git.Status{Detached: true}})

	if !strings.Contains(got, "Branch:   (detached)\n") {
		t.Errorf("details =\n%s\nwant the branch as only (detached)", got)
	}
}
