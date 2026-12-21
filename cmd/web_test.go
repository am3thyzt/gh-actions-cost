package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/config"
	"github.com/am3thyzt/gh-actions-cost/internal/github"
	"github.com/am3thyzt/gh-actions-cost/internal/tui"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
	"github.com/am3thyzt/gh-actions-cost/internal/web"
)

// freePort returns a loopback port that was free a moment ago.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := web.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func portOf(t *testing.T, rawURL string) int {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatalf("dashboard URL %q", rawURL)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// released reports whether the port can be bound again.
func released(t *testing.T, port int) {
	t.Helper()
	ln, err := web.Listen(port)
	if err != nil {
		t.Errorf("port %d was not released: %v", port, err)
		return
	}
	ln.Close()
}

// get reads a dashboard path as the page would and decodes the JSON body.
func get(t *testing.T, base, path string, v any) int {
	t.Helper()
	res, err := http.Get(strings.TrimSuffix(base, "/") + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if v != nil && res.StatusCode == http.StatusOK {
		must(t, json.Unmarshal(b, v))
	}
	return res.StatusCode
}

type reportBody struct {
	Month  string `json:"month"`
	Budget struct {
		State  string       `json:"state"`
		Target *json.Number `json:"target"`
	} `json:"budget"`
}

func dashboardLine(t *testing.T, out string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if u, ok := strings.CutPrefix(line, "Dashboard: "); ok {
			return u
		}
	}
	t.Fatalf("no dashboard URL in %q", out)
	return ""
}

func TestWebServesUntilInterrupted(t *testing.T) {
	h := newHarness(t)
	h.notTTY = true // --web alone needs no terminal
	must(t, (config.Store{Path: h.configPath}).Update(func(s *config.Settings) error {
		must(t, s.SetLang("ja"))
		return s.SetBudget(config.Account{Host: "github.com", UserID: 4242}, usage.NewDecimal(25))
	}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h.ctx = ctx
	var boot struct {
		Lang       string `json:"lang"`
		Month      string `json:"month"`
		BillingURL string `json:"billingUrl"`
	}
	var rep reportBody
	h.onOpen = func(u string) {
		// The browser opens while the server runs.
		if code := get(t, u, "/api/bootstrap", &boot); code != http.StatusOK {
			t.Errorf("bootstrap = %d", code)
		}
		if code := get(t, u, "/api/report", &rep); code != http.StatusOK {
			t.Errorf("report = %d", code)
		}
		cancel() // Ctrl+C
	}

	if code := h.run("--web", "-m", "2026-05"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, h.stderr.String())
	}
	u := dashboardLine(t, h.stdout.String())
	if len(h.opened) != 1 || h.opened[0] != u || h.tui != nil {
		t.Errorf("opened %v, tui %v", h.opened, h.tui != nil)
	}
	if !strings.Contains(h.stderr.String(), "Ctrl+C") {
		t.Errorf("stderr = %q", h.stderr.String())
	}
	if boot.Lang != "ja" || boot.Month != "2026-05" || boot.BillingURL != "https://github.com/settings/billing/usage" {
		t.Errorf("bootstrap = %+v", boot)
	}
	if rep.Month != "2026-05" || rep.Budget.State != "under" || rep.Budget.Target == nil || rep.Budget.Target.String() != "25" {
		t.Errorf("report = %+v", rep)
	}
	released(t, portOf(t, u))
}

func TestWebNoOpenPrintsTheURL(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.ctx = ctx
	if code := h.run("--web", "--no-open"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, h.stderr.String())
	}
	u := dashboardLine(t, h.stdout.String())
	if len(h.opened) != 0 {
		t.Errorf("opened %v with --no-open", h.opened)
	}
	released(t, portOf(t, u))
	h.noFile()
}

