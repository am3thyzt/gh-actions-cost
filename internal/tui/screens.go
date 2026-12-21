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
	case m.detail == detailDay && m.focused() == panelDaySKUs:
		return m.daySKUPageRows()
	case m.detail != detailNone:
		return m.detailPageRows()
	case m.tab == tabDaily:
		return m.dailyRows()
	case m.tab == tabRepos:
		return m.repoPageRows()
	case m.tab == tabCosts && m.focused() == panelCostsChart:
		return dayWeekPage
	case m.tab == tabCosts && m.focused() == panelCostRepos:
		return m.costReposPageRows()
	case m.tab == tabCosts:
		return m.costPageRows()
	case m.tab == tabOverview:
		l := m.overviewLayout(m.width, m.bodyHeight())
		switch m.focused() {
		case panelOverviewChart:
			return dayWeekPage
		case panelOverviewDayRepos:
			return max(1, l.dayRows)
		case panelOverviewTop:
			return max(1, l.topRows)
		}
	}
	return 1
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
	switch m.detail {
	case detailDay:
		return m.dayLayout(m.width, h).listRows()
	case detailCost:
		return listRows(m.costDetailH(), 0)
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
		values += " · " + m.cat.T("chart.max", "value", m.metricValueUnit(usage.Measure{Value: top}))
	}
	if r := m.report(); sel >= 0 && sel < len(ps) && ps[sel].started && r != nil && sel < len(r.Days) {
		values += " · " + m.cat.T("chart.selected", "date", m.cat.Date(r.Days[sel].Date), "value", m.metricValueUnit(ps[sel].value))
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

func (m *Model) topTitle() string {
	return m.cat.T("overview.top_repos", "metric", m.metricName())
}

func (m *Model) metricName() string {
	if m.metric == metricNet {
		return m.cat.T("tui.metric.net")
	}
	return m.cat.T("tui.metric.minutes")
}

// summaryLines lists minutes, net cost, the forecast and budget progress
// in at most n lines. Minutes and net cost always stay; the forecast goes
// first, then the budget, when n is too small. Costs shows the budget too.
func (m *Model) summaryLines(r *usage.Report, w, n int) []string {
	label := func(key string) string { return padRight(m.cat.T(key), labelW) }
	sum := r.Summary.Totals
	lines := []string{
		label("tui.summary.minutes") + bold(m.minutesUnit(sum.Minutes)) + incompleteMark(sum),
		label("tui.summary.net") + bold(m.usd(sum.Net)) + incompleteMark(sum),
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
		for _, l := range wrap(m.cat.T("tui.budget.unknown", "target", t), w) {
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

// dayPoints returns the report's daily series in the active metric.
func (m *Model) dayPoints() []point {
	r := m.report()
	return m.chartPoints(r.Days, func(i int) usage.Totals { return r.Days[i].Totals }, func(i int) bool { return r.Days[i].Empty() })
}

// --- Daily ---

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
		padLeft(m.cat.T("tui.column.minutes"), colNum) + " " + padLeft(m.cat.T("tui.column.net"), colNum) + " " +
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
	return panelBox(m.cat.T("repos.title", "count", itoa(len(rows)))+" · "+m.repoOrder(), lines, w, focused, m.rangeLabel(m.repos.offset, page, len(rows)))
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
		padLeft(m.cat.T("tui.column.minutes"), colNum) + " " + padLeft(m.cat.T("tui.column.net"), colNum)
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

func itoa(n int) string { return i18n.Number(usage.NewDecimal(int64(n))) }
