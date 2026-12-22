// Package cmd builds the gh actions-cost command tree with Cobra.
//
// Every explicit input is validated before any network access. Only
// account-specific settings need an identity lookup.
package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cli/go-gh/v2/pkg/browser"
	"github.com/cli/go-gh/v2/pkg/term"
	"github.com/spf13/cobra"

	"github.com/am3thyzt/gh-actions-cost/internal/config"
	"github.com/am3thyzt/gh-actions-cost/internal/github"
	"github.com/am3thyzt/gh-actions-cost/internal/output"
	"github.com/am3thyzt/gh-actions-cost/internal/tui"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
	"github.com/am3thyzt/gh-actions-cost/internal/web"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	// exitUsage reports invalid flags, arguments or values.
	exitUsage = 2
)

// Export formats.
const (
	formatJSON = "json"
	formatCSV  = "csv"
)

// shutdownTimeout bounds how long the dashboard waits for requests to finish
// when the command exits.
const shutdownTimeout = 5 * time.Second

// version is set at build time with -ldflags "-X .../cmd.version=v1.2.3".
// Otherwise the module version from the build info is used.
var version = ""

// usageClient is the part of *github.Client that commands use.
type usageClient interface {
	Host() string
	Account(ctx context.Context) (github.Account, error)
	Usage(ctx context.Context, p usage.Period, refresh bool) (*github.Snapshot, error)
}

// dashboard is the part of *web.Dashboard that commands use.
type dashboard interface {
	Start() (string, error)
	Done() <-chan struct{}
	Err() error
	Close(ctx context.Context) error
}

// env holds the process dependencies, replaced in tests.
type env struct {
	stdout     io.Writer
	stderr     io.Writer
	now        func() time.Time
	configPath func() (string, error)
	newClient  func() (usageClient, error)
	// terminal reports whether stdin and stdout are an interactive terminal.
	terminal func() bool
	// runTUI shows the terminal UI until the user quits.
	runTUI func(ctx context.Context, cfg tui.Config) error
	// openURL opens a URL in the user's browser. The terminal UI calls it
	// after releasing the terminal; stdout and stderr are the terminal's.
	openURL func(url string, stdout, stderr io.Writer) error
	// newDashboard builds the web dashboard. Nil means web.NewDashboard.
	newDashboard func(cfg web.Config, port int) dashboard
}

// Execute runs the command with the process arguments and exits.
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], env{
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		now:        time.Now,
		configPath: config.DefaultPath,
		newClient: func() (usageClient, error) {
			return github.New(github.Options{})
		},
		terminal: func() bool {
			t := term.FromEnv()
			return t.IsTerminalOutput() && term.IsTerminal(os.Stdin)
		},
		runTUI: tui.Run,
		openURL: func(url string, stdout, stderr io.Writer) error {
			return browser.New("", stdout, stderr).Browse(url)
		},
	})
	stop()
	os.Exit(code)
}

// usageError marks an error caused by invalid input.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func usageErrorf(format string, a ...any) error {
	return usageError{fmt.Errorf(format, a...)}
}

func run(ctx context.Context, args []string, e env) int {
	root := newRootCmd(e)
	root.SetArgs(args)
	root.SetOut(e.stdout)
	root.SetErr(e.stderr)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return exitOK
	}
	fmt.Fprintf(e.stderr, "error: %v\n", err)
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprintln(e.stderr, "Run 'gh actions-cost --help' for usage.")
		return exitUsage
	}
	return exitError
}

// rootFlags holds the raw flag values. Whether a flag was given explicitly
// is read from Cobra, so an omitted --budget differs from --budget 0.
type rootFlags struct {
	tui, web, noOpen bool
	port             int
	lang, month      string
	budget, format   string
}

// Options are the validated inputs for one invocation.
type Options struct {
	TUI, Web bool
	// NoOpen is the --no-open value. NoOpenSet reports an explicit flag,
	// including --no-open=false, which overrides a saved setting.
	NoOpen    bool
	NoOpenSet bool
	// Port is 0 to let the OS choose. PortSet reports an explicit --port.
	Port    int
	PortSet bool
	// Lang is the explicit --lang value, or "" when omitted.
	Lang   string
	Period usage.Period
	// Budget is the explicit --budget value, or nil when omitted. An
	// explicit zero is a zero target.
	Budget *usage.Decimal
	// Format is "json", "csv" or "" for the interactive views.
	Format string
}