func TestWebWithTUIShareOneServerAndSnapshot(t *testing.T) {
	h := newHarness(t)
	var inside bool
	var port int
	h.inTUI = func(cfg tui.Config) {
		inside = true
		// --web opened the browser before the TUI started.
		if len(h.opened) != 1 {
			t.Fatalf("opened %v before the TUI", h.opened)
		}
		u := h.opened[0]
		port = portOf(t, u)
		// o reuses the running server.
		again, err := cfg.StartDashboard()
		if err != nil || again != u {
			t.Errorf("o = %q, %v; want %q", again, err, u)
		}
		// Both views read the month through one client; local view
		// switches in the page or the TUI make no refresh.
		if _, err := cfg.Load(context.Background(), cfg.Period, false); err != nil {
			t.Fatal(err)
		}
		var rep reportBody
		for range 2 {
			if code := get(t, u, "/api/report?month=2026-06", &rep); code != http.StatusOK || rep.Month != "2026-06" {
				t.Errorf("report = %d %+v", code, rep)
			}
		}
		get(t, u, "/api/bootstrap", nil)
		get(t, u, "/api/i18n/en", nil)
		get(t, u, "/assets/app.js", nil)
	}
	if code := h.run("--tui", "--web"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, h.stderr.String())
	}
	if !inside {
		t.Fatal("the TUI did not start")
	}
	if h.clients != 1 {
		t.Errorf("clients = %d, want one shared client", h.clients)
	}
	june := usage.Period{Year: 2026, Month: 6}
	if len(h.client.periods) != 3 {
		t.Errorf("reads = %v, want the TUI's and two page reads", h.client.periods)
	}
	for i, p := range h.client.periods {
		if p != june || h.client.refresh[i] {
			t.Errorf("read %d = %v refresh %v", i, p, h.client.refresh[i])
		}
	}
	released(t, port)
}

func TestTUIStartsTheDashboardOnFirstO(t *testing.T) {
	h := newHarness(t)
	port := freePort(t)
	h.inTUI = func(cfg tui.Config) {
		// The default TUI opens no port.
		released(t, port)
		if len(h.opened) != 0 {
			t.Errorf("opened %v before o", h.opened)
		}
		u, err := cfg.StartDashboard()
		if err != nil || portOf(t, u) != port {
			t.Fatalf("o = %q, %v", u, err)
		}
		if again, err := cfg.StartDashboard(); err != nil || again != u {
			t.Errorf("second o = %q, %v", again, err)
		}
		if code := get(t, u, "/api/report", nil); code != http.StatusOK {
			t.Errorf("report = %d", code)
		}
		// The TUI opens the browser itself, after releasing the terminal.
		if cfg.OpenDashboard == nil {
			t.Fatal("no browser opener")
		}
		must(t, cfg.OpenDashboard(u, io.Discard, io.Discard))
		if len(h.opened) != 1 || h.opened[0] != u {
			t.Errorf("opened %v", h.opened)
		}
	}
	if code := h.run("--port", strconv.Itoa(port)); code != exitOK {
		t.Fatalf("exit = %d: %s", code, h.stderr.String())
	}
	// Quitting the TUI shuts the server down.
	released(t, port)
	if strings.Contains(h.stdout.String(), "Dashboard:") {
		t.Errorf("the TUI printed over the screen: %q", h.stdout.String())
	}
}

func TestDashboardSettingsAndFlags(t *testing.T) {
	saved, explicit := freePort(t), freePort(t)
	h := newHarness(t)
	must(t, (config.Store{Path: h.configPath}).Update(func(s *config.Settings) error {
		s.SetNoOpen(true)
		return s.SetPort(saved)
	}))
	var got string
	var opener bool
	h.inTUI = func(cfg tui.Config) {
		u, err := cfg.StartDashboard()
		must(t, err)
		got, opener = u, cfg.OpenDashboard != nil
	}

	// Saved port and no-open apply.
	must(t, errorIf(h.run() != exitOK, h.stderr.String()))
	if portOf(t, got) != saved || opener {
		t.Errorf("saved: url %s, opener %v", got, opener)
	}
	// Flags override them for one run, including --port 0 and
	// --no-open=false.
	must(t, errorIf(h.run("--port", strconv.Itoa(explicit), "--no-open=false") != exitOK, h.stderr.String()))
	if portOf(t, got) != explicit || !opener {
		t.Errorf("explicit: url %s, opener %v", got, opener)
	}
	must(t, errorIf(h.run("--port", "0") != exitOK, h.stderr.String()))
	if p := portOf(t, got); p == saved || p == 0 {
		t.Errorf("--port 0 used port %d", p)
	}

	// --web honors the saved no-open too.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.ctx = ctx
	h.opened = nil
	must(t, errorIf(h.run("--web") != exitOK, h.stderr.String()))
	if len(h.opened) != 0 || portOf(t, dashboardLine(t, h.stdout.String())) != saved {
		t.Errorf("--web opened %v, stdout %q", h.opened, h.stdout.String())
	}
}

