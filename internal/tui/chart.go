package tui

import (
	"strconv"
	"strings"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Eighth blocks draw bar heights. The charts use only Unicode block
// elements, so no special font is needed.
var eighths = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// Day markers in charts. A day without rows differs from a measured zero,
// and an unknown value differs from both. Days that have not started are
// left blank.
const (
	markEmpty   = '·'
	markZero    = '_'
	markUnknown = '?'
)

// point is one day of a chart.
type point struct {
	value   usage.Measure
	started bool // false leaves the day blank
	empty   bool // the day returned no rows
}

func points(vals []usage.Measure, ok []bool, empty func(i int) bool) []point {
	ps := make([]point, len(vals))
	for i := range vals {
		ps[i] = point{value: vals[i], started: ok[i], empty: ok[i] && empty(i)}
	}
	return ps
}

// scaleMax returns the largest known value, or zero.
func scaleMax(ps []point) usage.Decimal {
	var top usage.Decimal
	for _, p := range ps {
		if p.started && !p.value.Unknown && p.value.Value.Cmp(top) > 0 {
			top = p.value.Value
		}
	}
	return top
}

// level returns the height of p in eighths, from 0 to rows×8. A positive
// value is at least one eighth so that it is never drawn as zero.
func level(p point, top usage.Decimal, rows int) int {
	if top.Sign() <= 0 || p.value.Value.Sign() <= 0 {
		return 0
	}
	q, _ := p.value.Value.Quo(top)
	n := int(q.Mul(usage.NewDecimal(int64(rows * 8))).RoundHalfUp(0).Float64())
	return clamp(n, 1, rows*8)
}

// columnWidth returns the width of each day column for n days in w columns.
func columnWidth(n, w int) int {
	if n == 0 {
		return 1
	}
	return clamp(w/n, 1, 3)
}

// bars draws a vertical bar chart rows high in w columns, followed by an
// axis line that marks the selected day (sel, or -1) and labels days.
func bars(ps []point, rows, w, sel int) []string {
	cw := columnWidth(len(ps), w)
	barW := cw
	if cw > 1 {
		barW = cw - 1 // leave a gap between days
	}
	top := scaleMax(ps)
	out := make([]string, rows)
	for r := range rows {
		var b strings.Builder
		floor := (rows - 1 - r) * 8 // eighths below this row
		for i, p := range ps {
			var ch rune = ' '
			switch {
			case !p.started:
			case r == rows-1 && p.value.Unknown:
				ch = markUnknown
			case r == rows-1 && p.empty:
				ch = markEmpty
			case r == rows-1 && p.value.Value.Sign() == 0:
				ch = markZero
			default:
				n := level(p, top, rows) - floor
				ch = eighths[clamp(n, 0, 8)]
			}
			cell := strings.Repeat(string(ch), barW) + strings.Repeat(" ", cw-barW)
			if i == sel && ch != ' ' {
				cell = accent(cell)
			}
			b.WriteString(cell)
		}
		out[r] = b.String()
	}
	return append(out, axis(len(ps), cw, sel))
}

// axis labels the first day, every fifth day and the last day where they
// fit, with a caret under the selected day.
func axis(n, cw, sel int) string {
	line := []rune(strings.Repeat(" ", n*cw+2))
	free := func(col, l int) bool {
		if col < 0 || col+l > len(line) {
			return false
		}
		for j := max(0, col-1); j < min(len(line), col+l+1); j++ {
			if line[j] != ' ' {
				return false
			}
		}
		return true
	}
	if sel >= 0 && sel < n {
		line[sel*cw] = '▲'
	}
	labels := []int{1}
	for d := 5; d < n; d += 5 {
		labels = append(labels, d)
	}
	if n > 1 {
		labels = append(labels, n)
	}
	for _, d := range labels {
		s := strconv.Itoa(d)
		if col := (d - 1) * cw; free(col, len(s)) {
			copy(line[col:], []rune(s))
		}
	}
	s := strings.TrimRight(string(line), " ")
	return strings.Replace(s, "▲", accent("▲"), 1)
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
