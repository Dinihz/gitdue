package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestTheHelpListsEveryKeyByScrolling(t *testing.T) {
	t.Parallel()

	current := opened(orchard(), typed("?")...)
	lineWith(t, linesOf(current), "more lines")
	seen := current.View().Content
	current, _ = send(current, typed("G")...)
	seen += current.View().Content

	for _, line := range strings.Split(keyHelp, "\n") {
		if !strings.Contains(seen, line) {
			t.Errorf("never shown: %q", line)
		}
	}
}

func TestEveryUnopenedFolderIsShownWholeAndEscaped(t *testing.T) {
	t.Parallel()

	result := Result{Unopened: []string{"a\x1b[2J", strings.Repeat("ateliê/", 30) + "vault"}}

	screen := opened(result, typed("u")...).View().Content

	for _, want := range []string{"Unopened folders (2)", `a\x1b[2J`, "vault"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen =\n%s\nwant %q", screen, want)
		}
	}
	lineWith(t, linesOf(opened(orchard(), typed("u")...)), "No unopened folders")
}

func TestClosingAnOverlayLeavesEverythingAsItWas(t *testing.T) {
	t.Parallel()

	filtered := opened(manyBranches(), append(typed("/kil"), enterKey, enterKey, typed("jj")[0], typed("j")[0])...)
	before := linesOf(filtered)

	for name, sequence := range map[string][]tea.Msg{
		"escape":                  append(typed("?jjG"), escapeKey),
		"same key":                typed("uu"),
		"one in place of another": append(typed("?u"), escapeKey),
		"keys of the panes":       append(typed("?f+hl/"), escapeKey),
	} {
		current, _ := send(filtered, sequence...)

		if after := linesOf(current); !slices.Equal(after, before) {
			t.Errorf("%s: screen =\n%s\nwant\n%s", name, strings.Join(after, "\n"), strings.Join(before, "\n"))
		}
	}
}

func TestAReloadUpdatesTheDataUnderAnOpenOverlay(t *testing.T) {
	t.Parallel()

	current := opened(orchard(), typed("ru")...)

	current, _ = send(current, reloadDone{Unopened: []string{"locked"}})

	lineWith(t, linesOf(current), "Unopened folders (1)")
	lineWith(t, linesOf(current), "locked")
}
