package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/status"
)

func screenAt(width int, result Result, messages ...tea.Msg) []string {
	var current tea.Model = model{folder: "orchard"}
	for _, message := range append([]tea.Msg{tea.WindowSizeMsg{Width: width, Height: 24}, result}, messages...) {
		current, _ = current.Update(message)
	}

	return strings.Split(current.View().Content, "\n")
}

func lineWith(t *testing.T, lines []string, text string) string {
	t.Helper()

	index := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, text) })
	if index < 0 {
		t.Fatalf("no line with %q in:\n%s", text, strings.Join(lines, "\n"))
	}

	return lines[index]
}

func TestOnlyACleanRepositoryIsMarkedClean(t *testing.T) {
	t.Parallel()

	stashed := git.Activity{Stashes: 1}
	partial := git.Status{Warning: "could not open a folder"}
	diverged := partial
	diverged.Divergence = &git.Divergence{Ahead: 1, Behind: 2}
	lines := screenAt(80, Result{Repositories: []status.Repository{
		{Path: "kiln", Activity: stashed, Status: diverged},
		{Path: "loom", Status: partial},
		{Path: "anvil", Err: errors.New("broken")},
		{Path: "quill"},
	}})

	for name, want := range map[string][]string{
		"kiln":  {"*~", "kiln", "-", "+1/-2", "0", "1"},
		"loom":  {"~", "loom", "-", "-", "0", "0"},
		"anvil": {"!", "anvil", "-", "-", "-", "could", "not", "read", "-"},
		"quill": {".", "quill", "0", "-", "0", "0"},
	} {
		got := strings.Fields(strings.TrimPrefix(strings.Trim(lineWith(t, lines, name), "│"), ">"))
		if !slices.Equal(got, want) {
			t.Errorf("row of %s = %q, want %q", name, got, want)
		}
	}
}

func crowded(branches int) Result {
	long := strings.Repeat("deep/", 20) + "bakery-site"

	return Result{Repositories: []status.Repository{{
		Path:     long,
		Status:   git.Status{Branch: "feature/" + strings.Repeat("x", 60) + "-ovens"},
		Unpushed: git.Unpushed{NoRemote: true, Branches: make([]git.UnpushedBranch, branches), DetachedCommits: 1},
	}}}
}

func TestLongNamesGiveRoomToTheReasonsAndKeepTheirEnd(t *testing.T) {
	t.Parallel()

	lines := screenAt(80, crowded(2))

	row := lineWith(t, lines, "no remote, 2 branches")
	if !strings.Contains(row, "...") || !strings.Contains(row, "-site") || !strings.Contains(row, "ens ") {
		t.Errorf("row = %q, want both names cut at the start", row)
	}
	for _, line := range lines {
		if width := ansi.StringWidthWc(line); width > 80 {
			t.Errorf("line is %d columns wide: %q", width, line)
		}
	}
}

func TestReasonsThatDoNotFitAreVisiblyCut(t *testing.T) {
	t.Parallel()

	row := lineWith(t, screenAt(50, crowded(2)), "no remote")

	if !strings.HasSuffix(strings.TrimRight(row, " │"), "...") {
		t.Errorf("row = %q, want the cut reasons to end in an ellipsis", row)
	}
}

func TestNamesFromDiskAreEscaped(t *testing.T) {
	t.Parallel()

	lines := screenAt(80, Result{Repositories: []status.Repository{
		{Path: "evil\x1b[2J\nrow", Status: git.Status{Branch: "b\x07"}},
	}})

	row := lineWith(t, lines, `evil\x1b[2J\nrow`)
	if !strings.Contains(row, `b\a`) || strings.ContainsAny(strings.Join(lines, ""), "\x1b\x07") {
		t.Errorf("row = %q, want every control character escaped", row)
	}
}

func TestWideCharactersKeepColumnsAlignedAndInsideTheScreen(t *testing.T) {
	t.Parallel()

	// Terminals that report mode 2027 measure an emoji differently.
	grapheme := tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset}
	result := Result{Repositories: []status.Repository{
		{Path: strings.Repeat("果樹園", 20), Status: git.Status{Branch: "枝"}},
		{Path: "a" + strings.Repeat("果樹園", 20), Status: git.Status{Branch: strings.Repeat("枝", 30)}},
		{Path: "love-\u2764\ufe0f", Status: git.Status{Branch: "main"}},
	}}

	for method, messages := range map[ansi.Method][]tea.Msg{ansi.WcWidth: nil, ansi.GraphemeWidth: {grapheme}} {
		lines := screenAt(80, result, messages...)
		header := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "REPOSITORY") })
		if header < 0 {
			t.Fatalf("no titles in:\n%s", strings.Join(lines, "\n"))
		}
		title := lines[header]
		want := method.StringWidth(title[:strings.Index(title, "STASHES")])

		for _, row := range lines[header+1 : header+1+len(result.Repositories)] {
			if got := method.StringWidth(strings.TrimRight(row, " │")) - 1; got != want {
				t.Errorf("method %d: stashes of %q at column %d, want %d", method, row, got, want)
			}
		}
	}
}

func TestWrappingWideCharactersLosesNothing(t *testing.T) {
	t.Parallel()

	message := "open " + strings.Repeat("果", 60) + " denied"
	lines := screenAt(41, Result{Err: errors.New(message)})

	for _, line := range lines {
		if width := ansi.StringWidthWc(line); width > 41 {
			t.Errorf("line is %d columns wide: %q", width, line)
		}
	}
	if !strings.Contains(strings.Join(lines, ""), message) {
		t.Errorf("screen = %q, want the whole error", lines)
	}
}
