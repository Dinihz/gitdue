package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunReportsExitCodeAndOutput(t *testing.T) {
	tests := []struct {
		name       string
		arguments  []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"version flag prints the version", []string{"--version"}, 0, "gitdue " + buildVersion() + "\n", ""},
		{"help flag prints usage", []string{"--help"}, 0, "Usage: gitdue", ""},
		{"without a terminal the UI points to --once", nil, 1, "", "gitdue: the input and output must be a terminal; use --once to print a report\n"},
		{"unknown flag prints a short error", []string{"--nope"}, 2, "", "gitdue: flag provided but not defined: -nope\n"},
		{"unexpected argument is rejected", []string{"--version", "extra"}, 2, "", "gitdue: unexpected argument \"extra\"\n"},
		{"an empty folder name is rejected", []string{"--once", ""}, 2, "", "gitdue: the folder name is empty\n"},
		{"a missing folder fails", []string{"--once", "missing"}, 1, "", "gitdue: resolve missing: lstat missing: no such file or directory\n"},
		{"a second folder is rejected", []string{"--once", "a", "b"}, 2, "", "gitdue: unexpected argument \"b\"\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr strings.Builder

			code := run(test.arguments, &stdout, &stderr)

			if code != test.wantCode {
				t.Errorf("exit code = %d, want %d", code, test.wantCode)
			}
			if !strings.HasPrefix(stdout.String(), test.wantStdout) || (test.wantStdout == "" && stdout.Len() > 0) {
				t.Errorf("stdout = %q, want prefix %q", stdout.String(), test.wantStdout)
			}
			if stderr.String() != test.wantStderr {
				t.Errorf("stderr = %q, want %q", stderr.String(), test.wantStderr)
			}
		})
	}
}

func TestRunOncePrintsTheRepositoriesOfTheCurrentFolder(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	command := exec.Command("git", "init", "--quiet", "-b", "main", filepath.Join(root, "project"))
	// Nothing else is inherited: a GIT_DIR would point this command at a real repository.
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_SYSTEM=" + os.DevNull}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	// Root ignores folder permissions, so there is nothing to report for it.
	locked := os.Geteuid() != 0
	if locked {
		path := filepath.Join(root, "locked")
		if err := os.Mkdir(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
	}
	t.Chdir(root)
	var stdout, stderr strings.Builder

	code := run([]string{"--once"}, &stdout, &stderr)

	if code != 0 || !strings.Contains(stdout.String(), "\nproject ") || !strings.Contains(stdout.String(), "no remote") {
		t.Errorf("code = %d, stdout = %q, stderr = %q, want the project listed", code, stdout.String(), stderr.String())
	}
	unopened := "Folders not searched for repositories (1):\n  locked\n"
	if locked && !strings.Contains(stdout.String(), unopened) {
		t.Errorf("stdout = %q, want %q", stdout.String(), unopened)
	}
}

func TestDescribeVersion(t *testing.T) {
	tests := []struct {
		name          string
		moduleVersion string
		want          string
	}{
		{"release keeps its tag", "v0.1.0", "v0.1.0"},
		{"go run is a development build", "(devel)", "development build"},
		{"missing version is a development build", "", "development build"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := describeVersion(test.moduleVersion); got != test.want {
				t.Errorf("describeVersion(%q) = %q, want %q", test.moduleVersion, got, test.want)
			}
		})
	}
}
