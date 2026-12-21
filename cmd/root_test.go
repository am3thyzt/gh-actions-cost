package cmd

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/am3thyzt/gh-actions-cost/internal/config"
	"github.com/am3thyzt/gh-actions-cost/internal/github"
	"github.com/am3thyzt/gh-actions-cost/internal/tui"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// All accounts, repositories and amounts below are fictional.

var testNow = time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC)

type fakeClient struct {
	mu       sync.Mutex
	periods  []usage.Period
	accounts int
	source   *usage.Source
	err      error
	stale    bool
	// fetchedAt is the snapshot's read time; zero leaves it unset.
	fetchedAt time.Time
}

func (f *fakeClient) Host() string { return "github.com" }

func (f *fakeClient) Account(context.Context) (github.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accounts++
	if f.err != nil {
		return github.Account{}, f.err
	}
	return github.Account{Host: "github.com", Login: "octo-test", ID: 4242}, nil
}

func (f *fakeClient) Usage(_ context.Context, p usage.Period, _ bool) (*github.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.periods = append(f.periods, p)
	if f.err != nil {
		return nil, f.err
	}
	s := &github.Snapshot{Period: p, Source: f.source, Stale: f.stale, FetchedAt: f.fetchedAt}
	if f.stale {
		s.Err = errors.New("refresh failed")
	}
	return s, nil
}

func dec(t *testing.T, s string) usage.NullDecimal {
	t.Helper()
	d, err := usage.ParseDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return usage.NullDecimal{Decimal: d, Valid: true}
}

func sampleSource(t *testing.T) *usage.Source {
	return &usage.Source{Items: []usage.Item{
		{Date: "2026-06-01T00:00:00Z", Product: "actions", SKU: "actions_linux", UnitType: "Minutes", RepositoryName: "demo-app",
			Quantity: dec(t, "12"), GrossAmount: dec(t, "0.072"), DiscountAmount: dec(t, "0.072"), NetAmount: dec(t, "0")},
		{Date: "2026-06-02T00:00:00Z", Product: "actions", SKU: "actions_storage", UnitType: "GigabyteHours", RepositoryName: "sample-lib",
			Quantity: dec(t, "0.75"), GrossAmount: dec(t, "0.000225"), DiscountAmount: dec(t, "0"), NetAmount: dec(t, "0.000225")},
	}}
}

type harness struct {
	t          *testing.T
	client     *fakeClient
	clients    int
	configPath string
	stdout     bytes.Buffer
	stderr     bytes.Buffer
	notTTY     bool
	tui        *tui.Config // the configuration the TUI started with
	opened     []string
	openOut    []io.Writer
	now        time.Time // zero means testNow
}

func newHarness(t *testing.T) *harness {
	return &harness{
		t:          t,
		client:     &fakeClient{source: sampleSource(t)},
		configPath: filepath.Join(t.TempDir(), "gh-actions-cost", "config.json"),
	}
}

func (h *harness) run(args ...string) int {
	h.stdout.Reset()
	h.stderr.Reset()
	return run(context.Background(), args, env{
		stdout: &h.stdout,
		stderr: &h.stderr,
		now: func() time.Time {
			if !h.now.IsZero() {
				return h.now
			}
			return testNow
		},
		configPath: func() (string, error) { return h.configPath, nil },
		newClient: func() (usageClient, error) {
			h.clients++
			return h.client, nil
		},
		terminal: func() bool { return !h.notTTY },
		runTUI: func(_ context.Context, cfg tui.Config) error {
			h.tui = &cfg
			return nil
		},
		openURL: func(url string, stdout, stderr io.Writer) error {
			h.opened = append(h.opened, url)
			h.openOut = append(h.openOut, stdout, stderr)
			return nil
		},
	})
}

func (h *harness) noFile() {
	h.t.Helper()
	if _, err := os.Stat(h.configPath); !errors.Is(err, os.ErrNotExist) {
		h.t.Errorf("settings file exists: %v", err)
	}
}

