package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestQuittingDuringTheReadingRestoresTheTerminalAndStopsGit(t *testing.T) {
	t.Parallel()

	// Signals are listed on purpose: one dropped from the code must fail this test.
	tests := []struct {
		name     string
		key      string
		signal   syscall.Signal
		wantCode int
	}{
		{name: "q", key: "q"},
		{name: "ctrl+c", key: "\x03"},
		{name: "SIGINT", signal: syscall.SIGINT, wantCode: exitFailure},
		{name: "SIGTERM", signal: syscall.SIGTERM, wantCode: exitFailure},
		{name: "SIGHUP", signal: syscall.SIGHUP, wantCode: exitFailure},
		{name: "SIGQUIT", signal: syscall.SIGQUIT, wantCode: exitFailure},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			terminal := openTerminal(t)
			before := terminal.settings(t)
			running := startTerminalUI(t, terminal)
			// A quit before the first frame would leave nothing on the screen to restore.
			// The count replaces "Reading..." at once, and only the changed cells are written.
			terminal.waitFor(t, "eading")
			if terminal.settings(t) == before {
				t.Fatal("the terminal did not change, so restoring it proves nothing")
			}

			if test.key != "" {
				if _, err := terminal.screen.WriteString(test.key); err != nil {
					t.Fatal(err)
				}
			} else {
				running.send(t, test.signal)
			}
			code := running.wait(t)

			if code != test.wantCode {
				t.Errorf("exit code = %d, want %d", code, test.wantCode)
			}
			assertEnds(t, running.childPid)
			if terminal.settings(t) != before {
				t.Error("the terminal settings were not restored")
			}
			assertLeftTheFullScreen(t, terminal.output(t))
		})
	}
}

func TestARepositoryShowsWhileAnotherIsStillBeingRead(t *testing.T) {
	t.Parallel()

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	terminal := openTerminal(t)
	device := terminal.device.Name()
	// The fake git that startGitdue put in PATH hangs: only project keeps it.
	wrapper := t.TempDir()
	setup := `export FAKE="$(command -v git)" REAL=` + realGit + `
"$REAL" init --quiet "$1/alpha"
printf '%s\n' '#!/bin/sh' 'case "$2" in */project) exec "$FAKE" "$@";; esac' 'exec "$REAL" "$@"' >` + wrapper + `/git
chmod +x ` + wrapper + `/git
PATH=` + wrapper + `:$PATH TERM=xterm-256color exec "$0" "$1" <` + device + " >" + device + " 2>&1\n"
	running := startGitdue(t, setup)

	// Not the count read: the screen rewrites only the digit that changes.
	terminal.waitFor(t, "of 2")
	terminal.waitFor(t, "alpha")
	if _, err := terminal.screen.WriteString("q"); err != nil {
		t.Fatal(err)
	}

	if code := running.wait(t); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	assertEnds(t, running.childPid)
}

func TestQuittingDuringAReloadStopsGit(t *testing.T) {
	t.Parallel()

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root, fakes := t.TempDir(), t.TempDir()
	if output, err := exec.Command(realGit, "init", "--quiet", root+"/alpha").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	hang, pidFile := fakes+"/hang", fakes+"/pid"
	// Git works for the first reading, and hangs once the test asks it to.
	script := "#!/bin/sh\n[ -e " + hang + " ] || exec " + realGit + ` "$@"` + "\nsleep 30 &\necho $! >" +
		pidFile + ".new\nmv " + pidFile + ".new " + pidFile + "\nwait\n"
	if err := os.WriteFile(fakes+"/git", []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	terminal := openTerminal(t)
	running := &gitdue{command: exec.Command(os.Args[0], root), done: make(chan struct{})}
	running.command.Env = append(os.Environ(), runAsGitdue+"=1", "TERM=xterm-256color",
		"PATH="+fakes+string(os.PathListSeparator)+os.Getenv("PATH"))
	running.command.Stdin, running.command.Stdout, running.command.Stderr = terminal.device, terminal.device, terminal.device
	if err := running.command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = running.command.Wait()
		close(running.done)
	}()
	t.Cleanup(func() {
		_ = running.command.Process.Kill()
		<-running.done
	})

	terminal.waitFor(t, "alpha")
	if err := os.WriteFile(hang, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := terminal.screen.WriteString("r"); err != nil {
		t.Fatal(err)
	}
	childPid := waitForPid(t, pidFile)
	if _, err := terminal.screen.WriteString("q"); err != nil {
		t.Fatal(err)
	}

	if code := running.wait(t); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	assertEnds(t, childPid)
}

func assertLeftTheFullScreen(t *testing.T, output string) {
	t.Helper()

	for _, want := range []string{"\x1b[?1049h", "\x1b[?1049l"} {
		if !strings.Contains(output, want) {
			t.Errorf("output = %q, want %q", output, want)
		}
	}
}

func TestANullInputIsNotATerminal(t *testing.T) {
	t.Parallel()

	terminal := openTerminal(t)
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), runAsGitdue+"=1")
	// Without an input the command reads from /dev/null.
	command.Stdout = terminal.device
	var stderr strings.Builder
	command.Stderr = &stderr

	err := command.Run()

	if err == nil || !strings.Contains(stderr.String(), "--once") {
		t.Errorf("err = %v, stderr = %q, want a failure that points to --once", err, stderr.String())
	}
}

