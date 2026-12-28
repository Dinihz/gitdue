// Command gitdue shows what is left uncommitted or unpushed in local repositories.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/Dinihz/gitdue/internal/report"
	"github.com/Dinihz/gitdue/internal/scan"
	"github.com/Dinihz/gitdue/internal/status"
)

const (
	exitFailure = 1
	exitUsage   = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(arguments []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gitdue", flag.ContinueOnError)
	// The flag package would dump the whole usage after every error.
	flags.SetOutput(io.Discard)
	once := flags.Bool("once", false, "print a report of the repositories under the folder and exit")
	showVersion := flags.Bool("version", false, "print the version and exit")

	err := flags.Parse(arguments)
	if errors.Is(err, flag.ErrHelp) {
		printUsage(flags, stdout)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "gitdue: %s\n", report.Escape(err.Error()))
		return exitUsage
	}

	if err := checkArguments(flags.Args(), *once && !*showVersion); err != nil {
		fmt.Fprintf(stderr, "gitdue: %v\n", err)
		return exitUsage
	}

	if *showVersion {
		fmt.Fprintf(stdout, "gitdue %s\n", buildVersion())
		return 0
	}

	if *once {
		return printReport(folderToSearch(flags.Args()), stdout, stderr)
	}

	printUsage(flags, stdout)
	return 0
}

// Parsing stops at the first argument, so later flags would be silently ignored.
func checkArguments(arguments []string, takesFolder bool) error {
	allowed := 0
	if takesFolder {
		allowed = 1
	}

	if len(arguments) > allowed {
		return fmt.Errorf("unexpected argument %q", arguments[allowed])
	}
	// An empty name is usually an unset variable, not a wish to search here.
	if len(arguments) == 1 && arguments[0] == "" {
		return errors.New("the folder name is empty")
	}

	return nil
}

func folderToSearch(arguments []string) string {
	if len(arguments) == 0 {
		return "."
	}

	return arguments[0]
}

func printReport(folder string, stdout, stderr io.Writer) int {
	found, err := scan.Repositories(folder)
	if err != nil {
		fmt.Fprintf(stderr, "gitdue: %s\n", report.Escape(err.Error()))
		return exitFailure
	}

	err = report.Write(stdout, report.Report{
		Folder:       folder,
		Repositories: status.Collect(context.Background(), found.Repositories),
		Unopened:     found.Unopened,
	})
	if err != nil {
		fmt.Fprintf(stderr, "gitdue: %s\n", report.Escape(err.Error()))
		return exitFailure
	}

	return 0
}

func printUsage(flags *flag.FlagSet, output io.Writer) {
	fmt.Fprintln(output, "Usage: gitdue [flags]\n       gitdue --once [folder]")
	flags.SetOutput(output)
	flags.PrintDefaults()
}

func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return describeVersion("")
	}
	return describeVersion(info.Main.Version)
}

// describeVersion names builds that carry no module version, such as `go run`.
func describeVersion(moduleVersion string) string {
	if moduleVersion == "" || moduleVersion == "(devel)" {
		return "development build"
	}
	return moduleVersion
}
