package tui

import (
	"strings"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Column widths of numeric table cells.
const (
	colDate  = 10
	colNum   = 12
	colShare = 7
	labelW   = 16
)

// dayListW is the width a list of days needs: the date, two amounts and a
// note such as "today, provisional".
const dayListW = 4 + 1 + colDate + 1 + colNum + 1 + colNum + 2 + 24

// maxTopRepos bounds the Overview ranking; Repositories lists the rest.
const maxTopRepos = 10

// bodyHeight is the number of lines between the header and the warnings.
func (m *Model) bodyHeight() int {
	return m.height - 4 - len(m.warningLines(m.width))
}

// pageRows returns the number of visible rows in the current list.
func (m *Model) pageRows() int {
	switch {
	case m.detail != detailNone:
		return m.detailPageRows()
	case m.tab == tabDaily:
		return m.dailyRows()
	case m.tab == tabRepos:
		return m.repoPageRows()
	case m.tab == tabCosts:
		return m.costPageRows()
	}
	return 1
}

// dailyPair lays out the Daily chart and the list of days.
func (m *Model) dailyPair(w, h int) pair {
	return pairLayout(w, h, m.dayLen()+1, dayListW)
}

// repoTrendPair lays out a repository's chart and its list of days.
func (m *Model) repoTrendPair(w, h int) pair {
	n := 0
	if r := m.report(); r != nil {
		n = len(r.Days)
	}
	return pairLayout(w, h, n+1, dayListW)
}

// dailyRows is the number of visible rows in the Daily list.
func (m *Model) dailyRows() int {
	return listRows(m.dailyPair(m.width, m.bodyHeight()).listH, 0)
}

func (m *Model) detailPageRows() int {
	h := m.bodyHeight()
	if m.detail == detailDay {
		return listRows(h, 1)
	}
	return listRows(m.repoTrendPair(m.width, h).listH, 0)
}

func (m *Model) repoPageRows() int {
	return listRows(m.bodyHeight(), len(m.selectedNameLines(m.width-4)))
}

// maxNameLines bounds the lines used for the selected repository's name.
const maxNameLines = 3

// selectedNameLines shows the full name of the selected repository, wrapped
// to w columns, so trimmed names in the table stay readable.
func (m *Model) selectedNameLines(w int) []string {
	rows := m.repoRows()
	if len(rows) == 0 {
		return nil
	}
	name := m.repoName(rows[clamp(m.repos.cursor, 0, len(rows)-1)].Name)
	lines := wrap(m.cat.T("repos.selected", "name", name), w)
	if len(lines) > maxNameLines {
		lines = lines[:maxNameLines]
		lines[maxNameLines-1] = truncate(lines[maxNameLines-1]+"  ", w) // mark the cut
	}
	return lines
}

func (m *Model) costPageRows() int {
	if m.report() == nil {
		return 1
	}
	l := m.costsLayout(m.width, m.bodyHeight())
	return listRows(l.tableH, l.hintLines())
}

// chart draws the daily series ps in a box w columns wide and h lines
// high: bars for daily values, a line for running totals. The title gives
// the metric, then name when it is not empty, the largest value when the
// value axis does not fit and the selected day's exact value. A long name
// is shortened first, so the values stay in the title. focused marks a
// chart that shares the focused list's selection.
func (m *Model) chart(title, name string, ps []point, sel, w, h int, focused bool) []string {
	spec := chartSpec{points: ps, sel: sel, line: m.cumulative, usd: m.metric == metricNet,
		unit: " " + m.cat.T("unit.minutes")}
	lines, compact := plot(spec, w-4, boxLines(max(chartBoxMin, h)))
	var values string
	if top := scaleMax(ps); compact && top.Sign() > 0 {
		values += " · " + m.cat.T("chart.max", "value", m.metricValue(usage.Measure{Value: top}))
	}
	if r := m.report(); sel >= 0 && sel < len(ps) && ps[sel].started && r != nil && sel < len(r.Days) {
		values += " · " + m.cat.T("chart.selected", "date", m.cat.Date(r.Days[sel].Date), "value", m.metricValue(ps[sel].value))
	}
	if name != "" {
		// panelBox fits a title in w-6 columns.
		room := w - 6 - width(title) - width(values) - width(" · ")
		title += " · " + truncate(name, max(minNameW, room))
	}
	return panelBox(title+values, lines, w, focused, "")
}

// minNameW is the fewest columns a shortened name keeps in a chart title.
const minNameW = 8

// chartAndList renders a chart and a list box laid out by p. A chart with
// no height is left out. The chart and the list share one selection, so
// they share the focus too.
func (m *Model) chartAndList(p pair, title, name string, ps []point, sel int, list []string, focused bool) []string {
	var out []string
	if p.chartH > 0 {
		out = m.chart(title, name, ps, sel, p.chartW, p.chartH, focused)
	}
	if p.beside {
		return beside(out, list, p.chartW)
	}
	return append(out, list...)
}

// --- Overview ---

func (m *Model) overviewBody(w, h int) []string {
	r := m.report()
	repos := len(m.repoRowsBy(false))
	if w >= wideWidth {
		// The summary and the ranking side by side, the chart below them.
		lw := w / 2
		summary := m.summaryLines(r, lw, summaryMax(h))
		n := len(summary)
		if t := min(repos, maxTopRepos); t > n && h-t-2 >= 2*chartComfort {
			n = t // tall terminals show more of the ranking
		}
		top := m.topRepoLines(n, w-lw-4)
		for len(summary) < n {
			summary = append(summary, "")
		}
		for len(top) < n {
			top = append(top, "")
		}
		out := beside(box(m.cat.T("overview.this_month"), summary, lw), box(m.topTitle(), top, w-lw), lw)
		if rest := h - len(out); rest >= chartBoxMin {
			out = append(out, m.chart(m.metricLabel(), "", m.dayPoints(), m.selectedDay(), w, rest, false)...)
		}
		return out
	}
	// One column: the summary, the chart, then the ranking. The chart gets
	// the rows the ranking does not need.
	out := box(m.cat.T("overview.this_month"), m.summaryLines(r, w, summaryMax(h)), w)
	rest := h - len(out)
	if rest < chartBoxMin {
		return out
	}
	topH := 0
	if rest >= chartBoxMin+3 {
		need := max(1, min(repos, maxTopRepos)) + 2
		topH = min(need, rest-max(chartBoxMin, rest/2))
		if topH < 3 {
			topH = 0
		}
	}
	out = append(out, m.chart(m.metricLabel(), "", m.dayPoints(), m.selectedDay(), w, rest-topH, false)...)
	if topH > 0 {
		out = append(out, box(m.topTitle(), m.topRepoLines(topH-2, w-4), w)...)
	}
	return out
}

// summaryMax returns how many summary lines to show in a body of h rows,
// leaving room for at least a one-row chart where possible.
func summaryMax(h int) int {
	if n := h - 2 - chartBoxMin; n >= 2 {
		return n
	}
	return max(2, h-2)
}

func (m *Model) topTitle() string {
	return m.cat.T("overview.top_repos", "metric", m.metricName())
}

func (m *Model) metricName() string {
	if m.metric == metricNet {
		return m.cat.T("metric.net")
	}
	return m.cat.T("metric.minutes")
}

// summaryLines lists minutes, net cost, the forecast and budget progress
// in at most n lines. Minutes and net cost always stay; the forecast goes
// first, then the budget, when n is too small. Costs shows the budget too.
func (m *Model) summaryLines(r *usage.Report, w, n int) []string {
	label := func(key string) string { return padRight(m.cat.T(key), labelW) }
	sum := r.Summary.Totals
	lines := []string{
		label("summary.minutes") + bold(m.minutes(sum.Minutes)) + incompleteMark(sum),
		label("summary.net") + bold(m.usd(sum.Net)) + incompleteMark(sum),
	}
	var forecast, budget []string
	f := r.Forecast()
	switch {
	case f.Available:
		mark := ""
		if f.Incomplete {
			mark = warnText(" !")
		}
		end := r.Days[len(r.Days)-1].Date
		forecast = append(forecast, label("summary.forecast")+m.measure(f.Minutes, func(d usage.Decimal) string {
			return m.cat.T("forecast.value", "minutes", i18n.Rounded(d), "date", m.cat.Date(end))
		})+mark)
	case usage.PeriodOf(r.AsOf) == r.Period:
		forecast = append(forecast, label("summary.forecast")+faint(m.cat.T("forecast.later")))
	}
	if d := m.current().data; d != nil && d.Target != nil {
		for i, l := range m.budgetLines(r, d.Target, w-4-labelW, true) {
			if i == 0 {
				budget = append(budget, label("summary.budget")+l)
			} else {
				budget = append(budget, strings.Repeat(" ", labelW)+l)
			}
		}
	}
	if len(lines)+len(forecast)+len(budget) > n {
		forecast = nil
	}
	if len(lines)+len(budget) > n {
		budget = nil
	}
	return append(append(lines, forecast...), budget...)
}

// budgetLines shows progress against a local target in w columns: the
// text and its bar on one line when they fit, else the bar on a second line.
// Without withBar it shows only the text.
func (m *Model) budgetLines(r *usage.Report, target *usage.Decimal, w int, withBar bool) []string {
	b, err := r.Budget(target)
	if err != nil {
		return []string{m.cat.T("value.unknown")}
	}
	t := i18n.USD(b.Target)
	var s string
	switch b.State {
	case usage.BudgetUnknown:
		var out []string
		for _, l := range wrap(m.cat.T("budget.unknown", "target", t), w) {
			out = append(out, faint(l))
		}
		return out
	case usage.BudgetUnder, usage.BudgetAt:
		if b.HasPercent {
			s = m.cat.T("budget.under", "percent", i18n.Percent(b.Percent), "target", t, "remaining", i18n.USD(b.Remaining))
		} else {
			s = m.cat.T("budget.zero_within", "target", t)
		}
	case usage.BudgetOver:
		if b.HasPercent {
			s = warnText(m.cat.T("budget.over", "percent", i18n.Percent(b.Percent), "target", t, "excess", i18n.USD(b.Excess)))
		} else {
			s = warnText(m.cat.T("budget.zero_over", "target", t, "excess", i18n.USD(b.Excess)))
		}
	}
	if b.Understated {
		s += warnText(" !")
	}
	if !b.HasPercent || !withBar {
		return []string{s}
	}
	bar := func(n int) string {
		p := progress(b.Percent, n)
		if b.State == usage.BudgetOver {
			p = warnText(p)
		}
		return p
	}
	if barW := min(w-width(s)-3, 20); barW >= 10 {
		return []string{bar(barW) + " " + s}
	}
	return []string{s, bar(clamp(w-2, 1, 20))}
}

// topRepoLines lists up to n repositories by the active metric with their
// share.
func (m *Model) topRepoLines(n, w int) []string {
	rows := m.repoRowsBy(false) // Overview always ranks by the metric
	if len(rows) == 0 {
		return []string{faint(m.cat.T("repos.none"))}
	}
	rows = rows[:min(n, len(rows))]
	total := m.value(m.report().Summary.Totals)
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = m.repoName(r.Name)
	}
	nameW := nameWidth(names, 8, max(8, w-colNum-colShare-2))
	var out []string
	for _, r := range rows {
		out = append(out, padRight(m.repoName(r.Name), nameW)+" "+
			padLeft(m.metricValue(m.value(r.Totals)), colNum)+" "+
			padLeft(share(m.value(r.Totals), total), colShare-1))
	}
	return out
}

