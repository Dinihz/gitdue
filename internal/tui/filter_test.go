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

var (
	enterKey     = tea.KeyPressMsg{Code: tea.KeyEnter}
	escapeKey    = tea.KeyPressMsg{Code: tea.KeyEscape}
	backspaceKey = tea.KeyPressMsg{Code: tea.KeyBackspace}
)

func keys(groups ...[]tea.Msg) []tea.Msg {
	var messages []tea.Msg
	for _, group := range groups {
		messages = append(messages, group...)
	}

	return messages
}

func orchard() Result {
	return Result{Repositories: []status.Repository{
		{Path: "kiln", Status: git.Status{Branch: "main"}, Activity: git.Activity{Stashes: 1}},
		{Path: "Ateliê", Status: git.Status{Branch: "main", Warning: "could not open a folder"}},
		{Path: "loom", Err: errors.New("broken")},
		{Path: "press", Status: git.Status{Branch: "feature/Glaze"}},
	}}
}

// listed is the names in the list, in order.
func listed(lines []string) string {
	var names []string
	for _, repository := range orchard().Repositories {
		for _, line := range lines {
			isRow := strings.HasPrefix(line, "│> ") || strings.HasPrefix(line, "│  ")
			if isRow && strings.Contains(line, " "+repository.Path+" ") {
				names = append(names, repository.Path)
			}
		}
	}

	return strings.Join(names, " ")
}

func TestTheFilterAndTheScopeChooseWhatIsListed(t *testing.T) {
	t.Parallel()

	paste := func(text string) []tea.Msg { return []tea.Msg{tea.PasteMsg{Content: text}} }
	cases := []struct {
		name   string
		keys   []tea.Msg
		listed string
		header string
	}{
		{"path, ignoring case", keys(typed("/ATELIÊ")), "Ateliê", "[All]"},
		{"branch", keys(typed("/glaze")), "press", "[All]"},
		{"shortcuts are text", keys(typed("/qjf+")), "", "[All]"},
		{"backspace", keys(typed("/ateliêx"), []tea.Msg{backspaceKey}), "Ateliê", "[All]"},
		{"pasted breaks and controls", keys(typed("/"), paste("ki\r\n\tln\x1b\n")), "kiln", "[All]"},
		{"paste outside the filter", paste("kiln"), "kiln Ateliê loom press", "[All]"},
		{"enter keeps", keys(typed("/loom"), []tea.Msg{enterKey}), "loom", "[All] /loom"},
		{"escape clears", keys(typed("/loom"), []tea.Msg{enterKey, escapeKey}), "kiln Ateliê loom press", "[All]"},
		{"escape while typing", keys(typed("/loom"), []tea.Msg{escapeKey}), "kiln Ateliê loom press", "[All]"},
		{"pending and problems", typed("f"), "kiln Ateliê loom", "[Pending+Issues]"},
		{"only problems", typed("ff"), "Ateliê loom", "[Issues]"},
		{"all again", typed("fff"), "kiln Ateliê loom press", "[All]"},
		{"from the expanded details", typed("l+/ki"), "kiln", "[All]"},
		{"scope and filter", keys(typed("ff/lo"), []tea.Msg{enterKey}), "loom", "[Issues] /lo"},
	}

	for _, test := range cases {
		lines := screenAt(80, orchard(), test.keys...)

		if got := listed(lines); got != test.listed {
			t.Errorf("%s: listed %q, want %q", test.name, got, test.listed)
		}
		if !strings.HasSuffix(lines[0], " "+test.header) {
			t.Errorf("%s: header %q, want it to end with %q", test.name, lines[0], test.header)
		}
		if !strings.Contains(lines[0], "1 pending, 1 partial, 1 error, 1 clean") {
			t.Errorf("%s: header %q, want the totals of every repository", test.name, lines[0])
		}
	}
}

func TestLettersTypedInTheFilterAreNotShortcuts(t *testing.T) {
	t.Parallel()

	lineWith(t, screenAt(80, orchard(), typed("/qjf+")...), "Filter: qjf+_")
}

