package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunSetsTheEnvironmentOfGit(t *testing.T) {
	useFakeGit(t, "env")
	t.Setenv("LC_ALL", "pt_BR.UTF-8")
	// Listed here on purpose: a name dropped from the code must fail this test.
	redirecting := []string{
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_DIR", "GIT_INDEX_FILE",
		"GIT_NAMESPACE", "GIT_OBJECT_DIRECTORY", "GIT_WORK_TREE",
	}
	for _, name := range redirecting {
		t.Setenv(name, "/elsewhere")
	}

	output, err := run(context.Background(), t.TempDir(), "status")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"LC_ALL=C\n", "GIT_OPTIONAL_LOCKS=0\n"} {
		if !strings.Contains(output, want) {
			t.Errorf("environment is missing %q", want)
		}
	}
	for _, name := range redirecting {
		if strings.Contains(output, name+"=") {
			t.Errorf("environment still has %s", name)
		}
	}
}

func TestRunStopsAtTheDeadlineEvenIfAChildHoldsTheOutput(t *testing.T) {
	useFakeGit(t, "sleep 5")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()

	_, err := run(ctx, t.TempDir(), "status")

	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("error = %v, want a timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("run took %s, want it not to wait for the child", elapsed)
	}
}

func useFakeGit(t *testing.T, script string) {
	t.Helper()

	folder := t.TempDir()
	content := []byte("#!/bin/sh\n" + script + "\n")
	if err := os.WriteFile(filepath.Join(folder, "git"), content, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
}