// dayPoints returns the report's daily series in the active metric.
func (m *Model) dayPoints() []point {
	r := m.report()
	return m.chartPoints(r.Days, func(i int) usage.Totals { return r.Days[i].Totals }, func(i int) bool { return r.Days[i].Empty() })
}

// --- Daily ---

func (m *Model) dailyBody(w, h int) []string {
	if m.detail == detailDay {
		return m.dayDetailBody(w, h)
	}
	r := m.report()
	p := m.dailyPair(w, h)
	dayTotals := func(i int) usage.Totals { return r.Days[i].Totals }
	mins, ok := seriesOf(metricMinutes, m.cumulative, r.Days, dayTotals)
	nets, _ := seriesOf(metricNet, m.cumulative, r.Days, dayTotals)
	cum := ""
	if m.cumulative {
		cum = m.cat.T("column.cumulative_suffix")
	}
	header := " " + padRight(m.cat.T("column.date"), colDate) + " " +
		padLeft(m.cat.T("column.minutes")+cum, colNum) + " " +
		padLeft(m.cat.T("column.net")+cum, colNum) + "  " + m.cat.T("column.note")
	lines := []string{faint(header)}
	rows := m.dayRows()
	page := listRows(p.listH, 0)
	focused := m.focused() == panelDays
	for i := m.days.offset; i < min(len(rows), m.days.offset+page); i++ {
		d := &r.Days[rows[i]]
		minutes, net := "", ""
		if ok[rows[i]] {
			minutes, net = m.minutes(mins[rows[i]]), m.usd(nets[rows[i]])
		}
		mark := rowPlain
		if i == m.days.cursor {
			mark = rowSelected
			if d.Known() {
				mark = rowOpens // only started days have repositories to show
			}
		}
		cells := padRight(m.cat.Date(d.Date), colDate) + " " + padLeft(minutes, colNum) + " " + padLeft(net, colNum) + "  " + m.dayNote(d)
		lines = append(lines, row(mark, focused, cells))
	}
	title := m.cat.T("daily.title", "month", m.cat.Month(m.period))
	if m.sortByMetric {
		title += " · " + m.cat.T("sort.by_metric", "metric", m.metricName())
	}
	list := panelBox(title, lines, p.listW, focused, m.rangeLabel(m.days.offset, page, len(rows)))
	return m.chartAndList(p, m.metricLabel(), "", m.dayPoints(), m.selectedDay(), list, focused)
}

