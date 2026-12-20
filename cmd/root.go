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
	"time"

	"github.com/spf13/cobra"

	"github.com/am3thyzt/gh-actions-cost/internal/config"
	"github.com/am3thyzt/gh-actions-cost/internal/github"
	"github.com/am3thyzt/gh-actions-cost/internal/output"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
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

// version is set at build time with -ldflags "-X .../cmd.version=v1.2.3".
// Otherwise the module version from the build info is used.
var version = ""

// usageClient is the part of *github.Client that commands use.
type usageClient interface {
	Host() string
	Account(ctx context.Context) (github.Account, error)
	Usage(ctx context.Context, p usage.Period, refresh bool) (*github.Snapshot, error)
}

// env holds the process dependencies, replaced in tests.
type env struct {
	stdout     io.Writer
	stderr     io.Writer
	now        func() time.Time
	configPath func() (string, error)
	newClient  func() (usageClient, error)
}

// Execute runs the command with the process arguments and exits.
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], env{
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		now:        time.Now,
		configPath: config.DefaultPath,
		newClient: func() (usageClient, error) {
			return github.New(github.Options{})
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
	NoOpen   bool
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

The terminal UI and the web dashboard are planned and not available yet.
Use --format json or --format csv for machine-readable reports.

Net cost is metered Actions usage after discounts. It is not a final charge
and does not show credits or the remaining included allowance. --budget is a
local comparison target, independent of GitHub budgets.`,
		Example: `  gh actions-cost --format json
  gh actions-cost --month 2026-06 --format csv > usage.csv`,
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
			return runInteractive(e, opts)
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetVersionTemplate("gh actions-cost {{.Version}}\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })

	addRootFlags(root, &f)
	return root
}

// addRootFlags defines the root flags on c, stored in f.
func addRootFlags(c *cobra.Command, f *rootFlags) {
	fl := c.Flags()
	fl.SortFlags = false
	fl.BoolVar(&f.tui, "tui", false, "start the terminal UI (default view)")
	fl.BoolVarP(&f.web, "web", "w", false, "start the local web dashboard; add --tui for both")
	fl.IntVarP(&f.port, "port", "p", 0, "dashboard port with --web, 0 lets the OS choose (0-65535)")
	fl.BoolVar(&f.noOpen, "no-open", false, "with --web, do not open a browser; print the dashboard URL")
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
		TUI:     f.tui,
		Web:     f.web,
		NoOpen:  f.noOpen,
		Port:    f.port,
		PortSet: changed("port"),
		Period:  usage.PeriodOf(now),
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
		for _, name := range []string{"port", "no-open"} {
			if changed(name) {
				return Options{}, usageErrorf("--%s only applies to the web dashboard: add --web or remove --%s", name, name)
			}
		}
	}
	if !opts.Web {
		opts.TUI = true
	}
	return opts, nil
}

// runInteractive starts the requested views. The terminal UI (#11) and the
// web dashboard (#12, #13) are not implemented yet, so after checking that
// saved settings are readable it reports that, without any API access.
func runInteractive(e env, _ Options) error {
	path, err := e.configPath()
	if err != nil {
		return err
	}
	if _, err := (config.Store{Path: path}).Load(); err != nil {
		return err
	}
	return errors.New("the terminal UI and web dashboard are not available yet; use --format json or --format csv")
}

// resolveLang and resolveBudget give explicit flags precedence over saved
// settings for one invocation. The interactive views (#11, #12) use them.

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
