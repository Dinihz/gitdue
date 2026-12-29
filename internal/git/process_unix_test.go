//go:build unix

package git

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRunStopsWhatGitStartedAtTheDeadline(t *testing.T) {
	tests := []struct {
		name string
		then string
	}{
		{"git is still running", "wait"},
		{"git is gone and its child holds the output", "exit 0"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			useFakeGit(t, "sleep 30 &\necho $! >"+pidFile+"\n"+test.then)
			// Long enough for the script to start, shorter than the wait for the output.
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()

			_, err := run(ctx, t.TempDir(), "status")

			if err == nil {
				t.Error("error = nil, want a timeout")
			}
			assertEnds(t, readPid(t, pidFile))
		})
	}
}

// The process is killed when the test ends, so a failure leaves nothing running.
func readPid(t *testing.T, path string) int {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if syscall.Kill(pid, 0) == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})

	return pid
}

// An orphan stays visible until the system reaps it.
func assertEnds(t *testing.T, pid int) {
	t.Helper()

	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if syscall.Kill(pid, 0) != nil {
			return
		}
	}
	t.Errorf("process %d is still running", pid)
}
