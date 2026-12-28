// Command gitdue shows what is left uncommitted or unpushed in local repositories.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
)

const exitUsage = 2

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(arguments []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gitdue", flag.ContinueOnError)
	// The flag package would dump the whole usage after every error.
	flags.SetOutput(io.Discard)
	showVersion := flags.Bool("version", false, "print the version and exit")

	err := flags.Parse(arguments)
	if errors.Is(err, flag.ErrHelp) {
		printUsage(flags, stdout)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "gitdue: %v\n", err)
		return exitUsage
	}

	// Parsing stops at the first argument, so later flags would be silently ignored.
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "gitdue: unexpected argument %q\n", flags.Arg(0))
		return exitUsage
	}

	if *showVersion {
		fmt.Fprintf(stdout, "gitdue %s\n", buildVersion())
		return 0
	}

	printUsage(flags, stdout)
	return 0
}

func printUsage(flags *flag.FlagSet, output io.Writer) {
	fmt.Fprintln(output, "Usage: gitdue [flags]")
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
