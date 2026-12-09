package main

import (
	"bytes"
	"crypto/tls"
	_ "embed" // enables the //go:embed line below
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// helloTemplate is a browser-style TLS ClientHello (the handshake message itself, without the 5-byte
// record header) used only by -test. It was captured from a real Chromium handshake and the server name
// was replaced with the placeholder "example.com"; it holds a random value and key shares, nothing secret.
// helloForSNI rewrites the server name at run time. The compiler copies the file into the program at build
// time, so the finished program does not need it at run time.
//
//go:embed clienthello.bin
var helloTemplate []byte

// normalizeHost reduces what a user typed (a name, host:port, or a URL) to a plain host name.
func normalizeHost(in string) (string, error) {
	s := strings.TrimSpace(in)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if strings.HasPrefix(s, "[") {
		if h, _, err := net.SplitHostPort(s); err == nil {
			s = h
		} else {
			s = strings.Trim(s, "[]")
		}
	} else if strings.Count(s, ":") == 1 {
		h, _, err := net.SplitHostPort(s)
		if err != nil {
			return "", fmt.Errorf("%q is not a valid host:port", in)
		}
		s = h
	}
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	switch {
	case s == "":
		return "", fmt.Errorf("no host name given")
	case strings.Contains(s, ":") && net.ParseIP(s) == nil:
		return "", fmt.Errorf("%q is not a valid host name", in)
	case len(s) > 253:
		return "", fmt.Errorf("host name is longer than 253 characters")
	case strings.ContainsAny(s, " \t\r\n"):
		return "", fmt.Errorf("%q contains spaces", in)
	case net.ParseIP(s) != nil:
		return "", fmt.Errorf("give a host name, not an IP address (the test needs a name to send in the handshake)")
	}
	return s, nil
}

// helloForSNI builds a browser-style ClientHello for the given server name from
// the embedded template (see helloTemplate above), rewriting only the SNI field.
func helloForSNI(sni string) ([]byte, error) {
	if sni == "" || len(sni) > 253 {
		return nil, fmt.Errorf("server name must be 1 to 253 characters")
	}
	b := helloTemplate // read-only: everything below copies out of it
	if len(b) < 50 || b[0] != 0x01 {
		return nil, fmt.Errorf("embedded template is corrupt")
	}
	bad := fmt.Errorf("embedded template is malformed")
	p := 38
	if p >= len(b) {
		return nil, bad
	}
	p += 1 + int(b[p]) // session id
	if p+2 > len(b) {
		return nil, bad
	}
	p += 2 + (int(b[p])<<8 | int(b[p+1])) // cipher suites
	if p >= len(b) {
		return nil, bad
	}
	p += 1 + int(b[p]) // compression methods
	if p+2 > len(b) {
		return nil, bad
	}
	extLenPos := p
	extLen := int(b[p])<<8 | int(b[p+1])
	p += 2
	end := p + extLen
	if end > len(b) {
		return nil, bad
	}
	var exts bytes.Buffer
	for p < end {
		if p+4 > end {
			return nil, bad
		}
		t := int(b[p])<<8 | int(b[p+1])
		l := int(b[p+2])<<8 | int(b[p+3])
		if p+4+l > end {
			return nil, bad
		}
		body := b[p+4 : p+4+l]
		p += 4 + l
		if t == 0 {
			n := len(sni)
			body = append([]byte{byte((n + 3) >> 8), byte(n + 3), 0, byte(n >> 8), byte(n)}, sni...)
		}
		exts.Write([]byte{byte(t >> 8), byte(t), byte(len(body) >> 8), byte(len(body))})
		exts.Write(body)
	}
	out := append([]byte{}, b[:extLenPos]...)
	out = append(out, byte(exts.Len()>>8), byte(exts.Len()))
	out = append(out, exts.Bytes()...)
	out = append(out, b[end:]...)
	hl := len(out) - 4
	out[1], out[2], out[3] = byte(hl>>16), byte(hl>>8), byte(hl)
	return out, nil
}

// sendChunks connects to addr, writes the chunks (with a pause between them) and classifies the first reply.
func sendChunks(addr string, chunks [][]byte, delay time.Duration) string {
	c, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return "dial-error"
	}
	defer c.Close()
	for i, ch := range chunks {
		if _, err := c.Write(ch); err != nil {
			if isReset(err) {
				return "RESET"
			}
			return "write-error"
		}
		if i < len(chunks)-1 {
			time.Sleep(delay)
		}
	}
	c.SetReadDeadline(time.Now().Add(8 * time.Second))
	b := make([]byte, 5)
	n, err := c.Read(b)
	if n > 0 && b[0] == 0x16 {
		return "reply"
	}
	if n > 0 && b[0] == 0x15 {
		return "reply(tls-alert)"
	}
	if err != nil && isReset(err) {
		return "RESET"
	}
	return "closed"
}

