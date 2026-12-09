package main

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain lets the test binary double as a tiny helper program that exits with a chosen code.
func TestMain(m *testing.M) {
	if v := os.Getenv("HS_HELPER_EXIT"); v != "" {
		code, _ := strconv.Atoi(v)
		os.Exit(code)
	}
	os.Exit(m.Run())
}

type safeBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func waitFor(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

// startProxy runs a server on a loopback port and returns it, its address and its log.
func startProxy(t *testing.T, mutate func(*server)) (*server, string, *safeBuffer) {
	t.Helper()
	log := &safeBuffer{}
	s := newServer(50, 5*time.Millisecond, log)
	s.sniffTO = 300 * time.Millisecond
	s.relayGrace = 2 * time.Second
	if mutate != nil {
		mutate(s)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.serve(l)
	t.Cleanup(func() {
		l.Close()
		s.shutdown(500 * time.Millisecond)
	})
	return s, l.Addr().String(), log
}

// startUpstream runs a TCP server; fn handles each accepted connection.
func startUpstream(t *testing.T, fn func(net.Conn)) (host, port string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				fn(c)
			}()
		}
	}()
	h, p, _ := net.SplitHostPort(l.Addr().String())
	return h, p
}

// connectVia opens a CONNECT tunnel through the proxy and returns the client connection after the "200".
func connectVia(t *testing.T, proxy, target string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	io.WriteString(c, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\n\r\n")
	buf := make([]byte, 0, 256)
	one := make([]byte, 1)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	for !bytes.HasSuffix(buf, []byte("\r\n\r\n")) {
		if _, err := c.Read(one); err != nil {
			t.Fatalf("no response to CONNECT: %v (got %q)", err, buf)
		}
		buf = append(buf, one[0])
	}
	if !strings.HasPrefix(string(buf), "HTTP/1.1 200") {
		t.Fatalf("CONNECT was not accepted: %q", buf)
	}
	c.SetReadDeadline(time.Time{})
	return c
}

func rawResponse(t *testing.T, proxy, request string) string {
	t.Helper()
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, request)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	b, _ := io.ReadAll(c)
	return string(b)
}

func helloRecord(t *testing.T, host string) []byte {
	t.Helper()
	msg, err := helloForSNI(host)
	if err != nil {
		t.Fatal(err)
	}
	return append([]byte{0x16, 0x03, 0x01, byte(len(msg) >> 8), byte(len(msg))}, msg...)
}

// ---------- pure functions ----------

func TestFragment(t *testing.T) {
	rec := helloRecord(t, "example.com")
	payload := rec[5:]
	for _, split := range []int{-5, 0, 1, 50, len(payload) - 1, len(payload), len(payload) + 10} {
		parts := fragment(rec, split)
		wantTwo := split > 0 && split < len(payload)
		if wantTwo != (len(parts) == 2) {
			t.Fatalf("split %d: got %d parts", split, len(parts))
		}
		var joined []byte
		for _, p := range parts {
			if p[0] != 0x16 || p[1] != rec[1] || p[2] != rec[2] {
				t.Fatalf("split %d: bad record header % x", split, p[:5])
			}
			if int(p[3])<<8|int(p[4]) != len(p)-5 {
				t.Fatalf("split %d: record length field does not match", split)
			}
			joined = append(joined, p[5:]...)
		}
		if !bytes.Equal(joined, payload) {
			t.Fatalf("split %d: payload changed", split)
		}
	}
	if got := fragment([]byte{1, 2}, 1); len(got) != 1 {
		t.Fatal("a record shorter than its header must be returned unchanged")
	}
}

