// Package status joins what git knows about each repository and sorts it.
package status

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Dinihz/gitdue/internal/git"
)

const (
	// Fixed, not the number of CPUs: on a small machine one stuck repository would hold the queue.
	parallelReads = 8
	// One limit for all the commands: one for each would add up in a slow repository.
	repositoryTimeLimit = 10 * time.Second
)

// Repository is one row of the result. When Err is set, only Path is also filled.
type Repository struct {
	Path     string
	Err      error
	Status   git.Status
	Activity git.Activity
	Unpushed git.Unpushed
}

// Pending tells whether the repository has work that exists only on this machine.
// It is false for a repository that could not be read, so check Err first.
func (r Repository) Pending() bool {
	return r.Status.Files != (git.FileCounts{}) ||
		len(r.Unpushed.Branches) > 0 ||
		r.Unpushed.DetachedCommits > 0 ||
		r.Unpushed.NoRemote ||
		r.Activity.Stashes > 0
}

// Collect reads every path: first the pending ones, then those not fully read, then the clean.
func Collect(ctx context.Context, paths []string) []Repository {
	repositories := readAll(ctx, paths, repositoryTimeLimit)
	sortRepositories(repositories)

	return repositories
}

func readAll(ctx context.Context, paths []string, limit time.Duration) []Repository {
	repositories := make([]Repository, len(paths))
	slots := make(chan struct{}, parallelReads)

	var readers sync.WaitGroup
	for index, path := range paths {
		slots <- struct{}{}
		readers.Go(func() {
			defer func() { <-slots }()
			repositories[index] = readWithin(ctx, path, limit)
		})
	}
	readers.Wait()

	return repositories
}

// The limit starts here, so the wait for a free slot does not count.
func readWithin(ctx context.Context, path string, limit time.Duration) Repository {
	tooSlow := fmt.Errorf("took longer than %g seconds", limit.Seconds())
	ctx, cancel := context.WithTimeoutCause(ctx, limit, tooSlow)
	defer cancel()

	repository := read(ctx, path)
	// The cause tells the limit apart from a caller that canceled.
	if repository.Err != nil && errors.Is(context.Cause(ctx), tooSlow) {
		return Repository{Path: path, Err: fmt.Errorf("read %s: %w", path, tooSlow)}
	}

	return repository
}

// Any failed reading makes an error row: a partial one could pass for clean.
func read(ctx context.Context, path string) Repository {
	status, err := git.ReadStatus(ctx, path)
	if err != nil {
		return Repository{Path: path, Err: err}
	}

	activity, err := git.ReadActivity(ctx, path)
	if err != nil {
		return Repository{Path: path, Err: err}
	}

	unpushed, err := git.ReadUnpushed(ctx, path)
	if err != nil {
		return Repository{Path: path, Err: err}
	}

	return Repository{Path: path, Status: status, Activity: activity, Unpushed: unpushed}
}

func sortRepositories(repositories []Repository) {
	slices.SortStableFunc(repositories, func(first, second Repository) int {
		if order := group(first) - group(second); order != 0 {
			return order
		}
		return strings.Compare(first.Path, second.Path)
	})
}

// A repository not fully read may hold work, so it comes before the clean ones.
func group(repository Repository) int {
	switch {
	case repository.Err != nil:
		return 1
	case repository.Pending():
		return 0
	case repository.Status.Warning != "":
		return 1
	default:
		return 2
	}
}
