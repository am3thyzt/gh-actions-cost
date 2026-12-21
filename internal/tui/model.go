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
	// detailCost lists the repositories of the selected Costs breakdown
	// row at the full height.
	detailCost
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

// scroll moves the first visible row by delta within n rows shown in a
// window of h rows. It is for lists without a selection.
func (l *list) scroll(delta, n, h int) {
	l.offset += delta
	l.clampScroll(n, h)
}

// clampScroll keeps a window of h rows within n rows.
func (l *list) clampScroll(n, h int) {
	l.offset = clamp(l.offset, 0, max(0, n-max(1, h)))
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
	// sortByName switches Repositories from the active metric, largest
	// first, to names.
	sortByName bool
	// sortByMetric switches Daily from dates, oldest first, to the active
	// metric, largest first. Charts and running totals stay in date order.
	sortByMetric bool

	days  list
	repos list
	skus  list // the Costs breakdown
	// costRepos scrolls the repositories of the selected breakdown row. It
	// belongs to the row costReposOf and starts at the top for another.
	costRepos   list
	costReposOf string
	// costCache holds the breakdown rows' repositories for a report.
	costCache costContribCache
	// derived holds values worked out from a report.
	derived reportCache
	// costsMemo is the last Costs layout.
	costsMemo costsLayoutMemo
	// topRepos is the Overview ranking and dayRepos the selected day's
	// repositories on Overview. dayRepos belongs to day index dayReposOf
	// and starts at the top again for another day.
	topRepos, dayRepos list
	dayReposOf         int
	// detail is open in the Daily or Repositories view.
	detail     detail
	detailRepo string // repository name of a repository detail
	// detailRows is the selected day of a repository detail, the selected
	// repository of a day detail, or the scroll position of a cost detail.
	detailRows list
	// daySKUs scrolls the SKUs of the repository selected in a day detail.
	// It belongs to daySKUsOf and starts at the top again for another day
	// or repository.
	daySKUs   list
	daySKUsOf skuOwner

	// focus is the panel last chosen with Tab in each view. A view whose
	// choice is not available focuses its first interactive panel.
	focus [screenCount]panel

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
	var cmd tea.Cmd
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
		cmd = m.dashboardStarted(msg)
	case tea.KeyPressMsg:
		cmd = m.key(msg.String())
	}
	m.followDay()
	m.followCost()
	return m, cmd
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
	var keep selection
	if msg.period == m.period && !first {
		keep = m.selection()
	}
	st.data, st.err = &d, nil
	if msg.period == m.period {
		if first {
			m.resetSelection()
		} else {
			m.restoreSelection(keep)
		}
	}
	m.keepVisible()
}

// selection is what the user selected, by identity rather than by row, so
// that a refresh or a metric switch that reorders rows keeps it.
type selection struct {
	day int // index into Report.Days, or -1
	// Names of the selected repositories in Repositories, the Overview
	// ranking, the Overview day list and an open day detail.
	repo, top, dayRepo, detailRepo named
	// cost is the key of the selected Costs breakdown row.
	cost named
}

// named is the name of a selected repository, if one was selected.
type named struct {
	name string
	ok   bool
}

func (m *Model) selection() selection {
	s := selection{day: m.selectedDay()}
	if rows := m.repoRows(); len(rows) > 0 {
		s.repo = named{rows[clamp(m.repos.cursor, 0, len(rows)-1)].Name, true}
	}
	if cr, ok := m.selectedCostRow(); ok {
		s.cost = named{costKey(cr), true}
	}
	if rows := m.topRepoRows(); len(rows) > 0 {
		s.top = named{rows[clamp(m.topRepos.cursor, 0, len(rows)-1)].Name, true}
	}
	if rows := m.dayRepoRows(); len(rows) > 0 {
		s.dayRepo = named{rows[clamp(m.dayRepos.cursor, 0, len(rows)-1)].Name, true}
		if m.detail == detailDay {
			s.detailRepo = named{rows[clamp(m.detailRows.cursor, 0, len(rows)-1)].Name, true}
		}
	}
	return s
}

// find returns the row whose name is n, or cur when there is none.
func find[T any](rows []T, name func(T) string, n named, cur int) int {
	if n.ok {
		for i, r := range rows {
			if name(r) == n.name {
				return i
			}
		}
	}
	return cur
}