func TestHelpAndVersionNeedNoAuth(t *testing.T) {
	for _, args := range [][]string{
		{"--help"}, {"-h"}, {"--version"}, {"-v"},
		{"config", "--help"}, {"config"}, {"config", "set", "--help"},
	} {
		h := newHarness(t)
		if code := h.run(args...); code != exitOK {
			t.Errorf("%v exit = %d, stderr = %s", args, code, h.stderr.String())
		}
		if h.clients != 0 {
			t.Errorf("%v created an API client", args)
		}
		h.noFile()
	}
	h := newHarness(t)
	h.run("--help")
	for _, want := range []string{"gh actions-cost", "--format", "--budget", "--month", "--no-open", "-w, --web", "-p, --port", "-l, --lang", "config"} {
		if !strings.Contains(h.stdout.String(), want) {
			t.Errorf("help lacks %q", want)
		}
	}
	h.run("--version")
	if !strings.HasPrefix(h.stdout.String(), "gh actions-cost ") {
		t.Errorf("version = %q", h.stdout.String())
	}
}

func TestInvalidInputsFailBeforeAPI(t *testing.T) {
	cases := [][]string{
		{"--port", "-1"}, {"--port", "65536"}, {"-p", "x"},
		{"--lang", "fr"}, {"-l", "EN"},
		{"--month", "2026-13"}, {"--month", "2026-6"}, {"-m", "2026-07"}, {"--month", "0000-01"}, {"--month", "June"},
		{"--budget", "-1"}, {"--budget", "$5"}, {"--budget", "1e2"}, {"--budget", "1,000"}, {"--budget", "2.555"}, {"--budget", ""},
		{"--format", "xml"}, {"-f", "JSON"},
		{"--format", "json", "--web"}, {"--format", "csv", "--tui"}, {"--format", "json", "--port", "0"},
		{"--format", "json", "--no-open"}, {"--format", "json", "--budget", "0"}, {"-f", "csv", "-w"},
		{"--format", "json", "--lang", "en"}, {"-f", "csv", "-l", "ja"},
		{"--unknown"}, {"extra"},
		{"config", "set", "lang"}, {"config", "set", "theme", "dark"}, {"config", "get"},
		{"config", "set", "lang", "fr"}, {"config", "set", "budget", "-3"}, {"config", "unset", "x"},
		{"config", "path", "x"}, {"config", "nope"},
	}
	for _, args := range cases {
		h := newHarness(t)
		if code := h.run(args...); code != exitUsage {
			t.Errorf("%v exit = %d, want %d; stderr = %s", args, code, exitUsage, h.stderr.String())
		}
		if h.clients != 0 {
			t.Errorf("%v created an API client", args)
		}
		if h.stdout.Len() != 0 {
			t.Errorf("%v wrote to stdout: %s", args, h.stdout.String())
		}
		if !strings.HasPrefix(h.stderr.String(), "error: ") {
			t.Errorf("%v stderr = %q", args, h.stderr.String())
		}
		h.noFile()
	}
}

func TestValidMonthsAndFlags(t *testing.T) {
	for _, m := range []string{"2026-06", "2026-05", "2025-12", "1999-01"} {
		h := newHarness(t)
		if code := h.run("--format", "json", "--month", m); code != exitOK {
			t.Errorf("--month %s exit = %d: %s", m, code, h.stderr.String())
		}
		if got := h.client.periods[0].String(); got != m {
			t.Errorf("requested %s, want %s", got, m)
		}
	}
}

func TestExportJSON(t *testing.T) {
	h := newHarness(t)
	// A saved budget must not affect exports.
	must(t, config.Store{Path: h.configPath}.Update(func(s *config.Settings) error {
		return s.SetBudget(config.Account{Host: "github.com", UserID: 4242}, usage.NewDecimal(25))
	}))
	if code := h.run("--format", "json"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, h.stderr.String())
	}
	if len(h.client.periods) != 1 || h.client.periods[0] != (usage.Period{Year: 2026, Month: time.June}) {
		t.Errorf("periods = %v", h.client.periods)
	}
	var doc map[string]map[string]any
	if err := json.Unmarshal(h.stdout.Bytes(), &doc); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, h.stdout.String())
	}
	if doc["meta"]["period"] != "2026-06" || doc["meta"]["status"] != "complete" {
		t.Errorf("meta = %v", doc["meta"])
	}
	if strings.Contains(strings.ToLower(h.stdout.String()), "budget") {
		t.Error("export contains a budget")
	}
	if !strings.Contains(h.stdout.String(), "0.000225") {
		t.Error("export lost precision")
	}
	if h.stderr.Len() != 0 {
		t.Errorf("stderr = %q", h.stderr.String())
	}
}

