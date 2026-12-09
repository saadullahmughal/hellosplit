// HelloSplit - a tiny local HTTP CONNECT proxy that splits the first TLS record
// (the ClientHello) of every tunnel into two valid TLS records, then relays
// everything else untouched. It never decrypts, never edits bytes, and only
// listens on loopback.
//
// Why: some networks reset connections when a whole browser-style ClientHello
// arrives in one chunk. Sending the identical bytes as two TLS records (a
// valid TLS feature) gets past filters that only inspect the first chunk.
//
// Developed by Saadullah.
// Design, code and testing assistance from Claude (Anthropic).
//
// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Saadullah. See the LICENSE file.
package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	appName = "HelloSplit"
	version = "0.2.3"
	credits = "Developed by Saadullah. Design, code and testing assistance from Claude (Anthropic). Released under the MIT License."

	maxLogBytes = 10 << 20 // the log file is rotated once (to <name>.1) when it passes this size
)

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, `%s %s - local proxy that splits the first TLS record of each connection

Some networks reset HTTPS connections when a browser-style TLS handshake arrives
in one piece. %s sits on your own machine, sends the same handshake bytes in two
valid TLS records, and passes everything else through untouched. It never
decrypts or modifies your traffic.

Usage:
  hellosplit [options]          run the proxy (stays in the foreground, Ctrl-C to stop)
  hellosplit -test <host>       check a host (a name, host:port or URL; port 443 is used) and
                                verify the proxy gets past the filter
  hellosplit -launch <program> [-- <program args>]
                                start the proxy, then <program> with the proxy flag set;
                                stops when the program exits (asks for confirmation first)
  hellosplit -version | -help

Options:
`, appName, version, appName)
	flag.PrintDefaults()
	fmt.Fprintf(out, `
Using it:
  Start the proxy, then start a Chromium/Electron-based app or browser with
      --proxy-server=http://127.0.0.1:8899
  or any HTTP-proxy-aware tool:
      curl -x http://127.0.0.1:8899 https://example.com/
  Only the program you start that way is affected. No system settings change.

  Or let HelloSplit start the program for you (path or command name; extension optional on Windows):
      hellosplit -launch /opt/myapp/myapp
      hellosplit -y -launch myapp -- --some-flag
  Put HelloSplit's own options before -launch. -launch only works for apps that accept
  --proxy-server: Chromium-based browsers and Electron apps (tested with one Electron app).
  You get a short heads-up and a yes/no question; use -y to skip it.
  The app must not already be running (even in the tray), or it ignores the flag; HelloSplit
  will not start a second copy of a program that seems to be running (-y does not override that).

Notes:
  - Listens on loopback only (127.0.0.1, ::1, localhost); anything else is refused.
  - Handles only CONNECT to port 443; requests are limited to 16 KB and 1024 tunnels at a time.
    Nothing is decrypted; payloads are never logged.
  - The terminal stays quiet by default. Every tunnel (and every refused request) is written to the
    log file; a tunnel is logged when it closes. Add -show-logs (or -v) to watch the log live.
    The log file is moved to <name>.1 once when it passes 10 MB.
  - With -launch, the program's own console output is hidden; add -app-output to see it.
  - Ctrl-C with -launch: HelloSplit waits up to 5 seconds for the program to exit (press Ctrl-C
    again to stop sooner). If it stops first, the program keeps running but loses the proxy.
  - If you run it from a read-only location, use -log - (console only) or an absolute -log path.
  - Not a VPN and not a general-purpose circumvention tool: it only reshapes the first TLS record.

%s
`, credits)
}

// checkListenAddr only allows loopback addresses.
func checkListenAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%q is not a host:port address", addr)
	}
	h := strings.ToLower(host)
	if h == "localhost" {
		return nil
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("refusing to listen on %q: only loopback addresses (127.0.0.1, ::1, localhost) are allowed", addr)
}

