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
	"sync"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/report"
	"github.com/Dinihz/gitdue/internal/scan"
	"github.com/Dinihz/gitdue/internal/status"
	"github.com/Dinihz/gitdue/internal/tui"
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

	if err := checkArguments(flags.Args(), !*showVersion); err != nil {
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

	return openTerminalUI(folderToSearch(flags.Args()), stdout, stderr)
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

	repositories, interrupted := collect(found.Repositories)
	if interrupted {
		fmt.Fprintln(stderr, "gitdue: interrupted, so there is no report")
		return exitFailure
	}

	err = report.Write(stdout, report.Report{
		Folder:       folder,
		Repositories: repositories,
		Unopened:     found.Unopened,
	})
	if err != nil {
		fmt.Fprintf(stderr, "gitdue: %s\n", report.Escape(err.Error()))
		return exitFailure
	}

	return 0
}

// Signals are caught only while git runs: the search and the printing still end at once.
func collect(paths []string) ([]status.Repository, bool) {
	ctx, stop := git.NotifyInterrupt(context.Background())
	defer stop()

	repositories := status.Collect(ctx, paths)

	return repositories, ctx.Err() != nil
}

func openTerminalUI(folder string, stdout, stderr io.Writer) int {
	output, isFile := stdout.(*os.File)
	if !isFile || !isTerminal(os.Stdin) || !isTerminal(output) {
		fmt.Fprintln(stderr, "gitdue: the input and output must be a terminal; use --once to print a report")
		return exitFailure
	}

	// Signals are caught for as long as the screen is up: it must restore the terminal.
	ctx, stop := git.NotifyInterrupt(context.Background())
	defer stop()

	reading := newReading(ctx)
	err := tui.Run(ctx, folder, func() tui.Result { return reading.folder(folder) })
	// Bubble Tea does not wait for its commands, and git must not outlive gitdue.
	reading.stop()

	if ctx.Err() != nil {
		fmt.Fprintln(stderr, "gitdue: interrupted")
		return exitFailure
	}
	if err != nil {
		fmt.Fprintf(stderr, "gitdue: %s\n", report.Escape(err.Error()))
		return exitFailure
	}

	return 0
}

// reading runs git for the screen and can be stopped, with nothing left running.
type reading struct {
	ctx    context.Context
	cancel context.CancelFunc
	mutex  sync.Mutex
	active sync.WaitGroup
}

func newReading(parent context.Context) *reading {
	ctx, cancel := context.WithCancel(parent)

	return &reading{ctx: ctx, cancel: cancel}
}

// The search cannot be canceled, but it runs no git, so stop does not wait for it.
func (r *reading) folder(folder string) tui.Result {
	found, err := scan.Repositories(folder)
	if err != nil {
		return tui.Result{Err: err}
	}

	return tui.Result{
		Root:         found.Root,
		Repositories: r.collect(found.Repositories),
		Unopened:     found.Unopened,
	}
}

func (r *reading) collect(paths []string) []status.Repository {
	// The lock keeps a reading from starting while stop is about to wait.
	r.mutex.Lock()
	if r.ctx.Err() != nil {
		r.mutex.Unlock()
		return nil
	}
	r.active.Add(1)
	r.mutex.Unlock()
	defer r.active.Done()

	return status.Collect(r.ctx, paths)
}

func (r *reading) stop() {
	r.mutex.Lock()
	r.cancel()
	r.mutex.Unlock()

	r.active.Wait()
}

func printUsage(flags *flag.FlagSet, output io.Writer) {
	fmt.Fprintln(output, "Usage: gitdue [folder]\n       gitdue --once [folder]\n       gitdue --version")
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
