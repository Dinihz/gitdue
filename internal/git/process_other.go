//go:build !unix

package git

import (
	"context"
	"os/exec"
)

// Only git itself is stopped here.
func startInOwnGroup(*exec.Cmd) {}

func stopGroup(*exec.Cmd) error { return nil }

// NotifyInterrupt leaves signals alone: the console already sends them to every program.
func NotifyInterrupt(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithCancel(parent)
}
