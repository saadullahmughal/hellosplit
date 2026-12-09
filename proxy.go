package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	maxRequestHead = 16 << 10    // largest CONNECT request we will read
	maxHelloRecord = 16384 + 256 // largest TLS record we will buffer and split
)

type server struct {
	split      int           // bytes of handshake payload in the first fragment (0 = no fragmenting)
	delay      time.Duration // pause between fragments so they leave as separate packets
	dialTO     time.Duration
	port       string        // the only port CONNECT may target
	sniffTO    time.Duration // how long to wait for the client's first bytes after "200"
	relayGrace time.Duration // how long one direction may linger after the other has ended
	sem        chan struct{} // limits concurrent tunnels

	logMu  sync.Mutex
	logOut io.Writer

	wg      sync.WaitGroup // in-flight tunnels, so the log is complete when we exit
	actMu   sync.Mutex
	active  map[net.Conn]struct{}
	closing atomic.Bool
	refused atomic.Int64
}

func newServer(split int, delay time.Duration, out io.Writer) *server {
	return &server{
		split:      split,
		delay:      delay,
		dialTO:     10 * time.Second,
		port:       "443",
		sniffTO:    3 * time.Second,
		relayGrace: 60 * time.Second,
		sem:        make(chan struct{}, 1024),
		logOut:     out,
		active:     map[net.Conn]struct{}{},
	}
}

func (s *server) logf(format string, a ...any) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	fmt.Fprintf(s.logOut, "%s  %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, a...))
}

func writeStatus(c net.Conn, code int, msg string) {
	c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nConnection: close\r\nContent-Length: 0\r\nX-Proxy-Note: %s\r\n\r\n", code, http.StatusText(code), msg)
}

// refuse answers with a status line and then closes politely: it half-closes, then reads and discards
// whatever the client is still sending for a moment. Closing with unread data would make the OS reset the
// connection, and the client would never see the answer.
func refuse(c net.Conn, code int, msg string, linger time.Duration) {
	writeStatus(c, code, msg)
	closeWrite(c)
	c.SetReadDeadline(time.Now().Add(linger))
	io.Copy(io.Discard, io.LimitReader(c, 1<<20))
}