func TestExportCSVWithWarnings(t *testing.T) {
	h := newHarness(t)
	h.client.source.Gaps = []usage.Gap{{Code: "page_failed"}}
	h.client.source.Items[0].NetAmount = usage.NullDecimal{}
	if code := h.run("-f", "csv", "-m", "2026-06"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, h.stderr.String())
	}
	rows, err := csv.NewReader(&h.stdout).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if rows[0][0] != "record" || rows[1][0] != "summary" || rows[1][1] != "2026-06" {
		t.Errorf("first rows = %v", rows[:2])
	}
	stderr := h.stderr.String()
	if !strings.Contains(stderr, "warning: part of the month could not be read") || !strings.Contains(stderr, "warning: 1 rows had missing") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestExportErrors(t *testing.T) {
	h := newHarness(t)
	h.client.err = &github.AccessError{Host: "github.com", Action: "reading billing usage", Status: 404, MissingScope: "user"}
	if code := h.run("--format", "json"); code != exitError {
		t.Errorf("exit = %d", code)
	}
	if h.stdout.Len() != 0 {
		t.Errorf("stdout = %q", h.stdout.String())
	}
	if !strings.Contains(h.stderr.String(), "gh auth refresh -h github.com -s user") {
		t.Errorf("stderr = %q", h.stderr.String())
	}

	h = newHarness(t)
	h.client.stale = true
	if code := h.run("--format", "json"); code != exitError || h.stdout.Len() != 0 {
		t.Errorf("stale export exit = %d, stdout = %q", code, h.stdout.String())
	}

	h = newHarness(t)
	h.client.source = nil
	if code := h.run("--format", "csv"); code != exitError || h.stdout.Len() != 0 {
		t.Errorf("missing report exit = %d", code)
	}
}

func TestExportIgnoresInvalidSettingsFile(t *testing.T) {
	h := newHarness(t)
	must(t, os.MkdirAll(filepath.Dir(h.configPath), 0o700))
	must(t, os.WriteFile(h.configPath, []byte("{"), 0o600))
	if code := h.run("--format", "json"); code != exitOK {
		t.Errorf("exit = %d: %s", code, h.stderr.String())
	}
}

func TestWebNotAvailableYet(t *testing.T) {
	for _, args := range [][]string{
		{"--web"}, {"-w", "--tui", "-p", "9876", "--no-open"}, {"--web", "--budget", "0", "--lang", "ja"},
	} {
		h := newHarness(t)
		if code := h.run(args...); code != exitError {
			t.Errorf("%v exit = %d", args, code)
		}
		if !strings.Contains(h.stderr.String(), "web dashboard is not available yet") || h.clients != 0 || h.tui != nil {
			t.Errorf("%v stderr = %q, clients = %d", args, h.stderr.String(), h.clients)
		}
		h.noFile()
	}
}

func TestTUIStarts(t *testing.T) {
	for _, args := range [][]string{
		{}, {"--tui"}, {"--budget", "0", "--lang", "ja"}, {"-m", "2026-05"},
		// The TUI can start the dashboard later with o, so these apply too.
		{"--port", "9876"}, {"-p", "0"}, {"--tui", "--port", "9876"}, {"--no-open"}, {"--tui", "--no-open"},
	} {
		h := newHarness(t)
		if code := h.run(args...); code != exitOK {
			t.Errorf("%v exit = %d: %s", args, code, h.stderr.String())
		}
		if h.tui == nil {
			t.Fatalf("%v did not start the TUI", args)
		}
		// Starting the UI makes no request; the UI reads the month itself.
		if len(h.client.periods) != 0 || h.client.accounts != 0 {
			t.Errorf("%v: requests before the UI started", args)
		}
		h.noFile()
	}
}

func TestTUINeedsATerminal(t *testing.T) {
	h := newHarness(t)
	h.notTTY = true
	if code := h.run(); code != exitError || !strings.Contains(h.stderr.String(), "interactive terminal") || h.tui != nil || h.clients != 0 {
		t.Errorf("exit = %d, stderr = %q", code, h.stderr.String())
	}
}

func TestTUIInvalidSettingsFile(t *testing.T) {
	h := newHarness(t)
	must(t, os.MkdirAll(filepath.Dir(h.configPath), 0o700))
	must(t, os.WriteFile(h.configPath, []byte("{"), 0o600))
	if code := h.run(); code != exitError || h.tui != nil {
		t.Errorf("exit = %d, started = %v", code, h.tui != nil)
	}
}

