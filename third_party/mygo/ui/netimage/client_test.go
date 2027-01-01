package netimage

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDefaultClientRefusesLoopback(t *testing.T) {
	data := picture(t, 8, 8)
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(data)
	}))
	defer s.Close()

	m := newCache()
	m.dir = t.TempDir()
	m.once.Do(func() {})
	t.Cleanup(func() { idle(t, m) })

	// Default client (m.client == nil) refuses loopback without touching the server.
	if _, err := m.fetch(s.URL + "/pic.png"); err == nil {
		t.Fatal("default client fetched loopback URL")
	}
	if hits.Load() != 0 {
		t.Fatalf("loopback server received %d requests, want 0", hits.Load())
	}

	// Also refuse localhost with the same port.
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	localhostURL := "http://localhost:" + u.Port() + "/pic.png"
	if _, err := m.fetch(localhostURL); err == nil {
		t.Fatal("default client fetched localhost URL")
	}
	if hits.Load() != 0 {
		t.Fatalf("loopback server received %d requests via localhost, want 0", hits.Load())
	}

	// Explicit client opts in to loopback.
	m.mu.Lock()
	m.client = s.Client()
	m.mu.Unlock()
	if _, err := m.fetch(s.URL + "/pic.png"); err != nil {
		t.Fatalf("custom client failed on loopback: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("custom client hits = %d, want 1", hits.Load())
	}

	// Resetting to nil restores the safe default.
	m.mu.Lock()
	m.client = nil
	m.mu.Unlock()
	if _, err := m.fetch(s.URL + "/pic2.png"); err == nil {
		t.Fatal("resetting client to nil did not restore loopback refusal")
	}
	if hits.Load() != 1 {
		t.Fatalf("server received extra requests after reset: %d", hits.Load())
	}
}

func TestDefaultClientRefusesIPv6Loopback(t *testing.T) {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	var hits atomic.Int32
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(picture(t, 4, 4))
	}))
	s.Listener = ln
	s.Start()
	defer s.Close()

	m := newCache()
	m.dir = t.TempDir()
	m.once.Do(func() {})
	if _, err := m.fetch(s.URL + "/pic.png"); err == nil {
		t.Fatalf("default client fetched IPv6 loopback %s", s.URL)
	}
	if hits.Load() != 0 {
		t.Fatalf("IPv6 loopback server received %d requests, want 0", hits.Load())
	}
}

func TestValidateURL(t *testing.T) {
	refused := []string{
		"",
		"file:///etc/passwd",
		"ftp://example.com/pic.png",
		"data:image/png;base64,AA==",
		"javascript:alert(1)",
		"//example.com/pic.png",
		"http:///no-host.png",
		"http://localhost/pic.png",
		"http://LOCALHOST./pic.png",
		"http://api.localhost/pic.png",
		"http://127.0.0.1/pic.png",
		"http://127.255.255.254/pic.png",
		"http://[::1]/pic.png",
		"http://[::ffff:127.0.0.1]/pic.png",
		"http://[::ffff:7f00:1]/pic.png",
		"http://[::ffff:0:127.0.0.1]/pic.png",
		"http://[::127.0.0.1]/pic.png",
		"http://169.254.169.254/latest/meta-data/",
		"http://[fe80::1]/pic.png",
		"http://[fe80::1%25en0]/pic.png",
		"http://10.0.0.1/pic.png",
		"http://172.16.0.1/pic.png",
		"http://192.168.1.1/pic.png",
		"http://100.64.0.1/pic.png",
		"http://100.100.100.200/latest/meta-data/",
		"http://0.0.0.0/pic.png",
		"http://0.0.0.1/pic.png",
		"http://[::]/pic.png",
		"http://[fc00::1]/pic.png",
		"http://[fd12:3456::1]/pic.png",
		"http://224.0.0.1/pic.png",
		"http://[ff02::1]/pic.png",
		"http://240.0.0.1/pic.png",
		"http://255.255.255.255/pic.png",
		"http://[64:ff9b::127.0.0.1]/pic.png",
		"http://[64:ff9b::169.254.169.254]/pic.png",
		"http://[64:ff9b::10.0.0.1]/pic.png",
		"http://[64:ff9b:1::93.184.216.34]/pic.png",
		"http://[100::1]/pic.png",
		"http://2130706433/pic.png",
		"http://0x7f000001/pic.png",
		"http://0177.0.0.1/pic.png",
		"http://127.1/pic.png",
	}
	for _, raw := range refused {
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		if err := validateURL(u); err == nil {
			t.Errorf("validateURL(%q) = nil, want error", raw)
		}
	}

	allowed := []string{
		"https://example.com/pic.png",
		"http://example.com/pic.png",
		"HTTPS://CDN.EXAMPLE.COM/pic.png",
		"https://123.example.com/pic.png",
		"https://93.184.216.34/pic.png",
		"https://[2606:2800:220:1:248:1893:25c8:1946]/pic.png",
		"https://[::ffff:93.184.216.34]/pic.png",
		"https://[64:ff9b::93.184.216.34]/pic.png",
		"https://198.18.0.1/pic.png", // FakeIP range used by TUN proxies
	}
	for _, raw := range allowed {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", raw, err)
		}
		if err := validateURL(u); err != nil {
			t.Errorf("validateURL(%q) = %v, want nil", raw, err)
		}
	}
}

