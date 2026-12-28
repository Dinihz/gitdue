package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Reason tells why a branch has work that was not pushed.
type Reason int

const (
	NoUpstream Reason = iota + 1
	Ahead
	UpstreamGone
)

// UnpushedBranch is a local branch with work that was not pushed.
type UnpushedBranch struct {
	Name   string
	Reason Reason
	Ahead  int // commits missing from the upstream, only when Reason is Ahead
}

// Unpushed is the work of a repository that exists only on this machine.
type Unpushed struct {
	NoRemote bool
	Branches []UnpushedBranch
	// DetachedCommits counts commits of a detached HEAD that no branch or tag holds.
	DetachedCommits int
}

// ReadUnpushed looks for unpushed work in every local branch and in a detached HEAD,
// without using the network.
func ReadUnpushed(ctx context.Context, repository string) (Unpushed, error) {
	remotes, err := run(ctx, repository, "remote")
	if err != nil {
		return Unpushed{}, err
	}

	branches, err := readUnpushedBranches(ctx, repository)
	if err != nil {
		return Unpushed{}, err
	}

	detached, err := readDetachedCommits(ctx, repository)
	if err != nil {
		return Unpushed{}, err
	}

	return Unpushed{NoRemote: remotes == "", Branches: branches, DetachedCommits: detached}, nil
}

func readDetachedCommits(ctx context.Context, repository string) (int, error) {
	detached, err := isDetached(ctx, repository)
	if err != nil || !detached {
		return 0, err
	}

	// Without `--tags`, a shallow clone of a tag would look like unpushed work.
	output, err := run(ctx, repository,
		"rev-list", "--count", "HEAD", "--not", "--branches", "--remotes", "--tags", "--")
	if err != nil {
		return 0, err
	}

	count, err := parseCount(strings.TrimSpace(output), "")
	if err != nil {
		return 0, fmt.Errorf("count detached commits of %s: %w", repository, err)
	}

	return count, nil
}

// Asked first because `rev-list HEAD` also fails on a branch without commits.
func isDetached(ctx context.Context, repository string) (bool, error) {
	_, err := run(ctx, repository, "symbolic-ref", "--quiet", "HEAD")
	if err == nil {
		return false, nil
	}

	// Exit code 1 means HEAD is not a branch; any other one is a real failure.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return true, nil
	}

	return false, err
}

func readUnpushedBranches(ctx context.Context, repository string) ([]UnpushedBranch, error) {
	// `refname:short` would answer "heads/x" when a tag is also named "x".
	format := "--format=%(refname:lstrip=2)%00%(upstream)%00%(upstream:track,nobracket)"
	output, warnings, err := runWithWarnings(ctx, repository, "for-each-ref", format, "refs/heads")
	if err != nil {
		return nil, err
	}

	// Git leaves these branches out of the list, which would hide their work.
	if leftOutRefs(warnings) {
		return nil, fmt.Errorf("read branches of %s: %s", repository, strings.TrimSpace(warnings))
	}

	branches, err := parseUnpushedBranches(output)
	if err != nil {
		return nil, fmt.Errorf("read branches of %s: %w", repository, err)
	}

	return branches, nil
}

func leftOutRefs(warnings string) bool {
	return strings.Contains(warnings, "ignoring broken ref") ||
		strings.Contains(warnings, "ignoring ref with broken name")
}

func parseUnpushedBranches(output string) ([]UnpushedBranch, error) {
	var branches []UnpushedBranch

	for line := range strings.Lines(output) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), "\x00")
		if len(fields) != 3 {
			return nil, fmt.Errorf("parse branch %q: want 3 fields", line)
		}

		branch, err := parseBranch(fields[0], fields[1], fields[2])
		if err != nil {
			return nil, fmt.Errorf("parse branch %q: %w", fields[0], err)
		}

		if branch.Reason != 0 {
			branches = append(branches, branch)
		}
	}

	return branches, nil
}

// The reason stays zero when the upstream already has everything.
func parseBranch(name, upstream, track string) (UnpushedBranch, error) {
	branch := UnpushedBranch{Name: name}

	switch {
	case upstream == "":
		branch.Reason = NoUpstream
	case track == "gone":
		branch.Reason = UpstreamGone
	case track == "" || strings.HasPrefix(track, "behind "):
	default:
		aheadText, _, _ := strings.Cut(track, ", ")
		ahead, err := parseCount(aheadText, "ahead ")
		if err != nil {
			return UnpushedBranch{}, fmt.Errorf("ahead count: %w", err)
		}
		branch.Reason, branch.Ahead = Ahead, ahead
	}

	return branch, nil
}
