package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Status is the state of the checked out branch.
type Status struct {
	Branch    string // empty when HEAD is detached
	Detached  bool
	NoCommits bool
	Upstream  string // empty when the branch has none
	// Divergence is nil when unknown: no upstream, no commits or a deleted upstream.
	Divergence *Divergence
}

// Divergence counts the commits that only one side has.
type Divergence struct {
	Ahead  int
	Behind int
}

// ReadStatus reads the branch status of the repository at the given folder.
func ReadStatus(ctx context.Context, repository string) (Status, error) {
	output, err := run(ctx, repository, "status", "--porcelain=v2", "--branch", "--ahead-behind")
	if err != nil {
		return Status{}, err
	}

	status, err := parseStatus(output)
	if err != nil {
		return Status{}, fmt.Errorf("parse git status of %s: %w", repository, err)
	}

	return status, nil
}

func parseStatus(output string) (Status, error) {
	var status Status

	for line := range strings.Lines(output) {
		header, isHeader := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "# ")
		if !isHeader {
			continue
		}

		name, value, _ := strings.Cut(header, " ")
		if err := status.readHeader(name, value); err != nil {
			return Status{}, fmt.Errorf("header %q: %w", header, err)
		}
	}

	return status, nil
}

func (s *Status) readHeader(name, value string) error {
	switch name {
	case "branch.oid":
		s.NoCommits = value == "(initial)"
	case "branch.head":
		s.readHead(value)
	case "branch.upstream":
		s.Upstream = value
	case "branch.ab":
		return s.readDivergence(value)
	default:
		return nil
	}

	// Only known headers get here; an empty value must not pass for a real one.
	if value == "" {
		return errors.New("missing value")
	}

	return nil
}

func (s *Status) readHead(value string) {
	if value == "(detached)" {
		s.Detached = true
		return
	}

	s.Branch = value
}

func (s *Status) readDivergence(value string) error {
	aheadText, behindText, _ := strings.Cut(value, " ")

	ahead, err := parseCount(aheadText, "+")
	if err != nil {
		return fmt.Errorf("ahead count: %w", err)
	}

	behind, err := parseCount(behindText, "-")
	if err != nil {
		return fmt.Errorf("behind count: %w", err)
	}

	s.Divergence = &Divergence{Ahead: ahead, Behind: behind}

	return nil
}

func parseCount(text, sign string) (int, error) {
	digits, found := strings.CutPrefix(text, sign)
	if !found {
		return 0, fmt.Errorf("%q does not start with %q", text, sign)
	}

	count, err := strconv.ParseUint(digits, 10, 31)
	if err != nil {
		return 0, fmt.Errorf("read number: %w", err)
	}

	return int(count), nil
}
