package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadStatus(t *testing.T) {
	tests := []struct {
		name  string
		setup [][]string // git commands run in a clone of a repository with one commit
		want  Status
	}{
		{"up to date with upstream", nil,
			Status{Branch: "main", Upstream: "origin/main", Divergence: &Divergence{}}},
		{"ahead and behind upstream", [][]string{
			{"commit", "--allow-empty", "-m", "published"}, {"push"}, {"reset", "--hard", "HEAD~1"},
			{"commit", "--allow-empty", "-m", "local"}, {"commit", "--allow-empty", "-m", "another"},
		}, Status{Branch: "main", Upstream: "origin/main", Divergence: &Divergence{Ahead: 2, Behind: 1}}},
		{"branch without upstream", [][]string{{"switch", "-c", "topic"}},
			Status{Branch: "topic"}},
		{"deleted upstream is unknown", [][]string{{"update-ref", "-d", "refs/remotes/origin/main"}},
			Status{Branch: "main", Upstream: "origin/main"}},
		{"detached HEAD", [][]string{{"switch", "--detach"}},
			Status{Detached: true}},
		{"no commits", [][]string{{"switch", "--orphan", "fresh"}},
			Status{Branch: "fresh", NoCommits: true}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := makeClone(t)
			for _, arguments := range test.setup {
				runGit(t, repository, arguments...)
			}

			status, err := ReadStatus(context.Background(), repository)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(status, test.want) {
				t.Errorf("status = %+v (%+v), want %+v (%+v)",
					status, status.Divergence, test.want, test.want.Divergence)
			}
		})
	}
}

func TestReadStatusErrorNamesTheRepositoryAndCommand(t *testing.T) {
	parent := makeClone(t)
	broken := filepath.Join(parent, "broken")
	if err := os.MkdirAll(filepath.Join(broken, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(broken, link); err != nil {
		t.Fatal(err)
	}

	// A broken repository inside another one must not get the answer of its parent.
	tests := []struct {
		name string
		path string
	}{
		{"broken repository", broken},
		{"broken repository reached through a link", link},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ReadStatus(context.Background(), test.path)

			if err == nil {
				t.Fatal("error = nil, want one")
			}
			for _, want := range []string{test.path, "git status", "not a git repository"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v, want it to mention %q", err, want)
				}
			}
		})
	}
}

// A repository downloaded from others must not run its own programs during a scan.
func TestReadStatusDoesNotRunTheFsmonitorOfTheRepository(t *testing.T) {
	repository := makeClone(t)
	folder := t.TempDir()
	marker := filepath.Join(folder, "ran")
	monitor := filepath.Join(folder, "monitor.sh")
	if err := os.WriteFile(monitor, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repository, "config", "core.fsmonitor", monitor)

	if _, err := ReadStatus(context.Background(), repository); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(marker); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the marker: error = %v, want the fsmonitor not to run", err)
	}
}

// The sample is real `git status` output; its untracked folder holds two files.
func TestParseStatusCountsEachKindOfFile(t *testing.T) {
	output, err := os.ReadFile(filepath.Join("testdata", "status_changes.txt"))
	if err != nil {
		t.Fatal(err)
	}

	status, err := parseStatus(string(output))
	if err != nil {
		t.Fatal(err)
	}

	want := FileCounts{Changed: 3, Renamed: 1, Conflicted: 1, Untracked: 2}
	if status.Files != want {
		t.Errorf("files = %+v, want %+v", status.Files, want)
	}
}

