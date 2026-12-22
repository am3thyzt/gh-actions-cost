package tui

import (
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// A day's details, opened from Daily or Overview, show three panels: the
// day compared with the month to date, the day's repositories, and the SKUs
// of the selected repository. The layout below places them for any
// terminal and keeps every panel's size fixed while the selection moves,
// so it can serve other drill-downs with a summary, a list and a breakdown
// of the selected row.

// Content lines of the day comparison: the day's state and a table of the
// day and the month to date, or the table alone.
const (
	dayCompareFull  = 4
	dayCompareShort = 3
)

// detailWideMin is the narrowest left column of a wide detail layout,
// wide enough for the day comparison in either language, and detailPartMinW
// the narrowest breakdown beside it, which keeps its quantities and three
// amounts. Narrower terminals stack the panels.
const (
	detailWideMin  = 58
	detailPartMinW = 62
)

// detailLayout places a summary, a list and a breakdown of the list's
// selected row in a body of w×h. Heights are total box heights including
// borders.
type detailLayout struct {
	// wide puts the summary above the list in a left column of leftW
	// columns, about two fifths of the width, and the breakdown, which has
	// the most columns, beside them.
	wide  bool
	leftW int
	// merged draws the summary inside the list's box, which saves a border
	// on short terminals.
	merged bool
	// sumLines is the summary's content lines.
	sumLines int
	// listH is the height of the list box, including a merged summary.
	listH int
	// partH is the height of the breakdown box, 0 to leave it out. Without
	// partHeader the breakdown has no header row, so a single row still
	// fits.
	partH      int
	partHeader bool
}

// listRows is the number of visible rows of the list below its header.
func (l detailLayout) listRows() int {
	n := l.listH - 2 - 1
	if l.merged {
		n -= l.sumLines
	}
	return max(1, n)
}

// sumH is the height of a separate summary box, 0 when it is merged.
func (l detailLayout) sumH() int {
	if l.merged {
		return 0
	}
	return l.sumLines + 2
}

// partRows is the number of visible rows of the breakdown.
func (l detailLayout) partRows() int {
	if l.partH == 0 {
		return 0
	}
	n := l.partH - 2
	if l.partHeader {
		n--
	}
	return max(1, n)
}

// layoutDetail lays out a detail in w×h whose list needs listNeed rows and
// whose breakdown needs partNeed rows for its largest selection, 0 for
// none, and partW columns to show its names and values whole. The
// breakdown goes beside the summary and the list only when it keeps partW
// columns there. The full summary has full lines and the compact one
// short lines; short terminals cut the compact one further. The list
// keeps at least a row, and the breakdown follows it when rows remain.
func layoutDetail(w, h, listNeed, partNeed, partW, full, short int) detailLayout {
	listNeed = max(1, listNeed)
	listMin := 1 + 2 + 1 // a border, the header and a row
	listComfort := min(listNeed, 3) + 3
	partMin := 0
	if partNeed > 0 {
		partMin = 4
	}
	if partWide := max(detailPartMinW, partW); partNeed > 0 && w >= detailWideMin+partWide {
		l := detailLayout{wide: true, leftW: clamp(w*2/5, detailWideMin, w-partWide), partHeader: true}
		l.sumLines = 1
		for _, n := range []int{full, short, 2} {
			if h-(n+2) >= listComfort {
				l.sumLines = n
				break
			}
		}
		l.listH = clamp(listNeed+3, min(listMin, h-l.sumH()), h-l.sumH())
		l.partH = clamp(partNeed+3, 3, h)
		if h < 4 {
			l.partHeader = false
		}
		return l
	}
	// Stacked, with a separate summary box when the list and the breakdown
	// keep a few rows below it.
	for _, n := range []int{full, short} {
		rest := h - (n + 2)
		want := listMin
		if n == full {
			want = listComfort
		}
		if rest < want+partMin {
			continue
		}
		l := detailLayout{sumLines: n, partHeader: true}
		l.listH = min(listNeed+3, rest-partMin)
		if partNeed > 0 {
			l.partH = min(partNeed+3, rest-l.listH)
			l.listH = min(listNeed+3, rest-l.partH)
		}
		return l
	}
	// Short terminals put the summary inside the list's box and shorten it
	// until a row of the breakdown fits under the list.
	if partNeed == 0 {
		n := clamp(h-4, 1, short)
		return detailLayout{merged: true, sumLines: n, listH: min(n+listNeed+3, h)}
	}
	for n := short; n >= 1; n-- {
		l := detailLayout{merged: true, sumLines: n}
		rest := h - (2 + n + 2) // the box, the summary, the header and a row
		switch {
		case rest >= 4:
			l.partH, l.partHeader = min(partNeed+3, rest), true
		case rest == 3:
			l.partH = 3
		default:
			continue
		}
		l.listH = min(n+listNeed+3, h-l.partH)
		return l
	}
	// Too short for any breakdown: the summary and the list.
	n := clamp(h-4, 1, short)
	return detailLayout{merged: true, sumLines: n, listH: h}
}

// dayLayout lays out the open day detail in w×h. Sizes depend on the day's
// repositories, on the most SKUs any of them has and on the widest values
// of the day's SKUs, not on the selected repository, so the panels stay
// put while it moves.
func (m *Model) dayLayout(w, h int) detailLayout {
	size := m.daySKUSize(m.selectedDay())
	return layoutDetail(w, h, m.detailLen(), size.most, size.w, dayCompareFull, dayCompareShort)
}

// daySKUSize is the most SKUs any repository has on day index i and the
// width that shows every SKU of the day whole. A busy day has thousands
// of SKU rows, so it is worked out once per report and day.
func (m *Model) daySKUSize(i int) daySKUSize {
	c := m.reportCache()
	if s, ok := c.daySKUs[i]; ok {
		return s
	}
	groups := m.dayGroups(i)
	rows := make([]*usage.Group, len(groups))
	for j := range groups {
		rows[j] = &groups[j]
	}
	names, qtys, amounts := m.skuCells(rows)
	s := daySKUSize{most: m.busiestRepoSKUs(i), w: amountTableW(names, qtys, amounts)}
	c.daySKUs[i] = s
	return s
}

// skuCells returns the SKU, quantity with its unit, gross cost, discounts
// and net cost of rows, each list starting with its header.
func (m *Model) skuCells(rows []*usage.Group) (names, qtys []string, amounts [3][]string) {
	names = []string{m.cat.T("column.sku")}
	qtys = []string{m.cat.T("column.quantity")}
	amounts = [3][]string{{m.cat.T("column.gross")}, {m.cat.T("column.discounts")}, {m.cat.T("tui.column.net")}}
	for _, g := range rows {
		names = append(names, m.skuName(g.SKU))
		qtys = append(qtys, m.quantity(g.Quantity, g.Unit))
		for j, v := range []usage.Measure{g.Gross, g.Discount, g.Net} {
			amounts[j] = append(amounts[j], m.usd(v))
		}
	}
	return names, qtys, amounts
}

// dayDetailBody draws the day comparison, the day's repositories and the
// selected repository's SKUs.
func (m *Model) dayDetailBody(w, h int) []string {
	l := m.dayLayout(w, h)
	i := m.selectedDay()
	leftW := w
	if l.wide {
		leftW = l.leftW
	}
	var left []string
	sum := m.dayCompareLines(i, l.sumLines)
	if !l.merged {
		left = box(m.cat.T("detail.compare_title"), sum, leftW)
		sum = nil
	}
	left = append(left, m.dayReposTable(sum, l, leftW)...)
	if l.wide {
		return beside(left, m.daySKUsBox(l, w-leftW), leftW)
	}
	return append(left, m.daySKUsBox(l, w)...)
}

// dayReposTable draws the day's repositories with their minutes, net cost
// and share of the active metric in a box w columns wide, after the lines
// of a merged summary.
func (m *Model) dayReposTable(sum []string, l detailLayout, w int) []string {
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
		padLeft(m.cat.T("tui.column.minutes"), colNum) + " " + padLeft(m.cat.T("tui.column.net"), colNum)
	if showShare {
		header += " " + padLeft(m.cat.T("column.share"), colShare)
	}
	lines := append(padLines(sum, len(sum)), faint(header))
	if len(rows) == 0 {
		lines = append(lines, faint(" "+m.cat.T("day.empty")))
	}
	// The selected row opens nothing; it chooses the repository whose SKUs
	// the breakdown shows.
	page := l.listRows()
	focused := m.focused() == panelDayRepos
	for i := m.detailRows.offset; i < min(len(rows), m.detailRows.offset+page); i++ {
		rt := rows[i]
		name := padRight(m.repoName(rt.Name), nameW)
		if rt.Unattributed() {
			name = faint(name)
		}
		cells := name + " " + padLeft(m.minutes(rt.Minutes), colNum) + " " + padLeft(m.usd(rt.Net), colNum)
		if showShare {
			cells += " " + padLeft(share(m.value(rt.Totals), total), colShare)
		}
		mark := rowPlain
		if i == m.detailRows.cursor {
			mark = rowSelected
		}
		lines = append(lines, row(mark, focused, cells+incompleteMark(rt.Totals)))
	}
	title := m.cat.T("detail.day_title", "date", m.cat.Date(d.Date), "metric", m.metricName())
	return panelBox(title, lines, w, focused, m.rangeLabel(m.detailRows.offset, page, len(rows)))
}

// daySKUsBox draws the SKUs of the repository selected in the day detail,
// each with its quantity in its own unit, gross cost, discounts and net
// cost, in a box w columns wide. The rows open nothing, so the box only
// scrolls.
func (m *Model) daySKUsBox(l detailLayout, w int) []string {
	rt, ok := m.detailDayRepo()
	if l.partH == 0 || !ok {
		return nil
	}
	rows := m.detailSKURows()
	names, qtys, amounts := m.skuCells(rows)
	itemW, qtyW, amtW := amountColumns(w-4, names, qtys, amounts)
	cells := func(i int) string {
		s := padMiddle(names[i], itemW) + " " + padLeft(qtys[i], qtyW)
		for j := range amtW {
			s += " " + padLeft(amounts[j][i], amtW[j])
		}
		return s
	}
	var lines []string
	if l.partHeader {
		lines = append(lines, faint(" "+cells(0)))
	}
	page := l.partRows()
	off := clamp(m.daySKUs.offset, 0, max(0, len(rows)-page))
	for i := off; i < min(len(rows), off+page); i++ {
		lines = append(lines, row(rowPlain, false, cells(i+1)+incompleteMark(rows[i].Totals)))
	}
	title := m.cat.T("detail.skus_title", "name", m.repoName(rt.Name))
	return panelBox(title, padLines(lines, l.partH-2), w, m.focused() == panelDaySKUs,
		m.rangeLabel(off, page, len(rows)))
}

// daySKUPageRows is the number of visible rows of the day detail's SKUs.
func (m *Model) daySKUPageRows() int {
	return max(1, m.dayLayout(m.width, m.bodyHeight()).partRows())
}

// toDate sums the days of r that have started, from the first day through
// day index i inclusive.
func toDate(r *usage.Report, i int) usage.Totals {
	var t usage.Totals
	add := func(a *usage.Measure, b usage.Measure) {
		a.Value = a.Value.Add(b.Value)
		a.Unknown = a.Unknown || b.Unknown
	}
	for j := 0; j <= i && j < len(r.Days); j++ {
		d := &r.Days[j]
		if !d.Known() {
			continue
		}
		add(&t.Minutes, d.Minutes)
		add(&t.Gross, d.Gross)
		add(&t.Discount, d.Discount)
		add(&t.Net, d.Net)
		t.Rows += d.Rows
		t.Incomplete = t.Incomplete || d.Incomplete
	}
	return t
}

// dayCompareLines compares day index i with the month to date through it,
// in UTC days, in at most n lines: a line with the date, the
// weekday, the day's state and its number of repositories, then a table of
// runner minutes, net cost, gross cost and discounts with a row for the day,
// labeled with its date and weekday, and one for the month to date. Short
// terminals drop the first line, then the month to date. A day that has not
// started has only the first line.
func (m *Model) dayCompareLines(i, n int) []string {
	r := m.report()
	d := &r.Days[i]
	head := bold(m.dayLabel(d.Date))
	if note := m.dayNote(d); note != "" {
		head += "  " + note
	}
	if !d.Known() || n <= 0 {
		return []string{head}
	}
	head += "  " + faint(m.cat.T("overview.repo_count", "count", itoa(len(d.Repositories))))
	mtd := toDate(r, i)
	cols := [5][3]string{
		{"", m.dayLabel(d.Date), m.cat.T("detail.to_date")},
		{m.cat.T("tui.column.minutes"), m.minutes(d.Minutes), m.minutes(mtd.Minutes)},
		{m.cat.T("tui.column.net"), m.usd(d.Net), m.usd(mtd.Net)},
		{m.cat.T("column.gross"), m.usd(d.Gross), m.usd(mtd.Gross)},
		{m.cat.T("column.discounts"), m.usd(d.Discount), m.usd(mtd.Discount)},
	}
	line := func(j int, style func(string) string) string {
		s := padRight(cols[0][j], nameWidth(cols[0][:], 1, 1<<20))
		for _, c := range cols[1:] {
			s += " " + padLeft(c[j], nameWidth(c[:], 1, 1<<20))
		}
		return style(s)
	}
	plain := func(s string) string { return s }
	table := []string{
		line(0, faint),
		line(1, plain) + incompleteMark(d.Totals),
		line(2, plain) + incompleteMark(mtd),
	}
	switch {
	case n >= dayCompareFull:
		return append([]string{head}, table...)
	case n == 1:
		return []string{head}
	}
	return table[:n]
}