// openLog opens the log file for appending, moving an oversized one aside first.
func openLog(p string) (*os.File, error) {
	if st, err := os.Stat(p); err == nil && st.Size() > maxLogBytes {
		os.Remove(p + ".1")
		os.Rename(p, p+".1")
	}
	return os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

func main() { os.Exit(run()) }

func run() int {
	listen := flag.String("listen", "127.0.0.1:8899", "address to listen on (loopback only)")
	split := flag.Int("split", 50, "bytes of the handshake in the first fragment (0 = off)")
	delay := flag.Duration("delay", 50*time.Millisecond, "pause between the two fragments")
	logPath := flag.String("log", "hellosplit.log", "log file, relative to the program's folder ('-' = no file, log on the console)")
	test := flag.String("test", "", "self-test against `host` (e.g. example.com) and exit")
	showVer := flag.Bool("version", false, "print version and credits")
	launch := flag.String("launch", "", "start `program` (path, or command name on PATH) with --proxy-server set; stop when it exits")
	yes := flag.Bool("yes", false, "with -launch: answer yes to the question (it does not override the 'already running' check)")
	flag.BoolVar(yes, "y", false, "short for -yes")
	showLogs := flag.Bool("show-logs", false, "print the connection log on this terminal (it is always saved to the log file)")
	flag.BoolVar(showLogs, "v", false, "short for -show-logs")
	appOutput := flag.Bool("app-output", false, "with -launch: also show the launched program's own console output (hidden by default)")
	flag.Usage = usage
	flag.Parse()

	if *showVer {
		fmt.Printf("%s %s\n%s\n", appName, version, credits)
		return 0
	}
	launchSet, testSet := false, false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "launch":
			launchSet = true
		case "test":
			testSet = true
		}
	})
	extra := flag.Args()
	if testSet && strings.TrimSpace(*test) == "" {
		fmt.Println("-test needs a host name, for example:  hellosplit -test example.com")
		return 2
	}
	if launchSet && (*launch == "" || strings.HasPrefix(*launch, "-")) {
		fmt.Printf("-launch needs a program (a path or a command name), but got %q.\n", *launch)
		fmt.Println("Put HelloSplit's own options before it, for example:  hellosplit -y -launch myapp -- --its-flag")
		return 2
	}
	if len(extra) > 0 && !launchSet {
		fmt.Println("unexpected arguments:", strings.Join(extra, " "), "(extra arguments are only used with -launch, after --)")
		return 2
	}
	if launchSet && testSet {
		fmt.Println("use either -launch or -test, not both")
		return 2
	}
	if err := checkListenAddr(*listen); err != nil {
		fmt.Println(err)
		return 2
	}

	// The connection log goes to a file. It is shown on the terminal only with -show-logs
	// (or -v), or when the file is turned off with -log -.
	consoleLogs := *showLogs || *logPath == "-"
	var writers []io.Writer
	if consoleLogs {
		writers = append(writers, softWriter{os.Stdout})
	}
	logLoc := ""
	if *logPath != "-" && *test == "" {
		p := *logPath
		if !filepath.IsAbs(p) {
			if exe, err := os.Executable(); err == nil {
				p = filepath.Join(filepath.Dir(exe), p)
			}
		}
		if f, err := openLog(p); err == nil {
			defer f.Close()
			writers = append(writers, f)
			logLoc = p
		} else {
			fmt.Println("cannot open the log file, so the connection log will be shown here instead:", err)
			if !consoleLogs {
				consoleLogs = true
				writers = append(writers, softWriter{os.Stdout})
			}
		}
	}
	out := io.Writer(io.Discard)
	if len(writers) > 0 {
		out = io.MultiWriter(writers...)
	}
	// note prints a short status line on the terminal when the full log is hidden.
	note := func(format string, a ...any) {
		if !consoleLogs {
			fmt.Printf(format+"\n", a...)
		}
	}
	s := newServer(*split, *delay, out)

	if *test != "" {
		return s.selftest(*test)
	}

	l, err := net.Listen("tcp", *listen)
	if err != nil {
		fmt.Println("cannot listen:", err, "(is another copy already running?)")
		return 1
	}
	defer l.Close()
	if ta, ok := l.Addr().(*net.TCPAddr); !ok || !ta.IP.IsLoopback() {
		fmt.Printf("refusing to run: %s is not a loopback address\n", l.Addr())
		return 2
	}

	var progPath string
	var progArgs []string
	if launchSet {
		progPath, err = resolveProgram(*launch)
		if err != nil {
			fmt.Println(err)
			return 1
		}
		if !confirmLaunch(os.Stdin, os.Stderr, progPath, l.Addr().String(), extra, *yes, isRunning(progPath)) {
			fmt.Println("Cancelled. Nothing was started.")
			return 1
		}
		progArgs = append([]string{"--proxy-server=http://" + l.Addr().String()}, extra...)
	}

	s.logf("%s %s listening on %s (split@%d, delay %s)", appName, version, l.Addr(), s.split, s.delay)
	note("%s %s is running on %s. Press Ctrl-C to stop.", appName, version, l.Addr())
	if logLoc != "" {
		note("Connection log: %s  (add -show-logs to watch it here)", logLoc)
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- s.serve(l) }()

	stop := make(chan os.Signal, 2)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	if progPath != "" {
		return runProgram(s, note, progPath, progArgs, *appOutput, stop, serveErr)
	}

	select {
	case <-stop:
		l.Close()
		s.shutdown(time.Second)
		s.logf("interrupted, stopping")
		note("Stopping.")
		return 0
	case err := <-serveErr:
		if err != nil {
			fmt.Println("the proxy stopped unexpectedly:", err)
			s.logf("proxy stopped: %v", err)
			return 1
		}
		return 0
	}
}
