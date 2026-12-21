package tui

import "strings"

// Layout thresholds, in terminal columns and rows. Widths and heights are
// considered independently: a wide but short terminal puts panels side by
// side, while a narrow but tall one stacks them and gives the extra rows to
// charts and lists.
const (
	// minWidth and minHeight are the smallest terminal that shows the
	// views. Below it the UI only asks for a larger window.
	minWidth  = 60
	minHeight = 12
	// wideWidth puts the Overview summary beside the top repositories.
	wideWidth = 100
	// besideWidth puts a chart beside its list when the body is shorter
	// than tallBody, so both keep the full height.
	besideWidth = 120
	tallBody    = 18
	// costsBesideWidth puts the Costs summary beside the breakdown.
	costsBesideWidth = 150
	// shortHeight limits warnings to one line, so short terminals keep
	// their rows for totals.
	shortHeight = 20
)

// Smallest useful panels: a chart needs a border, one row of bars and an
// axis; a list needs a border, a header and one row.
const (
	chartBoxMin = 4
	listBoxMin  = 4
	// chartComfort is a chart box with seven rows of bars, enough to read
	// the shape of a month.
	chartComfort = 10
)

// split divides h rows between a chart box and a list box whose content,
// a header and its rows, needs need rows. The chart gets about two fifths
// and every row the list cannot use, so short tables are not stretched.
// When the whole list fits beside a chart of chartComfort rows, the list
// gets all its rows. When h cannot hold both, the list keeps every row: it
// carries the values, and the chart only draws them.
func split(h, need int) (chart, list int) {
	if h < chartBoxMin+listBoxMin {
		return 0, h
	}
	chart = max(chartBoxMin, h*2/5)
	if full := h - need - 2; full >= min(chart, chartComfort) {
		chart = full
	}
	chart = min(chart, h-listBoxMin)
	return chart, h - chart
}

// pair is a chart and a list shown together, either stacked or side by
// side. Heights and widths are total panel sizes including borders.
type pair struct {
	beside        bool
	chartW, listW int
	chartH, listH int
}

// pairLayout lays out a chart and a list of need content rows, a header
// and days, in w×h. listW is the width the list needs. A chart goes beside
// it only when the body is short and the chart keeps a column per day.
func pairLayout(w, h, need, listW int) pair {
	if w >= besideWidth && h < tallBody && w-listW-4 >= need-1 {
		return pair{beside: true, chartW: w - listW, listW: listW, chartH: h, listH: h}
	}
	c, l := split(h, need)
	return pair{chartW: w, listW: w, chartH: c, listH: l}
}

// listRows returns the visible rows of a list box of total height h with
// a header line and extra lines of its own.
func listRows(h, extra int) int {
	return max(1, h-2-1-extra)
}

// beside joins two panels into one block. The left panel is lw columns
// wide; the shorter panel is padded with blank lines.
func beside(left, right []string, lw int) []string {
	n := max(len(left), len(right))
	out := make([]string, n)
	for i := range out {
		var l, r string
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = fit(l, lw) + r
	}
	return out
}

// nameWidth returns the width of a name column: the widest name, at least
// lo and at most hi columns. Numeric columns then stay next to the names
// instead of moving to the far edge of a wide terminal.
func nameWidth(names []string, lo, hi int) int {
	w := lo
	for _, n := range names {
		w = max(w, width(n))
	}
	return max(1, min(w, hi))
}

// centered places plain lines in the middle of a w×h area.
func centered(lines []string, w, h int) []string {
	top := max(0, (h-len(lines))/2)
	out := make([]string, 0, top+len(lines))
	for range top {
		out = append(out, "")
	}
	for _, l := range lines {
		out = append(out, strings.Repeat(" ", max(0, (w-width(l))/2))+l)
	}
	return out
}

// amountColumns fits a table of items, quantities and three amounts, such
// as gross, discounts and net cost, in inner columns of a box. names,
// qtys and each list of amounts start with their header. It returns the
// width of the item, quantity and amount columns; the rows also take a
// cursor column, a space between columns and an incomplete mark.
//
// Amounts are colNum columns wide when every item and quantity still
// fits, else narrower down to their widest value, so narrow terminals
// never cut the net cost. Item and quantity share the rest, each up to
// its widest value, so short labels do not push the amounts away. When
// both do not fit, items keep itemVisible characters after their indent,
// so similar SKUs stay apart, and quantities keep their numbers; a unit
// gives way before a name. Widths come from every row, so they stay
// put while a table scrolls.
func amountColumns(inner int, names, qtys []string, amounts [3][]string) (itemW, qtyW int, amtW [3]int) {
	inner -= 1 + 2 // cursor, incomplete mark
	itemNeed, qtyNeed := nameWidth(names, 10, 1<<20), nameWidth(qtys, 8, 1<<20)
	used := 0
	for pad := colNum; pad >= 0; pad-- {
		used = 0
		for j := range amtW {
			amtW[j] = max(pad, nameWidth(amounts[j], 1, 1<<20))
			used += amtW[j] + 1
		}
		if inner-used-1 >= itemNeed+1+qtyNeed {
			break
		}
	}
	avail := inner - used - 1
	floor := min(itemNeed, itemFloor(names))
	qtyW = max(min(qtyNeed, quantityFloor(qtys)), min(qtyNeed, avail-floor))
	itemW = nameWidth(names, 10, max(10, avail-qtyW))
	return itemW, qtyW, amtW
}

// itemVisible is how many characters of an item amountColumns keeps
// before it shortens a quantity: enough for names such as
// actions_windows.
const itemVisible = 15

// itemFloor is the width that shows itemVisible characters of every item
// after the deepest indent among items.
func itemFloor(names []string) int {
	indent := 0
	for _, n := range names {
		indent = max(indent, width(n)-width(strings.TrimLeft(n, " ")))
	}
	return indent + itemVisible
}

// quantityFloor is the width that keeps the number of every quantity and
// its unit: whole for short units such as min, 分 and GBh, and otherwise
// two columns and an ellipsis, such as "1,670 Fi…".
func quantityFloor(qtys []string) int {
	n := 0
	for _, q := range qtys[1:] {
		num, unit, _ := strings.Cut(q, " ")
		n = max(n, width(num)+1+min(width(unit), shortUnitW))
	}
	return n
}

// shortUnitW is the widest unit label a quantity always keeps whole.
const shortUnitW = 3

// amountTableW is the narrowest box that shows every quantity whole and
// items of up to maxItemW columns whole, with amounts as wide as their
// widest value.
func amountTableW(names, qtys []string, amounts [3][]string) int {
	w := 4 + 3 + nameWidth(names, 10, maxItemW) + 1 + nameWidth(qtys, 8, 1<<20)
	for j := range amounts {
		w += 1 + nameWidth(amounts[j], 1, 1<<20)
	}
	return w
}

// maxItemW bounds the item width that a layout reserves for a table: a
// longer SKU name may be shortened, but never below this width.
const maxItemW = 24
