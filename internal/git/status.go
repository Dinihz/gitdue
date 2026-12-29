package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Status is the state of the checked out branch and of the files not committed.
type Status struct {
	Branch    string // empty when HEAD is detached
	Detached  bool
	NoCommits bool
	Upstream  string // empty when the branch has none
	// Divergence is nil when unknown: no upstream, no commits or a deleted upstream.
	Divergence *Divergence
	Files      FileCounts
	// Warning lists what git could not read, so Files may be missing work.
	Warning string
}

// FileCounts counts the entries `git status` reports, so an untracked folder is one.
type FileCounts struct {
	Changed    int // includes added and deleted
	Renamed    int // includes copied
	Conflicted int
	Untracked  int
}

// Divergence counts the commits that only one side has.
type Divergence struct {
	Ahead  int
	Behind int
}

// ReadStatus reads the branch and file status of the repository at the given folder.
func ReadStatus(ctx context.Context, repository string) (Status, error) {
	// Git settings can hide changes in submodules, work that may exist only here.
	output, warnings, err := runWithWarnings(ctx, repository, "status", "--porcelain=v2", "--branch", "--ahead-behind",
		"--ignore-submodules=none")
	if err != nil {
		return Status{}, err
	}

	status, err := parseStatus(output)
	if err != nil {
		return Status{}, fmt.Errorf("parse git status of %s: %w", repository, err)
	}

	status.Warning = unreadWarnings(warnings)

	// With a damaged branch file git succeeds and describes a new repository.
	if status.NoCommits {
		if _, err := run(ctx, repository, "symbolic-ref", "--quiet", "HEAD"); err != nil {
			return Status{}, fmt.Errorf("read branch of %s: %w", repository, err)
		}
	}

	return status, nil
}

// Other text on stderr, such as advice about line endings, does not hide work.
func unreadWarnings(stderr string) string {
	var unread []string

	for line := range strings.Lines(stderr) {
		line = strings.TrimSuffix(line, "\n")
		failed := strings.Contains(line, "could not open directory") || strings.HasSuffix(line, ": Permission denied")
		if failed && !slices.Contains(unread, line) {
			unread = append(unread, line)
		}
	}

	return strings.Join(unread, "\n")
}

func parseStatus(output string) (Status, error) {
	var status Status

	for line := range strings.Lines(output) {
		line = strings.TrimSuffix(line, "\n")
		header, isHeader := strings.CutPrefix(line, "# ")
		if !isHeader {
			status.Files.count(line)
			continue
		}

		name, value, _ := strings.Cut(header, " ")
		if err := status.readHeader(name, value); err != nil {
			return Status{}, fmt.Errorf("header %q: %w", header, err)
		}
	}

	return status, nil
}

// Only the first field is read, so spaces in file names do not matter.
func (f *FileCounts) count(line string) {
	kind, _, _ := strings.Cut(line, " ")

	switch kind {
	case "1":
		f.Changed++
	case "2":
		f.Renamed++
	case "u":
		f.Conflicted++
	case "?":
		f.Untracked++
	}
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
