//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Signals end a whole process, so the test binary runs itself as gitdue.
const runAsGitdue = "GITDUE_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runAsGitdue) != "" {
		main()
	}
	os.Exit(m.Run())
}

func TestSignalStopsGitAndItsChildrenWithoutAReport(t *testing.T) {
	// Listed here on purpose: a signal dropped from the code must fail this test.
	signals := []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}

	for _, signal := range signals {
		t.Run(signal.String(), func(t *testing.T) {
			running := startGitdue(t, "")

			running.send(t, signal)
			code := running.wait(t)

			if code != exitFailure {
				t.Errorf("exit code = %d, want %d", code, exitFailure)
			}
			if running.stdout.Len() > 0 {
				t.Errorf("stdout = %q, want no report", running.stdout.String())
			}
			if want := "gitdue: interrupted, so there is no report\n"; running.stderr.String() != want {
				t.Errorf("stderr = %q, want %q", running.stderr.String(), want)
			}
			assertEnds(t, running.childPid)
		})
	}
}

func TestAnIgnoredHangupStaysIgnored(t *testing.T) {
	// The shell ignores the signal before gitdue starts, as `nohup` does.
	running := startGitdue(t, "trap '' HUP\n")

	running.send(t, syscall.SIGHUP)

	select {
	case <-running.done:
		t.Fatalf("gitdue ended on an ignored signal, stderr = %q", running.stderr.String())
	case <-time.After(300 * time.Millisecond):
	}
	running.send(t, syscall.SIGTERM)
	running.wait(t)
	assertEnds(t, running.childPid)
}

type gitdue struct {
	command        *exec.Cmd
	stdout, stderr strings.Builder
	childPid       int
	done           chan struct{}
}

// startGitdue returns once a fake git and the program it started are running.
func startGitdue(t *testing.T, shellSetup string) *gitdue {
	t.Helper()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "project", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fakes := t.TempDir()
	pidFile := filepath.Join(fakes, "pid")
	// Renaming makes the file appear with the number already in it.
	script := "#!/bin/sh\nsleep 30 &\necho $! >" + pidFile + ".new\nmv " + pidFile + ".new " + pidFile + "\nwait\n"
	if err := os.WriteFile(filepath.Join(fakes, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	running := &gitdue{done: make(chan struct{})}
	running.command = exec.Command("sh", "-c", shellSetup+`exec "$0" --once "$1"`, os.Args[0], root)
	running.command.Env = append(os.Environ(), runAsGitdue+"=1",
		"PATH="+fakes+string(os.PathListSeparator)+os.Getenv("PATH"))
	running.command.Stdout, running.command.Stderr = &running.stdout, &running.stderr
	if err := running.command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		// The exit code is read from the process state.
		_ = running.command.Wait()
		close(running.done)
	}()
	t.Cleanup(func() {
		_ = running.command.Process.Kill()
		<-running.done
	})

	running.childPid = waitForPid(t, pidFile)

	return running
}

func (g *gitdue) send(t *testing.T, signal syscall.Signal) {
	t.Helper()

	if err := g.command.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
}

func (g *gitdue) wait(t *testing.T) int {
	t.Helper()

	// Far below the time limit of a repository, so only the signal can have ended it.
	select {
	case <-g.done:
		return g.command.ProcessState.ExitCode()
	case <-time.After(5 * time.Second):
		t.Fatal("gitdue did not end")
		return 0
	}
}

// The process is killed when the test ends, so a failure leaves nothing running.
func waitForPid(t *testing.T, path string) int {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		content, err := os.ReadFile(path)
		if err != nil {
			continue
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
	t.Fatal("the fake git did not start")

	return 0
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