// clip makes untrusted text safe and short for the log.
func clip(s string, n int) string {
	var b strings.Builder
	for i, r := range s {
		if i >= n {
			b.WriteString("...")
			break
		}
		if r < 32 || r == 127 {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// counter records the first byte and total bytes written through it.
type counter struct {
	w     io.Writer
	n     int64
	first byte
	got   bool
}

func (c *counter) Write(p []byte) (int, error) {
	if !c.got && len(p) > 0 {
		c.first, c.got = p[0], true
	}
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// softWriter never reports errors, so a broken console cannot stop the log file from being written.
type softWriter struct{ w io.Writer }

func (s softWriter) Write(p []byte) (int, error) {
	s.w.Write(p)
	return len(p), nil
}

func human(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1fMB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1fKB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%dB", n)
}

func closeWrite(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		tc.CloseWrite()
	} else {
		c.Close()
	}
}

// isReset reports whether err looks like the other side reset or aborted the connection.
func isReset(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.EPIPE) {
		return true
	}
	m := strings.ToLower(err.Error())
	for _, k := range []string{"reset", "forcibly closed", "aborted", "broken pipe"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}

// fragment splits one TLS handshake record into two valid records.
func fragment(rec []byte, split int) [][]byte {
	if len(rec) < 5 {
		return [][]byte{rec}
	}
	payload := rec[5:]
	if split <= 0 || split >= len(payload) {
		return [][]byte{rec}
	}
	mk := func(p []byte) []byte {
		out := make([]byte, 0, 5+len(p))
		out = append(out, rec[0], rec[1], rec[2], byte(len(p)>>8), byte(len(p)))
		return append(out, p...)
	}
	return [][]byte{mk(payload[:split]), mk(payload[split:])}
}

func (s *server) track(c net.Conn) {
	s.actMu.Lock()
	s.active[c] = struct{}{}
	s.actMu.Unlock()
}

func (s *server) untrack(c net.Conn) {
	s.actMu.Lock()
	delete(s.active, c)
	s.actMu.Unlock()
}

// handle serves one client connection. Every tunnel ends with exactly one log line;
// refused or malformed requests are logged too (silent connect-and-close probes are not).
func (s *server) handle(c net.Conn) {
	s.track(c)
	defer s.untrack(c)
	defer c.Close()
	start := time.Now()

	cr := &countReader{r: c}
	lr := &io.LimitedReader{R: cr, N: maxRequestHead} // a hostile "request line" cannot use unbounded memory
	br := bufio.NewReader(lr)
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	req, err := http.ReadRequest(br)
	if err != nil {
		if cr.n > 0 {
			code, note := 400, "bad-request"
			if lr.N <= 0 {
				code, note = 431, "request-too-large"
			}
			s.logf("refused  %s (%d bytes read)", note, cr.n)
			refuse(c, code, note, time.Second)
		}
		return
	}
	lr.N = math.MaxInt64

	if req.Method != http.MethodConnect {
		s.logf("refused  %s request (only CONNECT is supported)", clip(req.Method, 16))
		refuse(c, 405, "only-CONNECT-supported", time.Second)
		return
	}
	target := req.URL.Host
	if target == "" {
		target = req.Host
	}
	host, port, err := net.SplitHostPort(target)
	switch {
	case err != nil:
		s.logf("refused  CONNECT %s (target must be host:port)", clip(target, 80))
		refuse(c, 400, "bad-target-use-host-colon-port", time.Second)
		return
	case host == "":
		s.logf("refused  CONNECT %s (empty host name)", clip(target, 80))
		refuse(c, 400, "empty-host", time.Second)
		return
	case port != s.port:
		s.logf("refused  CONNECT %s (only port %s is allowed)", clip(target, 80), s.port)
		refuse(c, 403, "only-port-"+s.port+"-allowed", time.Second)
		return
	}
	up, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), s.dialTO)
	if err != nil {
		s.logf("CONNECT %s:%s  dial-failed  %s", clip(host, 100), port, clip(err.Error(), 120))
		refuse(c, 502, "upstream-dial-failed", 200*time.Millisecond)
		return
	}
	defer up.Close()

	res, note := "closed-no-data", "hello=-  split=none"
	upc := &countWriter{w: up}
	down := &counter{w: c}
	defer func() {
		s.logf("CONNECT %s:%s  %s  %s  %.2fs  up=%s down=%s", clip(host, 100), port, note, res,
			time.Since(start).Seconds(), human(upc.n), human(down.n))
	}()

	c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		res = "client-closed"
		return
	}
	c.SetWriteDeadline(time.Time{})

	// First client bytes: if it is a TLS ClientHello record, send it in two pieces.
	// Anything else (non-TLS, short, or slow) is simply relayed as it is, after a short wait.
	c.SetReadDeadline(time.Now().Add(s.sniffTO))
	hdr, _ := br.Peek(6)
	if len(hdr) == 6 && hdr[0] == 0x16 && hdr[1] == 0x03 && hdr[5] == 0x01 {
		l := int(hdr[3])<<8 | int(hdr[4])
		if l >= 4 && l <= maxHelloRecord {
			c.SetReadDeadline(time.Now().Add(10 * time.Second))
			rec := make([]byte, 5+l)
			if n, err := io.ReadFull(br, rec); err != nil {
				upc.Write(rec[:n])
				res = "client-closed"
				return
			}
			parts := fragment(rec, s.split)
			if len(parts) == 2 {
				note = fmt.Sprintf("hello=%dB  split@%d", l, s.split)
			} else {
				note = fmt.Sprintf("hello=%dB  split=none", l)
			}
			for i, p := range parts {
				if _, err := upc.Write(p); err != nil {
					res = "write-failed"
					if isReset(err) {
						res = "RESET-from-server"
					}
					return
				}
				if i < len(parts)-1 && s.delay > 0 {
					time.Sleep(s.delay)
				}
			}
		}
	}
	c.SetReadDeadline(time.Time{})

	// Relay the rest of the tunnel untouched. If either side errors (for example a reset),
	// both sockets are closed at once so nothing lingers.
	var upErr, downErr error
	done := make(chan struct{}, 2)
	go func() {
		_, upErr = io.Copy(upc, br)
		if upErr != nil {
			c.Close()
			up.Close()
		} else {
			closeWrite(up)
		}
		done <- struct{}{}
	}()
	go func() {
		_, downErr = io.Copy(down, up)
		if downErr != nil {
			c.Close()
			up.Close()
		} else {
			closeWrite(c)
		}
		done <- struct{}{}
	}()
	<-done
	select {
	case <-done:
	case <-time.After(s.relayGrace):
		c.Close()
		up.Close()
		<-done
	}

	switch {
	case down.got && down.first == 0x16:
		res = "ok"
	case down.got && down.first == 0x15:
		res = "tls-alert"
	case down.got:
		res = "ok-nontls"
	case downErr != nil && isReset(downErr):
		res = "RESET-from-server"
	case s.closing.Load():
		res = "shutdown"
	case upErr != nil:
		res = "client-closed"
	}
}

// serve accepts connections until the listener is closed. Temporary accept errors
// (for example running out of file handles) are retried with a growing pause.
func (s *server) serve(l net.Listener) error {
	var backoff time.Duration
	for {
		c, err := l.Accept()
		if err != nil {
			if s.closing.Load() || errors.Is(err, net.ErrClosed) {
				return nil
			}
			var te interface{ Temporary() bool }
			var ne net.Error
			if (errors.As(err, &te) && te.Temporary()) || (errors.As(err, &ne) && ne.Timeout()) {
				if backoff == 0 {
					backoff = 5 * time.Millisecond
				} else {
					backoff *= 2
				}
				if backoff > time.Second {
					backoff = time.Second
				}
				s.logf("accept error (retrying in %s): %s", backoff, clip(err.Error(), 120))
				time.Sleep(backoff)
				continue
			}
			return err
		}
		backoff = 0
		select {
		case s.sem <- struct{}{}:
		default:
			if n := s.refused.Add(1); n%100 == 1 {
				s.logf("refused  too many open tunnels (limit %d, %d refused so far)", cap(s.sem), n)
			}
			go func() {
				defer c.Close()
				refuse(c, 503, "too-many-connections", 200*time.Millisecond)
			}()
			continue
		}
		s.wg.Add(1)
		go func() {
			defer func() {
				<-s.sem
				s.wg.Done()
			}()
			s.handle(c)
		}()
	}
}

// drain waits up to d for in-flight tunnels to finish (and write their log line).
func (s *server) drain(d time.Duration) {
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// shutdown closes any tunnels that are still open so each one writes its log line, then waits briefly.
func (s *server) shutdown(grace time.Duration) {
	s.closing.Store(true)
	s.actMu.Lock()
	for c := range s.active {
		c.Close()
	}
	s.actMu.Unlock()
	s.drain(grace)
}
