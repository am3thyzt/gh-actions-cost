package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// All repositories, accounts and amounts below are fictional.

var testNow = time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC)

var june = usage.Period{Year: 2026, Month: time.June}

// loader is a fake report reader that records its calls.
type loader struct {
	mu    sync.Mutex
	calls []loadCall
	data  func(p usage.Period) (Data, error)
	block chan struct{} // when set, Load waits for it or for ctx
	seen  chan error    // receives ctx.Err() after a blocked Load returns
}

type loadCall struct {
	period  usage.Period
	refresh bool
}

func (l *loader) Load(ctx context.Context, p usage.Period, refresh bool) (Data, error) {
	l.mu.Lock()
	l.calls = append(l.calls, loadCall{p, refresh})
	l.mu.Unlock()
	if l.block != nil {
		select {
		case <-l.block:
		case <-ctx.Done():
			l.seen <- ctx.Err()
			return Data{}, ctx.Err()
		}
	}
	return l.data(p)
}

func (l *loader) Calls() []loadCall {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]loadCall(nil), l.calls...)
}

func newLoader(t *testing.T) *loader {
	t.Helper()
	return &loader{data: func(usage.Period) (Data, error) {
		return Data{}, errors.New("this test reads no report")
	}}
}

func testConfig(l *loader) Config {
	return Config{
		Lang:       "ja",
		Period:     june,
		Now:        func() time.Time { return testNow },
		Load:       l.Load,
		BillingURL: "https://github.com/settings/billing/usage",
	}
}

// start serves cfg on a free loopback port and stops it after the test.
func start(t *testing.T, cfg Config) *Server {
	t.Helper()
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Serve(cfg, ln)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})
	return s
}

type request struct {
	method, path string
	host         string // defaults to the server's own address
	header       map[string]string
}

func do(t *testing.T, s *Server, r request) (*http.Response, []byte) {
	t.Helper()
	if r.method == "" {
		r.method = http.MethodGet
	}
	req, err := http.NewRequest(r.method, s.URL()+strings.TrimPrefix(r.path, "/"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.host != "" {
		req.Host = r.host
	}
	for k, v := range r.header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, b
}

func errorCode(t *testing.T, b []byte) string {
	t.Helper()
	var e errorResponse
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatalf("not an error response: %s", b)
	}
	return e.Error.Code
}

func TestListenBindsLoopbackOnly(t *testing.T) {
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().(*net.TCPAddr)
	if !addr.IP.Equal(net.ParseIP("127.0.0.1")) || addr.Port == 0 {
		t.Errorf("Listen(0) = %v", addr)
	}
	for _, port := range []int{-1, 65536} {
		if _, err := Listen(port); err == nil {
			t.Errorf("Listen(%d) succeeded", port)
		}
	}
}

func TestListenHonorsAnExplicitPort(t *testing.T) {
	port := freePort(t)
	ln, err := Listen(port)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if got := ln.Addr().(*net.TCPAddr).Port; got != port {
		t.Errorf("port = %d, want %d", got, port)
	}
}

func TestListenReportsAConflictWithoutAnotherPort(t *testing.T) {
	busy, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port

	ln, err := Listen(port)
	if err == nil {
		ln.Close()
		t.Fatalf("Listen(%d) on a busy port succeeded on %v", port, ln.Addr())
	}
	var pe *PortError
	if !errors.As(err, &pe) || pe.Port != port {
		t.Fatalf("err = %v, want *PortError for %d", err, port)
	}
	msg := err.Error()
	if !strings.Contains(msg, "127.0.0.1:"+strconv.Itoa(port)) || !strings.Contains(msg, "--port") {
		t.Errorf("message = %q", msg)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

type fakeListener struct {
	net.Listener
	addr net.Addr
}

func (f fakeListener) Addr() net.Addr { return f.addr }

func TestServeRefusesOtherAddresses(t *testing.T) {
	l := newLoader(t)
	for _, addr := range []net.Addr{
		&net.TCPAddr{IP: net.IPv4zero, Port: 8080},
		&net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 8080},
		&net.TCPAddr{IP: net.IPv6loopback, Port: 8080},
		&net.UnixAddr{Name: "/tmp/socket", Net: "unix"},
	} {
		if _, err := Serve(testConfig(l), fakeListener{addr: addr}); err == nil {
			t.Errorf("Serve on %v succeeded", addr)
		}
	}
	if _, err := Serve(Config{}, fakeListener{addr: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1}}); err == nil {
		t.Error("Serve without a loader succeeded")
	}
}

func TestServesTheEmbeddedPage(t *testing.T) {
	l := newLoader(t)
	s := start(t, testConfig(l))
	if !regexp.MustCompile(`^http://127\.0\.0\.1:[0-9]+/$`).MatchString(s.URL()) {
		t.Errorf("URL = %q", s.URL())
	}

	res, body := do(t, s, request{path: "/"})
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("GET / = %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(body), `src="/assets/app.js"`) {
		t.Errorf("page does not load the local script: %s", body)
	}
	for k, want := range map[string]string{
		"Content-Security-Policy":      "default-src 'none'",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "no-referrer",
		"Cache-Control":                "no-store",
		"Cross-Origin-Resource-Policy": "same-origin",
	} {
		if got := res.Header.Get(k); !strings.Contains(got, want) {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}

	for path, ctype := range map[string]string{"/assets/app.js": "javascript", "/assets/app.css": "text/css"} {
		res, _ := do(t, s, request{path: path})
		if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Type"), ctype) {
			t.Errorf("GET %s = %d %s", path, res.StatusCode, res.Header.Get("Content-Type"))
		}
	}
	for _, path := range []string{"/missing", "/assets/", "/assets/missing.js", "/index.html/extra", "/api/unknown"} {
		if res, _ := do(t, s, request{path: path}); res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, res.StatusCode)
		}
	}
	if len(l.Calls()) != 0 {
		t.Errorf("serving the page read GitHub %d times", len(l.Calls()))
	}
}