// dayNote explains the state of a day in words, not only by color.
func (m *Model) dayNote(d *usage.Day) string {
	var notes []string
	switch {
	case !d.Known():
		return faint(m.cat.T("day.future"))
	case d.Status == usage.DayProvisional:
		notes = append(notes, accent(m.cat.T("day.provisional")))
	}
	if d.Empty() {
		notes = append(notes, faint(m.cat.T("day.empty")))
	}
	if d.Incomplete {
		notes = append(notes, warnText("! "+m.cat.T("day.incomplete")))
	}
	return strings.Join(notes, " · ")
}

func (m *Model) dayDetailBody(w, h int) []string {
	r := m.report()
	d := &r.Days[m.selectedDay()]
	rows := m.dayRepoRows()
	total := m.value(d.Totals)
	showShare := share(total, total) != "" // hidden when the day's total is zero
	avail := w - 4 - 2 - 2*(colNum+1)
	if showShare {
		avail -= colShare + 1
	}
	names := []string{m.cat.T("column.repository")}
	for _, rt := range rows {
		names = append(names, m.repoName(rt.Name))
	}
	nameW := nameWidth(names, 12, avail)
	header := " " + padRight(m.cat.T("column.repository"), nameW) + " " +
		padLeft(m.cat.T("column.minutes"), colNum) + " " + padLeft(m.cat.T("column.net"), colNum)
	if showShare {
		header += " " + padLeft(m.cat.T("column.share"), colShare)
	}
	lines := []string{
		m.cat.T("detail.day_total", "minutes", m.minutes(d.Minutes), "net", m.usd(d.Net)) + incompleteMark(d.Totals),
		faint(header),
	}
	if len(rows) == 0 {
		lines = append(lines, faint(" "+m.cat.T("day.empty")))
	}
	// The rows open nothing, so the list scrolls without a selection.
	page := listRows(h, 1)
	for i := m.detailRows.offset; i < min(len(rows), m.detailRows.offset+page); i++ {
		rt := rows[i]
		cells := padRight(m.repoName(rt.Name), nameW) + " " + padLeft(m.minutes(rt.Minutes), colNum) + " " + padLeft(m.usd(rt.Net), colNum)
		if showShare {
			cells += " " + padLeft(share(m.value(rt.Totals), total), colShare)
		}
		lines = append(lines, row(rowPlain, false, cells))
	}
	title := m.cat.T("detail.day_title", "date", m.cat.Date(d.Date), "metric", m.metricName())
	return panelBox(title, lines, w, m.focused() == panelDayRepos, m.rangeLabel(m.detailRows.offset, page, len(rows)))
}

