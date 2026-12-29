//go:build unix

package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// A group of its own lets one kill reach git and the programs it started.
func startInOwnGroup(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return stopGroup(command) }
}

// The group has the pid of git, which is not given away while the group has members.
func stopGroup(command *exec.Cmd) error {
	err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}

	return err
}

// NotifyInterrupt cancels the context on a signal that would end the program.
// Git is outside the group of the terminal, so only this can stop it then.
func NotifyInterrupt(parent context.Context) (context.Context, context.CancelFunc) {
	signals := []os.Signal{syscall.SIGTERM, syscall.SIGQUIT}
	// Asking for an ignored signal would bring it back, and `nohup` relies on it.
	for _, terminalSignal := range []os.Signal{syscall.SIGINT, syscall.SIGHUP} {
		if !signal.Ignored(terminalSignal) {
			signals = append(signals, terminalSignal)
		}
	}

	ctx, stop := signal.NotifyContext(parent, signals...)
	// Signals can repeat, as when a terminal closes: one more must not cut the stopping short.
	// The way out returns later, in case a git gets stuck.
	context.AfterFunc(ctx, func() { time.AfterFunc(waitDelay, stop) })

	return ctx, stop
}
