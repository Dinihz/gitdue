package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/status"
)

func sized(width, height int) tea.Msg { return tea.WindowSizeMsg{Width: width, Height: height} }

func assertFits(t *testing.T, lines []string, width, height int) {
	t.Helper()

	tooWide := func(line string) bool { return ansi.StringWidthWc(line) > width }
	if len(lines) > height || slices.ContainsFunc(lines, tooWide) {
		t.Errorf("screen does not fit %dx%d:\n%s", width, height, strings.Join(lines, "\n"))
	}
}

func TestASmallWindowShowsOnePaneAtATime(t *testing.T) {
	t.Parallel()

	for _, size := range []tea.Msg{sized(79, 24), sized(80, 23)} {
		current := opened(orchard(), size)
		for _, step := range []struct {
			key            []tea.Msg
			shown, missing string
		}{
			{nil, "[1] Repositories", "[2] Details"},
			{[]tea.Msg{enterKey}, "[2] Details", "[1] Repositories"},
			{[]tea.Msg{escapeKey}, "[1] Repositories", "[2] Details"},
		} {
			current, _ = send(current, step.key...)

			screen := current.View().Content
			if !strings.Contains(screen, step.shown) || strings.Contains(screen, step.missing) {
				t.Errorf("%v: screen =\n%s\nwant only %s", size, screen, step.shown)
			}
		}
	}
}

func TestColumnsLeaveInOrderAndNoReasonLeavesWithThem(t *testing.T) {
	t.Parallel()

	result := Result{Repositories: []status.Repository{
		{Path: "greenhouse-orders", Status: git.Status{Branch: "seasonal-menu"}, Activity: git.Activity{Stashes: 1}},
		{Path: "kiln", Unpushed: git.Unpushed{NoRemote: true}, Activity: git.Activity{Stashes: 2}},
	}}
	cases := []struct {
		width         int
		shown, hidden []string
	}{
		{79, []string{"A/B", "STASHES"}, nil},
		{57, []string{"STASHES"}, []string{"A/B"}},
		{50, []string{"1 stash", "no remote"}, []string{"A/B", "STASHES"}},
	}

	for _, test := range cases {
		lines := screenAt(test.width, result)
		screen := strings.Join(lines, "\n")

		assertFits(t, lines, test.width, 24)
		for _, want := range test.shown {
			if !strings.Contains(screen, want) {
				t.Errorf("width %d: no %q in:\n%s", test.width, want, screen)
			}
		}
		for _, unwanted := range test.hidden {
			if strings.Contains(screen, unwanted) {
				t.Errorf("width %d: %q still in:\n%s", test.width, unwanted, screen)
			}
		}
	}
}

func TestTheSmallestWindowKeepsTheTotalsTheSelectionAndTheHelpKeys(t *testing.T) {
	t.Parallel()

	old := orchard()
	old.Unopened = []string{"locked"}
	current := opened(old, append(typed("/l"), enterKey, typed("r")[0])...)
	deep := strings.Repeat("deep/", 40)
	start := current.(model)
	start.folder = deep
	current, _ = send(start, reloadDone{Err: errors.New("search " + deep + ": gone")}, typed("r")[0], sized(40, 10))
	current, _ = send(current, reloadProgress{Repositories: old.Repositories[:1], Unread: 3}, typed("j")[0])

	lines := linesOf(current)

	assertFits(t, lines, 40, 10)
	for _, want := range []string{"OLD DATA | reloading 1 of 4", "1 pending, 1 partial", "! 1 unopened", "Reload failed", "...", "│> "} {
		lineWith(t, lines, want)
	}
	if footer := lines[len(lines)-1]; footer != "Enter details  j/k move  ? help  q quit" {
		t.Errorf("footer = %q, want whole keys and then help and quit", footer)
	}

	if !slices.Contains(lines, "! 1 unopened") {
		t.Errorf("screen =\n%s\nwant the unopened folders alone on a line", strings.Join(lines, "\n"))
	}

	for _, key := range []string{"?", "u"} {
		overlaid, _ := send(current, typed(key+"G")...)
		assertFits(t, linesOf(overlaid), 40, 10)
		last := map[string]string{"?": "Ctrl+C           quit", "u": "locked"}[key]
		lineWith(t, linesOf(overlaid), last)
	}
}

