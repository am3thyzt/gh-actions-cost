package tui

import (
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Content lines of the selected day's summary on Overview: a compact form,
// the core values, and the core values with the previous-day change and
// the share of the month.
const (
	dayCompact = 3
	dayCore    = 5
	dayFull    = 7
)

// dayWeekPage is how many days PgDn and PgUp move on the Overview chart.
const dayWeekPage = 7

// overviewLayout places the Overview panels: the monthly summary and the
// top repositories, the chart below them, then the selected day's summary
// and its repositories. Wide terminals put each pair side by side.
//
// Sizes depend only on the terminal, the month's report and its busiest
// day, not on the selected day, so the panels stay put while the
// selection moves.
type overviewLayout struct {
	wide    bool
	leftW   int      // width of the left column of a wide layout
	summary []string // monthly summary lines
	// topRows is the visible rows of the top repositories, 0 to leave the
	// box out.
	topRows int
	// chartH is the total height of the chart box, 0 to leave it out.
	chartH int
	// dayLines is the content lines of the day summary, 0 to leave the
	// day panels out; Enter on the chart then shows the day's details.
	dayLines int
	// dayRows is the visible rows of the day's repositories below their
	// header, 0 to leave the box out.
	dayRows int
}

// overviewLayout lays out Overview in w×h for the current report.
func (m *Model) overviewLayout(w, h int) overviewLayout {
	r := m.report()
	l := overviewLayout{wide: w >= wideWidth}
	if r == nil {
		return l
	}
	sumW := w
	if l.wide {
		l.leftW = w / 2
		sumW = l.leftW
	}
	topNeed := max(1, len(m.topRepoRows()))
	dayNeed := max(1, min(m.busiestDayRepos(r), maxTopRepos))
	sumLines := 2
	fit := func(c *overviewLayout) {
		c.summary = m.summaryLines(r, sumW, sumLines)
		if c.wide {
			// A row beside the summary or the day summary costs no height.
			c.topRows = max(c.topRows, min(topNeed, len(c.summary)))
			if c.dayLines > 0 {
				c.dayRows = max(c.dayRows, min(dayNeed, c.dayLines-1))
			}
		}
		c.chartH = h - c.topHeight() - c.dayHeight()
	}
	fit(&l)
	if l.chartH < chartBoxMin {
		// Only the monthly totals fit.
		sumLines = max(2, h-2)
		l = overviewLayout{wide: l.wide, leftW: l.leftW}
		l.summary = m.summaryLines(r, sumW, sumLines)
		if l.wide {
			l.topRows = min(topNeed, len(l.summary))
		}
		return l
	}
	// Grow the panels in order of use while the chart keeps the rows the
	// step needs: a few rows of the ranking, the day's values, then full
	// lists and the rest of the summary. Every row left goes to the chart.
	try := func(minChart int, grow func(c *overviewLayout), lines int) {
		c, keep := l, sumLines
		if lines > 0 {
			sumLines = lines
		}
		grow(&c)
		fit(&c)
		if c.chartH >= minChart {
			l = c
		} else {
			sumLines = keep
		}
	}
	top := func(n int) func(*overviewLayout) {
		return func(c *overviewLayout) { c.topRows = max(c.topRows, min(topNeed, n)) }
	}
	day := func(n int) func(*overviewLayout) {
		return func(c *overviewLayout) { c.dayLines = max(c.dayLines, n) }
	}
	dayRows := func(n int) func(*overviewLayout) {
		return func(c *overviewLayout) { c.dayRows = max(c.dayRows, min(dayNeed, n)) }
	}
	none := func(*overviewLayout) {}
	try(chartBoxMin, top(1), 0)
	try(chartBoxMin, top(2), 0)
	try(chartSmall, day(dayCompact), 0)
	try(chartSmall, top(3), 0)
	try(chartComfort, none, 1<<10)
	try(chartComfort, day(dayCore), 0)
	try(chartComfort, dayRows(3), 0)
	try(chartComfort, func(c *overviewLayout) { top(5)(c); dayRows(5)(c) }, 0)
	try(chartComfort, day(dayFull), 0)
	try(chartComfort, func(c *overviewLayout) { top(topNeed)(c); dayRows(dayNeed)(c) }, 0)
	return l
}

// chartSmall is the smallest Overview chart that comes with the day
// summary: three rows of bars.
const chartSmall = 6

// topHeight is the height of the monthly summary and the ranking.
func (l overviewLayout) topHeight() int {
	if l.wide {
		return max(len(l.summary), l.topRows) + 2
	}
	h := len(l.summary) + 2
	if l.topRows > 0 {
		h += l.topRows + 2
	}
	return h
}

// dayHeight is the height of the day summary and the day's repositories.
func (l overviewLayout) dayHeight() int {
	switch {
	case l.dayLines == 0:
		return 0
	case l.wide && l.dayRows > 0:
		return max(l.dayLines, l.dayRows+1) + 2
	case l.dayRows > 0:
		return l.dayLines + 2 + l.dayRows + 3
	}
	return l.dayLines + 2
}

// busiestDayRepos is the most repositories any day of r has.
func (m *Model) busiestDayRepos(r *usage.Report) int {
	n := 0
	for i := range r.Days {
		n = max(n, len(r.Days[i].Repositories))
	}
	return n
}

func (m *Model) overviewBody(w, h int) []string {
	l := m.overviewLayout(w, h)
	f := m.focused()
	var out []string
	if l.wide {
		n := max(len(l.summary), l.topRows)
		out = beside(box(m.cat.T("overview.this_month"), padLines(l.summary, n), l.leftW),
			m.topReposBox(l.topRows, n, w-l.leftW, f == panelOverviewTop), l.leftW)
	} else {
		out = box(m.cat.T("overview.this_month"), l.summary, w)
		if l.topRows > 0 {
			out = append(out, m.topReposBox(l.topRows, l.topRows, w, f == panelOverviewTop)...)
		}
	}
	if l.chartH > 0 {
		out = append(out, m.chart(m.metricLabel(), "", m.dayPoints(), m.overviewDay(), w, l.chartH, f == panelOverviewChart)...)
	}
	if l.dayLines == 0 {
		return out
	}
	focused := f == panelOverviewDayRepos
	switch {
	case l.wide && l.dayRows > 0:
		n := max(l.dayLines, l.dayRows+1)
		out = append(out, beside(
			box(m.cat.T("overview.day_title"), padLines(m.daySummaryLines(m.overviewDay(), l.dayLines, l.leftW-4), n), l.leftW),
			m.dayReposBox(l.dayRows, n, w-l.leftW, focused), l.leftW)...)
	default:
		out = append(out, box(m.cat.T("overview.day_title"), padLines(m.daySummaryLines(m.overviewDay(), l.dayLines, w-4), l.dayLines), w)...)
		if l.dayRows > 0 {
			out = append(out, m.dayReposBox(l.dayRows, l.dayRows+1, w, focused)...)
		}
	}
	return out
}

// padLines pads lines with blank lines to n lines.
func padLines(lines []string, n int) []string {
	for len(lines) < n {
		lines = append(lines, "")
	}
	return lines
}

// topRepoRows returns the Overview ranking: up to maxTopRepos repositories
// by the active metric, whatever the Repositories sort.
func (m *Model) topRepoRows() []*usage.Repository {
	rows := m.repoRowsBy(false)
	return rows[:min(len(rows), maxTopRepos)]
}

// topReposBox draws the ranking with page visible rows in a box of n
// content lines and w columns. A selected row opens the repository's
// daily trend.
func (m *Model) topReposBox(page, n, w int, focused bool) []string {
	rows := m.topRepoRows()
	var lines []string
	if len(rows) == 0 {
		lines = []string{faint(" " + m.cat.T("repos.none"))}
	}
	total := m.value(m.report().Summary.Totals)
	// The ranking has no header, so minutes carry their unit.
	names := make([]string, len(rows))
	values := make([]string, len(rows))
	for i, rp := range rows {
		names[i] = m.repoName(rp.Name)
		values[i] = m.metricValueUnit(m.value(rp.Totals))
	}
	valW := nameWidth(values, colNum, 1<<20)
	nameW := nameWidth(names, 8, max(8, w-4-1-valW-colShare-2))
	for i := m.topRepos.offset; i < min(len(rows), m.topRepos.offset+page); i++ {
		rp := rows[i]
		name := padRight(names[i], nameW)
		if rp.Unattributed() {
			name = faint(name)
		}
		mark := rowPlain
		if i == m.topRepos.cursor {
			mark = rowOpens
		}
		lines = append(lines, row(mark, focused, name+" "+padLeft(values[i], valW)+" "+
			padLeft(share(m.value(rp.Totals), total), colShare-1)))
	}
	return panelBox(m.topTitle(), padLines(lines, n), w, focused, m.rangeLabel(m.topRepos.offset, page, len(rows)))
}

// dayReposBox draws the selected day's repositories with page visible rows
// below a header, in a box of n content lines and w columns. A selected
// row opens the day's details with that repository selected.
func (m *Model) dayReposBox(page, n, w int, focused bool) []string {
	r := m.report()
	d := &r.Days[m.overviewDay()]
	rows := m.dayRepoRows()
	total := m.value(d.Totals)
	names := []string{m.cat.T("column.repository")}
	for _, rt := range rows {
		names = append(names, m.repoName(rt.Name))
	}
	nameW := nameWidth(names, 8, max(8, w-4-1-colNum-colShare-2))
	col := m.cat.T("tui.column.minutes")
	if m.metric == metricNet {
		col = m.cat.T("tui.column.net")
	}
	lines := []string{faint(" " + padRight(names[0], nameW) + " " + padLeft(col, colNum) + " " + padLeft(m.cat.T("column.share"), colShare-1))}
	if len(rows) == 0 {
		lines = append(lines, faint(" "+m.cat.T("day.empty")))
	}
	for i := m.dayRepos.offset; i < min(len(rows), m.dayRepos.offset+page); i++ {
		rt := rows[i]
		name := padRight(names[i+1], nameW)
		if rt.Unattributed() {
			name = faint(name)
		}
		mark := rowPlain
		if i == m.dayRepos.cursor {
			mark = rowOpens
		}
		lines = append(lines, row(mark, focused, name+" "+padLeft(m.metricValue(m.value(rt.Totals)), colNum)+" "+
			padLeft(share(m.value(rt.Totals), total), colShare-1)))
	}
	title := m.cat.T("detail.day_title", "date", m.cat.Date(d.Date), "metric", m.metricName())
	return panelBox(title, padLines(lines, n), w, focused, m.rangeLabel(m.dayRepos.offset, page, len(rows)))
}

// weekdayKeys are the catalog keys of weekday names, by time.Weekday.
var weekdayKeys = [7]string{
	"day.weekday_sun", "day.weekday_mon", "day.weekday_tue", "day.weekday_wed",
	"day.weekday_thu", "day.weekday_fri", "day.weekday_sat",
}

// dayLabel is a UTC day with its weekday, such as "Mon, Jun 8".
func (m *Model) dayLabel(t time.Time) string {
	t = t.UTC()
	return m.cat.T("day.with_weekday", "weekday", m.cat.T(weekdayKeys[t.Weekday()]), "date", m.cat.Date(t))
}

// daySummaryLines describes day index i in at most n lines of w columns: the date and state, the day's and month-to-date minutes and net
// cost, gross cost and discounts, and how many repositories ran. With
// dayFull lines it adds the change from the previous day and the share of
// the month in the active metric, each only when it is defined.
func (m *Model) daySummaryLines(i, n, w int) []string {
	r := m.report()
	d := &r.Days[i]
	head := bold(m.dayLabel(d.Date))
	if note := m.dayNote(d); note != "" {
		head += "  " + note
	}
	if !d.Known() {
		return []string{head}
	}
	upTo := func(met metric) usage.Measure {
		vals, _ := seriesOf(met, true, r.Days, func(j int) usage.Totals { return r.Days[j].Totals })
		return vals[i]
	}
	mtdMin, mtdNet := upTo(metricMinutes), upTo(metricNet)
	// A day's totals are understated when the day is; the running totals
	// when any day up to it is.
	mtdMark := ""
	for j := 0; j <= i; j++ {
		if r.Days[j].Incomplete {
			mtdMark = warnText(" !")
			break
		}
	}
	mark := incompleteMark(d.Totals)
	count := itoa(len(d.Repositories))
	unit := " " + m.cat.T("unit.minutes")
	if n < dayCore {
		lines := []string{
			head,
			m.minutes(d.Minutes) + unit + " · " + m.usd(d.Net) + mark + "  " +
				faint(m.cat.T("overview.to_date", "value", m.minutes(mtdMin)+unit+" · "+m.usd(mtdNet))) + mtdMark,
			m.cat.T("costs.gross") + " " + m.usd(d.Gross) + " · " + m.cat.T("costs.discounts") + " " + m.usd(d.Discount) +
				" · " + m.cat.T("overview.repo_count", "count", count),
		}
		return lines[:min(n, len(lines))]
	}
	label := func(key string) string { return padRight(m.cat.T(key), labelW) }
	lines := []string{
		head,
		label("tui.summary.minutes") + bold(m.minutesUnit(d.Minutes)) + mark + "  " +
			faint(m.cat.T("overview.to_date", "value", m.minutesUnit(mtdMin))) + mtdMark,
		label("tui.summary.net") + bold(m.usd(d.Net)) + mark + "  " +
			faint(m.cat.T("overview.to_date", "value", m.usd(mtdNet))) + mtdMark,
		label("costs.gross") + m.usd(d.Gross) + " · " + m.cat.T("costs.discounts") + " " + m.usd(d.Discount),
		label("overview.repositories") + count,
	}
	if n >= dayFull {
		if c := m.previousDayChange(r, i); c != "" {
			lines = append(lines, label("overview.previous_day")+c)
		}
		if s := share(m.value(d.Totals), m.value(r.Summary.Totals)); s != "" {
			lines = append(lines, label("overview.month_share")+s)
		}
	}
	return lines
}

// previousDayChange is how the active metric of day i changed from the day
// before, with the percentage when the previous day is positive. It is ""
// for the first day of the month, whose previous day is in another report,
// and whenever either value is unknown.
func (m *Model) previousDayChange(r *usage.Report, i int) string {
	if i <= 0 || i >= len(r.Days) || !r.Days[i-1].Known() || !r.Days[i].Known() {
		return ""
	}
	cur, prev := m.value(r.Days[i].Totals), m.value(r.Days[i-1].Totals)
	if cur.Unknown || prev.Unknown {
		return ""
	}
	diff := cur.Value.Sub(prev.Value)
	format := func(d usage.Decimal) string {
		if m.metric == metricNet {
			return i18n.USD(d)
		}
		return i18n.Number(d) + " " + m.cat.T("unit.minutes")
	}
	s := signed(diff, format)
	if prev.Value.Sign() > 0 {
		if p, ok := usage.Share(diff, prev.Value); ok {
			s += " (" + signed(p, i18n.Percent) + ")"
		}
	}
	return s
}

// signed formats d with f and an explicit sign, such as "+40" or "-$0.12".
// A value that rounds to zero keeps no sign.
func signed(d usage.Decimal, f func(usage.Decimal) string) string {
	switch {
	case d.Sign() < 0:
		if s := f(d.Neg()); s != f(usage.Decimal{}) {
			return "-" + s
		}
	case d.Sign() > 0:
		if s := f(d); s != f(usage.Decimal{}) {
			return "+" + s
		}
	}
	return f(usage.Decimal{})
}

// lastStartedDay is the index of the latest day of r that has started, or
// -1.
func lastStartedDay(r *usage.Report) int {
	for i := len(r.Days) - 1; i >= 0; i-- {
		if r.Days[i].Known() {
			return i
		}
	}
	return -1
}

// overviewDay is the selected day as Overview shows it: never a day that
// has not started.
func (m *Model) overviewDay() int {
	r := m.report()
	if r == nil {
		return -1
	}
	return min(m.selectedDay(), lastStartedDay(r))
}

// moveDay moves the shared day selection by delta days in date order,
// within the days that have started, whatever the order of the Daily list.
func (m *Model) moveDay(delta int) {
	r := m.report()
	last := lastStartedDay(r)
	if last < 0 {
		return
	}
	m.selectDay(clamp(m.overviewDay()+delta, 0, last))
}

// selectDay selects day index i in the shared selection and keeps it
// visible in the Daily list.
func (m *Model) selectDay(i int) {
	m.days.cursor = m.dayRowOf(m.report(), i)
	m.days.show(m.dayLen(), m.dailyRows())
}

// snapOverviewDay moves a selection on a day that has not started, which
// Daily allows, to the latest day that has, as Overview shows it.
func (m *Model) snapOverviewDay() {
	if r := m.report(); r != nil {
		if d := m.overviewDay(); d >= 0 && d != m.selectedDay() {
			m.selectDay(d)
		}
	}
}

// followDay starts the day's repositories at the top when the selected
// day changes, and a day detail's SKUs when its repository changes.
func (m *Model) followDay() {
	if d := m.selectedDay(); d != m.dayReposOf {
		m.dayRepos, m.dayReposOf = list{}, d
	}
	var owner skuOwner
	if rt, ok := m.detailDayRepo(); ok {
		owner = skuOwner{day: m.selectedDay(), repo: rt.Name, ok: true}
	}
	if owner != m.daySKUsOf {
		m.daySKUs, m.daySKUsOf = list{}, owner
	}
}

// skuOwner is the day and repository whose SKUs a day detail shows.
type skuOwner struct {
	day  int
	repo string
	ok   bool
}