func TestAssetsAreLocal(t *testing.T) {
	// No CDN, external font, network address or inline script: everything
	// ships in the binary and the CSP allows only same-origin files.
	external := regexp.MustCompile(`(?i)(https?:)?//[a-z0-9.-]+\.[a-z]{2,}|@import|<script>|\son[a-z]+=|javascript:`)
	err := fs.WalkDir(assets, "assets", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(assets, path)
		if err != nil {
			return err
		}
		// The SVG namespace is an identifier that is never fetched.
		b = bytes.ReplaceAll(b, []byte(`"http://www.w3.org/2000/svg"`), nil)
		if m := external.Find(b); m != nil {
			t.Errorf("%s refers to %q", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRejectsOtherHosts(t *testing.T) {
	l := newLoader(t)
	s := start(t, testConfig(l))
	port := strconv.Itoa(s.Port())
	for _, host := range []string{
		"attacker.example:" + port, // DNS rebinding
		"attacker.example",
		"127.0.0.1",
		"127.0.0.1:1",
		"127.0.0.2:" + port,
		"[::1]:" + port,
		"0.0.0.0:" + port,
	} {
		for _, path := range []string{"/", "/api/bootstrap", "/assets/app.js"} {
			res, body := do(t, s, request{path: path, host: host})
			if res.StatusCode != http.StatusMisdirectedRequest || errorCode(t, body) != "invalid_host" {
				t.Errorf("Host %q %s = %d %s", host, path, res.StatusCode, body)
			}
		}
	}
	for _, host := range []string{"127.0.0.1:" + port, "localhost:" + port, "LOCALHOST:" + port} {
		if res, _ := do(t, s, request{path: "/", host: host}); res.StatusCode != http.StatusOK {
			t.Errorf("Host %q = %d", host, res.StatusCode)
		}
	}
	if len(l.Calls()) != 0 {
		t.Errorf("rejected requests read GitHub %d times", len(l.Calls()))
	}
}

func TestRejectsCrossOriginRequests(t *testing.T) {
	l := newLoader(t)
	s := start(t, testConfig(l))
	self := strings.TrimSuffix(s.URL(), "/")
	for name, h := range map[string]map[string]string{
		"foreign origin":  {"Origin": "https://attacker.example"},
		"null origin":     {"Origin": "null"},
		"other port":      {"Origin": "http://127.0.0.1:1"},
		"cross-site":      {"Sec-Fetch-Site": "cross-site"},
		"same-site":       {"Sec-Fetch-Site": "same-site"},
		"forged own host": {"Origin": "https://" + strings.TrimPrefix(self, "http://")},
	} {
		for _, path := range []string{"/", "/api/bootstrap", "/api/i18n/en"} {
			res, body := do(t, s, request{path: path, header: h})
			if res.StatusCode != http.StatusForbidden || errorCode(t, body) != "cross_origin" {
				t.Errorf("%s %s = %d %s", name, path, res.StatusCode, body)
			}
		}
	}
	for name, h := range map[string]map[string]string{
		"no headers":   nil,
		"own origin":   {"Origin": self, "Sec-Fetch-Site": "same-origin"},
		"typed URL":    {"Sec-Fetch-Site": "none"},
		"as localhost": {"Origin": strings.Replace(self, "127.0.0.1", "localhost", 1)},
	} {
		if res, body := do(t, s, request{path: "/api/bootstrap", header: h}); res.StatusCode != http.StatusOK {
			t.Errorf("%s = %d %s", name, res.StatusCode, body)
		}
	}
}

func TestBootstrapAndCatalogs(t *testing.T) {
	l := newLoader(t)
	cfg := testConfig(l)
	cfg.Period = usage.Period{Year: 2026, Month: time.April}
	s := start(t, cfg)

	res, body := do(t, s, request{path: "/api/bootstrap"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap = %d", res.StatusCode)
	}
	var b bootstrapResponse
	if err := json.Unmarshal(body, &b); err != nil {
		t.Fatal(err)
	}
	if b.Lang != "ja" || b.Month != "2026-04" || b.CurrentMonth != "2026-06" || b.BillingURL != cfg.BillingURL || len(b.Langs) != 2 || b.APIVersion != APIVersion {
		t.Errorf("bootstrap = %+v", b)
	}

	files, err := i18n.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range i18n.Langs() {
		res, body := do(t, s, request{path: "/api/i18n/" + lang})
		if res.StatusCode != http.StatusOK || string(body) != string(files[lang]) {
			t.Errorf("catalog %s = %d", lang, res.StatusCode)
		}
	}
	if res, _ := do(t, s, request{path: "/api/i18n/fr"}); res.StatusCode != http.StatusNotFound {
		t.Errorf("unknown catalog = %d", res.StatusCode)
	}
	if len(l.Calls()) != 0 {
		t.Errorf("bootstrap read GitHub %d times", len(l.Calls()))
	}
}

func TestShutdownReleasesThePort(t *testing.T) {
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Serve(testConfig(newLoader(t)), ln)
	if err != nil {
		t.Fatal(err)
	}
	if res, _ := do(t, s, request{path: "/"}); res.StatusCode != http.StatusOK {
		t.Fatalf("GET / = %d", res.StatusCode)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown = %v", err)
	}
	select {
	case <-s.Done():
	default:
		t.Error("Done is open after Shutdown")
	}
	again, err := Listen(s.Port())
	if err != nil {
		t.Fatalf("port %d was not released: %v", s.Port(), err)
	}
	again.Close()
	if _, err := http.Get(s.URL()); err == nil {
		t.Error("the server still answers after Shutdown")
	}
}

func TestDashboardStartsOnceAndReuses(t *testing.T) {
	l := newLoader(t)
	port := freePort(t)
	d := NewDashboard(testConfig(l), port)
	if d.Running() {
		t.Fatal("NewDashboard opened a port")
	}
	if ln, err := Listen(port); err != nil {
		t.Fatalf("the port is taken before Start: %v", err)
	} else {
		ln.Close()
	}

	url, err := d.Start()
	if err != nil {
		t.Fatal(err)
	}
	if url != "http://127.0.0.1:"+strconv.Itoa(port)+"/" || !d.Running() {
		t.Errorf("URL = %q", url)
	}
	again, err := d.Start()
	if err != nil || again != url {
		t.Errorf("second Start = %q, %v", again, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Start(); !errors.Is(err, ErrClosed) {
		t.Errorf("Start after Close = %v", err)
	}
	ln, err := Listen(port)
	if err != nil {
		t.Fatalf("port not released: %v", err)
	}
	ln.Close()
	if err := d.Close(ctx); err != nil {
		t.Errorf("second Close = %v", err)
	}
}

func TestDashboardConflictCanBeRetried(t *testing.T) {
	busy, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	port := busy.Addr().(*net.TCPAddr).Port
	d := NewDashboard(testConfig(newLoader(t)), port)
	defer d.Close(context.Background())

	var pe *PortError
	if _, err := d.Start(); !errors.As(err, &pe) || d.Running() {
		t.Fatalf("Start on a busy port = %v, running %v", err, d.Running())
	}
	busy.Close()
	url, err := d.Start()
	if err != nil || !strings.HasSuffix(url, ":"+strconv.Itoa(port)+"/") {
		t.Errorf("retry = %q, %v", url, err)
	}
}

func TestDashboardCloseWithoutStart(t *testing.T) {
	d := NewDashboard(testConfig(newLoader(t)), 0)
	if err := d.Close(context.Background()); err != nil {
		t.Errorf("Close = %v", err)
	}
}

// On port 80 browsers omit the default port from Host and Origin.
func TestDefaultHTTPPortAcceptsHostsWithoutAPort(t *testing.T) {
	h, err := newHandler(testConfig(newLoader(t)), 80)
	if err != nil {
		t.Fatal(err)
	}
	serve := func(host string, header map[string]string) int {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/bootstrap", nil)
		req.Host = host
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, host := range []string{"127.0.0.1", "localhost", "127.0.0.1:80", "localhost:80"} {
		if code := serve(host, nil); code != http.StatusOK {
			t.Errorf("Host %q = %d", host, code)
		}
	}
	for _, origin := range []string{"http://127.0.0.1", "http://localhost", "http://127.0.0.1:80"} {
		if code := serve("127.0.0.1", map[string]string{"Origin": origin, "Sec-Fetch-Site": "same-origin"}); code != http.StatusOK {
			t.Errorf("Origin %q = %d", origin, code)
		}
	}
	for _, host := range []string{"attacker.example", "127.0.0.1:8080"} {
		if code := serve(host, nil); code != http.StatusMisdirectedRequest {
			t.Errorf("Host %q = %d, want 421", host, code)
		}
	}
	if code := serve("127.0.0.1", map[string]string{"Origin": "http://attacker.example"}); code != http.StatusForbidden {
		t.Errorf("foreign origin = %d", code)
	}

	// Other ports still need the port.
	other, err := newHandler(testConfig(newLoader(t)), 8080)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/bootstrap", nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	other.ServeHTTP(rec, req)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("port-less Host on 8080 = %d", rec.Code)
	}
}

// failingListener accepts nothing and fails at once, like a listener whose
// socket broke.
type failingListener struct{ net.Listener }

func (failingListener) Accept() (net.Conn, error) { return nil, errors.New("listener broke") }

func TestServerReportsItsOwnFailure(t *testing.T) {
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	s, err := Serve(testConfig(newLoader(t)), failingListener{ln})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not stop")
	}
	if err := s.Err(); err == nil || !strings.Contains(err.Error(), "listener broke") {
		t.Errorf("Err = %v", err)
	}
}

func TestDashboardDoneBeforeAndAfterStart(t *testing.T) {
	d := NewDashboard(testConfig(newLoader(t)), 0)
	defer d.Close(context.Background())
	if d.Done() != nil || d.Err() != nil {
		t.Error("an unstarted dashboard has a Done channel or an error")
	}
	if _, err := d.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.Done():
		t.Fatalf("Done is closed while serving: %v", d.Err())
	default:
	}
}
