package tui

import (
	"context"
	"io"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Data is one monthly report prepared for display.
type Data struct {
	Report *usage.Report
	// Target is the local budget target, or nil when none is set. It stays
	// the same across month switches.
	Target *usage.Decimal
	// FetchedAt is when the report was last read from GitHub.
	FetchedAt time.Time
	// Stale is true when the latest read failed and Report is an earlier
	// read of the same month. StaleErr is that failure.
	Stale    bool
	StaleErr error
}

// Config holds what the model needs from the command.
type Config struct {
	// Lang is "en" or "ja".
	Lang string
	// Period is the month shown first.
	Period usage.Period
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
	// Load reads the report for a month. refresh asks for a new read even
	// if a recent one is cached. Load must return an error rather than an
	// empty report when the month could not be read.
	Load func(ctx context.Context, p usage.Period, refresh bool) (Data, error)
	// OpenBilling opens GitHub Billing in a browser. The UI releases the
	// terminal first, so a launcher's output or a terminal browser cannot
	// draw over it; stdout and stderr are the terminal's. Nil hides the key.
	OpenBilling func(stdout, stderr io.Writer) error
	// StartDashboard starts the local web dashboard if it is not running
	// and returns its URL. Nil means the dashboard is not available.
	StartDashboard func() (string, error)
	// OpenDashboard opens the dashboard URL in a browser. Like OpenBilling
	// it runs with the terminal released. Nil means only show the URL, as
	// with --no-open.
	OpenDashboard func(url string, stdout, stderr io.Writer) error
}

type tab int

const (
	tabOverview tab = iota
	tabDaily
	tabRepos
	tabCosts
	tabCount
)

type metric int

const (
	metricMinutes metric = iota
	metricNet
)

// detail is a drill-down opened with Enter.
type detail int

const (
	detailNone detail = iota
	detailDay
	detailRepo
)

// list is a scrollable selection.
type list struct {
	cursor, offset int
}

// move changes the cursor by delta within n rows and keeps it visible in
// a window of h rows.
func (l *list) move(delta, n, h int) {
	l.cursor = clamp(l.cursor+delta, 0, n-1)
	l.show(n, h)
}

// center scrolls so that the cursor is near the middle of a window of h
// rows, showing rows before it.
func (l *list) center(n, h int) {
	l.offset = l.cursor - h/2
	l.show(n, h)
}

// show keeps the cursor within n rows and visible in a window of h rows.
func (l *list) show(n, h int) {
	l.cursor = clamp(l.cursor, 0, n-1)
	if h < 1 {
		h = 1
	}
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.cursor >= l.offset+h {
		l.offset = l.cursor - h + 1
	}
	l.offset = clamp(l.offset, 0, max(0, n-h))
}

// month is the state of one month's report.
type month struct {
	data    *Data
	err     error // the last failure when there is no data
	loading bool
}

// Model is the Bubble Tea model.
type Model struct {
	cfg Config
	cat *i18n.Catalog
	ctx context.Context

	width, height int

	period usage.Period
	months map[usage.Period]*month

	tab        tab
	metric     metric
	cumulative bool
	// sortByName switches Repositories from the active metric to names.
	sortByName bool
	// sortByMetric switches Daily from dates to the active metric.
	sortByMetric bool

	days  list
	repos list
	skus  list
	// detail is open in the Daily or Repositories view.
	detail     detail
	detailRepo string // repository name of a repository detail
	detailRows list

	help       bool
	helpOffset int    // first visible help line when the help scrolls
	notice     string // a short message after an action, such as opening a URL
	noticeErr  bool
}

// New returns a model for cfg. ctx bounds every read; cancel it to stop
// reads in progress.
func New(ctx context.Context, cfg Config) (*Model, error) {
	cat, err := i18n.Load(cfg.Lang)
	if err != nil {
		return nil, err
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Model{
		cfg:    cfg,
		cat:    cat,
		ctx:    ctx,
		width:  80,
		height: 24,
		period: cfg.Period,
		months: map[usage.Period]*month{},
	}, nil
}

// loadedMsg carries the result of a read.
type loadedMsg struct {
	period usage.Period
	data   Data
	err    error
}

// actionMsg reports the result of opening a URL.
type actionMsg struct {
	notice string
	err    error
}

// dashboardMsg reports that the dashboard started, or why it did not.
type dashboardMsg struct {
	url string
	err error
}

// Init starts reading the first month.
func (m *Model) Init() tea.Cmd {
	return m.load(m.period, false)
}

// load starts a read of p unless one is already running.
func (m *Model) load(p usage.Period, refresh bool) tea.Cmd {
	st := m.months[p]
	if st == nil {
		st = &month{}
		m.months[p] = st
	}
	if st.loading {
		return nil
	}
	st.loading = true
	ctx, load := m.ctx, m.cfg.Load
	return func() tea.Msg {
		d, err := load(ctx, p, refresh)
		return loadedMsg{period: p, data: d, err: err}
	}
}

// current returns the state of the selected month.
func (m *Model) current() *month {
	if st := m.months[m.period]; st != nil {
		return st
	}
	return &month{}
}

// report returns the selected month's report, or nil.
func (m *Model) report() *usage.Report {
	if d := m.current().data; d != nil {
		return d.Report
	}
	return nil
}

// Update handles messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.keepVisible()
	case loadedMsg:
		m.loaded(msg)
	case actionMsg:
		m.notice, m.noticeErr = msg.notice, msg.err != nil
		if msg.err != nil {
			m.notice = msg.notice + ": " + firstLine(msg.err)
		}
	case dashboardMsg:
		return m, m.dashboardStarted(msg)
	case tea.KeyPressMsg:
		return m, m.key(msg.String())
	}
	return m, nil
}

