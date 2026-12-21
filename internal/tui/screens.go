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

// bodyHeight is the number of lines between the header and the warnings.
func (m *Model) bodyHeight() int {
	return m.height - 4 - len(m.warningLines(m.width))
}

// chartRows returns the bar chart height for a body of h lines, or 0 to
// use a one-line sparkline instead.
func chartRows(h int) int {
	if h < 18 {
		return 0
	}
	return clamp((h-10)/2, 3, 8)
}

// chartBoxHeight is the total height of a chart box for a body of h lines.
func chartBoxHeight(h int) int {
	return max(1, chartRows(h)) + 1 + 2 // bars, axis, border
}

// tableRows is how many rows fit in a table box of total height h with a
// header line and extra lines of its own.
func tableRows(h, extra int) int {
	return max(1, h-2-1-extra)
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

func (m *Model) detailPageRows() int {
	h := m.bodyHeight()
	if m.detail == detailDay {
		return tableRows(h, 1)
	}
	return tableRows(h-chartBoxHeight(h), 0)
}

func (m *Model) repoPageRows() int {
	return tableRows(m.bodyHeight(), len(m.selectedNameLines(m.width-4)))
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
	return tableRows(m.bodyHeight()-len(m.costsSummary(m.width))-2, 1)
}

// chart draws the daily series ps in a box with rows of bars, which
// is a one-line sparkline when rows is 1.
func (m *Model) chart(title string, ps []point, sel, w, rows int) []string {
	lines := bars(ps, max(1, rows), w-4, sel)
	if top := scaleMax(ps); top.Sign() > 0 {
		title += " · " + m.cat.T("chart.max", "value", m.metricValue(usage.Measure{Value: top}))
	}
	return box(title, lines, w)
}

// --- Overview ---

func (m *Model) overviewBody(w, h int) []string {
	r := m.report()
	if w >= wideWidth {
		lw := w / 2
		summary := m.summaryLines(r, lw)
		var left []string
		top := m.topRepoLines(len(summary), w-lw-4)
		for len(top) < len(summary) {
			top = append(top, "")
		}
		for len(summary) < len(top) {
			summary = append(summary, "")
		}
		left = box(m.cat.T("overview.this_month"), summary, lw)
		right := box(m.topTitle(), top, w-lw)
		out := make([]string, len(left))
		for i := range left {
			out[i] = fit(left[i], lw) + right[i]
		}
		if rows := min(h-len(out)-3, 12); rows >= 1 {
			out = append(out, m.chart(m.metricLabel(), m.dayPoints(), m.selectedDay(), w, rows)...)
		}
		return out
	}
	out := box(m.cat.T("overview.this_month"), m.summaryLines(r, w), w)
	out = append(out, m.chart(m.metricLabel(), m.dayPoints(), m.selectedDay(), w, 1)...)
	if rest := h - len(out) - 2; rest > 0 {
		out = append(out, box(m.topTitle(), m.topRepoLines(rest, w-4), w)...)
	}
	return out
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

// summaryLines lists minutes, net cost, the forecast and budget progress.
func (m *Model) summaryLines(r *usage.Report, w int) []string {
	label := func(key string) string { return padRight(m.cat.T(key), labelW) }
	sum := r.Summary.Totals
	lines := []string{
		label("summary.minutes") + bold(m.minutes(sum.Minutes)) + incompleteMark(sum),
		label("summary.net") + bold(m.usd(sum.Net)) + incompleteMark(sum),
	}
	f := r.Forecast()
	switch {
	case f.Available:
		mark := ""
		if f.Incomplete {
			mark = warnText(" !")
		}
		end := r.Days[len(r.Days)-1].Date
		lines = append(lines, label("summary.forecast")+m.measure(f.Minutes, func(d usage.Decimal) string {
			return m.cat.T("forecast.value", "minutes", i18n.Rounded(d), "date", m.cat.Date(end))
		})+mark)
	case usage.PeriodOf(r.AsOf) == r.Period:
		lines = append(lines, label("summary.forecast")+faint(m.cat.T("forecast.later")))
	}
	if d := m.current().data; d != nil && d.Target != nil {
		for i, l := range m.budgetLines(r, d.Target, w-4-labelW) {
			if i == 0 {
				lines = append(lines, label("summary.budget")+l)
			} else {
				lines = append(lines, strings.Repeat(" ", labelW)+l)
			}
		}
	}
	return lines
}

// budgetLines shows progress against a local target in w columns: the
// text and its bar on one line when they fit, else the bar on a second line.
func (m *Model) budgetLines(r *usage.Report, target *usage.Decimal, w int) []string {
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
	if !b.HasPercent {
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
	total := m.value(m.report().Summary.Totals)
	nameW := max(8, w-colNum-colShare-2)
	var out []string
	for _, r := range rows[:min(n, len(rows))] {
		out = append(out, padRight(m.repoName(r.Name), nameW)+" "+
			padLeft(m.metricValue(m.value(r.Totals)), colNum)+" "+
			padLeft(share(m.value(r.Totals), total), colShare-1))
	}
	return out
}

// dayPoints returns the report's daily series in the active metric.
func (m *Model) dayPoints() []point {
	r := m.report()
	vals, ok := m.series(r.Days, func(i int) usage.Totals { return r.Days[i].Totals })
	return points(vals, ok, func(i int) bool { return r.Days[i].Empty() })
}

// --- Daily ---

func (m *Model) dailyBody(w, h int) []string {
	if m.detail == detailDay {
		return m.dayDetailBody(w, h)
	}
	r := m.report()
	sel := m.selectedDay()
	out := m.chart(m.metricLabel(), m.dayPoints(), sel, w, chartRows(h))
	dayTotals := func(i int) usage.Totals { return r.Days[i].Totals }
	mins, ok := m.seriesOf(metricMinutes, r.Days, dayTotals)
	nets, _ := m.seriesOf(metricNet, r.Days, dayTotals)
	cum := ""
	if m.cumulative {
		cum = m.cat.T("column.cumulative_suffix")
	}
	header := " " + padRight(m.cat.T("column.date"), colDate) + " " +
		padLeft(m.cat.T("column.minutes")+cum, colNum) + " " +
		padLeft(m.cat.T("column.net")+cum, colNum) + "  " + m.cat.T("column.note")
	lines := []string{faint(header)}
	rows := m.dayRows()
	page := tableRows(h-len(out), 0)
	for i := m.days.offset; i < min(len(rows), m.days.offset+page); i++ {
		d := &r.Days[rows[i]]
		minutes, net := "", ""
		if ok[rows[i]] {
			minutes, net = m.minutes(mins[rows[i]]), m.usd(nets[rows[i]])
		}
		cells := padRight(m.cat.Date(d.Date), colDate) + " " + padLeft(minutes, colNum) + " " + padLeft(net, colNum) + "  " + m.dayNote(d)
		lines = append(lines, row(i == m.days.cursor, cells))
	}
	title := m.cat.T("daily.title", "month", m.cat.Month(m.period))
	if m.sortByMetric {
		title += " · " + m.cat.T("sort.by_metric", "metric", m.metricName())
	}
	return append(out, box(title, lines, w)...)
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
	nameW := w - 4 - 2 - 2*(colNum+1)
	if showShare {
		nameW -= colShare + 1
	}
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
	page := tableRows(h, 1)
	for i := m.detailRows.offset; i < min(len(rows), m.detailRows.offset+page); i++ {
		rt := rows[i]
		cells := padRight(m.repoName(rt.Name), nameW) + " " + padLeft(m.minutes(rt.Minutes), colNum) + " " + padLeft(m.usd(rt.Net), colNum)
		if showShare {
			cells += " " + padLeft(share(m.value(rt.Totals), total), colShare)
		}
		lines = append(lines, row(i == m.detailRows.cursor, cells))
	}
	title := m.cat.T("detail.day_title", "date", m.cat.Date(d.Date), "metric", m.metricName())
	return box(title, lines, w)
}

// --- Repositories ---

func (m *Model) reposBody(w, h int) []string {
	if m.detail == detailRepo {
		return m.repoDetailBody(w, h)
	}
	rows := m.repoRows()
	total := m.value(m.report().Summary.Totals)
	nameW := w - 4 - 2 - 3*(colNum+1) + colNum - colShare
	header := " " + padRight(m.cat.T("column.repository"), nameW) + " " +
		padLeft(m.cat.T("column.minutes"), colNum) + " " + padLeft(m.cat.T("column.net"), colNum) + " " +
		padLeft(m.cat.T("column.share"), colShare)
	lines := []string{faint(header)}
	if len(rows) == 0 {
		lines = append(lines, faint(" "+m.cat.T("repos.none")))
	}
	nameLines := m.selectedNameLines(w - 4)
	page := tableRows(h, len(nameLines))
	for i := m.repos.offset; i < min(len(rows), m.repos.offset+page); i++ {
		rp := rows[i]
		name := padRight(m.repoName(rp.Name), nameW)
		if rp.Unattributed() {
			name = faint(name)
		}
		cells := name + " " + padLeft(m.minutes(rp.Minutes), colNum) + " " + padLeft(m.usd(rp.Net), colNum) + " " +
			padLeft(share(m.value(rp.Totals), total), colShare)
		lines = append(lines, row(i == m.repos.cursor, cells))
	}
	for len(lines) < page+1 {
		lines = append(lines, "")
	}
	for _, l := range nameLines {
		lines = append(lines, faint(l))
	}
	order := m.cat.T("sort.by_metric", "metric", m.metricName())
	if m.sortByName {
		order = m.cat.T("sort.by_name")
	}
	return box(m.cat.T("repos.title", "count", itoa(len(rows)))+" · "+order, lines, w)
}

func (m *Model) repoDetailBody(w, h int) []string {
	rp := m.detailRepository()
	if rp == nil {
		return []string{faint(m.cat.T("repos.none"))}
	}
	r := m.report()
	vals, ok := m.series(r.Days, func(i int) usage.Totals { return rp.Daily[i] })
	ps := points(vals, ok, func(i int) bool { return rp.Daily[i].Rows == 0 })
	title := m.metricLabel() + " · " + m.repoName(rp.Name)
	out := m.chart(title, ps, m.detailRows.cursor, w, chartRows(h))
	header := " " + padRight(m.cat.T("column.date"), colDate) + " " +
		padLeft(m.cat.T("column.minutes"), colNum) + " " + padLeft(m.cat.T("column.net"), colNum)
	lines := []string{faint(header)}
	page := tableRows(h-len(out), 0)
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
		lines = append(lines, row(i == m.detailRows.cursor, cells))
	}
	return append(out, box(m.cat.T("detail.repo_title", "name", m.repoName(rp.Name)), lines, w)...)
}

// --- Costs ---

// costsSummary lists gross, discounts and net cost, then the local
// budget, for a box w columns wide.
func (m *Model) costsSummary(w int) []string {
	r := m.report()
	sum := r.Summary.Totals
	label := func(key string) string { return padRight(m.cat.T(key), labelW) }
	amount := func(v usage.Measure) string { return padLeft(m.usd(v), colNum) }
	indent := strings.Repeat(" ", labelW)
	lines := []string{
		label("costs.gross") + amount(sum.Gross),
		label("costs.discounts") + amount(sum.Discount),
		label("costs.net") + bold(amount(sum.Net)) + incompleteMark(sum),
	}
	d := m.current().data
	if d.Target == nil {
		lines = append(lines, label("summary.budget")+faint(m.cat.T("budget.none")),
			faint(indent+m.cat.T("budget.setup")))
	} else {
		for i, l := range m.budgetLines(r, d.Target, w-4-labelW) {
			if i == 0 {
				lines = append(lines, label("summary.budget")+l)
			} else {
				lines = append(lines, indent+l)
			}
		}
		for _, l := range wrap(m.cat.T("budget.local_only"), w-4-labelW) {
			lines = append(lines, faint(indent+l))
		}
	}
	for _, l := range wrap(m.cat.T("costs.note"), w-4) {
		lines = append(lines, faint(l))
	}
	return lines
}

func (m *Model) costsBody(w, h int) []string {
	amount := func(v usage.Measure) string { return padLeft(m.usd(v), colNum) }
	out := box(m.cat.T("costs.title", "month", m.cat.Month(m.period)), m.costsSummary(w), w)

	// Breakdown: categories, then SKUs.
	qtyW := 16
	if w >= wideWidth {
		qtyW = 24
	}
	itemW := max(10, w-4-2-qtyW-3*(colNum+1)-1)
	header := " " + padRight(m.cat.T("column.item"), itemW) + " " + padLeft(m.cat.T("column.quantity"), qtyW) + " " +
		padLeft(m.cat.T("column.gross"), colNum) + " " + padLeft(m.cat.T("column.discounts"), colNum) + " " +
		padLeft(m.cat.T("column.net"), colNum)
	table := []string{faint(header)}
	rows := m.costRows()
	rest := h - len(out)
	page := tableRows(rest, 1)
	for i := m.skus.offset; i < min(len(rows), m.skus.offset+page); i++ {
		cr := rows[i]
		var name, qty string
		if cr.sku == nil {
			name = bold(padRight(m.cat.T("category."+string(cr.category)), itemW))
			if cr.category == usage.CategoryRunner {
				qty = m.minutes(cr.totals.Minutes) + " " + m.cat.T("unit.minutes")
			}
		} else {
			name = padRight("  "+sanitize(cr.sku.SKU), itemW)
			qty = m.measure(cr.sku.Quantity, i18n.Number) + " " + sanitize(cr.sku.Unit)
		}
		cells := name + " " + padLeft(qty, qtyW) + " " + amount(cr.totals.Gross) + " " + amount(cr.totals.Discount) + " " +
			amount(cr.totals.Net) + incompleteMark(cr.totals)
		table = append(table, row(i == m.skus.cursor, cells))
	}
	for len(table) < page+1 {
		table = append(table, "")
	}
	if m.cfg.OpenBilling != nil {
		table = append(table, faint(m.cat.T("costs.billing_hint")))
	} else {
		table = append(table, "")
	}
	if rest >= 5 {
		out = append(out, box(m.cat.T("costs.breakdown"), table, w)...)
	}
	return out
}

func itoa(n int) string { return i18n.Number(usage.NewDecimal(int64(n))) }

// dailyRows is the number of visible rows in the Daily list.
func (m *Model) dailyRows() int {
	h := m.bodyHeight()
	return tableRows(h-chartBoxHeight(h), 0)
}
