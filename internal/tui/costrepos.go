package tui

import (
	"slices"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// The Costs breakdown selects a category or a SKU, and a panel below it
// shows which repositories it came from in the month: each repository's
// quantity in the row's own unit, gross cost, discounts, net cost and
// share of the row's gross cost. Enter opens the same list at the full
// height, so small terminals reach every repository too.

// costContrib is one repository's part of a breakdown row in the month.
type costContrib struct {
	name string // "" for usage without a repository
	// quantity is in the unit of the row: a SKU's own unit, or runner
	// minutes for the runner category. hasQty is false for other
	// categories, whose SKUs may use different units.
	quantity usage.Measure
	hasQty   bool
	usage.Totals
}

func (c *costContrib) unattributed() bool { return c.name == "" }

// costContribCache holds every breakdown row's repositories for one
// report, so moving the selection, drawing and laying out never sum the
// report's groups again.
type costContribCache struct {
	report *usage.Report
	rows   map[string][]costContrib
	most   int // the most repositories of any row
	// tables holds the formatted cells and column widths of a row's
	// repositories for a box width, so a frame formats and measures only
	// the rows it shows. A row can have thousands of repositories.
	tables map[costTableKey]*costTable
}

// maxCostTables bounds the formatted tables kept for a report: a few rows
// at a few widths. Resizing through many widths starts over.
const maxCostTables = 32

type costTableKey struct {
	row string
	w   int
}

// costTable is the formatted repositories of a breakdown row for a box
// width. names, qtys and amounts start with their header.
type costTable struct {
	names, qtys []string
	amounts     [3][]string
	itemW, qtyW int
	amtW        [3]int
	shares      bool
	shareW      int
}

// costKey identifies a breakdown row: a category, or a SKU with its unit.
// It keeps the selection by identity across a refresh. Units are compared
// as the report groups them, so "GigabyteHours" and "gigabyte-hours" are
// one SKU whichever spelling a refresh returns first.
func costKey(cr costRow) string {
	if cr.sku != nil {
		return skuKey(cr.sku.SKU, cr.sku.Unit)
	}
	return "category\x00" + string(cr.category)
}

func skuKey(sku, unit string) string { return "sku\x00" + sku + "\x00" + unitKey(unit) }

// costContribs returns the repositories of breakdown row cr, the largest
// gross cost first, unattributed usage last, then by name. Each group of
// the report adds to its SKU's row and to its category's row once, so a
// category is never counted twice.
func (m *Model) costContribs(cr costRow) []costContrib {
	return m.costContribTable().rows[costKey(cr)]
}

// mostCostContribs is the most repositories any breakdown row has. The
// layout sizes the panel from it, so the panel keeps its size while the
// selection moves.
func (m *Model) mostCostContribs() int { return m.costContribTable().most }

func (m *Model) costContribTable() *costContribCache {
	r := m.report()
	if m.costCache.report == r && m.costCache.rows != nil {
		return &m.costCache
	}
	c := costContribCache{report: r, rows: map[string][]costContrib{}, tables: map[costTableKey]*costTable{}}
	if r != nil {
		index := map[string]map[string]int{}
		add := func(key string, g *usage.Group, qty usage.Measure, hasQty bool) {
			at, ok := index[key]
			if !ok {
				at = map[string]int{}
				index[key] = at
			}
			i, ok := at[g.Repository]
			if !ok {
				i = len(c.rows[key])
				at[g.Repository] = i
				c.rows[key] = append(c.rows[key], costContrib{name: g.Repository, hasQty: hasQty})
			}
			cc := &c.rows[key][i]
			addTotals(&cc.Totals, g.Totals)
			cc.quantity = addMeasure(cc.quantity, qty)
		}
		for i := range r.Groups {
			g := &r.Groups[i]
			add(skuKey(g.SKU, g.Unit), g, g.Quantity, true)
			add("category\x00"+string(g.Category), g, g.Minutes, g.Category == usage.CategoryRunner)
		}
		for key, rows := range c.rows {
			slices.SortStableFunc(rows, func(a, b costContrib) int {
				if a.unattributed() != b.unattributed() {
					if a.unattributed() {
						return 1
					}
					return -1
				}
				if c := cmpMeasure(a.Gross, b.Gross); c != 0 {
					return c
				}
				return compareNames(a.name, b.name)
			})
			c.rows[key] = rows
			c.most = max(c.most, len(rows))
		}
	}
	m.costCache = c
	return &m.costCache
}

// addMeasure returns the sum of two measures, unknown when either is.
func addMeasure(a, b usage.Measure) usage.Measure {
	return usage.Measure{Value: a.Value.Add(b.Value), Unknown: a.Unknown || b.Unknown}
}

// addTotals adds o to t field by field, as the report sums its totals.
func addTotals(t *usage.Totals, o usage.Totals) {
	t.Minutes = addMeasure(t.Minutes, o.Minutes)
	t.Gross = addMeasure(t.Gross, o.Gross)
	t.Discount = addMeasure(t.Discount, o.Discount)
	t.Net = addMeasure(t.Net, o.Net)
	t.Rows += o.Rows
	t.Incomplete = t.Incomplete || o.Incomplete
}

// selectedCostRow returns the selected breakdown row.
func (m *Model) selectedCostRow() (costRow, bool) {
	rows := m.costRows()
	if len(rows) == 0 {
		return costRow{}, false
	}
	return rows[clamp(m.skus.cursor, 0, len(rows)-1)], true
}

// selectedCostContribs returns the repositories of the selected row.
func (m *Model) selectedCostContribs() []costContrib {
	cr, ok := m.selectedCostRow()
	if !ok {
		return nil
	}
	return m.costContribs(cr)
}

// costRowLabel names a breakdown row without its indent.
func (m *Model) costRowLabel(cr costRow) string {
	if cr.sku == nil {
		return m.cat.T("category." + string(cr.category))
	}
	return m.skuName(cr.sku.SKU)
}

// followCost starts the repositories at the top when the selected row
// changes.
func (m *Model) followCost() {
	key := ""
	if cr, ok := m.selectedCostRow(); ok {
		key = costKey(cr)
	}
	if key != m.costReposOf {
		m.costRepos, m.costReposOf = list{}, key
	}
}

// costReposTable draws the repositories of the selected breakdown row in
// a box w columns wide and h lines high, starting at row offset off. The
// rows open nothing, so the box only scrolls.
func (m *Model) costReposTable(w, h int, l *list, focused bool) []string {
	cr, ok := m.selectedCostRow()
	if !ok {
		return nil
	}
	rows := m.costContribs(cr)
	t := m.costTable(cr, w)
	names, qtys, amounts := t.names, t.qtys, t.amounts
	itemW, qtyW, amtW, shares, shareW := t.itemW, t.qtyW, t.amtW, t.shares, t.shareW
	cells := func(i int) string {
		s := padRight(names[i], itemW)
		if i > 0 && rows[i-1].unattributed() {
			s = faint(s)
		}
		if qtyW > 0 {
			s += " " + padLeft(qtys[i], qtyW)
		}
		for j := range amtW {
			s += " " + padLeft(amounts[j][i], amtW[j])
		}
		return s
	}
	header := cells(0)
	if shares {
		header += " " + padLeft(m.cat.T("tui.column.gross_share"), shareW)
	}
	lines := []string{faint(" " + header)}
	page := listRows(h, 0)
	if len(rows) == 0 {
		lines = append(lines, faint(" "+m.cat.T("repos.none")))
	}
	off := clamp(l.offset, 0, max(0, len(rows)-page))
	for i := off; i < min(len(rows), off+page); i++ {
		s := cells(i + 1)
		if shares {
			s += " " + padLeft(share(rows[i].Gross, cr.totals.Gross), shareW)
		}
		lines = append(lines, row(rowPlain, false, s+incompleteMark(rows[i].Totals)))
	}
	title := m.cat.T("tui.costs.repos_title", "item", m.costRowLabel(cr), "month", m.cat.Month(m.period))
	return panelBox(title, padLines(lines, boxLines(h)), w, focused, m.rangeLabel(off, page, len(rows)))
}

// costTable formats the repositories of breakdown row cr and fits their
// columns in a box w columns wide. Widths come from every row, so they
// stay put while the box scrolls; the result is kept for the report.
func (m *Model) costTable(cr costRow, w int) *costTable {
	cache := m.costContribTable()
	key := costTableKey{row: costKey(cr), w: w}
	if t, ok := cache.tables[key]; ok {
		return t
	}
	rows := cache.rows[key.row]
	t := &costTable{
		names:   []string{m.cat.T("column.repository")},
		qtys:    []string{m.cat.T("column.quantity")},
		amounts: [3][]string{{m.cat.T("column.gross")}, {m.cat.T("column.discounts")}, {m.cat.T("tui.column.net")}},
	}
	for i := range rows {
		c := &rows[i]
		t.names = append(t.names, m.repoName(c.name))
		var q string
		switch {
		case !c.hasQty:
		case cr.sku != nil:
			q = m.quantity(c.quantity, cr.sku.Unit)
		default:
			q = m.minutesUnit(c.quantity)
		}
		t.qtys = append(t.qtys, q)
		for j, v := range []usage.Measure{c.Gross, c.Discount, c.Net} {
			t.amounts[j] = append(t.amounts[j], m.usd(v))
		}
	}
	// The share of the row's gross cost needs a defined total, and gives
	// way when names would be cut short.
	t.shareW = max(colShare, width(m.cat.T("tui.column.gross_share")))
	t.shares = share(cr.totals.Gross, cr.totals.Gross) != ""
	t.itemW, t.qtyW, t.amtW = amountColumns(w-4-t.shareW-1, t.names, t.qtys, t.amounts)
	if !t.shares || t.itemW < min(nameWidth(t.names, 1, 1<<20), itemVisible) {
		t.shares = false
		t.itemW, t.qtyW, t.amtW = amountColumns(w-4, t.names, t.qtys, t.amounts)
	}
	// A category whose SKUs may use different units has no quantities; its
	// names take that column.
	if !slices.ContainsFunc(t.qtys[1:], func(q string) bool { return q != "" }) {
		t.itemW, t.qtyW = max(t.itemW, min(t.itemW+t.qtyW+1, nameWidth(t.names, 1, 1<<20))), 0
	}
	if len(cache.tables) >= maxCostTables {
		// A run of resizes leaves widths that are not shown any more.
		clear(cache.tables)
	}
	cache.tables[key] = t
	return t
}

// costDetailBody shows the repositories of the selected breakdown row at
// the full height, below the row's totals.
func (m *Model) costDetailBody(w, h int) []string {
	cr, ok := m.selectedCostRow()
	if !ok {
		return nil
	}
	sum := box(m.cat.T("tui.costs.row_total"), m.costDetailTotals(cr, w-4, h), w)
	// The list takes only the rows it needs.
	boxH := clamp(len(m.costContribs(cr))+3, listBoxMin, max(listBoxMin, h-len(sum)))
	return append(sum, m.costReposTable(w, boxH, &m.detailRows, m.focused() == panelCostDetail)...)
}

// costDetailTotals is the totals of breakdown row cr in w columns, short
// enough to leave a list box below them in a body h lines high: all of
// them, else the row and its net cost, else as many lines of those as fit.
func (m *Model) costDetailTotals(cr costRow, w, h int) []string {
	room := max(1, h-2-listBoxMin)
	if lines := m.costRowTotals(cr, w); len(lines) <= room {
		return lines
	}
	t := cr.totals
	lines := wrap(m.costRowLabel(cr)+" · "+m.cat.T("tui.costs.net")+" "+m.usd(t.Net)+incompleteMark(t), w)
	return lines[:min(len(lines), room)]
}

// costRowTotals is the quantity, gross cost, discounts, net cost and
// discount rate of breakdown row cr, wrapped to w columns.
func (m *Model) costRowTotals(cr costRow, w int) []string {
	t := cr.totals
	s := m.costRowLabel(cr)
	if q := m.costRowQuantity(cr); q != "" {
		s += " · " + q
	}
	s += " · " + m.cat.T("costs.gross") + " " + m.usd(t.Gross) + " · " + m.cat.T("costs.discounts") + " " + m.usd(t.Discount) +
		" · " + m.cat.T("tui.costs.net") + " " + m.usd(t.Net)
	if rate, ok := discountRate(t); ok {
		s += " · " + m.cat.T("tui.costs.discount_rate") + " " + rate
	}
	return wrap(s+incompleteMark(t), w)
}

// costDetailH is the most the repositories box of an open cost detail
// can take, which sets its page size.
func (m *Model) costDetailH() int {
	h := m.bodyHeight()
	if cr, ok := m.selectedCostRow(); ok {
		h -= len(m.costDetailTotals(cr, m.width-4, h)) + 2
	}
	return max(listBoxMin, h)
}