// --- Repositories ---

func (m *Model) reposBody(w, h int) []string {
	if m.detail == detailRepo {
		return m.repoDetailBody(w, h)
	}
	rows := m.repoRows()
	total := m.value(m.report().Summary.Totals)
	names := []string{m.cat.T("column.repository")}
	for _, rp := range rows {
		names = append(names, m.repoName(rp.Name))
	}
	nameW := nameWidth(names, 12, w-4-2-2*(colNum+1)-colShare-1)
	header := " " + padRight(m.cat.T("column.repository"), nameW) + " " +
		padLeft(m.cat.T("column.minutes"), colNum) + " " + padLeft(m.cat.T("column.net"), colNum) + " " +
		padLeft(m.cat.T("column.share"), colShare)
	lines := []string{faint(header)}
	if len(rows) == 0 {
		lines = append(lines, faint(" "+m.cat.T("repos.none")))
	}
	nameLines := m.selectedNameLines(w - 4)
	page := listRows(h, len(nameLines))
	focused := m.focused() == panelRepos
	for i := m.repos.offset; i < min(len(rows), m.repos.offset+page); i++ {
		rp := rows[i]
		name := padRight(m.repoName(rp.Name), nameW)
		if rp.Unattributed() {
			name = faint(name)
		}
		cells := name + " " + padLeft(m.minutes(rp.Minutes), colNum) + " " + padLeft(m.usd(rp.Net), colNum) + " " +
			padLeft(share(m.value(rp.Totals), total), colShare)
		mark := rowPlain
		if i == m.repos.cursor {
			mark = rowOpens
		}
		lines = append(lines, row(mark, focused, cells))
	}
	for _, l := range nameLines {
		lines = append(lines, faint(l))
	}
	order := m.cat.T("sort.by_metric", "metric", m.metricName())
	if m.sortByName {
		order = m.cat.T("sort.by_name")
	}
	return panelBox(m.cat.T("repos.title", "count", itoa(len(rows)))+" · "+order, lines, w, focused, m.rangeLabel(m.repos.offset, page, len(rows)))
}

