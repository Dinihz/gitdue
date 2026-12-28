package main

import (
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
		{"no arguments prints usage", nil, 0, "Usage: gitdue", ""},
		{"unknown flag prints a short error", []string{"--nope"}, 2, "", "gitdue: flag provided but not defined: -nope\n"},
		{"unexpected argument is rejected", []string{"extra"}, 2, "", "gitdue: unexpected argument \"extra\"\n"},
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