func TestHelloForSNI(t *testing.T) {
	long := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 61)
	if len(long) != 253 {
		t.Fatalf("test setup: %d", len(long))
	}
	for _, h := range []string{"example.com", "a.b.c.example.org", long} {
		m, err := helloForSNI(h)
		if err != nil {
			t.Fatalf("%s: %v", h, err)
		}
		if m[0] != 1 || int(m[1])<<16|int(m[2])<<8|int(m[3]) != len(m)-4 {
			t.Fatalf("%s: bad handshake length", h)
		}
		// walk the extensions and confirm they end exactly at the end of the message
		p := 38
		p += 1 + int(m[p])
		p += 2 + (int(m[p])<<8 | int(m[p+1]))
		p += 1 + int(m[p])
		end := p + 2 + (int(m[p])<<8 | int(m[p+1]))
		p += 2
		found := false
		for p < end {
			typ := int(m[p])<<8 | int(m[p+1])
			l := int(m[p+2])<<8 | int(m[p+3])
			if typ == 0 && string(m[p+9:p+4+l]) == h {
				found = true
			}
			p += 4 + l
		}
		if p != end || end != len(m) || !found {
			t.Fatalf("%s: extensions malformed (p=%d end=%d len=%d found=%v)", h, p, end, len(m), found)
		}
	}
	if _, err := helloForSNI(strings.Repeat("a", 254)); err == nil {
		t.Fatal("a 254-character name must be rejected")
	}
	if _, err := helloForSNI(""); err == nil {
		t.Fatal("an empty name must be rejected")
	}
}

