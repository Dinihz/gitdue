package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Dinihz/gitdue/internal/status"
)

const (
	orangeCode  = "\x1b[38;2;240;80;50m"
	nameCode    = "\x1b[38;2;240;80;50;1mgitdue\x1b[m"
	reverseCode = "\x1b[7m"
)

func colored(result Result, noColor string, size tea.Msg, messages ...tea.Msg) []string {
	current := opened(result, size).(model)
	current.styles = stylesFor(noColor)
	after, _ := send(current, messages...)

	return linesOf(after)
}

func TestOnlyWhatHasTheFocusIsOrange(t *testing.T) {
	t.Parallel()

	cases := []struct {
		keys           string
		orange, others string
	}{
		{"", "*[1] Repositories", "[2] Details"},
		{"l", "*[2] Details", "[1] Repositories"},
		{"?", "Keys", ""},
		{"u", "Unopened folders", ""},
	}

	for _, test := range cases {
		lines := colored(orchard(), "", sized(80, 24), typed(test.keys)...)

		if !strings.HasPrefix(lineWith(t, lines, test.orange), orangeCode+"┌") {
			t.Errorf("%q: %q is not orange", test.keys, test.orange)
		}
		if test.others != "" && strings.Contains(lineWith(t, lines, test.others), orangeCode) {
			t.Errorf("%q: %q is orange", test.keys, test.others)
		}
		if !strings.HasPrefix(lines[0], nameCode) {
			t.Errorf("%q: header = %q, want the name orange and bold", test.keys, lines[0])
		}
	}
}

func TestTheSelectedRowIsHighlightedFromBorderToBorder(t *testing.T) {
	t.Parallel()

	var long Result
	for number := range 30 {
		long.Repositories = append(long.Repositories, status.Repository{Path: fmt.Sprintf("repo-%02d", number)})
	}

	cases := []struct {
		result Result
		keys   string
	}{
		{orchard(), "j"},
		// The details having the focus must not take the highlight away.
		{orchard(), "jl"},
		// The last row of a list longer than the screen, which has scrolled.
		{long, "G"},
	}

	for _, test := range cases {
		keys := test.keys
		lines := colored(test.result, "", sized(80, 24), typed(keys)...)

		highlighted := slices.DeleteFunc(slices.Clone(lines), func(line string) bool {
			return !strings.Contains(line, reverseCode)
		})
		if len(highlighted) != 1 || !strings.Contains(highlighted[0], "> ") {
			t.Fatalf("%q: highlighted = %q, want the selected row alone", keys, highlighted)
		}

		_, after, _ := strings.Cut(highlighted[0], reverseCode)
		row, _, _ := strings.Cut(after, ansi.ResetStyle)
		if width := ansi.StringWidth(row); width != 78 {
			t.Errorf("%q: %d columns highlighted, want 78", keys, width)
		}
	}
}

func TestAnyNoColorValueLeavesNoStyle(t *testing.T) {
	t.Parallel()

	screen := strings.Join(colored(orchard(), "yes", sized(80, 24)), "\n")

	if strings.Contains(screen, "\x1b") {
		t.Errorf("screen has styles:\n%q", screen)
	}
}

func TestColorNeverChangesTheText(t *testing.T) {
	t.Parallel()

	for _, size := range []tea.Msg{sized(40, 10), sized(80, 24), sized(160, 40)} {
		for _, keys := range []string{"", "l", "?"} {
			with := ansi.Strip(strings.Join(colored(orchard(), "", size, typed(keys)...), "\n"))
			without := strings.Join(colored(orchard(), "1", size, typed(keys)...), "\n")

			if with != without {
				t.Errorf("%v %q: with color =\n%s\nwithout =\n%s", size, keys, with, without)
			}
		}
	}
}