func TestDashboardPortConflict(t *testing.T) {
	busy, err := web.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := strconv.Itoa(busy.Addr().(*net.TCPAddr).Port)

	h := newHarness(t)
	h.notTTY = true
	if code := h.run("--web", "--port", port); code != exitError {
		t.Errorf("exit = %d", code)
	}
	if !strings.Contains(h.stderr.String(), "127.0.0.1:"+port) || !strings.Contains(h.stderr.String(), "--port") || len(h.opened) != 0 || strings.Contains(h.stdout.String(), "Dashboard:") {
		t.Errorf("stderr = %q, stdout = %q, opened %v", h.stderr.String(), h.stdout.String(), h.opened)
	}

	// From the TUI, o reports the conflict and never picks another port.
	h = newHarness(t)
	h.inTUI = func(cfg tui.Config) {
		var pe *web.PortError
		if _, err := cfg.StartDashboard(); !errors.As(err, &pe) {
			t.Errorf("o on a busy port = %v", err)
		}
	}
	must(t, errorIf(h.run("--port", port) != exitOK, h.stderr.String()))
}

func TestWebStartsNothingOnBadInput(t *testing.T) {
	h := newHarness(t)
	h.notTTY = true
	// The TUI half still needs a terminal; the server never starts.
	if code := h.run("--tui", "--web"); code != exitError || !strings.Contains(h.stderr.String(), "interactive terminal") || len(h.opened) != 0 || h.clients != 0 {
		t.Errorf("exit = %d, stderr = %q", code, h.stderr.String())
	}
	h = newHarness(t)
	must(t, os.MkdirAll(filepath.Dir(h.configPath), 0o700))
	must(t, os.WriteFile(h.configPath, []byte("{"), 0o600))
	if code := h.run("--web"); code != exitError || h.clients != 0 || strings.Contains(h.stdout.String(), "Dashboard:") {
		t.Errorf("invalid settings: exit = %d, stdout = %q", code, h.stdout.String())
	}
	for _, args := range [][]string{{"--web", "--port", "65536"}, {"--web", "--format", "json"}, {"--web", "--month", "2026-07"}} {
		h := newHarness(t)
		if code := h.run(args...); code != exitUsage || h.clients != 0 {
			t.Errorf("%v exit = %d", args, code)
		}
	}
}

// stoppedDashboard starts and then reports that it stopped on its own.
type stoppedDashboard struct {
	done   chan struct{}
	closed bool
}

func (d *stoppedDashboard) Start() (string, error)      { return "http://127.0.0.1:9/", nil }
func (d *stoppedDashboard) Done() <-chan struct{}       { return d.done }
func (d *stoppedDashboard) Err() error                  { return errors.New("listener broke") }
func (d *stoppedDashboard) Close(context.Context) error { d.closed = true; return nil }

func TestWebStopsWaitingWhenTheServerDies(t *testing.T) {
	h := newHarness(t)
	h.notTTY = true
	d := &stoppedDashboard{done: make(chan struct{})}
	close(d.done)
	code := run(context.Background(), []string{"--web", "--no-open"}, env{
		stdout:       &h.stdout,
		stderr:       &h.stderr,
		now:          func() time.Time { return testNow },
		configPath:   func() (string, error) { return h.configPath, nil },
		newClient:    func() (usageClient, error) { return h.client, nil },
		terminal:     func() bool { return false },
		newDashboard: func(web.Config, int) dashboard { return d },
	})
	if code != exitError || !strings.Contains(h.stderr.String(), "the dashboard stopped: listener broke") || !d.closed {
		t.Errorf("exit = %d, stderr = %q, closed = %v", code, h.stderr.String(), d.closed)
	}
}

func TestWebLoadError(t *testing.T) {
	for code, cause := range map[string]error{
		"auth":          &github.AuthError{Host: "github.com"},
		"access":        &github.AccessError{Status: 403},
		"missing_scope": &github.AccessError{Status: 404, MissingScope: "user"},
		"rate_limited":  &github.AccessError{Status: 403, RateLimited: true, MissingScope: "user"},
	} {
		err := fmt.Errorf("read: %w", cause)
		got, ok := webLoadError(err).(*web.LoadError)
		if !ok || got.Code != code || got.Message != err.Error() {
			t.Errorf("%s: got %#v", code, got)
		}
	}
	for _, err := range []error{nil, context.DeadlineExceeded, errors.New("offline")} {
		if webLoadError(err) != err {
			t.Errorf("unexpected conversion of %v", err)
		}
	}
}