func TestTheTextOfTheOpenedFolderMatchesNothing(t *testing.T) {
	t.Parallel()

	result := Result{Root: "orchard", Repositories: []status.Repository{{Path: "orchard/kiln"}}}

	lineWith(t, screenAt(80, result, typed("/orchard")...), `No repositories match "orchard"`)
	lineWith(t, screenAt(80, result, typed("/kiln")...), "│> ")
}

func TestTheSelectionFollowsItsRepository(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		keys     []tea.Msg
		selected string
	}{
		{"still shown", typed("jjf"), "loom"},
		{"filtered out", typed("jjj/ki"), "kiln"},
		{"filter cleared", keys(typed("/loom"), []tea.Msg{escapeKey}), "loom"},
	}

	for _, test := range cases {
		lines := screenAt(80, orchard(), test.keys...)

		if row := lineWith(t, lines, "│> "); !strings.Contains(row, test.selected) {
			t.Errorf("%s: selected %q, want %s", test.name, row, test.selected)
		}
		lineWith(t, lines, "[2] Details: "+test.selected)
	}
}

func TestEscapeLeavesTheDetailsBeforeClearingTheFilter(t *testing.T) {
	t.Parallel()

	inDetails := keys(typed("/loom"), []tea.Msg{enterKey, enterKey, escapeKey})
	lines := screenAt(80, orchard(), inDetails...)

	lineWith(t, lines, "*[1]")
	if got := listed(lines); got != "loom" {
		t.Errorf("listed %q, want the filter kept", got)
	}
}

func TestAnEmptyListSaysWhyAndCanBeLeft(t *testing.T) {
	t.Parallel()

	clean := Result{Repositories: []status.Repository{{Path: "kiln"}, {Path: "loom"}}}
	unopened := Result{Repositories: clean.Repositories, Unopened: []string{"locked"}}
	stashed := Result{Repositories: []status.Repository{{Path: "kiln", Activity: git.Activity{Stashes: 1}}}}
	cases := []struct {
		name    string
		result  Result
		keys    []tea.Msg
		message string
		leave   []tea.Msg
	}{
		{"no match", clean, keys(typed("/zz"), []tea.Msg{enterKey}), `No repositories match "zz"`, []tea.Msg{escapeKey}},
		{"all clean", clean, typed("f"), "All 2 repositories clean", typed("ff")},
		{"unopened", unopened, typed("f"), "No repositories in this scope", typed("ff")},
		{"pending but no problem", stashed, typed("ff"), "No repositories in this scope", typed("f")},
		{"search again", clean, keys(typed("/zz"), []tea.Msg{enterKey}), `No repositories match "zz"`,
			[]tea.Msg{tea.KeyPressMsg{Code: '/', Text: "/"}, backspaceKey, backspaceKey}},
		{"from the details", stashed, keys([]tea.Msg{enterKey}, typed("ff")), "No repositories in this scope", typed("f")},
	}

	for _, test := range cases {
		screen := strings.Join(screenAt(80, test.result, test.keys...), "\n")

		if !strings.Contains(screen, test.message) || !strings.Contains(screen, "q quit") && !strings.Contains(screen, "Filter: ") {
			t.Errorf("%s: screen =\n%s\nwant %q and a way out", test.name, screen, test.message)
		}
		left := screenAt(80, test.result, keys(test.keys, test.leave)...)
		lineWith(t, left, "*[1]")
		lineWith(t, left, "│> ")
	}
}

func TestALongFilterKeepsTheTotalsAndTheHeight(t *testing.T) {
	t.Parallel()

	long := []tea.Msg{tea.PasteMsg{Content: strings.Repeat("orchard/", 100)}}
	for name, sequence := range map[string][]tea.Msg{
		"typing": keys(typed("/"), long),
		"kept":   keys(typed("/"), long, []tea.Msg{enterKey}),
	} {
		lines := screenAt(80, orchard(), sequence...)

		if len(lines) > 24 {
			t.Errorf("%s: %d lines on a screen of 24", name, len(lines))
		}
		lineWith(t, lines, "1 pending, 1 partial, 1 error, 1 clean")
		lineWith(t, lines, "gitdue orchard")
		for _, line := range lines {
			if width := len([]rune(line)); width > 80 {
				t.Errorf("%s: line of %d columns: %q", name, width, line)
			}
		}
	}
}

