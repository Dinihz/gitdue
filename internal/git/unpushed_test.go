package git

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadUnpushedFindsTheBranchesWithWorkThatWasNotPushed(t *testing.T) {
	repository := makeClone(t)
	commit := []string{"commit", "--allow-empty", "-m", "more"}
	for _, arguments := range [][]string{
		{"switch", "-c", "behind"}, commit, {"push", "-u", "origin", "behind"}, {"reset", "--hard", "HEAD~1"},
		{"switch", "-c", "diverged", "main"}, commit, {"push", "-u", "origin", "diverged"},
		{"reset", "--hard", "HEAD~1"}, {"commit", "--allow-empty", "-m", "other"},
		{"switch", "-c", "ahead", "main"}, {"push", "-u", "origin", "ahead"}, commit, commit,
		{"switch", "-c", "gone", "main"}, {"push", "-u", "origin", "gone"}, {"push", "origin", ":gone"},
		{"branch", "alone"}, {"tag", "alone"},
	} {
		runGit(t, repository, arguments...)
	}

	unpushed, err := ReadUnpushed(context.Background(), repository)

	want := Unpushed{Branches: []UnpushedBranch{
		{Name: "ahead", Reason: Ahead, Ahead: 2},
		{Name: "alone", Reason: NoUpstream},
		{Name: "diverged", Reason: Ahead, Ahead: 1},
		{Name: "gone", Reason: UpstreamGone},
	}}
	if err != nil || !reflect.DeepEqual(unpushed, want) {
		t.Errorf("unpushed = %+v, error = %v, want %+v", unpushed, err, want)
	}
}

func TestReadUnpushedCountsTheCommitsOnlyADetachedHeadHolds(t *testing.T) {
	repository := makeClone(t)
	commit := []string{"commit", "--allow-empty", "-m", "detached"}
	for _, step := range []struct {
		arguments []string
		want      int
	}{
		{[]string{"switch", "--detach"}, 0},
		{commit, 1},
		{commit, 2},
		{[]string{"tag", "kept"}, 0},
		{commit, 1},
		{[]string{"update-ref", "refs/remotes/origin/kept", "HEAD"}, 0},
		{commit, 1},
		{[]string{"branch", "kept"}, 0},
	} {
		runGit(t, repository, step.arguments...)

		unpushed, err := ReadUnpushed(context.Background(), repository)

		if err != nil || unpushed.DetachedCommits != step.want {
			t.Errorf("after %v: count = %d, error = %v, want %d", step.arguments, unpushed.DetachedCommits, err, step.want)
		}
	}
}

func TestReadUnpushedFailsWhenTheDetachedHeadIsMissing(t *testing.T) {
	repository := makeClone(t)
	writeFile(t, filepath.Join(repository, ".git", "HEAD"), "1234567890123456789012345678901234567890\n")

	unpushed, err := ReadUnpushed(context.Background(), repository)

	if err == nil {
		t.Errorf("unpushed = %+v, error = nil, want one instead of zero commits", unpushed)
	}
}

func TestReadDetachedCommitsFailsWhenGitCannotReadHead(t *testing.T) {
	useFakeGit(t, "exit 128")

	count, err := readDetachedCommits(context.Background(), t.TempDir())

	if err == nil {
		t.Errorf("count = %d, error = nil, want one", count)
	}
}

func TestReadUnpushedTellsThatThereIsNoRemote(t *testing.T) {
	repository := makeClone(t)
	runGit(t, repository, "init", "-b", "main", "local")

	unpushed, err := ReadUnpushed(context.Background(), filepath.Join(repository, "local"))

	if err != nil || !reflect.DeepEqual(unpushed, Unpushed{NoRemote: true}) {
		t.Errorf("unpushed = %+v, error = %v, want only no remote", unpushed, err)
	}
}

func TestReadUnpushedFailsOnABrokenBranch(t *testing.T) {
	for _, broken := range []struct{ name, warning string }{
		{"broken", "ignoring broken ref refs/heads/broken"},
		// Folder sync programs create names like this one.
		{"main (conflicted copy)", "ignoring ref with broken name refs/heads/main (conflicted copy)"},
	} {
		repository := makeClone(t)
		writeFile(t, filepath.Join(repository, ".git", "refs", "heads", broken.name), "junk\n")

		unpushed, err := ReadUnpushed(context.Background(), repository)

		if err == nil || !strings.Contains(err.Error(), repository) || !strings.Contains(err.Error(), broken.warning) {
			t.Errorf("unpushed = %+v, error = %v, want the repository and %q", unpushed, err, broken.warning)
		}
	}
}

func TestReadUnpushedAcceptsOtherWarnings(t *testing.T) {
	useFakeGit(t, "echo 'warning: something else' >&2\n")

	_, err := ReadUnpushed(context.Background(), t.TempDir())

	if err != nil {
		t.Errorf("error = %v, want none", err)
	}
}

func TestParseUnpushedBranchesRejectsMalformedValues(t *testing.T) {
	for _, output := range []string{
		"main\x00refs/remotes/origin/main\n",
		"main\x00refs/remotes/origin/main\x00unknown\n",
	} {
		branches, err := parseUnpushedBranches(output)

		if err == nil {
			t.Errorf("parse %q = %+v, error = nil, want one", output, branches)
		}
	}
}