func TestReadStatusCountsNewFilesWhateverTheUntrackedFilesSetting(t *testing.T) {
	repository := makeClone(t)
	folder := filepath.Join(repository, "new folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(folder, "first"), "work")
	writeFile(t, filepath.Join(folder, "second"), "work")

	// "no" would hide the folder and "all" would count each of its files.
	for _, setting := range []string{"no", "all"} {
		runGit(t, repository, "config", "status.showUntrackedFiles", setting)

		status, err := ReadStatus(context.Background(), repository)
		if err != nil {
			t.Fatal(err)
		}

		if status.Files.Untracked != 1 {
			t.Errorf("showUntrackedFiles=%s: untracked = %d, want 1", setting, status.Files.Untracked)
		}
	}
}

func TestReadStatusCountsSubmoduleWorkThatSettingsIgnore(t *testing.T) {
	library := makeClone(t)
	writeFile(t, filepath.Join(library, "file"), "original")
	runGit(t, library, "add", "file")
	runGit(t, library, "commit", "-m", "add file")

	repository := makeClone(t)
	for _, name := range []string{"moved", "edited", "added"} {
		runGit(t, repository, "-c", "protocol.file.allow=always", "submodule", "add", library, name)
		runGit(t, repository, "config", "-f", ".gitmodules", "submodule."+name+".ignore", "all")
	}
	runGit(t, repository, "add", ".gitmodules")
	runGit(t, repository, "commit", "-m", "add submodules")
	runGit(t, repository, "config", "diff.ignoreSubmodules", "all")
	runGit(t, filepath.Join(repository, "moved"), "commit", "--allow-empty", "-m", "local")
	writeFile(t, filepath.Join(repository, "edited", "file"), "changed")
	runGit(t, filepath.Join(repository, "added"), "config", "status.showUntrackedFiles", "no")
	writeFile(t, filepath.Join(repository, "added", "new"), "work")

	status, err := ReadStatus(context.Background(), repository)
	if err != nil {
		t.Fatal(err)
	}

	if want := (FileCounts{Changed: 3}); status.Files != want {
		t.Errorf("files = %+v, want %+v", status.Files, want)
	}
}

func TestReadStatusFailsOnADamagedBranch(t *testing.T) {
	repository := makeClone(t)
	writeFile(t, filepath.Join(repository, ".git", "refs", "heads", "main"), "junk\n")

	status, err := ReadStatus(context.Background(), repository)

	if err == nil {
		t.Errorf("status = %+v, error = nil, want one instead of a new repository", status)
	}
}

func TestReadStatusWarnsAboutWhatItCouldNotRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads folders without permission")
	}
	repository := makeClone(t)
	for _, folder := range []string{"tracked", "untracked", "ignored"} {
		if err := os.Mkdir(filepath.Join(repository, folder), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(repository, folder, "file"), "work")
	}
	writeFile(t, filepath.Join(repository, ".gitignore"), "ignored/\n")
	runGit(t, repository, "add", ".gitignore", "tracked")
	lock := func(folder string) {
		path := filepath.Join(repository, folder)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
	}

	lock("ignored")
	status, err := ReadStatus(context.Background(), repository)
	if err != nil || status.Warning != "" {
		t.Errorf("warning = %q, error = %v, want none for an ignored folder", status.Warning, err)
	}

	lock("tracked")
	lock("untracked")
	status, err = ReadStatus(context.Background(), repository)

	if err != nil || status.Files.Changed != 2 {
		t.Errorf("files = %+v, error = %v, want the 2 added files kept", status.Files, err)
	}
	for _, path := range []string{"tracked/file", "untracked/"} {
		if !strings.Contains(status.Warning, path) {
			t.Errorf("warning = %q, want it to name %s", status.Warning, path)
		}
	}
}

func TestUnreadWarningsLeavesOutUnrelatedAndRepeatedText(t *testing.T) {
	unread := "warning: unable to access '.git/info/exclude': Permission denied"

	warning := unreadWarnings("warning: in the working copy of 'a', LF will be replaced by CRLF\n" +
		unread + "\n" + unread + "\n")

	if warning != unread {
		t.Errorf("warning = %q, want %q once", warning, unread)
	}
}

func TestParseStatusIgnoresUnknownLines(t *testing.T) {
	status, err := parseStatus("# branch.head main\n# stash 2\n# new.header\n! file\n")

	if err != nil || status.Branch != "main" || status.Files != (FileCounts{}) {
		t.Errorf("status = %+v, error = %v, want branch main and no files", status, err)
	}
}

func TestParseStatusRejectsMalformedValues(t *testing.T) {
	lines := []string{
		"# branch.head",
		"# branch.ab 1 -0",
		"# branch.ab +x -0",
	}

	for _, line := range lines {
		if _, err := parseStatus(line + "\n"); err == nil {
			t.Errorf("parseStatus(%q) error = nil, want one", line)
		}
	}
}

func makeClone(t *testing.T) string {
	t.Helper()

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "Test Author")
		t.Setenv("GIT_"+role+"_EMAIL", "author@example.com")
	}

	root := t.TempDir()
	runGit(t, root, "init", "--bare", "-b", "main", "origin.git")
	runGit(t, root, "clone", "origin.git", "clone")
	clone := filepath.Join(root, "clone")
	runGit(t, clone, "commit", "--allow-empty", "-m", "first")
	runGit(t, clone, "push", "-u", "origin", "main")

	return clone
}

func runGit(t *testing.T, folder string, arguments ...string) {
	t.Helper()

	if output, err := gitCommand(folder, arguments...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", arguments, err, output)
	}
}

func gitCommand(folder string, arguments ...string) *exec.Cmd {
	command := exec.Command("git", arguments...)
	command.Dir = folder
	// An inherited GIT_DIR would make the tests commit and push in a real repository.
	command.Env = environment(folder)

	return command
}