func (m *Model) repoDetailBody(w, h int) []string {
	rp := m.detailRepository()
	if rp == nil {
		return []string{faint(m.cat.T("repos.none"))}
	}
	r := m.report()
	ps := m.chartPoints(r.Days, func(i int) usage.Totals { return rp.Daily[i] }, func(i int) bool { return rp.Daily[i].Rows == 0 })
	p := m.repoTrendPair(w, h)
	header := " " + padRight(m.cat.T("column.date"), colDate) + " " +
		padLeft(m.cat.T("column.minutes"), colNum) + " " + padLeft(m.cat.T("column.net"), colNum)
	lines := []string{faint(header)}
	page := listRows(p.listH, 0)
	focused := m.focused() == panelRepoDays
	for i := m.detailRows.offset; i < min(len(r.Days), m.detailRows.offset+page); i++ {
		d := &r.Days[i]
		minutes, net, note := "", "", m.dayNote(d)
		if d.Known() {
			t := rp.Daily[i]
			minutes, net = m.minutes(t.Minutes), m.usd(t.Net)
			if t.Rows == 0 {
				note = faint(m.cat.T("day.empty"))
			}
		}
		cells := padRight(m.cat.Date(d.Date), colDate) + " " + padLeft(minutes, colNum) + " " + padLeft(net, colNum) + "  " + note
		mark := rowPlain
		if i == m.detailRows.cursor {
			mark = rowSelected // the day drives the chart marker; Enter opens nothing
		}
		lines = append(lines, row(mark, focused, cells))
	}
	list := panelBox(m.cat.T("detail.repo_title", "name", m.repoName(rp.Name)), lines, p.listW, focused,
		m.rangeLabel(m.detailRows.offset, page, len(r.Days)))
	return m.chartAndList(p, m.metricLabel(), m.repoName(rp.Name), ps, m.detailRows.cursor, list, focused)
}

// --- Costs ---

// Detail levels of the Costs summary, from the most complete.
const (
	costsFull    = iota // amounts, the budget and notes
	costsNoNotes        // amounts and the budget
	costsMinimal        // amounts and one budget line, without its bar
	costsCompact        // the amounts on one line, then the budget line
	costsTotals         // only the amounts, on one line
	costsLevels
)