// stillReading is what the screen gets while some repositories are not read yet.
func stillReading(repositories ...status.Repository) Result {
	return Result{Repositories: repositories, Unread: 3}
}

func TestAnUnfinishedReadingShowsItsProgressAndConcludesNothing(t *testing.T) {
	t.Parallel()

	clean := stillReading(status.Repository{Path: "kiln"}, status.Repository{Path: "loom"})
	unopened := clean
	unopened.Unopened = []string{"locked"}
	cases := []struct {
		name     string
		result   Result
		keys     []tea.Msg
		progress string
	}{
		{"none read", stillReading(), nil, "reading 0 of 3"},
		{"only clean ones, out of scope", clean, typed("f"), "reading 2 of 5"},
		{"no match yet", clean, typed("/zz"), "reading 2 of 5"},
		{"all totals", unopened, nil, "reading 2 of 5"},
	}

	for _, test := range cases {
		screen := strings.Join(screenAt(80, test.result, test.keys...), "\n")

		for _, want := range []string{test.progress, " pending, ", " clean"} {
			if !strings.Contains(screen, want) {
				t.Errorf("%s: screen =\n%s\nwant %q", test.name, screen, want)
			}
		}
		for _, conclusion := range []string{"No git repositories", "All 2", "No repositories"} {
			if strings.Contains(screen, conclusion) {
				t.Errorf("%s: screen =\n%s\nwant no %q", test.name, screen, conclusion)
			}
		}
	}
	lineWith(t, screenAt(80, unopened), "0 pending, 0 partial, 0 error, 2 clean | ! 1 unopened")
}

func TestTheSelectionStaysOnTheFirstRowUntilTheUserChoosesOne(t *testing.T) {
	t.Parallel()

	kiln, loom := status.Repository{Path: "kiln"}, status.Repository{Path: "loom"}
	pending := status.Repository{Path: "press", Activity: git.Activity{Stashes: 1}}
	arrival := []tea.Msg{stillReading(pending, kiln, loom)}
	cases := []struct {
		name     string
		keys     []tea.Msg
		selected string
	}{
		{"not moved", arrival, "press"},
		{"moved", keys(typed("j"), arrival), "loom"},
		{"moved back to the top", keys(typed("jk"), arrival), "kiln"},
		{"details read, then back to the list", keys(typed("lh"), arrival), "kiln"},
		{"filtered, not moved", keys(typed("/o"), arrival, []tea.Msg{escapeKey}), "press"},
		{"filtered while arriving", keys(typed("j/o"), arrival), "loom"},
		{"match arrives after the filter", keys(typed("/press"), arrival), "press"},
	}

	for _, test := range cases {
		lines := screenAt(80, stillReading(kiln, loom), test.keys...)

		if row := lineWith(t, lines, "│> "); !strings.Contains(row, test.selected) {
			t.Errorf("%s: selected %q, want %s", test.name, row, test.selected)
		}
	}
}

func TestTheDetailsBeingReadStayWhenRepositoriesArriveAbove(t *testing.T) {
	t.Parallel()

	partial := manyBranches()
	partial.Unread = 1
	anvil := status.Repository{Path: "anvil", Unpushed: partial.Repositories[0].Unpushed}
	arrival := Result{Repositories: append([]status.Repository{anvil}, partial.Repositories...)}
	scrolled := typed("ljj")

	before := screenAt(80, partial, scrolled...)
	after := screenAt(80, partial, keys(scrolled, []tea.Msg{arrival})...)

	lineWith(t, after, "[2] Details: kiln")
	if got, want := shownDetails(after), shownDetails(before); !slices.Equal(got, want) {
		t.Errorf("details = %q, want %q", got, want)
	}
}