type tallyResult struct {
	counts map[string]int
	order  []string
}

func tally(f func() string, tries int) tallyResult {
	t := tallyResult{counts: map[string]int{}}
	for i := 0; i < tries; i++ {
		r := f()
		if t.counts[r] == 0 {
			t.order = append(t.order, r)
		}
		t.counts[r]++
	}
	return t
}

func (t tallyResult) String() string {
	var parts []string
	for _, k := range t.order {
		parts = append(parts, fmt.Sprintf("%s x%d", k, t.counts[k]))
	}
	return strings.Join(parts, ", ")
}

func (t tallyResult) has(k string) bool { return t.counts[k] > 0 }

func (t tallyResult) onlyReplies() bool {
	if len(t.counts) == 0 {
		return false
	}
	for k := range t.counts {
		if k != "reply" && k != "reply(tls-alert)" {
			return false
		}
	}
	return true
}

// verdict turns the two probe results into a message and a pass/fail.
func verdict(direct, frag tallyResult) (string, bool) {
	connErr := func(t tallyResult) bool { return t.has("dial-error") || t.has("write-error") }
	switch {
	case connErr(direct) || connErr(frag):
		return "FAIL - could not reach the host (see the errors above). Check the name, your connection, or a firewall.", false
	case direct.has("RESET") && frag.onlyReplies():
		return "PASS - this network resets the normal handshake and the proxy gets past it.", true
	case direct.onlyReplies() && frag.onlyReplies():
		return "no filtering detected for this host right now (nothing to work around); proxy works.", true
	default:
		return "FAIL - splitting did not give clean replies here (try -split / -delay, or use a VPN).", false
	}
}

// selftest returns 0 on success, 1 on failure, 2 if the host argument is unusable.
func (s *server) selftest(rawHost string) int {
	host, err := normalizeHost(rawHost)
	if err != nil {
		fmt.Println("cannot test that host:", err)
		return 2
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("cannot listen:", err)
		return 1
	}
	defer l.Close()
	go s.serve(l)
	proxyURL, _ := url.Parse("http://" + l.Addr().String())
	fails := 0

	fmt.Printf("%s %s self-test against %s (port 443)\n", appName, version, host)
	fmt.Println("1) Normal HTTPS request through the proxy (any HTTP reply is a pass)")
	hc := &http.Client{
		Timeout:   25 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL), TLSClientConfig: &tls.Config{}},
	}
	resp, err := hc.Get("https://" + host + "/")
	if err != nil {
		fmt.Printf("   FAIL  %v\n", err)
		fails++
	} else {
		resp.Body.Close()
		fmt.Printf("   PASS  HTTP %d\n", resp.StatusCode)
	}

	fmt.Println("2) Does this network reset a browser-style handshake to this host?")
	msg, err := helloForSNI(host)
	if err != nil {
		fmt.Println("   FAIL ", err)
		return 1
	}
	addr := net.JoinHostPort(host, "443")
	rec := append([]byte{0x16, 0x03, 0x01, byte(len(msg) >> 8), byte(len(msg))}, msg...)
	direct := tally(func() string { return sendChunks(addr, [][]byte{rec}, 0) }, 5)
	frag := tally(func() string { return sendChunks(addr, fragment(rec, s.split), s.delay) }, 5)
	fmt.Printf("   one chunk (what browsers send)      -> %s\n", direct)
	fmt.Printf("   split in two (what the proxy sends) -> %s\n", frag)
	msgText, ok := verdict(direct, frag)
	fmt.Println("   RESULT:", msgText)
	if !ok {
		fails++
	}
	if fails == 0 {
		return 0
	}
	return 1
}
