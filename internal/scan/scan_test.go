package scan

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRepositoriesInATree(t *testing.T) {
	tests := []struct {
		name    string
		entries []string
		want    []string
	}{
		{"a .git folder marks a repository", []string{"project/.git/"}, []string{"project"}},
		{"a .git file marks a repository", []string{"worktree/.git"}, []string{"worktree"}},
		{"the starting folder counts", []string{".git/"}, []string{"."}},
		{"nested repositories are found", []string{"outer/.git/", "outer/inner/.git"}, []string{"outer", "outer/inner"}},
		{"the inside of .git is not searched", []string{"project/.git/modules/library/.git/"}, []string{"project"}},
		{"node_modules is skipped", []string{"web/node_modules/library/.git/"}, nil},
		{"paths are sorted", []string{"b/.git/", "a/.git/", "a/-first/.git/"}, []string{"a", "a/-first", "b"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := makeTree(t, test.entries...)

			assertRepositories(t, root, root, test.want)
		})
	}
}

func TestRepositoriesDoesNotFollowLinksInside(t *testing.T) {
	root := makeTree(t, "searched/")
	outside := makeTree(t, "project/.git/")
	makeLink(t, filepath.Join(outside, "project"), filepath.Join(root, "searched", "folder-link"))

	assertRepositories(t, root, root, nil)
}

func TestRepositoriesCountsAGitLinkWithoutCheckingItsTarget(t *testing.T) {
	root := makeTree(t, "project/inner/.git/")
	makeLink(t, filepath.Join(root, "missing"), filepath.Join(root, "project", ".git"))

	assertRepositories(t, root, root, []string{"project", "project/inner"})
}

func TestRepositoriesResolvesALinkedStartingFolder(t *testing.T) {
	target := makeTree(t, "project/.git/")
	link := filepath.Join(t.TempDir(), "link")
	makeLink(t, target, link)

	assertRepositories(t, link, target, []string{"project"})

	if result, err := Repositories(link); err != nil || result.Root != target {
		t.Errorf("root = %q, error = %v, want %q", result.Root, err, target)
	}
}

func TestRepositoriesSkipsAndReportsForbiddenSubfolders(t *testing.T) {
	// The walk meets "a/forbidden" before "a-forbidden", which sorts first.
	root := makeTree(t, "a/forbidden/hidden/.git/", "a-forbidden/", "project/.git/locked/",
		"web/node_modules/locked/", "z/.git/")
	for _, folder := range []string{"a/forbidden", "a-forbidden", "project/.git/locked", "web/node_modules/locked"} {
		forbid(t, filepath.Join(root, folder))
	}

	result, err := Repositories(root)

	repositories := []string{filepath.Join(root, "project"), filepath.Join(root, "z")}
	unopened := []string{filepath.Join(root, "a-forbidden"), filepath.Join(root, "a", "forbidden")}
	if err != nil || !slices.Equal(result.Repositories, repositories) || !slices.Equal(result.Unopened, unopened) {
		t.Errorf("result = %q, error = %v, want %q and unopened %q", result, err, repositories, unopened)
	}
}

// A folder cannot be made to vanish mid-scan without a race, so the walk callback is called.
func TestVisitSkipsAVanishedSubfolderButNotTheStartingFolder(t *testing.T) {
	found := search{root: "start"}

	if err := found.visit(filepath.Join("start", "gone"), nil, fs.ErrNotExist); err != nil {
		t.Errorf("vanished subfolder: error = %v, want nil", err)
	}
	if len(found.result.Unopened) != 0 {
		t.Errorf("vanished subfolder: unopened = %q, want none", found.result.Unopened)
	}
	if err := found.visit("start", nil, fs.ErrNotExist); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("vanished starting folder: error = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestRepositoriesFailsOnAnUnusableStartingFolder(t *testing.T) {
	root := makeTree(t, "file", "forbidden/")
	forbidden := filepath.Join(root, "forbidden")
	forbid(t, forbidden)

	tests := []struct {
		name string
		path string
		want error
	}{
		{"missing folder", filepath.Join(root, "missing"), fs.ErrNotExist},
		{"file instead of folder", filepath.Join(root, "file"), errNotFolder},
		{"folder without permission", forbidden, fs.ErrPermission},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Repositories(test.path)

			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if !strings.Contains(err.Error(), test.path) {
				t.Errorf("error = %v, want it to name %s", err, test.path)
			}
		})
	}
}

// makeTree creates the entries in a new folder; a trailing slash means a folder.
func makeTree(t *testing.T, entries ...string) string {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		path := filepath.Join(root, entry)
		if strings.HasSuffix(entry, "/") {
			makeFolder(t, path)
			continue
		}

		makeFolder(t, filepath.Dir(path))
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func makeFolder(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func makeLink(t *testing.T, target, link string) {
	t.Helper()

	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func forbid(t *testing.T, path string) {
	t.Helper()

	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}

	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(path, 0o755); err != nil {
			t.Error(err)
		}
	})
}

func assertRepositories(t *testing.T, start, base string, relative []string) {
	t.Helper()

	var want []string
	for _, path := range relative {
		want = append(want, filepath.Join(base, path))
	}

	result, err := Repositories(start)
	if err != nil {
		t.Fatal(err)
	}

	got := result.Repositories
	if !slices.Equal(got, want) {
		t.Errorf("Repositories(%s) = %q, want %q", start, got, want)
	}
}