func TestCheckRedirect(t *testing.T) {
	mustReq := func(raw string) *http.Request {
		r, err := http.NewRequest("GET", raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	// Allowed redirects.
	if err := checkRedirect(mustReq("https://cdn.example.com/b.png"), []*http.Request{mustReq("https://example.com/a.png")}); err != nil {
		t.Errorf("public https->https redirect refused: %v", err)
	}
	if err := checkRedirect(mustReq("https://cdn.example.com/b.png"), []*http.Request{mustReq("http://example.com/a.png")}); err != nil {
		t.Errorf("public http->https upgrade refused: %v", err)
	}

	// Refused redirects.
	bad := []struct {
		name string
		from string
		to   string
	}{
		{"https to http downgrade", "https://example.com/a.png", "http://example.com/b.png"},
		{"to loopback IP", "https://example.com/a.png", "http://127.0.0.1/b.png"},
		{"to localhost", "https://example.com/a.png", "https://localhost/b.png"},
		{"to metadata", "https://example.com/a.png", "http://169.254.169.254/latest/meta-data"},
		{"to private IP", "https://example.com/a.png", "https://10.0.0.1/b.png"},
		{"to file scheme", "https://example.com/a.png", "file:///etc/passwd"},
	}
	for _, tc := range bad {
		if err := checkRedirect(mustReq(tc.to), []*http.Request{mustReq(tc.from)}); err == nil {
			t.Errorf("%s: checkRedirect allowed %s -> %s", tc.name, tc.from, tc.to)
		}
	}

	// Redirect cap.
	via := make([]*http.Request, 10)
	for i := range via {
		via[i] = mustReq("https://example.com/a.png")
	}
	if err := checkRedirect(mustReq("https://example.com/b.png"), via); err == nil {
		t.Error("checkRedirect allowed 11th redirect")
	}
}

func TestCheckPublicAddrBlocksDial(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var accepted atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			c.Close()
		}
	}()

	d := &net.Dialer{Timeout: 5 * time.Second, Control: checkPublicAddr}
	conn, err := d.DialContext(context.Background(), "tcp", ln.Addr().String())
	if err == nil {
		conn.Close()
		t.Fatal("dialer with checkPublicAddr connected to loopback")
	}
	if !strings.Contains(err.Error(), "non-public") {
		t.Errorf("unexpected dial error: %v", err)
	}
	if accepted.Load() != 0 {
		t.Fatalf("loopback listener accepted %d connections, want 0", accepted.Load())
	}
}