// costsSummary lists gross, discounts and net cost, then the local budget,
// for a box w columns wide. At costsFull it adds how to set a budget and
// what the amounts mean; short terminals leave the notes to the help.
func (m *Model) costsSummary(w, level int) []string {
	notes := level == costsFull
	r := m.report()
	sum := r.Summary.Totals
	label := func(key string) string { return padRight(m.cat.T(key), labelW) }
	amount := func(v usage.Measure) string { return padLeft(m.usd(v), colNum) }
	indent := strings.Repeat(" ", labelW)
	var lines []string
	if level >= costsCompact {
		lines = []string{m.costsTotalsLine(w - 4)}
	} else {
		lines = []string{
			label("costs.gross") + amount(sum.Gross),
			label("costs.discounts") + amount(sum.Discount),
			label("costs.net") + bold(amount(sum.Net)) + incompleteMark(sum),
		}
	}
	d := m.current().data
	if level == costsTotals {
		return lines
	}
	if d.Target == nil {
		lines = append(lines, label("summary.budget")+faint(m.cat.T("budget.none")))
		if notes {
			lines = append(lines, faint(indent+m.cat.T("budget.setup")))
		}
	} else {
		for i, l := range m.budgetLines(r, d.Target, w-4-labelW, level < costsMinimal) {
			if i == 0 {
				lines = append(lines, label("summary.budget")+l)
			} else {
				lines = append(lines, indent+l)
			}
		}
		if notes {
			for _, l := range wrap(m.cat.T("budget.local_only"), w-4-labelW) {
				lines = append(lines, faint(indent+l))
			}
		}
	}
	if notes {
		for _, l := range wrap(m.cat.T("costs.note"), w-4) {
			lines = append(lines, faint(l))
		}
	}
	return lines
}

// costsLayout places the Costs summary and breakdown in w×h.
type costsLayout struct {
	beside   bool
	summaryW int      // width of the summary box
	summary  []string // summary lines
	tableW   int
	tableH   int  // total height of the breakdown box, 0 to leave it out
	hint     bool // the breakdown ends with the billing hint
}

// costsTableMin is the smallest breakdown box: a border, a header and a
// row. Below costsHintMin the billing hint is left to the key line.
const (
	costsTableMin = 4
	costsHintMin  = 7
)

func (m *Model) costsLayout(w, h int) costsLayout {
	l := costsLayout{summaryW: w, tableW: w}
	if w >= costsBesideWidth {
		l.beside, l.summaryW = true, clamp(w*2/5, 50, 72)
		l.tableW, l.tableH = w-l.summaryW, h
		for level := costsFull; level < costsLevels; level++ {
			if l.summary = m.costsSummary(l.summaryW, level); len(l.summary)+2 <= h {
				break
			}
		}
	} else {
		// Drop notes, then the budget bar, then fold the amounts into one
		// line and drop the budget, until the breakdown keeps a few rows.
		// The most complete summary that leaves the breakdown at least one
		// row is the fallback, so the breakdown stays reachable at every
		// supported size.
		want := min(costsHintMin, len(m.costRows())+3+m.billingHintLines())
		var fallback []string
		for level := costsFull; level < costsLevels; level++ {
			l.summary = m.costsSummary(w, level)
			rest := h - len(l.summary) - 2
			if rest >= want {
				fallback = nil
				break
			}
			if fallback == nil && rest >= costsTableMin {
				fallback = l.summary
			}
		}
		if fallback != nil {
			l.summary = fallback
		}
		if rest := h - len(l.summary) - 2; rest >= costsTableMin {
			l.tableH = rest
		}
	}
	l.hint = m.cfg.OpenBilling != nil && l.tableH >= costsHintMin
	return l
}

// costsTotalsLine shows gross, discounts and net cost on one line of at
// most w columns, or only the net cost when they do not fit.
func (m *Model) costsTotalsLine(w int) string {
	sum := m.report().Summary.Totals
	net := m.cat.T("costs.net") + " " + bold(m.usd(sum.Net)) + incompleteMark(sum)
	all := m.cat.T("costs.gross") + " " + m.usd(sum.Gross) + " · " +
		m.cat.T("costs.discounts") + " " + m.usd(sum.Discount) + " · " + net
	if width(all) <= w {
		return all
	}
	return net
}

// hintLines is the number of lines the billing hint takes.
func (l costsLayout) hintLines() int {
	if l.hint {
		return 1
	}
	return 0
}

// billingHintLines is the number of lines the billing hint needs.
func (m *Model) billingHintLines() int {
	if m.cfg.OpenBilling != nil {
		return 1
	}
	return 0
}