func (m *Model) loaded(msg loadedMsg) {
	st := m.months[msg.period]
	if st == nil {
		st = &month{}
		m.months[msg.period] = st
	}
	st.loading = false
	if msg.err != nil {
		if m.ctx.Err() != nil {
			return // quitting; keep what is shown
		}
		if st.data != nil {
			// Keep the earlier report and mark it stale.
			d := *st.data
			d.Stale, d.StaleErr = true, msg.err
			st.data = &d
			return
		}
		st.err = msg.err
		return
	}
	d := msg.data
	first := st.data == nil
	st.data, st.err = &d, nil
	if msg.period == m.period && first {
		m.resetSelection()
	}
	m.keepVisible()
}

// resetSelection selects today in the current month, or the last day of a
// closed month.
func (m *Model) resetSelection() {
	r := m.report()
	if r == nil {
		return
	}
	m.days = list{cursor: m.defaultDay(r)}
	m.days.center(m.dayLen(), m.dailyRows())
	m.repos, m.skus = list{}, list{}
	m.closeDetail()
}

func (m *Model) defaultDay(r *usage.Report) int {
	return m.dayRowOf(r, m.defaultDayIndex(r))
}

// defaultDayIndex returns today's index in the current month, or the last
// day of a closed month.
func (m *Model) defaultDayIndex(r *usage.Report) int {
	for i := range r.Days {
		if r.Days[i].Status == usage.DayProvisional {
			return i
		}
	}
	return len(r.Days) - 1
}

func (m *Model) closeDetail() {
	m.detail, m.detailRepo, m.detailRows = detailNone, "", list{}
}

func (m *Model) key(k string) tea.Cmd {
	m.notice, m.noticeErr = "", false
	if m.help {
		// Movement keys scroll a help that does not fit; any other key
		// closes it.
		switch k {
		case "q", "ctrl+c":
			return tea.Quit
		case "up", "k":
			m.helpOffset--
		case "down", "j":
			m.helpOffset++
		case "pgup":
			m.helpOffset -= boxLines(m.height - 4)
		case "pgdown", "space":
			m.helpOffset += boxLines(m.height - 4)
		case "home":
			m.helpOffset = 0
		case "end":
			m.helpOffset = 1 << 20
		default:
			m.help = false
		}
		m.clampHelp()
		return nil
	}
	switch k {
	case "q", "ctrl+c":
		return tea.Quit
	case "?":
		m.help, m.helpOffset = true, 0
	case "right", "l", "tab":
		m.switchTab(1)
	case "left", "h", "shift+tab":
		m.switchTab(-1)
	case "1", "2", "3", "4":
		m.closeDetail()
		m.tab = tab(k[0] - '1')
	case "up", "k":
		m.moveRow(-1)
	case "down", "j":
		m.moveRow(1)
	case "pgup":
		m.moveRow(-m.pageRows())
	case "pgdown", "space":
		m.moveRow(m.pageRows())
	case "home":
		m.moveRow(-1 << 20)
	case "end":
		m.moveRow(1 << 20)
	case "enter":
		m.openDetail()
	case "esc", "backspace":
		m.closeDetailKeepRow()
	case "[":
		return m.switchMonth(-1)
	case "]":
		return m.switchMonth(1)
	case "m":
		m.metric = 1 - m.metric
		m.keepVisible()
	case "g":
		m.cumulative = !m.cumulative
	case "s":
		switch m.tab {
		case tabDaily:
			m.sortByMetric = !m.sortByMetric
			m.days = list{cursor: 0}
		case tabRepos:
			m.sortByName = !m.sortByName
			m.repos = list{}
		}
		m.closeDetail()
		m.keepVisible()
	case "r":
		return m.load(m.period, true)
	case "b":
		if m.cfg.OpenBilling == nil {
			return nil
		}
		return tea.Exec(&released{run: m.cfg.OpenBilling}, m.billingDone)
	case "o":
		if m.cfg.StartDashboard == nil {
			m.notice = m.cat.T("notice.web_unavailable")
			return nil
		}
		start := m.cfg.StartDashboard
		return func() tea.Msg {
			url, err := start()
			return dashboardMsg{url: url, err: err}
		}
	}
	return nil
}

