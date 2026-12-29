package main

import (
	"os"
	"syscall"
)

// Only a console has a console mode: NUL is a character device too.
func isTerminal(file *os.File) bool {
	var mode uint32

	return syscall.GetConsoleMode(syscall.Handle(file.Fd()), &mode) == nil
}
