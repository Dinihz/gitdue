// Package git is the only package that runs the git command.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A child of git can keep the output open after git itself was killed.
const waitDelay = time.Second

// Inherited from a hook or a shell, these would make git read another repository.
var redirectingVariables = []string{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_COMMON_DIR",
	"GIT_DIR",
	"GIT_INDEX_FILE",
	"GIT_NAMESPACE",
	"GIT_OBJECT_DIRECTORY",
	"GIT_WORK_TREE",
}

func run(ctx context.Context, repository string, arguments ...string) (string, error) {
	output, _, err := runWithWarnings(ctx, repository, arguments...)

	return output, err
}

// Git can succeed and still say on stderr that it left something out.
func runWithWarnings(ctx context.Context, repository string, arguments ...string) (string, string, error) {
	description := fmt.Sprintf("run git %s in %s", strings.Join(arguments, " "), repository)

	realPath, err := resolvePath(repository)
	if err != nil {
		return "", "", fmt.Errorf("%s: %w", description, err)
	}

	var stdout, stderr bytes.Buffer
	// core.fsmonitor names a program that git would run from the repository's own configuration.
	// The untracked cache can keep an unreadable folder as empty, with no warning.
	// New files must count in submodules too: only a `-c` option reaches the git run there.
	options := []string{"-C", realPath, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false",
		"-c", "status.showUntrackedFiles=normal"}
	command := exec.CommandContext(ctx, "git", append(options, arguments...)...)
	command.Env = environment(realPath)
	command.Stdout = &stdout
	command.Stderr = &stderr
	command.WaitDelay = waitDelay
	startInOwnGroup(command)

	err = command.Run()
	if err == nil {
		return stdout.String(), stderr.String(), nil
	}

	// Git may be gone while a program it started holds the output: Cancel is not called then.
	if command.Process != nil && (ctx.Err() != nil || errors.Is(err, exec.ErrWaitDelay)) {
		// The read has already failed, and there is nothing else to try.
		_ = stopGroup(command)
	}

	if ctx.Err() != nil {
		return "", "", fmt.Errorf("%s: timed out or canceled: %w", description, ctx.Err())
	}

	return "", "", fmt.Errorf("%s: %w: %s", description, err, strings.TrimSpace(stderr.String()))
}

// Git starts from the real folder, so a ceiling built from a link would not stop it.
func resolvePath(repository string) (string, error) {
	absolutePath, err := filepath.Abs(repository)
	if err != nil {
		return "", fmt.Errorf("make the path absolute: %w", err)
	}

	realPath, err := filepath.EvalSymlinks(absolutePath)
	if err != nil {
		return "", fmt.Errorf("resolve links: %w", err)
	}

	return realPath, nil
}

func environment(realPath string) []string {
	inherited := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return slices.Contains(redirectingVariables, name)
	})

	// The ceiling stops git from answering for a parent when `.git` here is broken.
	return append(inherited,
		"LC_ALL=C",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(realPath),
	)
}