// dashboardStarted opens the started dashboard in a browser after releasing
// the terminal, or only shows its URL when no browser should be opened.
func (m *Model) dashboardStarted(msg dashboardMsg) tea.Cmd {
	if msg.err != nil {
		m.notice, m.noticeErr = m.cat.T("notice.web_failed")+": "+firstLine(msg.err), true
		return nil
	}
	url := msg.url
	if m.cfg.OpenDashboard == nil {
		m.notice, m.noticeErr = m.cat.T("notice.web", "url", sanitize(url)), false
		return nil
	}
	open := m.cfg.OpenDashboard
	run := func(stdout, stderr io.Writer) error { return open(url, stdout, stderr) }
	return tea.Exec(&released{run: run}, func(err error) tea.Msg { return m.dashboardOpened(url, err) })
}

// dashboardOpened reports the result of opening the dashboard. The URL is
// shown either way, so it can be opened by hand.
func (m *Model) dashboardOpened(url string, err error) tea.Msg {
	if err != nil {
		return actionMsg{notice: m.cat.T("notice.web_open_failed", "url", sanitize(url)), err: err}
	}
	return actionMsg{notice: m.cat.T("notice.web_opened", "url", sanitize(url))}
}

// billingDone reports the result of opening GitHub Billing.
func (m *Model) billingDone(err error) tea.Msg {
	if err != nil {
		return actionMsg{notice: m.cat.T("notice.billing_failed"), err: err}
	}
	return actionMsg{notice: m.cat.T("notice.billing")}
}

func (m *Model) switchTab(delta int) {
	m.closeDetail()
	m.tab = (m.tab + tab(delta) + tabCount) % tabCount
}

// switchMonth moves to the previous or next month. Months after the current
// UTC month are not available.
func (m *Model) switchMonth(delta int) tea.Cmd {
	start := m.period.Start().AddDate(0, delta, 0)
	p := usage.PeriodOf(start)
	if usage.PeriodOf(m.cfg.Now()).Before(p) {
		m.notice = m.cat.T("notice.no_future_month")
		return nil
	}
	m.period = p
	m.closeDetail()
	m.days, m.repos, m.skus = list{}, list{}, list{}
	if st := m.months[p]; st != nil && st.data != nil {
		// Show the month already in memory at once. The read below lets the
		// loader apply its freshness window; it makes no request while the
		// cached report is fresh.
		m.resetSelection()
	}
	return m.load(p, false)
}

func (m *Model) moveRow(delta int) {
	h := m.pageRows()
	switch {
	case m.detail != detailNone:
		m.detailRows.move(delta, m.detailLen(), h)
	case m.tab == tabDaily:
		m.days.move(delta, m.dayLen(), h)
	case m.tab == tabRepos:
		m.repos.move(delta, len(m.repoRows()), h)
	case m.tab == tabCosts:
		m.skus.move(delta, m.skuLen(), h)
	}
}

func (m *Model) openDetail() {
	r := m.report()
	if r == nil || m.detail != detailNone {
		return
	}
	switch m.tab {
	case tabDaily:
		rows := m.dayRows()
		if len(rows) == 0 {
			return
		}
		if !r.Days[rows[m.days.cursor]].Known() {
			return // a future day has nothing to break down
		}
		m.detail = detailDay
	case tabRepos:
		rows := m.repoRows()
		if len(rows) == 0 {
			return
		}
		m.detail, m.detailRepo = detailRepo, rows[m.repos.cursor].Name
		// Start at today, or the last day of a closed month.
		m.detailRows = list{cursor: m.defaultDayIndex(r)}
		m.detailRows.center(len(r.Days), m.detailPageRows())
		return
	default:
		return
	}
	m.detailRows = list{}
}

// closeDetailKeepRow closes a detail. The list keeps the same row and
// scroll position as before it was opened.
func (m *Model) closeDetailKeepRow() {
	if m.detail == detailNone {
		return
	}
	m.closeDetail()
	m.keepVisible()
}

// keepVisible clamps every list after a resize or data change.
func (m *Model) keepVisible() {
	m.days.show(m.dayLen(), m.dailyRows())
	m.repos.show(len(m.repoRows()), m.repoPageRows())
	m.skus.show(m.skuLen(), m.costPageRows())
	if m.detail != detailNone {
		m.detailRows.show(m.detailLen(), m.detailPageRows())
	}
	m.clampHelp()
}

// clampHelp keeps the help offset within the lines that can scroll at the
// current size.
func (m *Model) clampHelp() {
	m.helpOffset = clamp(m.helpOffset, 0, max(0, len(m.helpLines(m.width))-boxLines(m.height-4)))
}

func firstLine(err error) string {
	lines := sanitizeLines(err.Error())
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

// released runs a function while Bubble Tea has released the terminal. It
// implements tea.ExecCommand.
type released struct {
	run            func(stdout, stderr io.Writer) error
	stdout, stderr io.Writer
}

func (c *released) Run() error            { return c.run(c.stdout, c.stderr) }
func (c *released) SetStdin(io.Reader)    {}
func (c *released) SetStdout(w io.Writer) { c.stdout = w }
func (c *released) SetStderr(w io.Writer) { c.stderr = w }
