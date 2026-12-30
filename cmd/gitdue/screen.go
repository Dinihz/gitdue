package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/Dinihz/gitdue/internal/git"
	"github.com/Dinihz/gitdue/internal/report"
	"github.com/Dinihz/gitdue/internal/scan"
	"github.com/Dinihz/gitdue/internal/status"
	"github.com/Dinihz/gitdue/internal/tui"
)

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
	err := tui.Run(ctx, folder, func(show func(tui.Result)) tui.Result {
		return reading.folder(folder, show)
	})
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
func (r *reading) folder(folder string, show func(tui.Result)) tui.Result {
	found, err := scan.Repositories(folder)
	if err != nil {
		return tui.Result{Err: err}
	}

	result := tui.Result{Root: found.Root, Unopened: found.Unopened}
	showRead := func(repositories []status.Repository) {
		partial := result
		partial.Repositories, partial.Unread = repositories, len(found.Repositories)-len(repositories)
		show(partial)
	}
	// The count of what was found shows before the first repository is read.
	showRead(nil)

	result.Repositories = r.collect(found.Repositories, showRead)

	return result
}

func (r *reading) collect(paths []string, show func([]status.Repository)) []status.Repository {
	// The lock keeps a reading from starting while stop is about to wait.
	r.mutex.Lock()
	if r.ctx.Err() != nil {
		r.mutex.Unlock()
		return nil
	}
	r.active.Add(1)
	r.mutex.Unlock()
	defer r.active.Done()

	return status.CollectEach(r.ctx, paths, show)
}

func (r *reading) stop() {
	r.mutex.Lock()
	r.cancel()
	r.mutex.Unlock()

	r.active.Wait()
}
