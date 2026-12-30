package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/status"
)

// send gives the screen the messages, and returns the command of the last one.
func send(current tea.Model, messages ...tea.Msg) (tea.Model, tea.Cmd) {
	var command tea.Cmd
	for _, message := range messages {
		current, command = current.Update(message)
	}

	return current, command
}

func opened(result Result, messages ...tea.Msg) tea.Model {
	start := model{folder: "orchard", again: func() tea.Msg { return reloadDone{} }}
	current, _ := send(start, append([]tea.Msg{tea.WindowSizeMsg{Width: 80, Height: 24}, result}, messages...)...)

	return current
}

func linesOf(current tea.Model) []string {
	return strings.Split(current.View().Content, "\n")
}

func TestAReloadKeepsTheOldListUntilTheNewOneIsComplete(t *testing.T) {
	t.Parallel()

	current, command := send(opened(orchard()), typed("r")...)
	if command == nil {
		t.Fatal("r did not read again")
	}
	current, second := send(current, typed("r")...)
	if second != nil {
		t.Error("a second r read again during the reload")
	}
	current, _ = send(current, reloadProgress{Repositories: orchard().Repositories[:1], Unread: 3})

	lineWith(t, linesOf(current), "reloading 1 of 4 | 1 pending, 1 partial, 1 error, 1 clean")
	if got := listed(linesOf(current)); got != "kiln Ateliê loom press" {
		t.Errorf("listed %q, want the old list", got)
	}

	current, _ = send(current, reloadDone{Repositories: orchard().Repositories[:2]})

	if got := listed(linesOf(current)); got != "kiln Ateliê" {
		t.Errorf("listed %q, want the new list", got)
	}
	if screen := current.View().Content; strings.Contains(screen, "reloading") {
		t.Errorf("screen =\n%s\nwant no mark", screen)
	}
}

func TestRIsIgnoredDuringTheFirstReadingAndIsTextInTheFilter(t *testing.T) {
	t.Parallel()

	for name, current := range map[string]tea.Model{
		"first reading": opened(stillReading()),
		"typing":        opened(orchard(), typed("/")...),
	} {
		if _, command := send(current, typed("r")...); command != nil {
			t.Errorf("%s: r read again", name)
		}
	}
	lineWith(t, linesOf(opened(orchard(), typed("/r?u")...)), "Filter: r?u_")
}

func TestTheSelectionAndTheScrollStayOnTheirRepositoryAfterAReload(t *testing.T) {
	t.Parallel()

	added := manyBranches()
	added.Repositories = append([]status.Repository{{Path: "anvil"}}, added.Repositories...)
	// The first row is selected, but the user never chose it.
	untouched, _ := send(opened(manyBranches(), typed("r")...), reloadDone(added))
	if row := lineWith(t, linesOf(untouched), "│> "); !strings.Contains(row, "kiln") {
		t.Errorf("selected %q, want kiln", row)
	}

	// The user scrolled the details and went back.
	current := opened(manyBranches(), typed("ljjhr")...)
	before := shownDetails(linesOf(current))

	current, _ = send(current, reloadDone(added))

	if row := lineWith(t, linesOf(current), "│> "); !strings.Contains(row, "kiln") {
		t.Errorf("selected %q, want kiln", row)
	}
	if got := shownDetails(linesOf(current)); !slices.Equal(got, before) {
		t.Errorf("details = %q, want %q", got, before)
	}
}

func TestAFailedReloadShowsItsErrorAndMarksTheOldData(t *testing.T) {
	t.Parallel()

	unopened := orchard()
	unopened.Unopened = []string{"locked"}
	failure := reloadDone{Err: errors.New("search \x1b[2J" + strings.Repeat("deep/", 20) + "end: gone")}
	current := opened(unopened, typed("ff/lo")...)
	current, _ = send(current, enterKey, typed("r")[0], failure)

	for _, want := range []string{"OLD DATA | 1 pending, 1 partial, 1 error, 1 clean | ! 1 unopened", `Reload failed: search \x1b[2J`, "end: gone", "│> "} {
		lineWith(t, linesOf(current), want)
	}
	if lines := linesOf(current); len(lines) > 24 {
		t.Errorf("%d lines on a screen of 24", len(lines))
	}

	current, _ = send(current, typed("r")...)
	// Too long for one line: the totals stay whole under the mark.
	current, _ = send(current, reloadProgress{Repositories: orchard().Repositories[:1], Unread: 3})
	lineWith(t, linesOf(current), "OLD DATA | reloading 1 of 4")
	lineWith(t, linesOf(current), "1 pending, 1 partial, 1 error, 1 clean | ! 1 unopened")
	current, _ = send(current, reloadDone(orchard()))

	if screen := current.View().Content; strings.Contains(screen, "OLD DATA") || strings.Contains(screen, "Reload failed") {
		t.Errorf("screen =\n%s\nwant the mark and the error gone", screen)
	}
}

func TestAReloadWorksAfterAFailedFirstSearchAndWithNothingListed(t *testing.T) {
	t.Parallel()

	for name, current := range map[string]tea.Model{
		"failed search": opened(Result{Err: errors.New("broken")}),
		"no repository": opened(Result{}),
		"no match":      opened(orchard(), append(typed("/zz"), enterKey)...),
		"only unopened": opened(Result{Unopened: []string{"locked"}}),
	} {
		current, command := send(current, typed("r")...)
		if command == nil {
			t.Errorf("%s: r did not read again", name)
		}
		current, _ = send(current, reloadDone(Result{Repositories: []status.Repository{{Path: "zz", Activity: git.Activity{Stashes: 1}}}}))

		lineWith(t, linesOf(current), "│> ")
	}
}