func TestAnErrorWithNoRoomLeavesBeforeTheSelectedRow(t *testing.T) {
	t.Parallel()

	many := orchard()
	many.Unopened = []string{"locked"}
	for number := range 1000 {
		many.Repositories = append(many.Repositories, status.Repository{Path: fmt.Sprint("repo-", number)})
	}
	current := opened(many, sized(40, 10), typed("r")[0], reloadDone{Err: errors.New("gone")})

	assertFits(t, linesOf(current), 40, 10)
	for _, want := range []string{"OLD DATA", "! 1 unopened", "│> "} {
		lineWith(t, linesOf(current), want)
	}
	for key, content := range map[string]string{"?": "Move", "u": "locked"} {
		overlaid, _ := send(current, typed(key)...)
		lineWith(t, linesOf(overlaid), content)
	}

	grown, _ := send(current, sized(40, 20))
	lineWith(t, linesOf(grown), "Reload failed: gone")
}

func TestAFailedSearchFitsTheSmallestWindowAndShowsItsReload(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("deep/", 80)
	start := opened(Result{Err: errors.New(long)}).(model)
	start.folder = long
	current, _ := send(start, sized(40, 10), typed("r")[0])

	assertFits(t, linesOf(current), 40, 10)
	lineWith(t, linesOf(current), "more lines")
	lineWith(t, linesOf(current), "? help  q quit")
	for _, key := range []string{"?", "u"} {
		overlaid, _ := send(current, typed(key)...)
		assertFits(t, linesOf(overlaid), 40, 10)
		lineWith(t, linesOf(overlaid), "Reloading...")
	}
}

func TestATooSmallWindowOnlyQuitsAndGivesEverythingBack(t *testing.T) {
	t.Parallel()

	current := opened(manyBranches(), append(typed("/kil"), enterKey, enterKey, typed("j")[0], typed("?")[0], typed("j")[0])...)
	before := linesOf(current)

	for _, size := range []tea.Msg{sized(39, 24), sized(80, 9)} {
		small, _ := send(current, size)
		lineWith(t, linesOf(small), "Terminal too small (")
		small, _ = send(small, append(typed("?f/jr"), escapeKey, enterKey, sized(80, 24))...)

		if after := linesOf(small); !slices.Equal(after, before) {
			t.Errorf("%v: screen =\n%s\nwant\n%s", size, strings.Join(after, "\n"), strings.Join(before, "\n"))
		}
	}

	var long Result
	for number := range 50 {
		long.Repositories = append(long.Repositories, status.Repository{Path: fmt.Sprint("repo-", number)})
	}
	// The selection in the middle of the screen must not come back at its top.
	scrolled := opened(long, typed(strings.Repeat("j", 20))...)
	restored, _ := send(scrolled, sized(80, 4), sized(80, 24))
	if after := linesOf(restored); !slices.Equal(after, linesOf(scrolled)) {
		t.Errorf("screen =\n%s\nwant the list where it was", strings.Join(after, "\n"))
	}

	// While typing, q is text, but not when there is nowhere to type.
	if _, command := send(opened(orchard(), typed("/")...), sized(39, 9), typed("q")[0]); command == nil {
		t.Error("q did not quit")
	}
}

func TestAWideWindowAddsTheDatesOnlyWhenNothingIsCutForThem(t *testing.T) {
	t.Parallel()

	day := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	fetch := day.AddDate(0, 0, 1)
	repository := func(path string) Result {
		return Result{Repositories: []status.Repository{{Path: path, Activity: git.Activity{LastCommit: &day, LastFetch: &fetch}}}}
	}
	long := strings.Repeat("orchard-", 6)
	cases := []struct {
		width int
		path  string
		dates bool
	}{
		{80, "kiln", false},
		{100, "kiln", true},
		{100, long, false},
		{120, strings.Repeat(long, 3), true},
	}

	for _, test := range cases {
		lines := screenAt(test.width, repository(test.path))

		assertFits(t, lines, test.width, 24)
		titles := lineWith(t, lines, "REPOSITORY")
		row := lineWith(t, lines, "│> ")
		got := strings.Contains(titles, "LAST COMMIT  LAST FETCH") && strings.Contains(row, "2026-03-14   2026-03-15")
		if got != test.dates {
			t.Errorf("width %d: dates = %t in:\n%s\n%s", test.width, got, titles, row)
		}
	}
}

func TestResizingKeepsTheSelectionAndTheFocus(t *testing.T) {
	t.Parallel()

	current := opened(manyBranches(), append(typed("j"), enterKey)...)

	for _, size := range []tea.Msg{sized(40, 10), sized(160, 50), sized(80, 24)} {
		current, _ = send(current, size)

		lineWith(t, linesOf(current), "*[2] Details: loom")
	}
}

func TestTheRestOfALongUnopenedPathIsSetIn(t *testing.T) {
	t.Parallel()

	result := Result{Unopened: []string{strings.Repeat("a", 90), "vault"}}

	lines := linesOf(opened(result, typed("u")...))

	lineWith(t, lines, "│ aaa")
	lineWith(t, lines, "│   aaa")
	lineWith(t, lines, "│ vault")
}