func newRootCmd(e env) *cobra.Command {
	var f rootFlags
	root := &cobra.Command{
		Use:   "actions-cost",
		Short: "Show GitHub Actions usage and cost for your personal account",
		Long: `Show GitHub Actions runner minutes and additional cost for your personal
account for one UTC calendar month, using your GitHub CLI login.

Without flags it starts the terminal UI. --web serves a local dashboard on
127.0.0.1 until you press Ctrl+C; add --tui for both, or press o in the
terminal UI to start it later. Use --format json or --format csv for
machine-readable reports.

Net cost is metered Actions usage after discounts. It is not a final charge
and does not show credits or the remaining included allowance. --budget is a
local comparison target, independent of GitHub budgets.`,
		Example: `  gh actions-cost
  gh actions-cost --web
  gh actions-cost --tui --web --port 9876 --no-open
  gh actions-cost --month 2026-06 --lang ja
  gh actions-cost --format json
  gh actions-cost --month 2026-06 --format csv > usage.csv
  gh actions-cost config set budget 25`,
		Args:          noArgs,
		Version:       buildVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
		Annotations:   map[string]string{cobra.CommandDisplayNameAnnotation: "gh actions-cost"},
		RunE: func(c *cobra.Command, _ []string) error {
			opts, err := parseOptions(c, f, e.now())
			if err != nil {
				return err
			}
			if opts.Format != "" {
				return runExport(c.Context(), e, opts)
			}
			return runInteractive(c.Context(), e, opts)
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetVersionTemplate("gh actions-cost {{.Version}}\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })

	addRootFlags(root, &f)
	root.AddCommand(newConfigCmd(e), newLicensesCmd(e))
	return root
}

// addRootFlags defines the root flags on c, stored in f.
func addRootFlags(c *cobra.Command, f *rootFlags) {
	fl := c.Flags()
	fl.SortFlags = false
	fl.BoolVar(&f.tui, "tui", false, "start the terminal UI (default view)")
	fl.BoolVarP(&f.web, "web", "w", false, "start the local web dashboard; add --tui for both")
	fl.IntVarP(&f.port, "port", "p", 0, "dashboard port for --web or the TUI's o key, 0 lets the OS choose (0-65535)")
	fl.BoolVar(&f.noOpen, "no-open", false, "do not open a browser when the dashboard starts; print its URL")
	fl.StringVarP(&f.lang, "lang", "l", "", "interface language: en or ja (default en)")
	fl.StringVarP(&f.month, "month", "m", "", "UTC month as YYYY-MM (default the current UTC month)")
	fl.StringVar(&f.budget, "budget", "", "local monthly target in USD for this run, e.g. 25.50")
	fl.StringVarP(&f.format, "format", "f", "", "print a report to stdout without UI: json or csv")

}

func noArgs(c *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usageErrorf("unexpected argument %q for %q", args[0], c.CommandPath())
	}
	return nil
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

var monthPattern = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})$`)

// parseMonth parses YYYY-MM and rejects months after the current UTC month.
func parseMonth(s string, now time.Time) (usage.Period, error) {
	m := monthPattern.FindStringSubmatch(s)
	if m == nil {
		return usage.Period{}, usageErrorf("invalid --month %q: use YYYY-MM, for example 2026-06", s)
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	if year < 1 || month < 1 || month > 12 {
		return usage.Period{}, usageErrorf("invalid --month %q: use YYYY-MM, for example 2026-06", s)
	}
	p := usage.Period{Year: year, Month: time.Month(month)}
	if usage.PeriodOf(now).Before(p) {
		return usage.Period{}, usageErrorf("invalid --month %q: the month has not started (UTC)", s)
	}
	return p, nil
}

// parseOptions validates every explicit flag before any API access.
func parseOptions(c *cobra.Command, f rootFlags, now time.Time) (Options, error) {
	changed := c.Flags().Changed
	opts := Options{
		TUI:       f.tui,
		Web:       f.web,
		NoOpen:    f.noOpen,
		NoOpenSet: changed("no-open"),
		Port:      f.port,
		PortSet:   changed("port"),
		Period:    usage.PeriodOf(now),
	}
	if f.port < 0 || f.port > 65535 {
		return Options{}, usageErrorf("invalid --port %d: use 0-65535", f.port)
	}
	if changed("lang") {
		l, err := config.ParseLang(f.lang)
		if err != nil {
			return Options{}, usageError{err}
		}
		opts.Lang = l
	}
	if changed("month") {
		p, err := parseMonth(f.month, now)
		if err != nil {
			return Options{}, err
		}
		opts.Period = p
	}
	if changed("budget") {
		b, err := config.ParseBudget(f.budget)
		if err != nil {
			return Options{}, usageError{err}
		}
		opts.Budget = &b
	}
	if changed("format") {
		switch f.format {
		case formatJSON, formatCSV:
			opts.Format = f.format
		default:
			return Options{}, usageErrorf("invalid --format %q: use json or csv", f.format)
		}
		for _, name := range []string{"tui", "web", "port", "no-open", "budget", "lang"} {
			if changed(name) {
				return Options{}, usageErrorf("--format cannot be combined with --%s: exports have no UI, server, budget or language; remove --%s", name, name)
			}
		}
	}
	if !opts.Web {
		opts.TUI = true
	}
	return opts, nil
}

// runInteractive starts the terminal UI, the web dashboard or both. Saved
// settings are read first, so an invalid file is reported before anything
// starts. The dashboard opens no port until --web or the TUI's o key asks
// for it, and every exit path shuts it down and releases the port.
func runInteractive(ctx context.Context, e env, opts Options) (err error) {
	path, err := e.configPath()
	if err != nil {
		return err
	}
	settings, err := (config.Store{Path: path}).Load()
	if err != nil {
		return err
	}
	if opts.TUI && !e.terminal() {
		return errors.New("the terminal UI needs an interactive terminal; use --web for the dashboard only, or --format json or --format csv to write a report")
	}
	client, err := e.newClient()
	if err != nil {
		return err
	}
	lang := resolveLang(opts.Lang, settings)
	load := reportLoader(e, opts, settings, client)
	newDashboard := e.newDashboard
	if newDashboard == nil {
		newDashboard = func(cfg web.Config, port int) dashboard { return web.NewDashboard(cfg, port) }
	}
	dash := newDashboard(web.Config{
		Lang:   lang,
		Period: opts.Period,
		Now:    e.now,
		Load: func(ctx context.Context, p usage.Period, refresh bool) (web.Data, error) {
			v, err := load(ctx, p, refresh)
			v.StaleErr = webLoadError(v.StaleErr)
			return web.Data(v), webLoadError(err)
		},
		BillingURL: billingURL(client.Host()),
	}, resolvePort(opts, settings))
	defer func() {
		sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if cerr := dash.Close(sctx); cerr != nil && err == nil {
			err = fmt.Errorf("stopping the dashboard: %w", cerr)
		}
	}()
	noOpen := resolveNoOpen(opts, settings)

	if opts.Web {
		url, err := dash.Start()
		if err != nil {
			return err
		}
		fmt.Fprintf(e.stdout, "Dashboard: %s\n", url)
		if !noOpen {
			if err := e.openURL(url, e.stdout, e.stderr); err != nil {
				fmt.Fprintf(e.stderr, "warning: could not open a browser (%v); open %s yourself\n", err, url)
			}
		}
		if !opts.TUI {
			fmt.Fprintln(e.stderr, "Serving on 127.0.0.1 only. Press Ctrl+C to stop.")
			select {
			case <-ctx.Done():
				return nil
			case <-dash.Done():
				// The server stopped on its own, for example because its
				// listener failed. Do not keep waiting on a dead server.
				if err := dash.Err(); err != nil {
					return fmt.Errorf("the dashboard stopped: %w", err)
				}
				return errors.New("the dashboard stopped unexpectedly")
			}
		}
	}

	cfg := tui.Config{
		Lang:   lang,
		Period: opts.Period,
		Now:    e.now,
		Load: func(ctx context.Context, p usage.Period, refresh bool) (tui.Data, error) {
			v, err := load(ctx, p, refresh)
			return tui.Data(v), err
		},
		OpenBilling: func(stdout, stderr io.Writer) error {
			return e.openURL(billingURL(client.Host()), stdout, stderr)
		},
		StartDashboard: dash.Start,
	}
	if !noOpen {
		cfg.OpenDashboard = e.openURL
	}
	return e.runTUI(ctx, cfg)
}

// monthView is one month prepared for the interactive views. Its fields
// match tui.Data and web.Data, so both views receive the same values.
type monthView struct {
	Report    *usage.Report
	Target    *usage.Decimal
	FetchedAt time.Time
	Stale     bool
	StaleErr  error
}

// reportLoader returns the report reader that the TUI and the dashboard
// share. Each month is read through the client's in-memory cache, so both
// views use one snapshot per account and month, and switching views or
// selections in either makes no extra request. The local budget target is
// resolved once per read for the active account and is never part of the
// request or the cache.
func reportLoader(e env, opts Options, settings *config.Settings, client usageClient) func(context.Context, usage.Period, bool) (monthView, error) {
	return func(ctx context.Context, p usage.Period, refresh bool) (monthView, error) {
		snap, err := client.Usage(ctx, p, refresh)
		if err != nil {
			return monthView{}, err
		}
		// Classify days as of the read, not as of now. A cached or stale
		// snapshot must not show days after it was read as closed zeros,
		// or understate the forecast.
		asOf := snap.FetchedAt
		if asOf.IsZero() {
			asOf = e.now()
		}
		report, err := usage.Build(p, asOf, snap.Source)
		if err != nil {
			return monthView{}, err
		}
		target := opts.Budget
		if target == nil && settings.HasBudgets() {
			acct, err := client.Account(ctx)
			if err != nil {
				return monthView{}, err
			}
			target = resolveBudget(nil, settings, config.Account{Host: acct.Host, UserID: acct.ID})
		}
		return monthView{
			Report:    report,
			Target:    target,
			FetchedAt: snap.FetchedAt,
			Stale:     snap.Stale,
			StaleErr:  snap.Err,
		}, nil
	}
}

// webLoadError translates provider-specific failures at the dashboard boundary.
// The TUI still receives the original errors, including any recovery hints.
func webLoadError(err error) error {
	var auth *github.AuthError
	var access *github.AccessError
	var code string
	switch {
	case errors.As(err, &auth):
		code = "auth"
	case errors.As(err, &access):
		switch {
		case access.RateLimited:
			code = "rate_limited"
		case access.MissingScope != "":
			code = "missing_scope"
		default:
			code = "access"
		}
	default:
		return err
	}
	return &web.LoadError{Code: code, Message: err.Error()}
}

// billingURL is the personal billing usage page on host.
func billingURL(host string) string {
	return "https://" + host + "/settings/billing/usage"
}

// resolveLang, resolvePort, resolveNoOpen and resolveBudget give explicit
// flags precedence over saved settings for one invocation. The interactive
// views use them.

// resolveLang returns the explicit language, else the saved one, else the
// default.
func resolveLang(explicit string, s *config.Settings) string {
	if explicit != "" {
		return explicit
	}
	if l, ok := s.Lang(); ok {
		return l
	}
	return config.DefaultLang
}

// resolvePort returns the explicit --port, including 0, else the saved port,
// else 0, which lets the OS choose.
func resolvePort(opts Options, s *config.Settings) int {
	if opts.PortSet {
		return opts.Port
	}
	if p, ok := s.Port(); ok {
		return p
	}
	return 0
}

// resolveNoOpen returns the explicit --no-open, including --no-open=false,
// else the saved choice, else false.
func resolveNoOpen(opts Options, s *config.Settings) bool {
	if opts.NoOpenSet {
		return opts.NoOpen
	}
	if v, ok := s.NoOpen(); ok {
		return v
	}
	return false
}

// resolveBudget returns the explicit target, else the account's saved
// target, else nil for no target. An explicit zero overrides a saved value.
// Exports never call it.
func resolveBudget(explicit *usage.Decimal, s *config.Settings, a config.Account) *usage.Decimal {
	if explicit != nil {
		return explicit
	}
	if d, ok := s.Budget(a); ok {
		return &d
	}
	return nil
}

func runExport(ctx context.Context, e env, opts Options) error {
	client, err := e.newClient()
	if err != nil {
		return err
	}
	snap, err := client.Usage(ctx, opts.Period, false)
	if err != nil {
		return err
	}
	if snap.Stale {
		return snap.Err
	}
	now := e.now()
	report, err := usage.Build(opts.Period, now, snap.Source)
	if err != nil {
		return err
	}
	doc := output.New(report, now)

	var buf bytes.Buffer
	switch opts.Format {
	case formatJSON:
		err = output.WriteJSON(&buf, doc)
	case formatCSV:
		err = output.WriteCSV(&buf, doc)
	}
	if err != nil {
		return err
	}
	if _, err := e.stdout.Write(buf.Bytes()); err != nil {
		return err
	}
	for _, w := range report.Warnings {
		fmt.Fprintf(e.stderr, "warning: %s\n", describeWarning(w))
	}
	return nil
}

func describeWarning(w usage.Warning) string {
	switch w.Code {
	case usage.WarningPartialReport:
		return fmt.Sprintf("part of the month could not be read (%s); usage and cost may be understated", strings.Join(w.Gaps, ", "))
	case usage.WarningUnknownValue:
		return fmt.Sprintf("%d rows had missing or non-numeric values; affected totals are null", w.Rows)
	case usage.WarningInvalidDate:
		return fmt.Sprintf("%d rows had an invalid date and were left out; totals may be understated", w.Rows)
	case usage.WarningOutOfPeriod:
		return fmt.Sprintf("%d rows were dated outside the month and were left out", w.Rows)
	}
	return string(w.Code)
}
