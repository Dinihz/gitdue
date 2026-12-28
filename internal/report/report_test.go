package report

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/status"
)

func TestWritePrintsAnAlignedTableAndWhatIsMissingFromIt(t *testing.T) {
	committed := time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC)
	fetched := committed.AddDate(0, 0, 1)

	output := write(t, Report{
		Unopened: []string{"work/locked"},
		Repositories: []status.Repository{
			{
				Path: "work/app",
				Status: git.Status{Branch: "main", Divergence: &git.Divergence{Ahead: 2},
					Files: git.FileCounts{Changed: 1, Renamed: 1, Conflicted: 1, Untracked: 1}},
				Activity: git.Activity{Stashes: 1, LastCommit: &committed, LastFetch: &fetched},
				Unpushed: git.Unpushed{Branches: make([]git.UnpushedBranch, 2)},
			},
			{
				Path:     "work/experiment",
				Status:   git.Status{Detached: true},
				Unpushed: git.Unpushed{NoRemote: true, Branches: make([]git.UnpushedBranch, 1), DetachedCommits: 2},
			},
			{
				Path:     "work/partial",
				Status:   git.Status{Branch: "main", Warning: "third", Files: git.FileCounts{Untracked: 1}},
				Unpushed: git.Unpushed{DetachedCommits: 1},
			},
			{Path: "work/broken", Err: errors.New("bad object HEAD")},
			{Path: "work/locked", Status: git.Status{Branch: "main", Warning: "first\nsecond"}},
		},
	})

	want := `REPOSITORY       BRANCH      CHANGED  AHEAD  BEHIND  UNPUSHED                                 STASHES  LAST COMMIT  LAST FETCH
work/app         main        4        2      0       2 branches                               1        2026-03-05   2026-03-06
work/experiment  (detached)  0        -      -       no remote, 1 branch, 2 detached commits  0        -            -
work/partial     main        1+       -      -       1 detached commit                        0        -            -
work/locked      main        -        -      -       0                                        0        -            -

Could not read:
  work/broken: bad object HEAD

Partly read, work may be missing:
  work/partial: third
  work/locked: first
  work/locked: second

Folders not searched for repositories (1):
  work/locked
`
	if output != want {
		t.Errorf("output:\n%s\nwant:\n%s", output, want)
	}
}

func TestWriteEscapesTextThatCouldFakeARowOrDriveTheTerminal(t *testing.T) {
	name := "ação\nfake\x1b[2J\u202e\x9b"
	safe := `ação\nfake\x1b[2J\u202e\x9b`

	output := write(t, Report{
		Unopened: []string{name},
		Repositories: []status.Repository{
			{Path: name, Status: git.Status{Branch: name, Warning: "\x1b]0;title"}},
			{Path: "broken", Err: errors.New(name)},
		},
	})

	// The path in the table, in the warning and in the unopened list, the branch and the error.
	if count := strings.Count(output, safe); count != 5 {
		t.Errorf("escaped text appears %d times, want 5:\n%q", count, output)
	}
	if !utf8.ValidString(output) || strings.ContainsAny(output, "\x1b\u202e") || strings.Contains(output, "\nfake") {
		t.Errorf("output = %q, want no raw control characters", output)
	}
}

func TestWriteTellsThatNoRepositoryWasFound(t *testing.T) {
	output := write(t, Report{Folder: "empty", Unopened: []string{"empty/locked"}})

	want := "No git repositories found under empty\n\nFolders not searched for repositories (1):\n  empty/locked\n"
	if output != want {
		t.Errorf("output = %q, want %q", output, want)
	}
}

func write(t *testing.T, report Report) string {
	t.Helper()

	var output strings.Builder
	if err := Write(&output, report); err != nil {
		t.Fatal(err)
	}

	return output.String()
}