// restoreSelection selects s again after the rows changed. A day or
// repository that is gone keeps the row number, clamped to the new rows,
// and an open repository detail that is gone closes.
func (m *Model) restoreSelection(s selection) {
	if r := m.report(); r != nil && s.day >= 0 && s.day < len(r.Days) {
		m.days.cursor = m.dayRowOf(r, s.day)
	}
	repoName := func(r *usage.Repository) string { return r.Name }
	dayName := func(r usage.RepositoryTotals) string { return r.Name }
	m.repos.cursor = find(m.repoRows(), repoName, s.repo, m.repos.cursor)
	m.topRepos.cursor = find(m.topRepoRows(), repoName, s.top, m.topRepos.cursor)
	m.skus.cursor = find(m.costRows(), costKey, s.cost, m.skus.cursor)
	if m.selectedDay() == s.day {
		m.dayRepos.cursor = find(m.dayRepoRows(), dayName, s.dayRepo, m.dayRepos.cursor)
		if m.detail == detailDay {
			m.detailRows.cursor = find(m.dayRepoRows(), dayName, s.detailRepo, m.detailRows.cursor)
		}
	}
	if m.detail == detailRepo && m.detailRepository() == nil {
		m.closeDetail()
	}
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
	m.repos, m.skus, m.costRepos, m.topRepos, m.dayRepos = list{}, list{}, list{}, list{}, list{}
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
	m.daySKUs, m.daySKUsOf = list{}, skuOwner{}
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
		case "ctrl+u":
			m.helpOffset -= halfPage(boxLines(m.height - 4))
		case "ctrl+d":
			m.helpOffset += halfPage(boxLines(m.height - 4))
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
	case "right", "l":
		m.switchTab(1)
	case "left", "h":
		m.switchTab(-1)
	case "1", "2", "3", "4":
		m.setTab(tab(k[0] - '1'))
	case "tab":
		m.cycleFocus(1)
	case "shift+tab":
		m.cycleFocus(-1)
	case "up", "k":
		m.moveFocused(-1)
	case "down", "j":
		m.moveFocused(1)
	case "ctrl+u":
		m.moveFocused(-halfPage(m.pageRows()))
	case "ctrl+d":
		m.moveFocused(halfPage(m.pageRows()))
	case "pgup":
		m.moveFocused(-m.pageRows())
	case "pgdown", "space":
		m.moveFocused(m.pageRows())
	case "home":
		m.moveFocused(-1 << 20)
	case "end":
		m.moveFocused(1 << 20)
	case "enter":
		m.openDetail()
	case "esc", "backspace":
		m.closeDetailKeepRow()
	case "[":
		return m.switchMonth(-1)
	case "]":
		return m.switchMonth(1)
	case "m":
		// Lists sorted by the metric reorder; keep the same day and
		// repository selected, and an open day detail on the same day.
		keep := m.selection()
		m.metric = 1 - m.metric
		m.restoreSelection(keep)
		m.keepVisible()
	case "g":
		m.cumulative = !m.cumulative
	case "s":
		if !m.canSort() {
			return nil
		}
		// Reordering keeps the same day or repository selected, by
		// identity, and scrolls only as far as it needs to show it.
		keep := m.selection()
		if m.tab == tabDaily {
			m.sortByMetric = !m.sortByMetric
		} else {
			m.sortByName = !m.sortByName
		}
		m.restoreSelection(keep)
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
	m.setTab((m.tab + tab(delta) + tabCount) % tabCount)
}

// setTab shows tab t with no detail open. The Overview and Costs charts
// never select a day that has not started, so a selection on one moves to
// the latest day that has.
func (m *Model) setTab(t tab) {
	m.closeDetail()
	m.tab = t
	if t == tabOverview || t == tabCosts {
		m.snapOverviewDay()
	}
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
	m.days, m.repos, m.skus, m.costRepos, m.topRepos, m.dayRepos = list{}, list{}, list{}, list{}, list{}, list{}
	if st := m.months[p]; st != nil && st.data != nil {
		// Show the month already in memory at once. The read below lets the
		// loader apply its freshness window; it makes no request while the
		// cached report is fresh.
		m.resetSelection()
	}
	return m.load(p, false)
}

// halfPage is the distance of Ctrl+D and Ctrl+U for a page of n rows.
func halfPage(n int) int { return max(1, n/2) }

// openDetail opens the details of the focused panel's selected row. Its
// view starts with its first panel focused; the view it came from keeps
// its own focus, row and scroll position for Esc.
func (m *Model) openDetail() {
	if !m.canOpen() {
		return
	}
	r := m.report()
	switch m.focused() {
	case panelDays, panelOverviewChart, panelCostsChart:
		m.snapOverviewDay() // the day a chart shows; Daily opens only started days
		m.detail, m.detailRows = detailDay, list{}
		m.focus[screenDayDetail] = panelNone
	case panelOverviewDayRepos:
		// The day's details, with the same repository selected.
		m.detail, m.detailRows = detailDay, list{cursor: m.dayRepos.cursor}
		m.focus[screenDayDetail] = panelNone
		m.detailRows.center(m.detailLen(), m.detailPageRows())
	case panelRepos:
		rows := m.repoRows()
		m.openRepo(rows[clamp(m.repos.cursor, 0, len(rows)-1)].Name, m.defaultDayIndex(r))
	case panelCostItems:
		m.detail, m.detailRows = detailCost, list{}
		m.focus[screenCostDetail] = panelNone
	case panelOverviewTop:
		// The trend starts at the day selected on Overview.
		rows := m.topRepoRows()
		m.openRepo(rows[clamp(m.topRepos.cursor, 0, len(rows)-1)].Name, m.overviewDay())
	}
}

// openRepo opens the daily trend of repository name with day index day
// selected.
func (m *Model) openRepo(name string, day int) {
	m.detail, m.detailRepo = detailRepo, name
	m.focus[screenRepoDetail] = panelNone
	m.detailRows = list{cursor: day}
	m.detailRows.center(m.detailLen(), m.detailPageRows())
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
	m.costRepos.clampScroll(len(m.selectedCostContribs()), m.costReposPageRows())
	if m.report() != nil {
		// Hidden lists keep their position for when they come back.
		l := m.overviewLayout(m.width, m.bodyHeight())
		if l.topRows > 0 {
			m.topRepos.show(len(m.topRepoRows()), l.topRows)
		}
		if l.dayRows > 0 && l.dayLines > 0 {
			m.dayRepos.show(len(m.dayRepoRows()), l.dayRows)
		}
	}
	switch m.detail {
	case detailNone:
	case detailCost:
		m.detailRows.clampScroll(m.detailLen(), m.detailPageRows())
	default:
		m.detailRows.show(m.detailLen(), m.detailPageRows())
	}
	if m.detail == detailDay {
		m.daySKUs.clampScroll(len(m.detailSKURows()), m.daySKUPageRows())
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