func (m *Model) costsBody(w, h int) []string {
	l := m.costsLayout(w, h)
	summary := box(m.cat.T("costs.title", "month", m.cat.Month(m.period)), l.summary, l.summaryW)
	if l.tableH == 0 {
		return summary
	}
	page := listRows(l.tableH, l.hintLines())
	table := panelBox(m.cat.T("costs.breakdown"), m.costsTable(l), l.tableW, m.focused() == panelCostItems,
		m.rangeLabel(m.skus.offset, page, len(m.costRows())))
	if l.beside {
		return beside(summary, table, l.summaryW)
	}
	return append(summary, table...)
}

// costsTable lists categories, then SKUs, in the breakdown box of l. The
// rows open nothing, so the table scrolls without a selection.
func (m *Model) costsTable(l costsLayout) []string {
	rows := m.costRows()
	names := []string{m.cat.T("column.item")}
	qtys := []string{m.cat.T("column.quantity")}
	amounts := [3][]string{{m.cat.T("column.gross")}, {m.cat.T("column.discounts")}, {m.cat.T("column.net")}}
	for _, cr := range rows {
		names = append(names, m.costRowName(cr))
		qtys = append(qtys, m.costRowQuantity(cr))
		for j, v := range []usage.Measure{cr.totals.Gross, cr.totals.Discount, cr.totals.Net} {
			amounts[j] = append(amounts[j], m.usd(v))
		}
	}
	// Amounts are colNum columns wide when every item and quantity still
	// fits, else narrower down to their widest value, so narrow terminals
	// never cut the net cost. Item and quantity share the rest, each up to
	// its widest value, so short labels do not push the amounts away.
	// Widths come from every row, so they stay put while scrolling.
	inner := l.tableW - 4 - 1 - 2 // border, cursor, incomplete mark
	need := nameWidth(names, 10, 1<<20) + 1 + nameWidth(qtys, 8, 1<<20)
	var amtW [3]int
	used := 0
	for pad := colNum; pad >= 0; pad-- {
		used = 0
		for j := range amtW {
			amtW[j] = max(pad, nameWidth(amounts[j], 1, 1<<20))
			used += amtW[j] + 1
		}
		if inner-used-1 >= need {
			break
		}
	}
	avail := inner - used - 1
	itemW := nameWidth(names, 10, max(10, avail-8))
	qtyW := max(1, min(nameWidth(qtys, 8, 1<<20), avail-itemW))
	header := " " + padRight(names[0], itemW) + " " + padLeft(qtys[0], qtyW)
	for j := range amtW {
		header += " " + padLeft(amounts[j][0], amtW[j])
	}
	table := []string{faint(header)}
	page := listRows(l.tableH, l.hintLines())
	for i := m.skus.offset; i < min(len(rows), m.skus.offset+page); i++ {
		cr := rows[i]
		name := padRight(names[i+1], itemW)
		if cr.sku == nil {
			name = bold(name)
		}
		cells := name + " " + padLeft(qtys[i+1], qtyW)
		for j := range amtW {
			cells += " " + padLeft(amounts[j][i+1], amtW[j])
		}
		table = append(table, row(rowPlain, false, cells+incompleteMark(cr.totals)))
	}
	if l.hint {
		table = append(table, faint(m.cat.T("costs.billing_hint")))
	}
	return table
}

// costRowQuantity is the quantity of a SKU with its unit, the runner
// minutes of the runner category, or "" for other categories, whose SKUs
// may use different units.
func (m *Model) costRowQuantity(cr costRow) string {
	switch {
	case cr.sku != nil:
		return m.measure(cr.sku.Quantity, i18n.Number) + " " + sanitize(cr.sku.Unit)
	case cr.category == usage.CategoryRunner:
		return m.minutes(cr.totals.Minutes) + " " + m.cat.T("unit.minutes")
	}
	return ""
}

// costRowName is the label of a category or an indented SKU.
func (m *Model) costRowName(cr costRow) string {
	if cr.sku == nil {
		return m.cat.T("category." + string(cr.category))
	}
	return "  " + sanitize(cr.sku.SKU)
}

func itoa(n int) string { return i18n.Number(usage.NewDecimal(int64(n))) }
