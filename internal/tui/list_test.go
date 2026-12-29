package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Dinihz/gitdue/internal/status"
)

func TestTheSelectionStaysInTheListAndOnTheScreen(t *testing.T) {
	t.Parallel()

	var result Result
	for number := range 50 {
		result.Repositories = append(result.Repositories, status.Repository{Path: fmt.Sprintf("repo-%02d", number)})
	}

	// At 80x24 there are 17 rows.
	press := func(code rune) tea.Msg { return tea.KeyPressMsg{Code: code} }
	text := func(key string) tea.Msg { return tea.KeyPressMsg{Code: []rune(key)[0], Text: key} }
	control := func(code rune) tea.Msg { return tea.KeyPressMsg{Code: code, Mod: tea.ModCtrl} }
	end := press(tea.KeyEnd)

	cases := []struct {
		name     string
		keys     []tea.Msg
		selected int
	}{
		{"up at the top", []tea.Msg{press(tea.KeyUp), text("k")}, 0},
		{"down", []tea.Msg{press(tea.KeyDown), text("j")}, 2},
		{"up", []tea.Msg{end, press(tea.KeyUp), text("k")}, 47},
		{"end", []tea.Msg{end, text("j"), press(tea.KeyDown)}, 49},
		{"G then g", []tea.Msg{text("G"), text("g")}, 0},
		{"G", []tea.Msg{text("G")}, 49},
		{"home", []tea.Msg{end, press(tea.KeyHome)}, 0},
		{"pages", []tea.Msg{press(tea.KeyPgDown), press(tea.KeyPgDown), press(tea.KeyPgUp)}, 17},
		{"half pages", []tea.Msg{control('d'), control('d'), control('d'), control('u')}, 16},
		{"smaller window", []tea.Msg{end, tea.WindowSizeMsg{Width: 80, Height: 12}}, 49},
		{"narrow window", []tea.Msg{end, tea.WindowSizeMsg{Width: 30, Height: 20}}, 49},
		{"larger window", []tea.Msg{end, tea.WindowSizeMsg{Width: 80, Height: 40}}, 49},
	}

	for _, test := range cases {
		lines := screenAt(80, result, test.keys...)

		row := lineWith(t, lines, "> ")
		if want := fmt.Sprintf("repo-%02d", test.selected); !strings.Contains(row, want) {
			t.Errorf("%s: selected %q, want %s", test.name, row, want)
		}
		height := 24
		for _, message := range test.keys {
			if size, ok := message.(tea.WindowSizeMsg); ok {
				height = size.Height
			}
		}
		if len(lines) > height {
			t.Errorf("%s: %d lines on a screen of %d", test.name, len(lines), height)
		}
	}
}