func TestNormalizeHost(t *testing.T) {
	ok := map[string]string{
		"example.com":                  "example.com",
		"  Example.COM  ":              "example.com",
		"https://example.com/":         "example.com",
		"https://example.com/x?y=1#z":  "example.com",
		"example.com:443":              "example.com",
		"example.com:8443/path":        "example.com",
		"user:pw@Example.com:443/p":    "example.com",
		"example.com.":                 "example.com",
		"http://sub.example.co.uk:80/": "sub.example.co.uk",
	}
	for in, want := range ok {
		got, err := normalizeHost(in)
		if err != nil || got != want {
			t.Errorf("normalizeHost(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", "1.2.3.4", "[::1]:443", "https://10.0.0.1/", "exa mple.com", "host:abc:def", strings.Repeat("a", 254)} {
		if got, err := normalizeHost(in); err == nil {
			t.Errorf("normalizeHost(%q) = %q; want an error", in, got)
		}
	}
}

func TestVerdict(t *testing.T) {
	mk := func(kv ...any) tallyResult {
		r := tallyResult{counts: map[string]int{}}
		for i := 0; i < len(kv); i += 2 {
			r.order = append(r.order, kv[i].(string))
			r.counts[kv[i].(string)] = kv[i+1].(int)
		}
		return r
	}
	cases := []struct {
		name         string
		direct, frag tallyResult
		wantOK       bool
		wantStart    string
	}{
		{"filter present and defeated", mk("RESET", 5), mk("reply", 5), true, "PASS"},
		{"intermittent reset", mk("RESET", 2, "reply", 3), mk("reply", 5), true, "PASS"},
		{"no filter", mk("reply", 5), mk("reply", 5), true, "no filtering"},
		{"alerts count as replies", mk("reply(tls-alert)", 5), mk("reply(tls-alert)", 5), true, "no filtering"},
		{"unreachable host must FAIL", mk("dial-error", 5), mk("dial-error", 5), false, "FAIL - could not reach"},
		{"write errors must FAIL", mk("write-error", 5), mk("reply", 5), false, "FAIL - could not reach"},
		{"split does not help", mk("RESET", 5), mk("RESET", 5), false, "FAIL - splitting"},
		{"server closes silently", mk("closed", 5), mk("closed", 5), false, "FAIL - splitting"},
		{"empty results", mk(), mk(), false, "FAIL - splitting"},
	}
	for _, c := range cases {
		msg, ok := verdict(c.direct, c.frag)
		if ok != c.wantOK || !strings.HasPrefix(msg, c.wantStart) {
			t.Errorf("%s: got ok=%v %q", c.name, ok, msg)
		}
	}
}

func TestIsReset(t *testing.T) {
	for _, m := range []string{"read tcp: connection reset by peer", "wsarecv: An existing connection was forcibly closed by the remote host.",
		"software caused connection abort: aborted", "write: broken pipe"} {
		if !isReset(errors.New(m)) {
			t.Errorf("%q should count as a reset", m)
		}
	}
	for _, m := range []string{"i/o timeout", "use of closed network connection", "EOF"} {
		if isReset(errors.New(m)) {
			t.Errorf("%q must not count as a reset", m)
		}
	}
	if isReset(nil) {
		t.Error("nil is not a reset")
	}
}

func TestCheckListenAddr(t *testing.T) {
	for _, a := range []string{"127.0.0.1:8899", "localhost:1", "LOCALHOST:1", "[::1]:1", "127.0.0.2:5"} {
		if err := checkListenAddr(a); err != nil {
			t.Errorf("%s should be allowed: %v", a, err)
		}
	}
	for _, a := range []string{"0.0.0.0:8899", "192.168.1.5:1", "", ":8899", "example.com:1", "8899", "[::]:1"} {
		if err := checkListenAddr(a); err == nil {
			t.Errorf("%q must be refused", a)
		}
	}
}

func TestClipAndHuman(t *testing.T) {
	if got := clip("a\r\nb\x00c", 100); got != "a??b?c" {
		t.Errorf("clip control characters: %q", got)
	}
	if got := clip(strings.Repeat("x", 50), 10); got != "xxxxxxxxxx..." {
		t.Errorf("clip length: %q", got)
	}
	if human(5) != "5B" || human(2048) != "2.0KB" || human(3<<20) != "3.0MB" {
		t.Error("human sizes")
	}
}

func TestExitCodeOf(t *testing.T) {
	if exitCodeOf(nil) != 0 {
		t.Fatal("nil must be 0")
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "HS_HELPER_EXIT=7")
	if got := exitCodeOf(cmd.Run()); got != 7 {
		t.Fatalf("exit code 7 was reported as %d", got)
	}
	if exitCodeOf(errors.New("could not start")) != 1 {
		t.Fatal("a non-exit error must be 1")
	}
}

func TestIsRunning(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Skip("no executable path")
	}
	if !isRunning(self) {
		t.Errorf("the running test program %s was not detected", self)
	}
	if isRunning(filepath.Join(t.TempDir(), "definitely_not_running_xyz")) {
		t.Error("a program that is not running was reported as running")
	}
}

func TestResolveProgram(t *testing.T) {
	dir := t.TempDir()
	prog := "tool"
	file := filepath.Join(dir, prog)
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(file, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	// absolute path (extension optional on Windows)
	got, err := resolveProgram(filepath.Join(dir, prog))
	if err != nil || !strings.EqualFold(got, file) {
		t.Fatalf("absolute path: %q, %v", got, err)
	}
	// bare name found on PATH
	t.Setenv("PATH", dir)
	got, err = resolveProgram(prog)
	if err != nil || !strings.EqualFold(got, file) {
		t.Fatalf("bare name on PATH: %q, %v", got, err)
	}
	// a folder is refused with a clear message, and a missing program with another
	sub := filepath.Join(dir, "somefolder")
	os.Mkdir(sub, 0o755)
	if _, err := resolveProgram(sub); err == nil || !strings.Contains(err.Error(), "is a folder") {
		t.Fatalf("folder: %v", err)
	}
	if _, err := resolveProgram(filepath.Join(dir, "missing")); err == nil || !strings.Contains(err.Error(), "cannot find") {
		t.Fatalf("missing: %v", err)
	}
	// a folder with the same base name must not hide the real program (extension omitted)
	if runtime.GOOS == "windows" {
		os.Mkdir(filepath.Join(dir, "samename"), 0o755)
		os.WriteFile(filepath.Join(dir, "samename.exe"), []byte("x"), 0o755)
		got, err = resolveProgram(filepath.Join(dir, "samename"))
		if err != nil || !strings.EqualFold(got, filepath.Join(dir, "samename.exe")) {
			t.Fatalf("folder next to program: %q, %v", got, err)
		}
	}
	// A bare name is only looked up on PATH (like a shell). If one sits in the current folder, the
	// error says how to run it, and the explicit ./name form works (extension optional on Windows).
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	t.Setenv("PATH", filepath.Join(dir, "nowhere"))
	if _, err := resolveProgram(prog); err == nil || !strings.Contains(err.Error(), "current folder") {
		t.Fatalf("bare name in the current folder: %v", err)
	}
	got, err = resolveProgram("." + string(filepath.Separator) + prog)
	if err != nil || !strings.EqualFold(filepath.Base(got), filepath.Base(file)) {
		t.Fatalf("explicit ./name in the current folder: %q, %v", got, err)
	}
}

func TestConfirmLaunch(t *testing.T) {
	ask := func(input string, yes, running bool) (bool, string) {
		var out bytes.Buffer
		ok := confirmLaunch(strings.NewReader(input), &out, "/x/app", "127.0.0.1:8899", []string{"--a"}, yes, running)
		return ok, out.String()
	}
	for _, in := range []string{"y\n", "Y\n", "yes\n", " YES \n"} {
		if ok, _ := ask(in, false, false); !ok {
			t.Errorf("%q should continue", in)
		}
	}
	for _, in := range []string{"", "\n", "n\n", "no\n", "maybe\n"} {
		if ok, _ := ask(in, false, false); ok {
			t.Errorf("%q must cancel", in)
		}
	}
	ok, out := ask("", true, false)
	if !ok || !strings.Contains(out, "-y given") || !strings.Contains(out, "--proxy-server=http://127.0.0.1:8899 --a") {
		t.Errorf("-y: ok=%v out=%q", ok, out)
	}
	if ok, out := ask("y\n", true, true); ok || !strings.Contains(out, "-y does not override") {
		t.Errorf("-y must not override the already-running check: ok=%v", ok)
	}
	if ok, _ := ask("y\n", false, true); !ok {
		t.Error("an explicit y may start a program that seems to be running")
	}
	if ok, _ := ask("\n", false, true); ok {
		t.Error("Enter must cancel when the program seems to be running")
	}
}

// ---------- proxy behaviour ----------

func TestSplitIsDeliveredAsTwoRecords(t *testing.T) {
	rec := helloRecord(t, "example.com")
	got := make(chan []byte, 1)
	host, port := startUpstream(t, func(c net.Conn) {
		var all []byte
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		buf := make([]byte, 4096)
		for len(all) < len(rec)+5+100 {
			n, err := c.Read(buf)
			all = append(all, buf[:n]...)
			if err != nil {
				break
			}
		}
		got <- all
		c.Write([]byte{0x16, 0x03, 0x03, 0, 1, 2}) // a fake reply so the tunnel is "ok"
	})
	s, proxy, log := startProxy(t, func(s *server) { s.port = port })
	_ = s
	c := connectVia(t, proxy, net.JoinHostPort(host, port))
	c.Write(rec)
	time.Sleep(50 * time.Millisecond)
	c.Write(bytes.Repeat([]byte{'z'}, 100)) // application data after the hello
	data := <-got
	if len(data) != len(rec)+5+100 {
		t.Fatalf("upstream got %d bytes, want %d", len(data), len(rec)+5+100)
	}
	l1 := int(data[3])<<8 | int(data[4])
	if l1 != 50 || data[0] != 0x16 {
		t.Fatalf("first record: type %x length %d (want a handshake record of 50 bytes)", data[0], l1)
	}
	second := data[5+l1:]
	l2 := int(second[3])<<8 | int(second[4])
	if second[0] != 0x16 || l1+l2 != len(rec)-5 {
		t.Fatalf("second record: type %x length %d", second[0], l2)
	}
	joined := append(append([]byte{}, data[5:5+l1]...), second[5:5+l2]...)
	if !bytes.Equal(joined, rec[5:]) {
		t.Fatal("the handshake bytes were altered")
	}
	if !bytes.Equal(data[5+l1+5+l2:], bytes.Repeat([]byte{'z'}, 100)) {
		t.Fatal("bytes after the hello were altered")
	}
	c.Close()
	// log: result ok, and up= counts the hello (both records) plus the 100 later bytes
	want := "up=" + human(int64(len(rec)+5+100))
	waitFor(t, "the tunnel log line", 3*time.Second, func() bool { return strings.Contains(log.String(), "CONNECT") })
	line := log.String()
	if !strings.Contains(line, "  ok  ") || !strings.Contains(line, want) || !strings.Contains(line, "split@50") {
		t.Fatalf("log line wrong (want ok, %s, split@50): %q", want, line)
	}
}

func TestRequestLineIsCapped(t *testing.T) {
	_, proxy, log := startProxy(t, nil)
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, "CONNECT ")
	chunk := bytes.Repeat([]byte{'a'}, 4096)
	c.SetWriteDeadline(time.Now().Add(3 * time.Second))
	for i := 0; i < 64; i++ { // 256 KB with no newline; the proxy must stop reading at 16 KB
		if _, err := c.Write(chunk); err != nil {
			break
		}
	}
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	b, _ := io.ReadAll(c)
	if !strings.Contains(string(b), "431") {
		t.Fatalf("expected a 431 answer, got %q", b)
	}
	waitFor(t, "the refusal in the log", 2*time.Second, func() bool { return strings.Contains(log.String(), "request-too-large") })
}

func TestRefusalsAreAnsweredAndLogged(t *testing.T) {
	_, proxy, log := startProxy(t, nil)
	cases := []struct{ req, status, logged string }{
		{"GET http://example.com/ HTTP/1.1\r\nHost: example.com\r\n\r\n", "405", "only CONNECT"},
		{"CONNECT example.com:80 HTTP/1.1\r\nHost: example.com:80\r\n\r\n", "403", "only port 443"},
		{"CONNECT :443 HTTP/1.1\r\nHost: :443\r\n\r\n", "400", "empty host"},
		{"CONNECT example.com HTTP/1.1\r\nHost: example.com\r\n\r\n", "400", "host:port"},
		{"garbage\r\n\r\n", "400", "bad-request"},
	}
	for _, c := range cases {
		r := rawResponse(t, proxy, c.req)
		if !strings.Contains(r, " "+c.status+" ") {
			t.Errorf("%q: want status %s, got %q", strings.Split(c.req, "\r\n")[0], c.status, r)
		}
		waitFor(t, "log for "+c.logged, 2*time.Second, func() bool { return strings.Contains(log.String(), c.logged) })
	}
	// a silent connect-and-close probe is not a request and writes nothing
	before := log.String()
	pc, _ := net.Dial("tcp", proxy)
	pc.Close()
	time.Sleep(150 * time.Millisecond)
	if log.String() != before {
		t.Error("an empty connection should not produce a log line")
	}
}

func TestShortNonTLSPayloadIsRelayedPromptly(t *testing.T) {
	got := make(chan string, 1)
	host, port := startUpstream(t, func(c net.Conn) {
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		b := make([]byte, 16)
		n, _ := c.Read(b)
		got <- string(b[:n])
	})
	_, proxy, log := startProxy(t, func(s *server) { s.port = port })
	c := connectVia(t, proxy, net.JoinHostPort(host, port))
	c.Write([]byte("hi")) // fewer than 5 bytes, not TLS
	select {
	case v := <-got:
		if v != "hi" {
			t.Fatalf("upstream got %q", v)
		}
	case <-time.After(2 * time.Second): // sniff wait is 300ms in tests; the old code waited 30 s and dropped the bytes
		t.Fatal("a short non-TLS payload was not relayed within the sniff window")
	}
	c.Close()
	waitFor(t, "log", 3*time.Second, func() bool { return strings.Contains(log.String(), "up=2B") })
}

func TestClientLeavingAfter200IsLogged(t *testing.T) {
	host, port := startUpstream(t, func(c net.Conn) { io.Copy(io.Discard, c) })
	_, proxy, log := startProxy(t, func(s *server) { s.port = port })
	c := connectVia(t, proxy, net.JoinHostPort(host, port))
	c.Close()
	waitFor(t, "a log line for a tunnel that never carried data", 3*time.Second, func() bool {
		l := log.String()
		return strings.Contains(l, "CONNECT") && (strings.Contains(l, "closed-no-data") || strings.Contains(l, "client-closed"))
	})
}

func TestUpstreamResetIsLoggedAndTornDownQuickly(t *testing.T) {
	rec := helloRecord(t, "example.com")
	host, port := startUpstream(t, func(c net.Conn) {
		b := make([]byte, 5)
		io.ReadFull(c, b) // read part of the first fragment, then reset the connection
		if tc, ok := c.(*net.TCPConn); ok {
			tc.SetLinger(0)
		}
		c.Close()
	})
	_, proxy, log := startProxy(t, func(s *server) { s.port = port; s.delay = 100 * time.Millisecond })
	start := time.Now()
	c := connectVia(t, proxy, net.JoinHostPort(host, port))
	c.Write(rec)
	waitFor(t, "RESET-from-server in the log", 5*time.Second, func() bool { return strings.Contains(log.String(), "RESET-from-server") })
	if time.Since(start) > 4*time.Second {
		t.Fatalf("the reset took %s to be reported (it used to linger for 30 s)", time.Since(start))
	}
	l := log.String()
	if !strings.Contains(l, "up=") || !strings.Contains(l, "s  up=") {
		t.Fatalf("the reset line must carry duration and byte counts: %q", l)
	}
	// the client side must be closed too, not left hanging
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("expected the client connection to be closed")
	}
}

