package tui

import (
	"strings"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Costs explains where the month's costs come from: gross cost, discounts,
// net cost and the discount rate beside the local budget, a chart that
// compares daily gross and net cost, and the breakdown by category and SKU.
// The summary always covers the whole month, whichever day the chart
// selects.

// Detail levels of the Costs summary, from the most complete.
const (
	costsFull    = iota // amounts, the budget and notes
	costsNoNotes        // amounts and the budget
	costsMinimal        // amounts and the budget, without its bar
	costsCompact        // the amounts on one line, then the budget line
	costsTotals         // only the amounts, on one line
	costsLevels
)

// costsColumnsMin is the narrowest summary content that puts the budget
// beside the amounts: an amount line, a gap and room for a budget line.
const costsColumnsMin = costsAmountW + 3 + 30

// costsAmountW is the width of an amount line: a label, an amount and an
// incomplete mark.
const costsAmountW = labelW + colNum + 2

// costsChartMin is the smallest Costs chart box: a border, a row of bars,
// the axis line, the dates and the legend. costsChartReadable has three
// rows of bars, enough to tell the gross shade from net bars.
const (
	costsChartMin      = 6
	costsChartReadable = 8
)

// discountRate formats the discounts of t as a share of its gross cost, or
// returns false when the rate is undefined: gross cost zero or either
// amount unknown.
func discountRate(t usage.Totals) (string, bool) {
	if t.Gross.Unknown || t.Discount.Unknown {
		return "", false
	}
	p, ok := usage.Share(t.Discount.Value, t.Gross.Value)
	if !ok {
		return "", false
	}
	return i18n.Percent(p), true
}

// costsAmountLines lists the month's gross cost, discounts, net cost and,
// when it is defined, the discount rate.
func (m *Model) costsAmountLines() []string {
	sum := m.report().Summary.Totals
	label := func(key string) string { return padRight(m.cat.T(key), labelW) }
	amount := func(v usage.Measure) string { return padLeft(m.usd(v), colNum) }
	lines := []string{
		label("costs.gross") + amount(sum.Gross) + incompleteMark(sum),
		label("costs.discounts") + amount(sum.Discount) + incompleteMark(sum),
		label("tui.costs.net") + bold(amount(sum.Net)) + incompleteMark(sum),
	}
	if rate, ok := discountRate(sum); ok {
		lines = append(lines, label("tui.costs.discount_rate")+padLeft(rate, colNum)+incompleteMark(sum))
	}
	return lines
}

// costsSummary lists the month's amounts and the local budget for a box w
// columns wide, at a detail level. Wide boxes put the budget beside the
// amounts. At costsFull it adds how to set a budget and what the amounts
// mean; short terminals leave the notes to the help.
func (m *Model) costsSummary(w, level int) []string {
	inner := w - 4
	if level >= costsCompact {
		lines := []string{m.costsTotalsLine(inner)}
		if level == costsTotals {
			return lines
		}
		return append(lines, m.costsBudget(inner, false, false)...)
	}
	notes, withBar := level == costsFull, level < costsMinimal
	var note []string
	if notes {
		for _, l := range wrap(m.cat.T("tui.costs.note"), inner) {
			note = append(note, faint(l))
		}
	}
	amounts := m.costsAmountLines()
	if inner < costsColumnsMin {
		return append(append(amounts, m.costsBudget(inner, withBar, notes)...), note...)
	}
	right := m.costsBudgetColumn(inner-costsAmountW-3, withBar, notes)
	lines := make([]string, max(len(amounts), len(right)))
	for i := range lines {
		var l, r string
		if i < len(amounts) {
			l = amounts[i]
		}
		if i < len(right) {
			r = right[i]
		}
		lines[i] = fit(l, costsAmountW) + "   " + r
	}
	return append(lines, note...)
}

// costsBudget is the local budget below the amounts, in w columns: a label
// with the first line, then any other lines and notes indented after it.
func (m *Model) costsBudget(w int, withBar, notes bool) []string {
	label := padRight(m.cat.T("summary.budget"), labelW)
	indent := strings.Repeat(" ", labelW)
	var lines []string
	for i, l := range m.costsBudgetLines(w-labelW, withBar, notes) {
		if i == 0 {
			lines = append(lines, label+l)
		} else {
			lines = append(lines, indent+l)
		}
	}
	return lines
}

// costsBudgetColumn is the local budget beside the amounts, in w columns:
// a label line, then progress and notes.
func (m *Model) costsBudgetColumn(w int, withBar, notes bool) []string {
	return append([]string{m.cat.T("summary.budget")}, m.costsBudgetLines(w, withBar, notes)...)
}

// costsBudgetLines shows progress against the local budget in w columns,
// or that there is none, followed by notes when asked for: how to set a
// budget, or that the comparison is local. The bar is capped at 100%;
// the text gives the actual percentage.
func (m *Model) costsBudgetLines(w int, withBar, notes bool) []string {
	d := m.current().data
	var lines []string
	note := "budget.local_only"
	if d.Target == nil {
		lines, note = []string{faint(m.cat.T("budget.none"))}, "budget.setup"
	} else {
		lines = m.budgetLines(m.report(), d.Target, w, withBar)
	}
	if notes {
		for _, l := range wrap(m.cat.T(note), w) {
			lines = append(lines, faint(l))
		}
	}
	return lines
}

// costsTotalsLine shows gross, discounts, net cost and the discount rate
// on one line of at most w columns, without the rate when it does not
// fit, or only the net cost.
func (m *Model) costsTotalsLine(w int) string {
	sum := m.report().Summary.Totals
	mark := incompleteMark(sum)
	net := m.cat.T("tui.costs.net") + " " + bold(m.usd(sum.Net)) + mark
	all := m.cat.T("costs.gross") + " " + m.usd(sum.Gross) + " · " +
		m.cat.T("costs.discounts") + " " + m.usd(sum.Discount) + " · " + net
	candidates := []string{all, net}
	if rate, ok := discountRate(sum); ok {
		candidates = append([]string{all + " · " + m.cat.T("tui.costs.discount_rate") + " " + rate}, candidates...)
	}
	for _, c := range candidates {
		if width(c) <= w {
			return c
		}
	}
	return net
}

// costsLayout places the Costs panels in w×h: the summary, the chart, the
// breakdown and the selected row's repositories. Narrow terminals stack
// them; wide ones put the summary, the breakdown and the repositories in a
// left column and the chart beside them, at the full height. Heights are
// total box heights including borders.
type costsLayout struct {
	wide    bool
	leftW   int      // width of the left column of a wide layout
	level   int      // detail level of the summary
	summary []string // summary lines
	chartW  int
	chartH  int  // 0 to leave the chart out
	tableH  int  // 0 to leave the breakdown out
	hint    bool // the breakdown ends with the billing hint
	reposH  int  // 0 to leave the repositories out
}

// costsTableMin is the smallest breakdown box: a border, a header and a
// row.
const costsTableMin = 4

// height is the height of the panels; beside each other, the taller
// column's.
func (l costsLayout) height() int {
	left := len(l.summary) + 2 + l.tableH + l.reposH
	if l.wide {
		return max(left, l.chartH)
	}
	return left + l.chartH
}

// costsLayout lays out Costs in w×h. Starting from the one-line totals and
// a row of the breakdown, it grows the panels in order of use while they
// fit: three rows, a small chart, three rows of bars, the amounts in
// full, six rows, the notes, a row of the selected row's repositories, a
// chart of five rows of bars, four repositories, every row, every
// repository and the billing hint. The chart takes the rows left; beside
// the chart, the repositories and then the breakdown do. The breakdown and its first row stay on screen down to
// the 60×12 minimum, and sizes do not depend on the selection.
func (m *Model) costsLayout(w, h int) costsLayout {
	// A key press asks for the layout several times: for the focus, the
	// page size and the frame. It depends only on the size and the data
	// shown, so the last one is kept.
	d := m.current().data
	if c := &m.costsMemo; c.ok && c.data == d && c.w == w && c.h == h {
		return c.l
	}
	l := m.layoutCosts(w, h)
	m.costsMemo = costsLayoutMemo{data: d, w: w, h: h, l: l, ok: true}
	return l
}

// costsLayoutMemo is the last Costs layout and what it was computed for.
// A report, its budget target and its freshness come with one *Data, and
// a new read or a failed refresh replaces it.
type costsLayoutMemo struct {
	data *Data
	w, h int
	l    costsLayout
	ok   bool
}

// layoutCosts computes costsLayout.
func (m *Model) layoutCosts(w, h int) costsLayout {
	l := costsLayout{wide: w >= costsBesideWidth, level: costsTotals, leftW: w, chartW: w}
	if m.report() == nil {
		return l
	}
	if l.wide {
		l.leftW = clamp(w*2/5, 60, 88)
		l.chartW = w - l.leftW
	}
	l.summary = m.costsSummary(l.leftW, l.level)
	if h-l.height() >= costsTableMin {
		l.tableH = costsTableMin
	}
	need := m.skuLen() + 3
	grow := func(f func(c *costsLayout)) {
		c := l
		f(&c)
		if c.height() <= h {
			l = c
		}
	}
	level := func(lv int) func(*costsLayout) {
		return func(c *costsLayout) {
			c.level = min(c.level, lv)
			c.summary = m.costsSummary(c.leftW, c.level)
		}
	}
	table := func(rows int) func(*costsLayout) {
		return func(c *costsLayout) {
			if c.tableH > 0 {
				c.tableH = max(c.tableH, min(need, rows+3))
			}
		}
	}
	chart := func(n int) func(*costsLayout) {
		return func(c *costsLayout) { c.chartH = max(c.chartH, n) }
	}
	reposNeed := max(1, m.mostCostContribs()) + 3
	repos := func(rows int) func(*costsLayout) {
		return func(c *costsLayout) {
			if c.tableH > 0 {
				c.reposH = max(c.reposH, min(reposNeed, rows+3))
			}
		}
	}
	grow(level(costsCompact))
	grow(table(3))
	grow(chart(costsChartMin))
	grow(chart(costsChartReadable))
	grow(level(costsMinimal))
	grow(level(costsNoNotes))
	grow(table(6))
	grow(level(costsFull))
	// The repositories come after a readable chart; until then Enter on a
	// row lists them.
	grow(repos(1))
	grow(chart(chartComfort))
	grow(repos(4))
	grow(table(need))
	grow(repos(reposNeed))
	// The billing hint ends a breakdown that shows every row; otherwise
	// the key line has b.
	grow(func(c *costsLayout) {
		if m.cfg.OpenBilling != nil && c.tableH == need {
			c.tableH, c.hint = need+1, true
		}
	})
	switch {
	case l.wide && l.chartH > 0:
		// The chart takes the full height. Rows left in the left column go
		// to the repositories, then to the breakdown.
		l.chartH = h
		left := h - (len(l.summary) + 2 + l.tableH + l.reposH)
		if l.reposH > 0 {
			add := max(0, min(left, reposNeed-l.reposH))
			l.reposH, left = l.reposH+add, left-add
		}
		l.tableH += max(0, min(left, need-l.tableH))
	case l.chartH > 0:
		// Every row left goes to the chart.
		l.chartH += h - l.height()
	case l.tableH > 0:
		// Without a chart, to the breakdown rows that do not fit.
		l.tableH += max(0, min(h-l.height(), need-l.tableH))
	}
	return l
}

// hintLines is the number of lines the billing hint takes.
func (l costsLayout) hintLines() int {
	if l.hint {
		return 1
	}
	return 0
}

func (m *Model) costsBody(w, h int) []string {
	switch m.detail {
	case detailDay:
		return m.dayDetailBody(w, h)
	case detailCost:
		return m.costDetailBody(w, h)
	}
	l := m.costsLayout(w, h)
	f := m.focused()
	left := box(m.cat.T("costs.title", "month", m.cat.Month(m.period)), l.summary, l.leftW)
	if l.tableH > 0 {
		page := listRows(l.tableH, l.hintLines())
		left = append(left, panelBox(m.cat.T("tui.costs.breakdown", "month", m.cat.Month(m.period)), m.costsTable(l), l.leftW,
			f == panelCostItems, m.rangeLabel(m.skus.offset, page, m.skuLen()))...)
	}
	if l.reposH > 0 {
		left = append(left, m.costReposTable(l.leftW, l.reposH, &m.costRepos, f == panelCostRepos)...)
	}
	if l.chartH == 0 {
		return left
	}
	chart := m.costsChart(l.chartW, l.chartH, f == panelCostsChart)
	if l.wide {
		return beside(left, chart, l.leftW)
	}
	// Stacked, the chart goes between the summary and the breakdown.
	n := len(l.summary) + 2
	return append(append(left[:n:n], chart...), left[n:]...)
}

// costPoints returns the daily gross and net cost, or their running totals
// when the chart is cumulative. A day counts as a measured zero only when
// both amounts are, so a fully discounted day keeps its gross column.
func (m *Model) costPoints() (gross, net []point) {
	r := m.report()
	gv, ok := runningSeries(m.cumulative, r.Days, func(i int) usage.Measure { return r.Days[i].Gross })
	nv, _ := runningSeries(m.cumulative, r.Days, func(i int) usage.Measure { return r.Days[i].Net })
	gross, net = make([]point, len(r.Days)), make([]point, len(r.Days))
	zero := func(v usage.Measure) bool { return !v.Unknown && v.Value.Sign() == 0 }
	for i := range r.Days {
		d := &r.Days[i]
		p := point{day: d.Date.UTC().Day()}
		if ok[i] {
			p.started, p.empty = true, d.Empty()
			p.zero = !p.empty && zero(d.Gross) && zero(d.Net)
			p.provisional = d.Status == usage.DayProvisional
		}
		gross[i], net[i] = p, p
		gross[i].value, net[i].value = gv[i], nv[i]
	}
	return gross, net
}

// costsChart compares daily gross and net cost, or their running totals,
// in a box w columns wide and h lines high. Gross cost is shaded behind
// net cost, drawn as bars or, when cumulative, as a line, so the shade
// that shows is the discount and a fully discounted day keeps its gross
// column. The chart selects the day that Overview and Daily select, and
// the title gives that day's values. A legend line ends the box.
func (m *Model) costsChart(w, h int, focused bool) []string {
	r := m.report()
	gross, net := m.costPoints()
	sel := m.overviewDay()
	spec := chartSpec{points: net, back: gross, sel: sel, line: m.cumulative, usd: true}
	lines, compact := plot(spec, w-4, max(1, boxLines(h)-1))
	netMark := "█"
	label := m.cat.T("tui.costs.chart_daily")
	if m.cumulative {
		netMark, label = "⠒", m.cat.T("tui.costs.chart_cumulative")
	}
	lines = append(lines, faint(m.cat.T("tui.costs.legend", "gross", string(markShade), "net", netMark)))
	var parts []string
	if top := spec.max(); compact && top.Sign() > 0 {
		parts = append(parts, m.cat.T("chart.max", "value", i18n.USD(top)))
	}
	if sel >= 0 && sel < len(net) && net[sel].started {
		parts = append(parts, m.cat.T("tui.costs.chart_selected", "date", m.cat.Date(r.Days[sel].Date),
			"gross", m.usd(gross[sel].value), "net", m.usd(net[sel].value)))
	}
	// The values matter more than the label, which the legend explains.
	title := strings.Join(append([]string{label}, parts...), " · ")
	if room := w - 6; width(title) > room && len(parts) > 0 {
		title = strings.Join(parts, " · ")
		if width(title) > room {
			title = parts[len(parts)-1]
		}
	}
	return panelBox(title, lines, w, focused, "")
}

// costsTable lists categories, then SKUs, in the breakdown box of l. The
// selected row chooses the repositories shown below, and Enter lists them
// at the full height.
func (m *Model) costsTable(l costsLayout) []string {
	rows := m.costRows()
	names := []string{m.cat.T("column.item")}
	qtys := []string{m.cat.T("column.quantity")}
	amounts := [3][]string{{m.cat.T("column.gross")}, {m.cat.T("column.discounts")}, {m.cat.T("tui.column.net")}}
	for _, cr := range rows {
		names = append(names, m.costRowName(cr))
		qtys = append(qtys, m.costRowQuantity(cr))
		for j, v := range []usage.Measure{cr.totals.Gross, cr.totals.Discount, cr.totals.Net} {
			amounts[j] = append(amounts[j], m.usd(v))
		}
	}
	itemW, qtyW, amtW := amountColumns(l.leftW-4, names, qtys, amounts)
	header := " " + padRight(names[0], itemW) + " " + padLeft(qtys[0], qtyW)
	for j := range amtW {
		header += " " + padLeft(amounts[j][0], amtW[j])
	}
	table := []string{faint(header)}
	page := listRows(l.tableH, l.hintLines())
	focused := m.focused() == panelCostItems
	for i := m.skus.offset; i < min(len(rows), m.skus.offset+page); i++ {
		cr := rows[i]
		name := padMiddle(names[i+1], itemW)
		if cr.sku == nil {
			name = bold(name)
		}
		cells := name + " " + padLeft(qtys[i+1], qtyW)
		for j := range amtW {
			cells += " " + padLeft(amounts[j][i+1], amtW[j])
		}
		mark := rowPlain
		if i == m.skus.cursor {
			mark = rowOpens
		}
		table = append(table, row(mark, focused, cells+incompleteMark(cr.totals)))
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
		return m.quantity(cr.sku.Quantity, cr.sku.Unit)
	case cr.category == usage.CategoryRunner:
		return m.minutesUnit(cr.totals.Minutes)
	}
	return ""
}

// costRowName is the label of a category or an indented SKU.
func (m *Model) costRowName(cr costRow) string {
	if cr.sku == nil {
		return m.cat.T("category." + string(cr.category))
	}
	return "  " + m.skuName(cr.sku.SKU)
}

// skuName is the display name of a SKU, with a label for a SKU the report
// did not name.
func (m *Model) skuName(name string) string {
	if s := sanitize(name); s != "" {
		return s
	}
	return m.cat.T("tui.costs.unnamed_sku")
}

// costReposPageRows is the number of visible rows of the selected row's
// repositories on Costs.
func (m *Model) costReposPageRows() int {
	return listRows(m.costsLayout(m.width, m.bodyHeight()).reposH, 0)
}
