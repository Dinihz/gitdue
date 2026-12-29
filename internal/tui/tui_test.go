package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/status"
)

func screenAfter(result Result) string {
	updated, _ := model{folder: "orchard"}.Update(result)

	return updated.View().Content
}

func TestTotalsNeverCountUnreadOrPartlyReadAsClean(t *testing.T) {
	t.Parallel()

	stashed := git.Activity{Stashes: 1}
	partial := git.Status{Warning: "could not open a folder"}

	screen := screenAfter(Result{
		Repositories: []status.Repository{
			{Path: "pending", Activity: stashed},
			{Path: "pending-and-partial", Activity: stashed, Status: partial},
			{Path: "partial", Status: partial},
			{Path: "unread", Err: errors.New("broken")},
			{Path: "clean"},
		},
		Unopened: []string{"locked", "private"},
	})

	want := "2 pending, 2 partly read, 1 unread, 1 clean\nFolders not opened: 2"
	if !strings.Contains(screen, want) {
		t.Errorf("screen = %q, want %q", screen, want)
	}
}

func TestAFailedSearchShowsItsErrorAndNoTotals(t *testing.T) {
	t.Parallel()

	screen := screenAfter(Result{Err: errors.New("resolve \x1b[2Jfolder: no such file")})

	if !strings.Contains(screen, `Search failed: resolve \x1b[2Jfolder: no such file`) {
		t.Errorf("screen = %q, want the escaped error", screen)
	}
	if strings.Contains(screen, "clean") || strings.Contains(screen, "No git repositories") {
		t.Errorf("screen = %q, want no empty result", screen)
	}
}