func TestTUIConfig(t *testing.T) {
	h := newHarness(t)
	must(t, (config.Store{Path: h.configPath}).Update(func(s *config.Settings) error {
		must(t, s.SetLang("ja"))
		return s.SetBudget(config.Account{Host: "github.com", UserID: 4242}, usage.NewDecimal(25))
	}))

	// Saved settings apply.
	must(t, errorIf(h.run("-m", "2026-05") != exitOK, h.stderr.String()))
	cfg := h.tui
	if cfg.Lang != "ja" || cfg.Period.String() != "2026-05" || cfg.Now().IsZero() {
		t.Errorf("cfg = %+v", cfg)
	}
	d, err := cfg.Load(context.Background(), cfg.Period, true)
	must(t, err)
	if d.Report == nil || d.Report.Period != cfg.Period || d.Target == nil || d.Target.String() != "25" || d.Stale {
		t.Errorf("data = %+v", d)
	}
	if got := h.client.periods; len(got) != 1 || got[0] != cfg.Period {
		t.Errorf("reads = %v", got)
	}

	// Explicit flags override them, including a zero budget.
	must(t, errorIf(h.run("--lang", "en", "--budget", "0") != exitOK, h.stderr.String()))
	d, err = h.tui.Load(context.Background(), h.tui.Period, false)
	must(t, err)
	if h.tui.Lang != "en" || d.Target == nil || !d.Target.IsZero() {
		t.Errorf("lang = %s, target = %v", h.tui.Lang, d.Target)
	}

	// The billing key opens the account's host with the writers the TUI
	// passes once it has released the terminal.
	var out, errOut bytes.Buffer
	must(t, h.tui.OpenBilling(&out, &errOut))
	if len(h.opened) != 1 || h.opened[0] != "https://github.com/settings/billing/usage" {
		t.Errorf("opened %v", h.opened)
	}
	if len(h.openOut) != 2 || h.openOut[0] != &out || h.openOut[1] != &errOut {
		t.Errorf("opener got writers %v", h.openOut)
	}
	if h.tui.OpenDashboard != nil {
		t.Error("dashboard offered before #12")
	}
}

func TestTUILoaderErrorsAndStale(t *testing.T) {
	h := newHarness(t)
	must(t, errorIf(h.run() != exitOK, h.stderr.String()))
	// Without saved budgets no identity lookup is needed for a target.
	d, err := h.tui.Load(context.Background(), h.tui.Period, false)
	must(t, err)
	if d.Target != nil || h.client.accounts != 0 {
		t.Errorf("target = %v, account lookups = %d", d.Target, h.client.accounts)
	}

	h.client.stale = true
	d, err = h.tui.Load(context.Background(), h.tui.Period, true)
	must(t, err)
	if !d.Stale || d.StaleErr == nil || d.Report == nil {
		t.Errorf("stale data = %+v", d)
	}

	h.client.err = errors.New("boom")
	if _, err := h.tui.Load(context.Background(), h.tui.Period, true); err == nil {
		t.Error("failed read returned no error")
	}
}

func errorIf(cond bool, msg string) error {
	if cond {
		return errors.New(msg)
	}
	return nil
}

func parse(t *testing.T, args ...string) (Options, error) {
	t.Helper()
	var f rootFlags
	c := &cobra.Command{}
	addRootFlags(c, &f)
	must(t, c.ParseFlags(args))
	return parseOptions(c, f, testNow)
}

