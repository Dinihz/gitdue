package status

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Dinihz/gitdue/internal/git"
)

func TestPendingIsWorkThatExistsOnlyOnThisMachine(t *testing.T) {
	for _, test := range []struct {
		name       string
		repository Repository
		want       bool
	}{
		{"clean", Repository{}, false},
		{"only behind", Repository{Status: git.Status{Divergence: &git.Divergence{Behind: 2}}}, false},
		{"detached without commits", Repository{Status: git.Status{Detached: true}}, false},
		{"files", Repository{Status: git.Status{Files: git.FileCounts{Untracked: 1}}}, true},
		{"branch", Repository{Unpushed: git.Unpushed{Branches: []git.UnpushedBranch{{Name: "x"}}}}, true},
		{"detached commits", Repository{Unpushed: git.Unpushed{DetachedCommits: 1}}, true},
		{"no remote", Repository{Unpushed: git.Unpushed{NoRemote: true}}, true},
		{"stash", Repository{Activity: git.Activity{Stashes: 1}}, true},
	} {
		if got := test.repository.Pending(); got != test.want {
			t.Errorf("%s: pending = %t, want %t", test.name, got, test.want)
		}
	}
}

func TestSortPutsPendingThenUnreadThenCleanEachByPath(t *testing.T) {
	pending := git.Unpushed{NoRemote: true}
	unread := errors.New("unread")
	repositories := []Repository{
		{Path: "a"},
		{Path: "f", Unpushed: pending},
		{Path: "d", Err: unread},
		{Path: "b"},
		{Path: "c", Err: unread},
		{Path: "e", Unpushed: pending},
		{Path: "cc", Status: git.Status{Warning: "partial"}},
		{Path: "g", Unpushed: pending, Status: git.Status{Warning: "partial"}},
	}

	sortRepositories(repositories)

	assertPaths(t, repositories, "e", "f", "g", "c", "cc", "d", "a", "b")
}

func TestCollectFindsANewFileAndAStashAsTheOnlyWork(t *testing.T) {
	root := isolateGit(t)
	origin := filepath.Join(root, "origin.git")
	runGit(t, "init", "--quiet", "--bare", "-b", "main", origin)
	clean, edited, stashed := filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")
	// Every branch is in sync with its upstream, so nothing else can make one pending.
	runGit(t, "clone", "--quiet", origin, clean)
	runGit(t, "-C", clean, "commit", "--quiet", "--allow-empty", "-m", "first")
	runGit(t, "-C", clean, "push", "--quiet", "-u", "origin", "main")
	runGit(t, "clone", "--quiet", origin, edited)
	runGit(t, "clone", "--quiet", origin, stashed)
	writeFile(t, filepath.Join(edited, "new"), "work")
	writeFile(t, filepath.Join(stashed, "new"), "work")
	runGit(t, "-C", stashed, "stash", "push", "--quiet", "--include-untracked")

	repositories := Collect(context.Background(), []string{clean, edited, stashed})

	assertPaths(t, repositories, edited, stashed, clean)
	if !repositories[0].Pending() || !repositories[1].Pending() || repositories[2].Pending() {
		t.Errorf("repositories = %+v, want only the clean one not pending", repositories)
	}
}

func TestCollectMakesARowOfAFailureAndReadsTheOthers(t *testing.T) {
	root := isolateGit(t)
	index, other, pending := filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")
	for _, path := range []string{index, other, pending} {
		runGit(t, "init", "--quiet", "-b", "main", path)
	}
	for _, path := range []string{index, other} {
		runGit(t, "-C", path, "remote", "add", "origin", root)
	}
	// Only `git status` reads the index, so only the first reading fails here.
	writeFile(t, filepath.Join(index, ".git", "index"), "junk\n")
	// Only the last reading fails on a damaged branch that is not the current one.
	writeFile(t, filepath.Join(other, ".git", "refs", "heads", "other"), "junk\n")

	repositories := Collect(context.Background(), []string{index, other, pending})

	assertPaths(t, repositories, pending, index, other)
	for _, repository := range repositories {
		if failed := repository.Err != nil; failed == (repository.Path == pending) {
			t.Errorf("%s: error = %v, want one on every damaged repository", repository.Path, repository.Err)
		}
	}
}

func assertPaths(t *testing.T, repositories []Repository, want ...string) {
	t.Helper()

	var paths []string
	for _, repository := range repositories {
		paths = append(paths, repository.Path)
	}

	if !slices.Equal(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// isolateGit keeps the configuration of the machine out of the test and returns a new folder.
func isolateGit(t *testing.T) string {
	t.Helper()

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)

	return t.TempDir()
}

func runGit(t *testing.T, arguments ...string) {
	t.Helper()

	command := exec.Command("git", arguments...)
	// Nothing else is inherited: a GIT_DIR would point these commands at a real repository.
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_SYSTEM=" + os.DevNull,
		"GIT_AUTHOR_NAME=Test Author",
		"GIT_AUTHOR_EMAIL=author@example.com",
		"GIT_COMMITTER_NAME=Test Author",
		"GIT_COMMITTER_EMAIL=author@example.com",
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", arguments, err, output)
	}
}
