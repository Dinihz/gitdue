// Package report prints what status found as plain text.
package report

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/Dinihz/gitdue/internal/status"
)

// Report is everything one search found, already in the order to print.
type Report struct {
	Folder       string
	Repositories []status.Repository
	// Unopened lists the folders that were not searched for repositories.
	Unopened []string
}

// Write prints the table and, below it, what is missing from it.
func Write(output io.Writer, report Report) error {
	buffered := bufio.NewWriter(output)

	if len(report.Repositories) == 0 {
		fmt.Fprintf(buffered, "No git repositories found under %s\n", Escape(report.Folder))
	}
	if err := writeTable(buffered, report.Repositories); err != nil {
		return fmt.Errorf("write table: %w", err)
	}

	writeSection(buffered, "Could not read", unreadLines(report.Repositories))
	writeSection(buffered, "Partly read, work may be missing", warningLines(report.Repositories))
	title := fmt.Sprintf("Folders not searched for repositories (%d)", len(report.Unopened))
	writeSection(buffered, title, escapeAll(report.Unopened))

	if err := buffered.Flush(); err != nil {
		return fmt.Errorf("write report: %w", err)
	}

	return nil
}

func writeSection(output io.Writer, title string, lines []string) {
	if len(lines) == 0 {
		return
	}

	fmt.Fprintf(output, "\n%s:\n", title)
	for _, line := range lines {
		fmt.Fprintf(output, "  %s\n", line)
	}
}

func unreadLines(repositories []status.Repository) []string {
	var lines []string

	for _, repository := range repositories {
		if repository.Err != nil {
			lines = append(lines, Escape(repository.Path)+": "+Escape(repository.Err.Error()))
		}
	}

	return lines
}

// Each warning repeats the path, so text from git can never pass for another entry.
func warningLines(repositories []status.Repository) []string {
	var lines []string

	for _, repository := range repositories {
		if repository.Status.Warning == "" {
			continue
		}

		for warning := range strings.SplitSeq(repository.Status.Warning, "\n") {
			lines = append(lines, Escape(repository.Path)+": "+Escape(warning))
		}
	}

	return lines
}