func TestParseOptions(t *testing.T) {
	opts, err := parse(t, "--web", "--port", "0")
	must(t, err)
	if opts.TUI || !opts.Web || !opts.PortSet || opts.Port != 0 || opts.Budget != nil || opts.Lang != "" || opts.Format != "" {
		t.Errorf("opts = %+v", opts)
	}

	opts, err = parse(t, "--budget", "0", "-l", "ja", "-p", "9876", "--no-open")
	must(t, err)
	if !opts.TUI || opts.Web || !opts.PortSet || opts.Port != 9876 || !opts.NoOpen || opts.Budget == nil || !opts.Budget.IsZero() || opts.Lang != "ja" {
		t.Errorf("opts = %+v", opts)
	}
	if opts.Period != (usage.Period{Year: 2026, Month: time.June}) {
		t.Errorf("default period = %v", opts.Period)
	}

	opts, err = parse(t, "--web", "--tui", "--budget", "25.50", "-p", "65535", "--no-open")
	must(t, err)
	if !opts.TUI || !opts.Web || opts.Budget.String() != "25.5" || opts.Port != 65535 || !opts.NoOpen {
		t.Errorf("opts = %+v", opts)
	}

	opts, err = parse(t, "-f", "csv", "-m", "2026-01")
	must(t, err)
	if opts.Format != "csv" || opts.Period.String() != "2026-01" {
		t.Errorf("opts = %+v", opts)
	}

	// The month check uses UTC: 2026-07-01 in JST is still June in UTC.
	if _, err := parseMonth("2026-07", time.Date(2026, time.June, 30, 20, 0, 0, 0, time.UTC)); err == nil {
		t.Error("July accepted on June 30 UTC")
	}
	if _, err := parseMonth("2026-07", time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Errorf("July rejected on July 1 UTC: %v", err)
	}
}

func TestResolveLangAndBudget(t *testing.T) {
	acct := config.Account{Host: "github.com", UserID: 4242}
	other := config.Account{Host: "github.com", UserID: 7}
	var s config.Settings
	if got := resolveLang("", &s); got != "en" {
		t.Errorf("default lang = %s", got)
	}
	must(t, s.SetLang("ja"))
	if got := resolveLang("", &s); got != "ja" {
		t.Errorf("saved lang = %s", got)
	}
	if got := resolveLang("en", &s); got != "en" {
		t.Errorf("explicit lang = %s", got)
	}

	if got := resolveBudget(nil, &s, acct); got != nil {
		t.Errorf("no budget = %v", got)
	}
	must(t, s.SetBudget(acct, usage.NewDecimal(25)))
	if got := resolveBudget(nil, &s, acct); got == nil || got.String() != "25" {
		t.Errorf("saved budget = %v", got)
	}
	if got := resolveBudget(nil, &s, other); got != nil {
		t.Errorf("other account budget = %v", got)
	}
	zero := usage.NewDecimal(0)
	if got := resolveBudget(&zero, &s, acct); got == nil || !got.IsZero() {
		t.Errorf("explicit zero = %v", got)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A snapshot is classified as of its read time, so days after the read are
// not drawn as closed zeros and the forecast is not understated.
func TestTUILoaderUsesTheReadTime(t *testing.T) {
	h := newHarness(t)
	src := &usage.Source{}
	for day := 1; day <= 10; day++ {
		src.Items = append(src.Items, usage.Item{
			Date: time.Date(2026, time.June, day, 0, 0, 0, 0, time.UTC).Format(time.RFC3339), Product: "actions",
			SKU: "actions_linux", UnitType: "Minutes", RepositoryName: "demo-app",
			Quantity: dec(t, "100"), GrossAmount: dec(t, "0.6"), DiscountAmount: dec(t, "0.6"), NetAmount: dec(t, "0"),
		})
	}
	h.client.source = src
	h.client.fetchedAt = time.Date(2026, time.June, 10, 23, 0, 0, 0, time.UTC) // read late on June 10
	h.now = time.Date(2026, time.June, 13, 9, 0, 0, 0, time.UTC)               // shown on June 13
	must(t, errorIf(h.run() != exitOK, h.stderr.String()))
	d, err := h.tui.Load(context.Background(), h.tui.Period, false)
	must(t, err)
	r := d.Report
	if !r.AsOf.Equal(h.client.fetchedAt) {
		t.Errorf("AsOf = %v, want the read time", r.AsOf)
	}
	if r.Days[9].Status != usage.DayProvisional || r.Days[10].Known() || r.Days[11].Known() {
		t.Errorf("days 10-12: %s, known %t, %t", r.Days[9].Status, r.Days[10].Known(), r.Days[11].Known())
	}
	// 1,000 minutes so far, 100 per completed day, 20 days after June 10.
	if f := r.Forecast(); !f.Available || f.Minutes.Value.String() != "3000" {
		t.Errorf("forecast = %+v, want 3000 minutes", f)
	}

	// Without a read time the current time is used.
	h.client.fetchedAt = time.Time{}
	d, err = h.tui.Load(context.Background(), h.tui.Period, false)
	must(t, err)
	if !d.Report.AsOf.Equal(h.now) {
		t.Errorf("AsOf without a read time = %v", d.Report.AsOf)
	}
}