type tempErr struct{}

func (tempErr) Error() string   { return "too many open files (simulated)" }
func (tempErr) Temporary() bool { return true }

type fakeListener struct {
	mu    sync.Mutex
	first bool
	ch    chan net.Conn
}

func (f *fakeListener) Accept() (net.Conn, error) {
	f.mu.Lock()
	if !f.first {
		f.first = true
		f.mu.Unlock()
		return nil, tempErr{}
	}
	f.mu.Unlock()
	c, ok := <-f.ch
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}
func (f *fakeListener) Close() error   { return nil }
func (f *fakeListener) Addr() net.Addr { return &net.TCPAddr{} }

func TestAcceptLoopSurvivesTemporaryErrors(t *testing.T) {
	log := &safeBuffer{}
	s := newServer(50, 0, log)
	fl := &fakeListener{ch: make(chan net.Conn, 1)}
	done := make(chan error, 1)
	go func() { done <- s.serve(fl) }()
	client, server := net.Pipe()
	fl.ch <- server
	io.WriteString(client, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
	client.SetReadDeadline(time.Now().Add(3 * time.Second))
	b, _ := io.ReadAll(client)
	if !strings.Contains(string(b), "405") {
		t.Fatalf("the connection after the temporary error was not served: %q", b)
	}
	if !strings.Contains(log.String(), "accept error (retrying") {
		t.Fatalf("the temporary error was not logged: %q", log.String())
	}
	close(fl.ch)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v after the listener closed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("serve did not stop when the listener closed")
	}
}

func TestTunnelLimit(t *testing.T) {
	_, proxy, log := startProxy(t, func(s *server) { s.sem = make(chan struct{}, 1) })
	hold, err := net.Dial("tcp", proxy) // occupies the only slot (it never sends a request)
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Close()
	time.Sleep(100 * time.Millisecond)
	r := rawResponse(t, proxy, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	if !strings.Contains(r, " 503 ") {
		t.Fatalf("the second connection should be refused with 503, got %q", r)
	}
	if !strings.Contains(log.String(), "too many open tunnels") {
		t.Fatalf("refusal not logged: %q", log.String())
	}
}

func TestShutdownLogsOpenTunnels(t *testing.T) {
	host, port := startUpstream(t, func(c net.Conn) { io.Copy(io.Discard, c) })
	s, proxy, log := startProxy(t, func(s *server) { s.port = port })
	c := connectVia(t, proxy, net.JoinHostPort(host, port))
	c.Write([]byte("hi"))
	time.Sleep(500 * time.Millisecond) // past the sniff window: the tunnel is now relaying
	s.shutdown(2 * time.Second)
	if !strings.Contains(log.String(), "shutdown") {
		t.Fatalf("an open tunnel must log itself when HelloSplit stops: %q", log.String())
	}
}
