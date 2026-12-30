package tui

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/Dinihz/gitdue/internal/report"
	"github.com/Dinihz/gitdue/internal/status"
)

type scope int

const (
	scopeAll scope = iota
	scopePending
	scopeProblems
	scopeCount
)

var scopeNames = [scopeCount]string{"All", "Pending+Issues", "Issues"}

// filter is what narrows the list. It never changes the totals.
type filter struct {
	query string
	// typing means that keys are text, not shortcuts.
	typing bool
	scope  scope
}

// matching is the repositories that are in the scope and hold the query.
func (f filter) matching(repositories []status.Repository, root string) []status.Repository {
	if f.query == "" && f.scope == scopeAll {
		return repositories
	}

	return slices.DeleteFunc(slices.Clone(repositories), func(repository status.Repository) bool {
		return !f.inScope(repository) || !f.holds(repository, root)
	})
}

func (f filter) inScope(repository status.Repository) bool {
	switch f.scope {
	case scopePending:
		return needsAttention(repository)
	case scopeProblems:
		return hasProblem(repository)
	default:
		return true
	}
}

func needsAttention(repository status.Repository) bool {
	return repository.Pending() || hasProblem(repository)
}

func hasProblem(repository status.Repository) bool {
	return repository.Err != nil || repository.Status.Warning != ""
}

// The path is searched inside the root: text of the root would match every repository.
func (f filter) holds(repository status.Repository, root string) bool {
	query := strings.ToLower(f.query)
	contains := func(text string) bool { return strings.Contains(strings.ToLower(text), query) }
	if contains(report.Escape(pathInside(root, repository.Path))) {
		return true
	}

	return contains(report.BranchName(repository))
}

// pathInside is the path from the root, or all of it when it is not inside.
func pathInside(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(relative) {
		return path
	}
	if relative != "." {
		return relative
	}

	// The root is itself a repository, maybe opened as ".": its name is what is left.
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}

	return filepath.Base(absolute)
}

// edit handles a key while the filter is being typed.
func (m model) edit(key tea.KeyPressMsg) model {
	switch key.String() {
	case "enter":
		m.filter.typing = false
		return m
	case "esc":
		m.filter.typing = false
		return m.searching("")
	case "backspace":
		_, size := utf8.DecodeLastRuneInString(m.filter.query)
		return m.searching(m.filter.query[:len(m.filter.query)-size])
	default:
		return m.insert(key.Text)
	}
}

// Line breaks and control characters in pasted text would break the screen.
func (m model) insert(text string) model {
	printable := strings.Map(func(character rune) rune {
		if !strconv.IsPrint(character) {
			return -1
		}

		return character
	}, text)

	return m.searching(m.filter.query + printable)
}

func (m model) searching(query string) model {
	next := m.filter
	next.query = query

	return m.filteredBy(next)
}

// filteredBy keeps the selected repository when it is still shown, else takes the first.
func (m model) filteredBy(next filter) model {
	previous := m.selectedPath()
	// While reading, a row the user did not choose gives way to the first one.
	keep := m.chosen || m.result.Unread == 0
	m.filter = next

	return m.reselected(previous, keep)
}

// selectedPath is empty when nothing is listed.
func (m model) selectedPath() string {
	shown := m.repositories()
	if len(shown) == 0 {
		return ""
	}

	return shown[m.selected].Path
}

// reselected selects previous again if asked to and it is listed, else the first row.
func (m model) reselected(previous string, keep bool) model {
	index := slices.IndexFunc(m.repositories(), func(repository status.Repository) bool {
		return repository.Path == previous
	})
	if index < 0 {
		index, m.chosen = 0, false
	}
	if !keep {
		index = 0
	}

	m.selected = index
	if m.selectedPath() != previous {
		m.detailTop = 0
	}

	return m
}

// tag names the scope and the filter that was kept, for the header.
func (f filter) tag() string {
	tag := "[" + scopeNames[f.scope] + "]"
	if f.query != "" && !f.typing {
		tag += " /" + f.query
	}

	return tag
}

// prompt is the footer while typing. It keeps the end of the text on the screen.
func (m model) prompt() string {
	const label, hint = "Filter: ", "  Enter keep  Esc clear"

	text := m.filter.query + "_"
	if m.width > 0 {
		text = keepEnd(m.method, text, m.width-len(label)-len(hint))
	}

	return label + text + hint
}

// emptyMessage says why none of the repositories is listed.
func (m model) emptyMessage() string {
	// What is still unread may match, or need attention.
	if m.result.Unread > 0 {
		return "Nothing to list yet, still reading"
	}

	if query := m.filter.query; query != "" {
		const start = `No repositories match "`
		if m.width > 0 {
			query = keepStart(m.method, query, m.width-len(start)-1)
		}

		return start + query + `"`
	}

	if isAllClean(*m.result) {
		count := report.Counted(len(m.result.Repositories), "repository", "repositories")

		return "All " + count + " clean"
	}

	return "No repositories in this scope"
}

func isAllClean(result Result) bool {
	return len(result.Unopened) == 0 && !slices.ContainsFunc(result.Repositories, needsAttention)
}