func TestStopWaitsForTheActiveReading(t *testing.T) {
	t.Parallel()

	reading := newReading(t.Context())
	reading.active.Add(1)
	stopped := make(chan struct{})
	go func() {
		reading.stop()
		close(stopped)
	}()
	<-reading.ctx.Done()

	select {
	case <-stopped:
		t.Error("stop returned while a reading was active")
	case <-time.After(100 * time.Millisecond):
	}

	reading.active.Done()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not return after the reading ended")
	}
}

func TestNoReadingStartsAfterTheStop(t *testing.T) {
	t.Parallel()

	reading := newReading(t.Context())
	reading.stop()

	if repositories := reading.collect([]string{t.TempDir()}, nil); repositories != nil {
		t.Errorf("repositories = %v, want none read", repositories)
	}
}

func startTerminalUI(t *testing.T, terminal *terminal) *gitdue {
	t.Helper()

	device := terminal.device.Name()

	return startGitdue(t, `TERM=xterm-256color exec "$0" "$1" <`+device+` >`+device+" 2>&1\n")
}

// terminal is a pseudo terminal: gitdue gets the device, the test plays the screen.
type terminal struct {
	screen, device *os.File
	mutex          sync.Mutex
	written        strings.Builder
	closed         chan struct{}
}

func openTerminal(t *testing.T) *terminal {
	t.Helper()

	screen, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = screen.Close() })
	var unlock, number int32
	control(t, screen, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock))
	control(t, screen, syscall.TIOCGPTN, unsafe.Pointer(&number))
	device, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = device.Close() })
	size := [4]uint16{24, 80}
	control(t, screen, syscall.TIOCSWINSZ, unsafe.Pointer(&size))

	opened := &terminal{screen: screen, device: device, closed: make(chan struct{})}
	go opened.read()

	return opened
}

// Nobody else drains the output, and a full buffer would block gitdue.
func (p *terminal) read() {
	defer close(p.closed)

	buffer := make([]byte, 4096)
	for {
		count, err := p.screen.Read(buffer)
		p.mutex.Lock()
		p.written.Write(buffer[:count])
		p.mutex.Unlock()
		if err != nil {
			return
		}
	}
}

// Closing the device ends the reading, after all that was written to it.
func (p *terminal) output(t *testing.T) string {
	t.Helper()

	if err := p.device.Close(); err != nil {
		t.Fatal(err)
	}
	<-p.closed
	p.mutex.Lock()
	defer p.mutex.Unlock()

	return p.written.String()
}

func (p *terminal) waitFor(t *testing.T, text string) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		p.mutex.Lock()
		shown := strings.Contains(p.written.String(), text)
		p.mutex.Unlock()
		if shown {
			return
		}
	}
	t.Fatalf("the screen did not show %q", text)
}

func (p *terminal) settings(t *testing.T) syscall.Termios {
	t.Helper()

	var settings syscall.Termios
	control(t, p.device, syscall.TCGETS, unsafe.Pointer(&settings))

	return settings
}

func control(t *testing.T, file *os.File, request uintptr, argument unsafe.Pointer) {
	t.Helper()

	connection, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var errno syscall.Errno
	err = connection.Control(func(descriptor uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, descriptor, request, uintptr(argument))
	})
	if err != nil || errno != 0 {
		t.Fatalf("ioctl %#x: %v, %v", request, err, errno)
	}
}
