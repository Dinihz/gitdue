package status

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testLimit = 2 * time.Second

func TestCollectGivesAllTheCommandsOfARepositoryOneLimit(t *testing.T) {
	root := isolateGit(t)
	paths := append(initRepositories(t, root, "slow", 1), initRepositories(t, root, "other", 1)...)
	slowDownGit(t)

	repositories := readAll(context.Background(), paths, testLimit, func([]Repository) {})

	// Without a remote the other one is pending, so it sorts before the error.
	other, slow := repositories[0], repositories[1]
	if slow.Err == nil || !strings.Contains(slow.Err.Error(), "took longer than 2 seconds") {
		t.Fatalf("error = %v, want the limit", slow.Err)
	}
	// What was read before the limit must not show: it could pass for clean.
	if want := (Repository{Path: paths[0], Err: slow.Err}); !reflect.DeepEqual(slow, want) {
		t.Errorf("row = %+v, want only the path and the error", slow)
	}
	if other.Err != nil {
		t.Errorf("other repository: %v", other.Err)
	}
}

func TestCollectDoesNotCountTheWaitForASlotInTheLimit(t *testing.T) {
	root := isolateGit(t)
	// The slow ones take every slot for the whole limit, so the last one waits that long.
	paths := append(initRepositories(t, root, "slow", parallelReads), initRepositories(t, root, "other", 1)...)
	slowDownGit(t)

	repositories := readAll(context.Background(), paths, testLimit, func([]Repository) {})

	if err := repositories[0].Err; err != nil {
		t.Errorf("repository that waited: %v", err)
	}
}

func TestCollectDoesNotBlameTheLimitWhenTheCallerCancels(t *testing.T) {
	root := isolateGit(t)
	paths := initRepositories(t, root, "other", 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := Collect(ctx, paths)[0].Err

	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "took longer") {
		t.Errorf("error = %v, want only the cancel", err)
	}
}

// Every command in a repository named slow takes a fifth of testLimit, and reading needs more than five.
func slowDownGit(t *testing.T) {
	t.Helper()

	useFakeGit(t, `#!/bin/sh
case "${2##*/}" in
slow-*) sleep 0.4 ;;
esac
exec "$REAL_GIT" "$@"
`)
}
