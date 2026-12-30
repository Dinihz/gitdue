package status

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Shorter than the limit of a repository, which would end a stuck reading by itself.
const startDeadline = 5 * time.Second

func TestCollectReadsTheOthersWhileOneRepositoryIsStuck(t *testing.T) {
	root := isolateGit(t)
	// More than the limit, so they all start only if finished readings make room.
	paths := append(initRepositories(t, root, "stuck", 1), initRepositories(t, root, "other", 20)...)
	reads := holdStuckRepositories(t, paths)

	reads.waitForStarted(t, len(paths))
	repositories := reads.release(t)

	if len(repositories) != len(paths) {
		t.Fatalf("got %d rows, want %d", len(repositories), len(paths))
	}
	for _, repository := range repositories {
		if repository.Err != nil {
			t.Errorf("%s: %v", repository.Path, repository.Err)
		}
	}
}

func TestCollectEachShowsTheOthersInOrderBeforeAStuckRepositoryIsRead(t *testing.T) {
	root := isolateGit(t)
	paths := initRepositories(t, root, "other", 2)
	paths = append(paths, initRepositories(t, root, "stuck", 1)...)
	// One that cannot be read goes after the stuck one, which is pending for having no remote.
	writeFile(t, filepath.Join(paths[1], ".git", "HEAD"), "broken")
	reads := holdStuckRepositories(t, paths)

	var shown []Repository
	for range 2 {
		select {
		case shown = <-reads.shown:
		case <-time.After(startDeadline):
			t.Fatal("the repositories that were read did not show")
		}
	}
	assertPaths(t, shown, paths[0], paths[1])

	assertPaths(t, reads.release(t), paths[0], paths[2], paths[1])
	// What was shown before must not change when more is read.
	assertPaths(t, shown, paths[0], paths[1])
}

func TestCollectReadsAtMostEightRepositoriesAtOnce(t *testing.T) {
	root := isolateGit(t)
	reads := holdStuckRepositories(t, initRepositories(t, root, "stuck", 20))

	reads.waitForStarted(t, 8)
	// A ninth reading would start right away, so a short pause is enough to see it.
	time.Sleep(300 * time.Millisecond)

	if started := reads.started(t); started != 8 {
		t.Errorf("%d repositories being read, want 8", started)
	}
	reads.release(t)
}

func initRepositories(t *testing.T, root, prefix string, count int) []string {
	t.Helper()

	paths := make([]string, count)
	for index := range paths {
		paths[index] = filepath.Join(root, fmt.Sprintf("%s-%02d", prefix, index))
		runGit(t, "init", "--quiet", "-b", "main", paths[index])
	}

	return paths
}

// heldReads is a Collect running while git hangs in every repository named stuck.
type heldReads struct {
	startedFolder string
	releaseFile   string
	result        chan []Repository
	shown         chan []Repository
}

// A fake git in PATH holds the readings and leaves one file for each repository it is run in.
func holdStuckRepositories(t *testing.T, paths []string) heldReads {
	t.Helper()

	folder := t.TempDir()
	reads := heldReads{
		startedFolder: t.TempDir(),
		releaseFile:   filepath.Join(folder, "release"),
		result:        make(chan []Repository, 1),
		shown:         make(chan []Repository, len(paths)),
	}
	// The second argument is the repository: git is always run as `git -C <path> ...`.
	script := `#!/bin/sh
: > "$STARTED_FOLDER/${2##*/}"
case "${2##*/}" in
stuck-*) while [ ! -e "$RELEASE_FILE" ]; do sleep 0.02; done ;;
esac
exec "$REAL_GIT" "$@"
`
	useFakeGit(t, script)
	t.Setenv("STARTED_FOLDER", reads.startedFolder)
	t.Setenv("RELEASE_FILE", reads.releaseFile)

	done := make(chan struct{})
	go func() {
		defer close(done)
		reads.result <- CollectEach(context.Background(), paths, func(read []Repository) { reads.shown <- read })
	}()
	// A failed test must not leave git running in folders about to be removed.
	t.Cleanup(func() {
		writeFile(t, reads.releaseFile, "")
		<-done
	})

	return reads
}

// The script runs in place of git and finds the real one in $REAL_GIT.
func useFakeGit(t *testing.T, script string) {
	t.Helper()

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}

	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("REAL_GIT", realGit)
}

func (r heldReads) started(t *testing.T) int {
	t.Helper()

	entries, err := os.ReadDir(r.startedFolder)
	if err != nil {
		t.Fatal(err)
	}

	return len(entries)
}

func (r heldReads) waitForStarted(t *testing.T, want int) {
	t.Helper()

	for deadline := time.Now().Add(startDeadline); r.started(t) < want; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d repositories started, want %d", r.started(t), want)
		}
	}
}

func (r heldReads) release(t *testing.T) []Repository {
	t.Helper()

	writeFile(t, r.releaseFile, "")

	return <-r.result
}
