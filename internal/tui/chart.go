package tui

import (
	"math"
	"strconv"
	"strings"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Eighth blocks draw bar heights. The charts use only Unicode block
// elements, box drawing and Braille patterns, so no special font is needed.
var eighths = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// Day markers in charts. A day without rows differs from a measured zero,
// and an unknown value differs from both. Days that have not started are
// left blank. The provisional current day is marked on the axis line, and
// the selected day by a caret under it and, on a line, a dot.
const (
	markEmpty       = '·'
	markZero        = '_'
	markUnknown     = '?'
	markProvisional = '~'
	markSelected    = '▲'
	markPoint       = '●'
	// markShade fills the background series of a chart, such as gross
	// cost behind net cost, so the two differ without color.
	markShade = '░'
)

// point is one day of a chart.
type point struct {
	day         int           // day of the month, for the date axis
	value       usage.Measure // the charted value: the day's or a running total
	started     bool          // false leaves the day blank
	empty       bool          // the day returned no rows
	zero        bool          // the day's own value is a measured zero
	provisional bool          // the current UTC day, which can still grow
}

// drawable reports whether p has a value to plot.
func (p point) drawable() bool { return p.started && !p.value.Unknown }

// chartSpec describes what a chart draws. Ticks are labeled in USD, or in
// minutes followed by unit.
type chartSpec struct {
	points []point
	// back is an optional series drawn behind points as shaded columns,
	// aligned with points by day. It shares the value axis.
	back []point
	sel  int  // selected point, or -1
	line bool // a connected line, for running totals, instead of bars
	usd  bool
	unit string // suffix of minute ticks, such as " min"
}

// scaleMax returns the largest known value, or zero.
func scaleMax(ps []point) usage.Decimal {
	var top usage.Decimal
	for _, p := range ps {
		if p.drawable() && p.value.Value.Cmp(top) > 0 {
			top = p.value.Value
		}
	}
	return top
}

// max returns the largest known value of both series, or zero.
func (s chartSpec) max() usage.Decimal {
	top := scaleMax(s.points)
	if b := scaleMax(s.back); b.Cmp(top) > 0 {
		top = b
	}
	return top
}

// maxTicks bounds the ticks above zero on a value axis.
const maxTicks = 8

// valueScale is the value axis of a chart. Each step is span whole rows
// high, so ticks are evenly spaced; top is the value at the top edge of the
// plot and need not be a tick.
type valueScale struct {
	step, top usage.Decimal
	span      int
}

// newValueScale returns the scale from zero of a plot rows high with the
// smallest step that still shows hi. A step is 1, 2, 2.5 or 5 times a power
// of ten and a multiple of unit, so tick labels never repeat after rounding
// to unit. Without a positive hi the scale is one unit.
func newValueScale(hi usage.Decimal, rows int, unit usage.Decimal) valueScale {
	rows = max(1, rows)
	if hi.Sign() <= 0 {
		return valueScale{step: unit, top: unit, span: rows}
	}
	// Two rows per step keep the labels apart; taller plots use more.
	span := min(rows, max(2, (rows+maxTicks-1)/maxTicks))
	step := niceStep(hi, rows, span, unit)
	// Stretch the step while hi still fits, so the values fill the plot.
	for span < rows && reaches(step, rows, span+1, hi) {
		span++
	}
	top, _ := step.Mul(usage.NewDecimal(int64(rows))).Quo(usage.NewDecimal(int64(span)))
	return valueScale{step: step, top: top, span: span}
}

// reaches reports whether rows rows show hi with span rows per step.
func reaches(step usage.Decimal, rows, span int, hi usage.Decimal) bool {
	return step.Mul(usage.NewDecimal(int64(rows))).Cmp(hi.Mul(usage.NewDecimal(int64(span)))) >= 0
}

// niceStep returns the smallest step for newValueScale. hi is positive.
func niceStep(hi usage.Decimal, rows, span int, unit usage.Decimal) usage.Decimal {
	// Start a little below the step's magnitude; the loop moves up.
	e := 0
	if raw := hi.Float64() * float64(span) / float64(rows); raw > 0 && !math.IsInf(raw, 0) {
		e = int(math.Floor(math.Log10(raw))) - 1
	}
	half, _ := usage.NewDecimal(5).Quo(usage.NewDecimal(2))
	factors := []usage.Decimal{usage.NewDecimal(1), usage.NewDecimal(2), half, usage.NewDecimal(5)}
	for ; ; e++ {
		for _, f := range factors {
			step := f.Mul(pow10(e))
			if step.Cmp(unit) < 0 || !multipleOf(step, unit) {
				continue
			}
			if reaches(step, rows, span, hi) {
				return step
			}
		}
	}
}

// pow10 returns 10 to the power e.
func pow10(e int) usage.Decimal {
	d := usage.NewDecimal(1)
	ten := usage.NewDecimal(10)
	for ; e > 0; e-- {
		d = d.Mul(ten)
	}
	for ; e < 0; e++ {
		d, _ = d.Quo(ten)
	}
	return d
}

// multipleOf reports whether d is a whole multiple of unit.
func multipleOf(d, unit usage.Decimal) bool {
	q, ok := d.Quo(unit)
	return ok && q.RoundHalfUp(0).Cmp(q) == 0
}

// level returns the height of p in eighths, from 0 to rows×8, on a scale
// that ends at top. A positive value is at least one eighth so that it is
// never drawn as zero.
func level(p point, top usage.Decimal, rows int) int {
	if top.Sign() <= 0 || p.value.Value.Sign() <= 0 {
		return 0
	}
	q, _ := p.value.Value.Quo(top)
	n := int(q.Mul(usage.NewDecimal(int64(rows * 8))).RoundHalfUp(0).Float64())
	return clamp(n, 1, rows*8)
}

// plotRows returns the rows of bars or line in a chart body of h lines,
// and whether an axis line fits under them. The date line always stays.
func plotRows(h int) (rows int, rule bool) {
	if h >= 3 {
		return h - 2, true
	}
	return max(1, h-1), false
}

// dayColumns places n days across w columns, the first day at the left
// edge and the last at the right edge. Day i starts at x(i); bars are bw
// columns wide, leaving a gap between days when there is room.
type dayColumns struct {
	n, w, bw int
}

func newDayColumns(n, w int) dayColumns {
	cw := 1
	if n > 0 {
		cw = max(1, w/n)
	}
	bw := cw
	if cw > 1 {
		bw = cw - max(1, cw/3)
	}
	return dayColumns{n: n, w: w, bw: bw}
}

func (c dayColumns) x(i int) int {
	if c.n == 0 {
		return 0
	}
	if c.w < c.n || c.n == 1 {
		return i // too narrow to spread: one column a day, clipped by the box
	}
	return i * (c.w - c.bw) / (c.n - 1)
}

// center is the column that stands for day i on the axis.
func (c dayColumns) center(i int) int { return c.x(i) + (c.bw-1)/2 }

// grid is a block of cells of one chart, with the cells to highlight.
type grid struct {
	cells [][]rune
	hl    [][]bool
}

func newGrid(rows, cols int) grid {
	g := grid{cells: make([][]rune, rows), hl: make([][]bool, rows)}
	for r := range rows {
		g.cells[r] = []rune(strings.Repeat(" ", cols))
		g.hl[r] = make([]bool, cols)
	}
	return g
}

func (g grid) set(r, c int, ch rune, hl bool) {
	if r < 0 || r >= len(g.cells) || c < 0 || c >= len(g.cells[r]) {
		return
	}
	g.cells[r][c] = ch
	g.hl[r][c] = g.hl[r][c] || hl
}

// line renders row r, highlighting marked cells with the accent color.
func (g grid) line(r int) string {
	var b strings.Builder
	run := []rune{}
	on := false
	flush := func() {
		if len(run) == 0 {
			return
		}
		if on {
			b.WriteString(accent(string(run)))
		} else {
			b.WriteString(string(run))
		}
		run = run[:0]
	}
	for c, ch := range g.cells[r] {
		if g.hl[r][c] != on {
			flush()
			on = g.hl[r][c]
		}
		run = append(run, ch)
	}
	flush()
	return b.String()
}

// plot draws spec in a chart body w columns wide and h lines high: a value
// axis with evenly spaced ticks from zero, the bars or line,
// an axis line marking the provisional day, and a date line with day
// numbers and a caret under the selected day. When the value axis would
// not leave a column per day, it is left out and compact is true; the
// caller then shows the largest value in words.
func plot(spec chartSpec, w, h int) (lines []string, compact bool) {
	rows, rule := plotRows(h)
	unit := usage.NewDecimal(1)
	if spec.usd {
		unit, _ = usage.NewDecimal(1).Quo(usage.NewDecimal(100))
	}
	sc := newValueScale(spec.max(), rows, unit)
	label := func(v usage.Decimal) string {
		if spec.usd {
			return i18n.USD(v)
		}
		return i18n.Number(v) + spec.unit
	}

	// Value ticks: zero on the axis line, the rest every span rows above it.
	// A tick is on the row whose top edge is its value.
	ticks := make([]string, rows)
	zero := label(usage.Decimal{})
	yw := width(zero)
	for k := 1; k*sc.span <= rows; k++ {
		r := rows - k*sc.span
		ticks[r] = label(sc.step.Mul(usage.NewDecimal(int64(k))))
		yw = max(yw, width(ticks[r]))
	}
	n := len(spec.points)
	pw := w - yw - 2
	if pw < n {
		compact, yw, pw = true, 0, w
	}
	cols := newDayColumns(n, pw)

	g := newGrid(rows, pw)
	drawShade(g, spec, cols, sc.top, rows)
	if spec.line {
		drawLine(g, spec, cols, sc.top, rows, rule)
	} else {
		drawBars(g, spec, cols, sc.top, rows)
	}
	for r := range rows {
		prefix := ""
		if !compact {
			axis := "│"
			if ticks[r] != "" {
				axis = "┤"
			}
			prefix = padLeft(ticks[r], yw) + " " + faint(axis)
		}
		lines = append(lines, prefix+g.line(r))
	}
	labels := dateLabels(spec.points, cols, spec.sel, !rule) // without an axis line, ~ goes on the date line
	if rule {
		lines = append(lines, axisLine(spec, cols, labels, zero, yw, compact))
	}
	dates := labels.text()
	switch {
	case compact:
	case rule:
		dates = strings.Repeat(" ", yw+2) + dates
	default:
		dates = padLeft(zero, yw) + "  " + dates // no axis line: zero goes here
	}
	return append(lines, dates), compact
}

// drawBars draws a bar for each day with eighth blocks. A day without a bar
// shows its state on the bottom row.
func drawBars(g grid, spec chartSpec, cols dayColumns, top usage.Decimal, rows int) {
	for i, p := range spec.points {
		if !p.started {
			continue
		}
		sel := i == spec.sel
		x := cols.x(i)
		// An unknown day gets no bar, even when some of its rows had
		// values: a partial sum would read as the day's total.
		if mark, ok := dayMark(p); ok && (p.value.Unknown || level(p, top, rows) == 0) {
			for c := range cols.bw {
				g.set(rows-1, x+c, mark, sel)
			}
			continue
		}
		lv := level(p, top, rows)
		for r := range rows {
			ch := eighths[clamp(lv-(rows-1-r)*8, 0, 8)]
			if ch == ' ' {
				continue
			}
			for c := range cols.bw {
				g.set(r, x+c, ch, sel)
			}
		}
	}
}

// drawShade draws the background series as columns of shade from the
// bottom, as wide as the bars or, under a line, as an area up to the next
// day that has started, rounded up to whole cells so that a positive value
// always shows. The main series is drawn over it.
func drawShade(g grid, spec chartSpec, cols dayColumns, top usage.Decimal, rows int) {
	for i, p := range spec.back {
		if !p.drawable() {
			continue
		}
		cells := (level(p, top, rows) + 7) / 8
		// Under a line the shade is an area: each day reaches the next.
		x, end := cols.x(i), cols.x(i)+cols.bw
		if spec.line && i+1 < len(spec.back) && spec.back[i+1].started {
			end = max(end, cols.x(i+1))
		}
		for r := rows - cells; r < rows; r++ {
			for c := x; c < end; c++ {
				g.set(r, c, markShade, i == spec.sel)
			}
		}
	}
}

// dayMark returns the marker of a day that has no bar or point of its own:
// unknown, without rows or a measured zero.
func dayMark(p point) (rune, bool) {
	switch {
	case p.value.Unknown:
		return markUnknown, true
	case p.empty:
		return markEmpty, true
	case p.zero:
		return markZero, true
	}
	return 0, false
}

// drawLine draws running totals as a line of Braille dots, two across and
// four down per cell, joining neighboring days with known values. The
// line stops at an unknown value or a day that has not started, so it
// never suggests values that were not reported. Day markers go on the axis
// line, so they never cut the line; without an axis line they go on the
// bottom row.
func drawLine(g grid, spec chartSpec, cols dayColumns, top usage.Decimal, rows int, rule bool) {
	h := rows * 4
	dot := func(p point) int { // dots above the bottom
		if top.Sign() <= 0 || p.value.Value.Sign() <= 0 {
			return 0
		}
		q, _ := p.value.Value.Quo(top)
		return clamp(int(q.Mul(usage.NewDecimal(int64(h-1))).RoundHalfUp(0).Float64()), 0, h-1)
	}
	dots := make([][]bool, h)
	for y := range dots {
		dots[y] = make([]bool, cols.w*2)
	}
	plotDot := func(x, y int) {
		if y >= 0 && y < h && x >= 0 && x < len(dots[0]) {
			dots[h-1-y][x] = true
		}
	}
	for i, p := range spec.points {
		if !p.drawable() {
			continue
		}
		x0, y0 := 2*cols.center(i), dot(p)
		plotDot(x0, y0)
		if i+1 < len(spec.points) && spec.points[i+1].drawable() {
			segment(plotDot, x0, y0, 2*cols.center(i+1), dot(spec.points[i+1]))
		}
	}
	bits := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	for r := range rows {
		for c := range cols.w {
			var b rune
			for dy := range 4 {
				for dx := range 2 {
					if x := 2*c + dx; x < len(dots[0]) && dots[r*4+dy][x] {
						b |= bits[dy][dx]
					}
				}
			}
			if b != 0 {
				g.set(r, c, 0x2800+b, false)
			}
		}
	}
	for i, p := range spec.points {
		if !p.started {
			continue
		}
		c := cols.center(i)
		marked := false
		if mark, ok := dayMark(p); ok && !rule {
			g.set(rows-1, c, mark, i == spec.sel)
			marked = true
		}
		// The selected point; a marker in the same cell stays, highlighted.
		if r := rows - 1 - dot(p)/4; i == spec.sel && p.drawable() && !(marked && r == rows-1) {
			g.set(r, c, markPoint, true)
		}
	}
}

// segment calls set for each dot on the straight line between two dots.
func segment(set func(x, y int), x0, y0, x1, y1 int) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	e := dx + dy
	for {
		set(x0, y0)
		if x0 == x1 && y0 == y1 {
			return
		}
		if e2 := 2 * e; e2 >= dy {
			e += dy
			x0 += sx
		} else {
			e += dx
			y0 += sy
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Styles of axis line cells.
const (
	axisRule  = iota // the faint rule and its ticks
	axisMark         // a day marker
	axisShown        // the provisional or selected day, in the accent color
)

// axisLine draws the zero line under the plot, with a tick under each
// labeled day and the provisional day marked by tildes. Under a line it
// also carries each day's marker, beside the tilde of a provisional day.
func axisLine(spec chartSpec, cols dayColumns, labels dateAxis, zero string, yw int, compact bool) string {
	line := []rune(strings.Repeat("─", cols.w))
	style := make([]int, len(line))
	put := func(c int, r rune, st int) {
		if c >= 0 && c < len(line) {
			line[c], style[c] = r, st
		}
	}
	for _, l := range labels.labels {
		put(l.center, '┴', axisRule)
	}
	for i, p := range spec.points {
		if !p.started {
			continue
		}
		c := cols.center(i)
		mark, marked := dayMark(p)
		if spec.line && marked {
			st := axisMark
			if i == spec.sel {
				st = axisShown
			}
			put(c, mark, st)
		}
		if !p.provisional {
			continue
		}
		if !spec.line {
			for x := cols.x(i); x < cols.x(i)+cols.bw; x++ {
				put(x, markProvisional, axisShown)
			}
			continue
		}
		if !marked {
			put(c, markProvisional, axisShown)
			continue
		}
		// Beside the day's marker: right of it, or left of it at the right
		// edge or where the next day has a marker of its own.
		at := c + 1
		if at >= len(line) || style[at] != axisRule && c > 0 && style[c-1] == axisRule {
			at = c - 1
		}
		put(at, markProvisional, axisShown)
	}
	var b strings.Builder
	for start := 0; start < len(line); {
		end := start
		for end < len(line) && style[end] == style[start] {
			end++
		}
		switch run := string(line[start:end]); style[start] {
		case axisRule:
			b.WriteString(faint(run))
		case axisMark:
			b.WriteString(run)
		default:
			b.WriteString(accent(run))
		}
		start = end
	}
	s := b.String()
	if compact {
		return s
	}
	return padLeft(zero, yw) + " " + faint("└") + s
}

// dateLabel is a day number on the date axis.
type dateLabel struct {
	text   string
	start  int // first column
	center int // column of the day
}

// dateAxis is the date line: day numbers that do not touch, and a caret.
type dateAxis struct {
	w           int
	labels      []dateLabel
	caret       int   // column of the caret, or -1
	provisional []int // columns of the provisional day's ~
}

// dateLabels picks the day numbers to label in the plot of cols: the
// first and last day and every day, every second, fifth or tenth day,
// whichever is the densest whose labels stay a column apart. Labels that
// would touch the caret or another label are left out. With provisional,
// the provisional day's ~ also goes on the line, under the day or beside
// the caret, before any label, so it is never crowded out.
func dateLabels(ps []point, cols dayColumns, sel int, provisional bool) dateAxis {
	a := dateAxis{w: cols.w, caret: -1}
	used := make([]bool, cols.w+1)
	free := func(from, to int) bool {
		if from < 0 || to > cols.w {
			return false
		}
		for c := max(0, from-1); c < min(len(used), to+1); c++ {
			if used[c] {
				return false
			}
		}
		return true
	}
	take := func(from, to int) {
		for c := from; c < to; c++ {
			used[c] = true
		}
	}
	if sel >= 0 && sel < len(ps) {
		a.caret = cols.center(sel)
		if a.caret < cols.w {
			take(a.caret, a.caret+1)
		}
	}
	for i, p := range ps {
		if !provisional || !p.started || !p.provisional {
			continue
		}
		c := cols.center(i)
		for _, at := range []int{c, c + 1, c - 1} {
			if at >= 0 && at < cols.w && !used[at] {
				take(at, at+1)
				a.provisional = append(a.provisional, at)
				break
			}
		}
	}
	n := len(ps)
	if n == 0 {
		return a
	}
	every := 10
	for _, e := range []int{1, 2, 5} {
		// Two-digit labels need two columns and a gap.
		if cols.w >= n && e*cols.w/n >= 3 {
			every = e
			break
		}
	}
	try := func(i int) {
		s := strconv.Itoa(ps[i].day)
		c := cols.center(i)
		start := min(c-(len(s)-1)/2, cols.w-len(s)) // keep the last day inside
		if free(start, start+len(s)) {
			take(start, start+len(s))
			a.labels = append(a.labels, dateLabel{text: s, start: start, center: c})
		}
	}
	// The ends first, so they are never crowded out.
	try(0)
	if n > 1 {
		try(n - 1)
	}
	for i := 1; i < n-1; i++ {
		if d := ps[i].day; every == 1 || d%every == 0 {
			try(i)
		}
	}
	return a
}

// text renders the date line.
func (a dateAxis) text() string {
	line := []rune(strings.Repeat(" ", a.w))
	for _, l := range a.labels {
		copy(line[l.start:], []rune(l.text))
	}
	caret := a.caret >= 0 && a.caret < len(line)
	if caret {
		line[a.caret] = markSelected
	}
	for _, c := range a.provisional {
		line[c] = markProvisional
	}
	s := strings.TrimRight(string(line), " ")
	for _, m := range []rune{markSelected, markProvisional} {
		s = strings.ReplaceAll(s, string(m), accent(string(m)))
	}
	return s
}

// progress draws a bar w columns wide for a percentage. The bar is capped at
// 100% while the caller shows the actual percentage.
func progress(pct usage.Decimal, w int) string {
	if w <= 0 {
		return ""
	}
	q, _ := pct.Quo(usage.NewDecimal(100))
	n := int(q.Mul(usage.NewDecimal(int64(w))).RoundHalfUp(0).Float64())
	n = clamp(n, 0, w)
	if pct.Sign() > 0 && n == 0 {
		n = 1
	}
	return "[" + strings.Repeat("█", n) + strings.Repeat("░", w-n) + "]"
}