func TestDefaultClientWorksWithLocalProxy(t *testing.T) {
	data := picture(t, 8, 8)
	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		if r.URL.Path == "/redir-loopback" {
			http.Redirect(w, r, "http://127.0.0.1:9/secret", http.StatusFound)
			return
		}
		if r.URL.Path == "/redir-downgrade" {
			http.Redirect(w, r, "http://example.com/pic.png", http.StatusFound)
			return
		}
		w.Write(data)
	}))
	defer proxySrv.Close()

	proxyURL, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := newDefaultClient(func(*http.Request) (*url.URL, error) { return proxyURL, nil })

	// Public URL succeeds through the local proxy on 127.0.0.1.
	res, err := c.Get("http://example.com/pic.png")
	if err != nil {
		t.Fatalf("public request via local proxy failed: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || proxyHits.Load() != 1 {
		t.Fatalf("status=%d proxyHits=%d", res.StatusCode, proxyHits.Load())
	}

	// Non-public targets are still blocked before contacting the proxy.
	for _, bad := range []string{
		"http://127.0.0.1:8080/secret",
		"http://localhost:8080/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://0x7f000001/secret",
		"file:///etc/passwd",
	} {
		if res, err := c.Get(bad); err == nil {
			res.Body.Close()
			t.Errorf("request to %q succeeded through proxy", bad)
		}
	}
	if proxyHits.Load() != 1 {
		t.Fatalf("proxy received %d requests for blocked targets, want 1 total", proxyHits.Load())
	}

	// A redirect from a public host to loopback is refused before the second hop.
	if res, err := c.Get("http://example.com/redir-loopback"); err == nil {
		res.Body.Close()
		t.Fatal("redirect to loopback succeeded")
	}
	if proxyHits.Load() != 2 {
		t.Fatalf("proxyHits = %d, want 2 (only the initial hop)", proxyHits.Load())
	}
}

func TestCustomClientRefusesNonHTTPScheme(t *testing.T) {
	m, _ := testCache(t)
	for _, bad := range []string{"file:///etc/passwd", "data:image/png;base64,AA==", "ftp://example.com/a.png"} {
		if _, err := m.fetch(bad); err == nil {
			t.Errorf("custom client accepted %q", bad)
		}
	}
}

func TestDefaultClientTransportDialer(t *testing.T) {
	c := newDefaultClient(nil)
	st, ok := c.Transport.(*safeTransport)
	if !ok {
		t.Fatalf("Transport = %T, want *safeTransport", c.Transport)
	}
	if runtime.GOOS == "js" {
		// Go's net/http/roundtrip_js.go bypasses the browser Fetch API
		// whenever any dial hook is set on http.Transport.
		for name, tr := range map[string]*http.Transport{"direct": st.direct, "via": st.via} {
			if tr.Dial != nil || tr.DialContext != nil || tr.DialTLS != nil || tr.DialTLSContext != nil {
				t.Errorf("%s transport sets a dial hook on js/wasm, which disables Fetch", name)
			}
		}
		return
	}
	if st.direct.DialContext == nil {
		t.Fatal("direct transport has nil DialContext on non-js platform")
	}
}

type closeTrackBody struct {
	io.Reader
	closed bool
}

func (b *closeTrackBody) Close() error {
	b.closed = true
	return nil
}

func TestCheckBrowserRedirect(t *testing.T) {
	mustReq := func(raw string) *http.Request {
		r, err := http.NewRequest("GET", raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	// No redirect (same URL pointer as original request).
	orig := mustReq("https://example.com/a.png")
	body := &closeTrackBody{Reader: strings.NewReader("ok")}
	if err := checkBrowserRedirect(orig, &http.Response{Request: orig, Body: body}); err != nil {
		t.Errorf("unredirected response failed: %v", err)
	}
	if body.closed {
		t.Error("unredirected response body was closed")
	}

	// Allowed public redirect.
	body = &closeTrackBody{Reader: strings.NewReader("ok")}
	if err := checkBrowserRedirect(orig, &http.Response{Request: mustReq("https://cdn.example.com/b.png"), Body: body}); err != nil {
		t.Errorf("public redirect failed: %v", err)
	}
	if body.closed {
		t.Error("allowed redirect body was closed")
	}

	// Refused redirects close the body.
	for _, target := range []string{
		"http://example.com/b.png",
		"http://127.0.0.1/secret.png",
		"https://localhost/secret.png",
		"https://10.0.0.1/secret.png",
	} {
		body := &closeTrackBody{Reader: strings.NewReader("secret")}
		if err := checkBrowserRedirect(orig, &http.Response{Request: mustReq(target), Body: body}); err == nil {
			t.Errorf("checkBrowserRedirect allowed redirect to %s", target)
		}
		if !body.closed {
			t.Errorf("checkBrowserRedirect did not close body on refused redirect to %s", target)
		}
	}
}
