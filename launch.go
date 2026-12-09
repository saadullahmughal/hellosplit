package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// resolveProgram turns a path (absolute or relative, extension optional on Windows)
// or a bare command name found on PATH into an absolute path to the program.
func resolveProgram(p string) (string, error) {
	found, err := exec.LookPath(p)
	if err != nil && errors.Is(err, exec.ErrDot) {
		// The name only resolves to the current folder. Treat that exactly like "not on PATH", so the
		// behaviour is the same whether or not Windows' NoDefaultCurrentDirectoryInExePath is set
		// (it is set on some machines, not on others). The error below says how to run it on purpose.
		found, err = "", exec.ErrNotFound
	}
	if err != nil {
		if st, serr := os.Stat(p); serr == nil && st.IsDir() {
			return "", folderError(p)
		}
		if !strings.ContainsAny(p, `/\`) {
			// Like a shell, a bare name is only looked up on PATH. If a copy sits in the current
			// folder, say how to run that one instead of failing with a bare "not found".
			if _, lerr := exec.LookPath("." + string(filepath.Separator) + p); lerr == nil {
				return "", fmt.Errorf("%q is not on PATH, but there is one in the current folder: use .%c%s to run that one", p, filepath.Separator, p)
			}
		}
		return "", fmt.Errorf("cannot find %q as a file or as a command on PATH", p)
	}
	abs, aerr := filepath.Abs(found)
	if aerr != nil {
		abs = found
	}
	if st, serr := os.Stat(abs); serr == nil && st.IsDir() {
		return "", folderError(abs)
	}
	return abs, nil
}

func folderError(p string) error {
	hint := ""
	if strings.HasSuffix(strings.ToLower(strings.TrimRight(p, `/\`)), ".app") {
		hint = " (for a macOS .app, give the program inside it, e.g. MyApp.app/Contents/MacOS/MyApp)"
	}
	return fmt.Errorf("%q is a folder, not a program%s", p, hint)
}

// exitCodeOf converts the result of cmd.Wait into a process exit code (128+signal for a killed child on Unix).
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		if c := ee.ExitCode(); c >= 0 {
			return c
		}
	}
	return 1
}

// confirmLaunch shows a plain-language heads-up and asks for an explicit yes.
// An already-running program is never started again behind your back: -y does not override that.
func confirmLaunch(in io.Reader, out io.Writer, path, proxyAddr string, extra []string, assumeYes, running bool) bool {
	cmdline := path + " --proxy-server=http://" + proxyAddr
	if len(extra) > 0 {
		cmdline += " " + strings.Join(extra, " ")
	}
	fmt.Fprintf(out, `
Heads up before we start
------------------------
%s is about to open this program and send its internet traffic through itself:

    %s

Good to know:
  * This works with apps built on Chromium: Chrome, Edge, Chromium and Electron apps
    (we have tested it with one Electron app).
  * Any other app will simply ignore it. Nothing breaks, but nothing gets fixed either,
    and a few apps may refuse to start.
  * If the app is already open (even hidden in the tray or running in the background),
    close it completely first. An open app ignores this.
`, appName, cmdline)
	if running {
		fmt.Fprintf(out, "\n  !! It looks like %s is open right now, so it would probably ignore the proxy.\n", filepath.Base(path))
		if assumeYes {
			fmt.Fprintln(out, "     (-y does not override this check.) Close it completely and run this again.")
			return false
		}
		fmt.Fprint(out, "\nStart it anyway? Type y for yes, or just press Enter to cancel: ")
	} else if assumeYes {
		fmt.Fprintln(out, "\n(-y given, so I won't ask. Starting now.)")
		return true
	} else {
		fmt.Fprint(out, "\nStart it? Type y for yes, or just press Enter to cancel: ")
	}
	line, _ := bufio.NewReader(in).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes"
}

// runProgram starts the program with the proxy flag and waits for it. It returns the exit code to use.
// Ctrl-C: wait up to 5 seconds for the program to exit (it usually receives Ctrl-C too);
// a second Ctrl-C, or the timeout, stops HelloSplit and leaves the program running without a proxy.
func runProgram(s *server, note func(string, ...any), path string, args []string, showOutput bool,
	stop <-chan os.Signal, serveErr <-chan error) int {
	cmd := exec.Command(path, args...)
	if showOutput {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("cannot start the program:", err)
		return 1
	}
	name := filepath.Base(path)
	s.logf("started %s (pid %d) with %s", name, cmd.Process.Pid, args[0])
	note("Started %s. HelloSplit stops when it exits.", name)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	finish := func(err error) int {
		code := exitCodeOf(err)
		s.drain(2 * time.Second)
		s.shutdown(time.Second)
		s.logf("program exited (code %d), stopping", code)
		note("%s exited (code %d). Stopping.", name, code)
		return code
	}
	select {
	case err := <-exited:
		return finish(err)
	case err := <-serveErr:
		if err != nil {
			fmt.Println("the proxy stopped unexpectedly:", err)
			s.logf("proxy stopped: %v", err)
			return 1
		}
		return finish(<-exited)
	case <-stop:
		note("Ctrl-C received. Waiting up to 5 seconds for %s to exit (Ctrl-C again to stop HelloSplit now).", name)
		select {
		case err := <-exited:
			return finish(err)
		case <-stop:
		case <-time.After(5 * time.Second):
		}
		s.shutdown(time.Second)
		s.logf("interrupted, stopping (the program was left running)")
		note("Stopping. %s was left running and no longer has a proxy.", name)
		return 130
	}
}
