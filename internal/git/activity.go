package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Activity tells how long the work of a repository has been waiting.
type Activity struct {
	Stashes    int
	LastCommit *time.Time // nil when HEAD has no commits
	LastFetch  *time.Time // nil when there was no fetch, or the last one failed
}

// ReadActivity reads the stashes, last commit and last fetch of the repository.
func ReadActivity(ctx context.Context, repository string) (Activity, error) {
	stashes, err := countStashes(ctx, repository)
	if err != nil {
		return Activity{}, err
	}

	lastCommit, err := readLastCommit(ctx, repository)
	if err != nil {
		return Activity{}, err
	}

	lastFetch, err := readLastFetch(ctx, repository)
	if err != nil {
		return Activity{}, err
	}

	return Activity{Stashes: stashes, LastCommit: lastCommit, LastFetch: lastFetch}, nil
}

// `--show-stash` is not used: git older than 2.35 would silently report no stashes.
// A signature check would run the program named in the repository's configuration.
func countStashes(ctx context.Context, repository string) (int, error) {
	output, err := run(ctx, repository, "stash", "list", "--no-show-signature", "--format=%H")
	if err != nil {
		return 0, err
	}

	count := strings.Count(output, "\n")
	if count == 0 {
		return 0, requireNoStashRef(ctx, repository)
	}

	return count, nil
}

// With a damaged ref or without its log, `stash list` shows nothing and succeeds.
func requireNoStashRef(ctx context.Context, repository string) error {
	output, warnings, err := runWithWarnings(ctx, repository, "for-each-ref", "--format=%(refname)", "refs/stash")
	if err != nil {
		return err
	}

	if leftOutRefs(warnings) {
		return fmt.Errorf("count stashes of %s: %s", repository, strings.TrimSpace(warnings))
	}

	if output != "" {
		return fmt.Errorf("count stashes of %s: refs/stash exists but lists no stash", repository)
	}

	return nil
}

func readLastCommit(ctx context.Context, repository string) (*time.Time, error) {
	output, err := run(ctx, repository, "log", "-1", "--no-show-signature", "--format=%ct", "HEAD", "--")
	if err != nil {
		if hasNoCommits(ctx, repository) {
			return nil, nil
		}
		return nil, err
	}

	seconds, err := strconv.ParseInt(strings.TrimSpace(output), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parse commit date of %s: %w", repository, err)
	}

	date := time.Unix(seconds, 0)

	return &date, nil
}

// Only a branch that does not exist yet counts: a broken one must stay an error.
func hasNoCommits(ctx context.Context, repository string) bool {
	branch, err := run(ctx, repository, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return false
	}

	_, err = run(ctx, repository, "show-ref", "--verify", "--quiet", strings.TrimSpace(branch))

	var exit *exec.ExitError

	return errors.As(err, &exit) && exit.ExitCode() == 1
}

// A worktree has its own FETCH_HEAD but shares the remote branches, so both count.
func readLastFetch(ctx context.Context, repository string) (*time.Time, error) {
	output, err := run(ctx, repository, "rev-parse", "--git-dir", "--git-common-dir")
	if err != nil {
		return nil, err
	}

	// git answers from the real path, where "../" may differ from the one given.
	realPath, err := resolvePath(repository)
	if err != nil {
		return nil, fmt.Errorf("read last fetch of %s: %w", repository, err)
	}

	var latest *time.Time
	for folder := range strings.Lines(output) {
		folder = strings.TrimSuffix(folder, "\n")
		if !filepath.IsAbs(folder) {
			folder = filepath.Join(realPath, folder)
		}

		date, err := fetchDate(filepath.Join(folder, "FETCH_HEAD"))
		if err != nil {
			return nil, fmt.Errorf("read last fetch of %s: %w", repository, err)
		}

		if date != nil && (latest == nil || date.After(*latest)) {
			latest = date
		}
	}

	return latest, nil
}

// A failed fetch also touches the file, but leaves it empty.
func fetchDate(path string) (*time.Time, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}
	if info.Size() == 0 {
		return nil, nil
	}

	date := info.ModTime()

	return &date, nil
}
