package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadActivityCountsStashesAndDatesTheCommitByItsCommitter(t *testing.T) {
	repository := makeClone(t)
	t.Setenv("GIT_AUTHOR_DATE", "@1600000000 +0000")
	t.Setenv("GIT_COMMITTER_DATE", "@1700000000 +0000")
	runGit(t, repository, "commit", "--allow-empty", "-m", "dated")
	for _, name := range []string{"one", "two"} {
		writeFile(t, filepath.Join(repository, name), "change")
		runGit(t, repository, "stash", "push", "--include-untracked")
	}

	activity := readActivity(t, repository)

	if activity.Stashes != 2 {
		t.Errorf("stashes = %d, want 2", activity.Stashes)
	}
	assertDate(t, "last commit", activity.LastCommit, time.Unix(1700000000, 0))
}

func TestReadActivityOfARepositoryWithoutCommits(t *testing.T) {
	repository := makeClone(t)
	runGit(t, repository, "switch", "--orphan", "fresh")

	activity := readActivity(t, repository)

	if activity != (Activity{}) {
		t.Errorf("activity = %+v, want no stashes, commit or fetch", activity)
	}
}

func TestReadActivityFailsOnABrokenBranch(t *testing.T) {
	repository := makeClone(t)
	ref := filepath.Join(repository, ".git", "refs", "heads", "main")
	writeFile(t, ref, "1234567890123456789012345678901234567890\n")

	activity, err := ReadActivity(context.Background(), repository)

	if err == nil {
		t.Errorf("activity = %+v, error = nil, want one instead of no commits", activity)
	}
}

func TestReadActivityFailsWhenTheStashesCannotBeListed(t *testing.T) {
	for name, damage := range map[string]func(t *testing.T, gitFolder string){
		"damaged ref": func(t *testing.T, gitFolder string) {
			writeFile(t, filepath.Join(gitFolder, "refs", "stash"), "junk\n")
		},
		"missing log": func(t *testing.T, gitFolder string) {
			if err := os.Remove(filepath.Join(gitFolder, "logs", "refs", "stash")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		repository := makeClone(t)
		writeFile(t, filepath.Join(repository, "file"), "work")
		runGit(t, repository, "stash", "push", "--include-untracked")
		damage(t, filepath.Join(repository, ".git"))

		activity, err := ReadActivity(context.Background(), repository)

		if err == nil {
			t.Errorf("%s: activity = %+v, error = nil, want one instead of no stashes", name, activity)
		}
	}
}

func TestReadActivityDatesTheLastSuccessfulFetch(t *testing.T) {
	repository := makeClone(t)
	fetched := time.Unix(1700000000, 0)
	runGit(t, repository, "fetch")
	setDate(t, filepath.Join(repository, ".git", "FETCH_HEAD"), fetched)

	assertDate(t, "last fetch", readActivity(t, repository).LastFetch, fetched)

	runGit(t, repository, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing"))
	if err := gitCommand(repository, "fetch").Run(); err == nil {
		t.Fatal("fetch succeeded, want it to fail")
	}

	if date := readActivity(t, repository).LastFetch; date != nil {
		t.Errorf("last fetch after a failed one = %v, want none", date)
	}
}

func TestReadActivityOfAWorktreeTakesTheLatestFetch(t *testing.T) {
	repository := makeClone(t)
	worktree := filepath.Join(t.TempDir(), "worktree")
	runGit(t, repository, "worktree", "add", worktree)
	runGit(t, repository, "fetch")
	runGit(t, worktree, "fetch")
	shared := filepath.Join(repository, ".git", "FETCH_HEAD")
	own := filepath.Join(repository, ".git", "worktrees", "worktree", "FETCH_HEAD")
	older, newer := time.Unix(1600000000, 0), time.Unix(1700000000, 0)

	for _, latest := range []string{shared, own} {
		setDate(t, shared, older)
		setDate(t, own, older)
		setDate(t, latest, newer)

		assertDate(t, "last fetch", readActivity(t, worktree).LastFetch, newer)
	}
}

func TestReadActivityDoesNotRunTheSignatureProgramOfTheRepository(t *testing.T) {
	repository := makeClone(t)
	folder := t.TempDir()
	marker := filepath.Join(folder, "verified")
	program := filepath.Join(folder, "gpg.sh")
	// It signs with a fake signature, and leaves a mark when asked to verify one.
	script := "#!/bin/sh\ncat >/dev/null\ncase \"$*\" in *--verify*) touch '" + marker + "';; esac\n" +
		"echo '[GNUPG:] SIG_CREATED ' >&2\n" +
		"printf -- '-----BEGIN PGP SIGNATURE-----\\nfake\\n-----END PGP SIGNATURE-----\\n'\n"
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{
		"gpg.program": program, "commit.gpgSign": "true", "log.showSignature": "true",
	} {
		runGit(t, repository, "config", key, value)
	}
	runGit(t, repository, "commit", "--allow-empty", "-m", "signed")
	// `stash push` does not sign, so the signed commit is listed as a stash.
	runGit(t, repository, "update-ref", "--create-reflog", "-m", "signed", "refs/stash", "HEAD")

	readActivity(t, repository)

	if _, err := os.Stat(marker); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the marker: error = %v, want no signature check", err)
	}
}

func readActivity(t *testing.T, repository string) Activity {
	t.Helper()

	activity, err := ReadActivity(context.Background(), repository)
	if err != nil {
		t.Fatal(err)
	}

	return activity
}

func assertDate(t *testing.T, name string, got *time.Time, want time.Time) {
	t.Helper()

	if got == nil || !got.Equal(want) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setDate(t *testing.T, path string, date time.Time) {
	t.Helper()

	if err := os.Chtimes(path, date, date); err != nil {
		t.Fatal(err)
	}
}
