package tui

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/status"
)

func typed(keys string) []tea.Msg {
	var messages []tea.Msg
	for _, key := range keys {
		messages = append(messages, tea.KeyPressMsg{Code: key, Text: string(key)})
	}

	return messages
}

// manyBranches has details that do not fit, each branch with its own name.
func manyBranches() Result {
	var branches []git.UnpushedBranch
	for number := range 20 {
		branches = append(branches, git.UnpushedBranch{Name: "glaze-" + strconv.Itoa(number), Reason: git.NoUpstream})
	}

	return Result{Repositories: []status.Repository{
		{Path: "kiln", Unpushed: git.Unpushed{Branches: branches}},
		{Path: "loom", Unpushed: git.Unpushed{Branches: branches}},
	}}
}

// shownDetails is the rows inside the details box.
func shownDetails(lines []string) []string {
	start := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "[2] Details") })

	var rows []string
	for _, line := range lines[start+1:] {
		if inside, isRow := strings.CutPrefix(line, "│"); isRow {
			rows = append(rows, strings.TrimRight(inside, " │"))
		}
	}

	return rows
}

func TestTheFocusKeysMarkOnePaneAndNeverQuit(t *testing.T) {
	t.Parallel()

	tab, enter := tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: tea.KeyEnter}
	escape := tea.KeyPressMsg{Code: tea.KeyEscape}
	cases := []struct {
		name    string
		keys    []tea.Msg
		focused string
	}{
		{"at the start", nil, "*[1]"},
		{"tab", []tea.Msg{tab}, "*[2]"},
		{"tab twice", []tea.Msg{tab, tab}, "*[1]"},
		{"enter", []tea.Msg{enter}, "*[2]"},
		{"l", typed("ll"), "*[2]"},
		{"h", typed("lh"), "*[1]"},
		{"escape", []tea.Msg{tab, escape, escape}, "*[1]"},
	}

	for _, test := range cases {
		screen := strings.Join(screenAt(80, manyBranches(), test.keys...), "\n")
		if strings.Count(screen, "*[") != 1 || !strings.Contains(screen, test.focused) {
			t.Errorf("%s: want only %s marked in:\n%s", test.name, test.focused, screen)
		}
	}

	if _, command := (model{}).Update(escape); command != nil {
		t.Error("escape returned a command, want the program to go on")
	}
}

func TestEveryLineOfTheDetailsCanBeReached(t *testing.T) {
	t.Parallel()

	all := detailsOf(t, manyBranches().Repositories[0])
	pageDown := tea.KeyPressMsg{Code: tea.KeyPgDown}
	keys := typed("l")
	seen := map[string]bool{}
	for range 8 {
		for _, row := range shownDetails(screenAt(80, manyBranches(), keys...)) {
			seen[row] = true
		}
		keys = append(keys, pageDown)
	}

	for line := range strings.SplitSeq(all, "\n") {
		if !seen[line] {
			t.Errorf("paging never showed %q", line)
		}
	}
}

func TestScrollingStopsAtBothEndsAndCountsTheLinesBelow(t *testing.T) {
	t.Parallel()

	// The details have 25 lines and 9 rows.
	cases := []struct {
		keys        string
		first, last string
	}{
		{"ljj", "Files:", "... 15 more lines"},
		{"lG", "glaze-13", "Warnings: none"},
		{"lGjjk", "glaze-12", "... 2 more lines"},
		{"ljjg", "Path:", "... 17 more lines"},
		{"lkj", "Branch:", "... 16 more lines"},
	}

	for _, test := range cases {
		rows := shownDetails(screenAt(80, manyBranches(), typed(test.keys)...))
		if !strings.Contains(rows[0], test.first) || !strings.Contains(rows[len(rows)-1], test.last) {
			t.Errorf("%s: rows = %q, want from %s to %s", test.keys, rows, test.first, test.last)
		}
	}
}

func TestANewSelectionShowsTheDetailsFromTheTop(t *testing.T) {
	t.Parallel()

	rows := shownDetails(screenAt(80, manyBranches(), typed("lGhj")...))
	if !strings.Contains(rows[0], "Path:     loom") {
		t.Errorf("rows = %q, want the top of the second repository", rows)
	}

	// The selection does not move past the top, so the details stay.
	rows = shownDetails(screenAt(80, manyBranches(), typed("lGhk")...))
	if !strings.Contains(rows[len(rows)-1], "Warnings") {
		t.Errorf("rows = %q, want the details still at their end", rows)
	}
}

func TestPlusGivesTheFocusedPaneTheWholeHeight(t *testing.T) {
	t.Parallel()

	result := manyBranches()
	for range 30 {
		result.Repositories = append(result.Repositories, status.Repository{Path: "quill"})
	}

	list := screenAt(80, result, typed("G+")...)
	lineWith(t, list, "> .  quill")
	if len(list) != 24 || strings.Contains(strings.Join(list, "\n"), "[2]") {
		t.Errorf("want only the list on 24 lines:\n%s", strings.Join(list, "\n"))
	}
	back := screenAt(80, result, typed("G++")...)
	lineWith(t, back, "> .  quill")
	lineWith(t, back, "[2] Details")

	// Scrolled to the end while small, then expanded: no blank rows after the end.
	details := screenAt(80, manyBranches(), typed("lG+")...)
	rows := shownDetails(details)
	if len(details) != 24 || len(rows) != 20 || !strings.Contains(rows[19], "Warnings") {
		t.Errorf("want the end of the details on the last of 20 rows:\n%s", strings.Join(details, "\n"))
	}
}

func TestAWindowThatFitsAllTheDetailsForgetsTheScroll(t *testing.T) {
	t.Parallel()

	tall, small := tea.WindowSizeMsg{Width: 80, Height: 80}, tea.WindowSizeMsg{Width: 80, Height: 24}
	rows := shownDetails(screenAt(80, manyBranches(), append(typed("lG"), tall, small)...))
	if !strings.Contains(rows[0], "Path:") {
		t.Errorf("rows = %q, want the top after the window grew and shrank", rows)
	}
}

// x/ansi counts and cuts keycaps differently, in one way for each measure.
func TestKeycapEmojiNeverHideTheEndOfADetailsLine(t *testing.T) {
	t.Parallel()

	keycaps := strings.Repeat("1\uFE0F\u20E3", 80)
	repository := status.Repository{Path: keycaps + "end"}
	grapheme := tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset}
	cases := []struct {
		name     string
		method   ansi.Method
		messages []tea.Msg
	}{
		{"wcwidth", ansi.WcWidth, nil},
		{"graphemes", ansi.GraphemeWidth, []tea.Msg{grapheme}},
	}

	for _, test := range cases {
		lines := screenAt(80, Result{Repositories: []status.Repository{repository}}, test.messages...)

		rows := shownDetails(lines)
		for _, row := range rows {
			if wc, grapheme := ansi.StringWidthWc(row), ansi.StringWidth(row); max(wc, grapheme) > 78 {
				t.Errorf("%s: row takes %d or %d columns of 78: %q", test.name, wc, grapheme, row)
			}
		}
		shown := strings.Join(rows, "")
		if got := strings.Count(shown, "\u20E3"); got != 80 || !strings.Contains(shown, "end") {
			t.Errorf("%s: %d of 80 keycaps in %q, want all and the end", test.name, got, rows)
		}
		for _, line := range lines[1 : len(lines)-1] {
			if got := test.method.StringWidth(line); got != 80 {
				t.Errorf("%s: line is %d columns wide: %q", test.name, got, line)
			}
		}
	}
}
