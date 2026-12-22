package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// dec parses a fictional amount.
func dec(t *testing.T, s string) usage.NullDecimal {
	t.Helper()
	d, err := usage.ParseDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return usage.NullDecimal{Decimal: d, Valid: true}
}

func pt(t *testing.T, v string, started, empty bool) point {
	t.Helper()
	d := dec(t, v).Decimal
	return point{value: usage.Measure{Value: d}, started: started, empty: empty, zero: started && !empty && d.Sign() == 0}
}

// days returns n started days valued by f, numbered from 1.
func days(t *testing.T, n int, f func(i int) string) []point {
	t.Helper()
	ps := make([]point, n)
	for i := range ps {
		ps[i] = pt(t, f(i), true, false)
		ps[i].day = i + 1
	}
	return ps
}

// body splits plot output into the plot rows, the axis line and the date
// line, without styles.
func body(t *testing.T, lines []string) (rows []string, rule, dates string) {
	t.Helper()
	if len(lines) < 3 {
		t.Fatalf("too few lines: %q", lines)
	}
	for _, l := range lines[:len(lines)-2] {
		rows = append(rows, stripStyles(l))
	}
	return rows, stripStyles(lines[len(lines)-2]), stripStyles(lines[len(lines)-1])
}

// plotCells returns the plot columns of a row, after the value axis.
func plotCells(t *testing.T, row string) []rune {
	t.Helper()
	r := []rune(row)
	for i, c := range r {
		if c == '│' || c == '┤' || c == '└' {
			return r[i+1:]
		}
	}
	t.Fatalf("no value axis in %q", row)
	return nil
}

func TestNewValueScale(t *testing.T) {
	cent := dec(t, "0.01").Decimal
	one := usage.NewDecimal(1)
	for _, c := range []struct {
		hi   string
		rows int
		unit usage.Decimal
		step string
		top  string
		span int
	}{
		{"345", 4, one, "200", "400", 2},
		{"433", 5, one, "200", "500", 2}, // the top need not be a tick
		{"860", 15, one, "200", "1000", 3},
		{"860", 20, one, "200", "1000", 4},
		{"12.69", 3, cent, "10", "15", 2},
		{"0", 3, one, "1", "1", 3},            // all zeros: one unit
		{"0.4", 3, one, "1", "1", 3},          // fractional minutes: whole ticks
		{"0.003", 3, cent, "0.01", "0.01", 3}, // tiny amounts: one cent
		{"0.07", 6, cent, "0.05", "0.075", 4}, // never 0.025, which rounds to $0.03
		{"7", 1, one, "10", "10", 1},
	} {
		s := newValueScale(dec(t, c.hi).Decimal, c.rows, c.unit)
		if s.step.String() != c.step || s.top.String() != c.top || s.span != c.span {
			t.Errorf("newValueScale(%s, %d) = step %s top %s span %d, want %s %s %d", c.hi, c.rows, s.step, s.top, s.span, c.step, c.top, c.span)
		}
	}
}

// The plot always reaches the largest value, has one to maxTicks ticks
// above zero, and its labels never repeat once rounded for display.
func TestNewValueScaleLabelsAreDistinct(t *testing.T) {
	cent := dec(t, "0.01").Decimal
	for cents := int64(0); cents <= 5000; cents += 7 {
		hi, _ := usage.NewDecimal(cents).Quo(usage.NewDecimal(100))
		for rows := 1; rows <= 20; rows++ {
			s := newValueScale(hi, rows, cent)
			if s.span < 1 || s.span > rows || rows/s.span > maxTicks || !reaches(s.step, rows, s.span, hi) {
				t.Fatalf("newValueScale(%s, %d) = step %s span %d", hi, rows, s.step, s.span)
			}
			seen := map[string]bool{}
			for k := 0; k <= rows/s.span; k++ {
				l := i18n.USD(s.step.Mul(usage.NewDecimal(int64(k))))
				if seen[l] {
					t.Fatalf("newValueScale(%s, %d): label %s repeats", hi, rows, l)
				}
				seen[l] = true
			}
		}
	}
}

// Ticks are the same number of rows apart, counted from zero on the axis
// line, at every chart height.
func TestPlotTicksAreEvenlySpaced(t *testing.T) {
	for _, hi := range []string{"0", "0.07", "2.07", "12.69", "99.5", "433"} {
		ps := days(t, 30, func(int) string { return hi })
		for h := 3; h <= 40; h++ {
			lines, _ := plot(chartSpec{points: ps, sel: 0, usd: true}, 90, h)
			rows, _, _ := body(t, lines)
			gap, last := 0, len(rows)
			for r := len(rows) - 1; r >= 0; r-- {
				if !strings.Contains(rows[r], "┤") {
					continue
				}
				if gap == 0 {
					gap = last - r
				}
				if last-r != gap {
					t.Errorf("max %s, height %d: ticks %d and %d rows apart:\n%s", hi, h, gap, last-r, strings.Join(rows, "\n"))
				}
				last = r
			}
			if gap == 0 {
				t.Errorf("max %s, height %d: no tick above zero", hi, h)
			}
		}
	}
}

func TestPlotMarksEveryDayState(t *testing.T) {
	ps := []point{
		pt(t, "8", true, false),    // top of the scale
		pt(t, "0.01", true, false), // tiny but positive
		pt(t, "0", true, false),    // measured zero
		pt(t, "0", true, true),     // no rows
		{value: usage.Measure{Unknown: true}, started: true},
		pt(t, "0", false, false), // not started: blank
	}
	for i := range ps {
		ps[i].day = i + 1
	}
	ps[1].provisional = true
	lines, compact := plot(chartSpec{points: ps, sel: 1, unit: " min"}, 30, 5)
	if compact || len(lines) != 5 {
		t.Fatalf("compact %t, %d lines: %q", compact, len(lines), lines)
	}
	rows, rule, dates := body(t, lines)
	bottom := plotCells(t, rows[len(rows)-1])
	cols := newDayColumns(len(ps), len(bottom))
	want := []rune{'█', '▁', markZero, markEmpty, markUnknown, ' '}
	for i, r := range want {
		if got := bottom[cols.x(i)]; got != r {
			t.Errorf("day %d bottom = %q, want %q (row %q)", i+1, got, r, string(bottom))
		}
	}
	if !strings.Contains(lines[len(lines)-3], sgrCyan+"▁") {
		t.Errorf("selected bar is not highlighted: %q", lines[len(lines)-3])
	}
	if r := plotCells(t, rule); r[cols.x(1)] != markProvisional {
		t.Errorf("provisional day not marked on the axis line: %q", rule)
	}
	if r := []rune(dates); !strings.ContainsRune(dates, markSelected) || r[strings.IndexRune(string(r), markSelected)] != markSelected {
		t.Errorf("no caret: %q", dates)
	}
	if !strings.HasPrefix(strings.TrimSpace(rule), "0 min └") {
		t.Errorf("axis line lacks zero: %q", rule)
	}
}

func TestPlotAllZerosDrawsNoBars(t *testing.T) {
	ps := days(t, 30, func(int) string { return "0" })
	lines, _ := plot(chartSpec{points: ps, sel: -1, unit: " min"}, 60, 8)
	rows, rule, _ := body(t, lines)
	for _, l := range rows[:len(rows)-1] {
		if strings.TrimSpace(string(plotCells(t, l))) != "" {
			t.Errorf("row %q should be empty", l)
		}
	}
	if !strings.ContainsRune(rows[len(rows)-1], markZero) {
		t.Errorf("bottom row %q should mark zeros", rows[len(rows)-1])
	}
	if !strings.Contains(rows[0], "1 min ┤") || !strings.Contains(rule, "0 min └") {
		t.Errorf("all zeros need a one-unit scale:\n%s", strings.Join(append(rows, rule), "\n"))
	}
}

// Every value of a spike month stays visible, and the scale tops out
// above the spike with a round number.
func TestPlotLargeSpike(t *testing.T) {
	ps := days(t, 31, func(i int) string {
		if i == 15 {
			return "50000"
		}
		return "1"
	})
	lines, _ := plot(chartSpec{points: ps, sel: 15, unit: " min"}, 80, 12)
	rows, _, _ := body(t, lines)
	bottom := plotCells(t, rows[len(rows)-1])
	cols := newDayColumns(31, len(bottom))
	for i := range ps {
		if bottom[cols.x(i)] == ' ' {
			t.Errorf("day %d vanished: %q", i+1, string(bottom))
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(rows[0]), "50,000 min ┤") {
		t.Errorf("top tick = %q", rows[0])
	}
}

func TestPlotSmallUSD(t *testing.T) {
	ps := days(t, 28, func(i int) string { return []string{"0.001", "0.004", "0"}[i%3] })
	lines, _ := plot(chartSpec{points: ps, sel: 0, usd: true}, 60, 6)
	rows, rule, _ := body(t, lines)
	if !strings.Contains(rows[0], "$0.01 ┤") || !strings.Contains(rule, "$0.00 └") {
		t.Errorf("ticks:\n%s\n%s", strings.Join(rows, "\n"), rule)
	}
	all := strings.Join(rows, "\n")
	for _, bad := range []string{"$0.001", "$0.004", "$0.005"} {
		if strings.Contains(all, bad) {
			t.Errorf("tick %s is finer than a cent", bad)
		}
	}
	bottom := plotCells(t, rows[len(rows)-1])
	if cols := newDayColumns(28, len(bottom)); bottom[cols.x(0)] == ' ' || bottom[cols.x(0)] == markZero {
		t.Errorf("tiny amounts are not visible: %q", string(bottom))
	}
}

// Short and long months spread across the plot with readable dates:
// the first and last days are labeled, labels never touch and stay in
// date order, and future days stay blank.
func TestPlotDateAxis(t *testing.T) {
	for _, n := range []int{28, 29, 30, 31} {
		for _, w := range []int{40, 56, 76, 116, 216} {
			ps := days(t, n, func(i int) string { return strconv.Itoa(i % 7) })
			for i := n - 5; i < n; i++ {
				ps[i] = point{day: i + 1}
			}
			for _, c := range []struct {
				sel  int
				line bool
			}{{0, false}, {n - 6, false}, {n - 1, false}, {0, true}, {n - 6, true}, {n - 1, true}} {
				sel := c.sel
				lines, compact := plot(chartSpec{points: ps, sel: sel, line: c.line, unit: " min"}, w, 10)
				rows, rule, dates := body(t, lines)
				name := fmt.Sprintf("%d days in %d columns, day %d selected, line %t", n, w, sel+1, c.line)
				for _, l := range append(append(rows, rule), dates) {
					if width(l) > w {
						t.Errorf("%s: line wider than the plot: %q", name, l)
					}
				}
				if compact {
					t.Errorf("%s: the value axis should fit", name)
					continue
				}
				pw := len(plotCells(t, rows[0]))
				cols := newDayColumns(n, pw)
				for i := 1; i < n && pw >= 2*n-1; i++ {
					if gap := cols.x(i) - cols.x(i-1) - cols.bw; gap < 1 {
						t.Errorf("%s: days %d and %d touch", name, i, i+1)
					}
				}
				if cols.x(n-1)+cols.bw != pw {
					t.Errorf("%s: last day ends at %d of %d", name, cols.x(n-1)+cols.bw, pw)
				}
				axis := dateLabels(ps, cols, sel, false)
				prevEnd, prevDay := -2, 0
				sorted := append([]dateLabel(nil), axis.labels...)
				sortLabels(sorted)
				for _, l := range sorted {
					d, _ := strconv.Atoi(l.text)
					if l.start <= prevEnd || d <= prevDay {
						t.Errorf("%s: label %q touches or precedes the previous one: %q", name, l.text, dates)
					}
					prevEnd, prevDay = l.start+len(l.text), d
				}
				has := map[string]bool{}
				for _, l := range axis.labels {
					has[l.text] = true
				}
				for _, d := range []int{1, n} {
					if d-1 != sel && !has[strconv.Itoa(d)] {
						t.Errorf("%s: day %d is not labeled: %q", name, d, dates)
					}
				}
				if axis.caret != cols.center(sel) {
					t.Errorf("%s: caret at %d, want %d", name, axis.caret, cols.center(sel))
				}
				for _, row := range rows {
					c := plotCells(t, row)
					if s := strings.TrimSpace(string(c[cols.x(n-5):])); s != "" {
						t.Errorf("%s: future days drawn: %q", name, row)
					}
				}
			}
		}
	}
}

func sortLabels(ls []dateLabel) {
	for i := range ls {
		for j := i + 1; j < len(ls); j++ {
			if ls[j].start < ls[i].start {
				ls[i], ls[j] = ls[j], ls[i]
			}
		}
	}
}

// The chart always fills the lines it is given, at any height.
func TestPlotHeight(t *testing.T) {
	ps := days(t, 30, func(i int) string { return strconv.Itoa(i * 3) })
	for h := 2; h <= 60; h++ {
		for _, line := range []bool{false, true} {
			lines, _ := plot(chartSpec{points: ps, sel: 3, line: line, unit: " min"}, 70, h)
			if len(lines) != h {
				t.Errorf("height %d (line %t): %d lines", h, line, len(lines))
			}
		}
	}
	// One row: the top tick on the row; zero and the provisional day on
	// the date line, which also serves as the axis.
	ps[20].provisional = true
	lines, _ := plot(chartSpec{points: ps, sel: 3, unit: " min"}, 70, 2)
	dates := stripStyles(lines[1])
	if !strings.Contains(stripStyles(lines[0]), "┤") || !strings.HasPrefix(strings.TrimSpace(dates), "0 min") ||
		!strings.ContainsRune(dates, markProvisional) {
		t.Errorf("one-row chart: %q", lines)
	}
}

// When the value axis would leave less than a column per day, the chart
// keeps the days and leaves the axis out.
func TestPlotCompact(t *testing.T) {
	ps := days(t, 31, func(i int) string { return strconv.Itoa(1000 * i) })
	lines, compact := plot(chartSpec{points: ps, sel: 3, unit: " min"}, 36, 6)
	if !compact {
		t.Fatalf("not compact: %q", lines)
	}
	for _, l := range lines {
		if strings.ContainsAny(l, "┤└") || strings.Contains(l, "min") {
			t.Errorf("compact chart has an axis: %q", l)
		}
	}
}

func TestPlotLine(t *testing.T) {
	// Running totals: 10, 20, 30, unknown from day 4, then not started.
	ps := days(t, 6, func(i int) string { return strconv.Itoa(10 * (i + 1)) })
	ps[3].value = usage.Measure{Unknown: true}
	ps[4].value = usage.Measure{Unknown: true}
	ps[5] = point{day: 6}
	lines, _ := plot(chartSpec{points: ps, sel: 2, line: true, unit: " min"}, 40, 8)
	rows, rule, _ := body(t, lines)
	pw := len(plotCells(t, rows[0]))
	cols := newDayColumns(len(ps), pw)
	braille := func(c rune) bool { return c >= 0x2800 && c <= 0x28ff }
	var dots, points int
	for _, row := range rows {
		cells := plotCells(t, row)
		for c, ch := range cells {
			switch {
			case braille(ch) && c > cols.center(2):
				t.Errorf("line continues past the last known day: %q", row)
			case braille(ch):
				dots++
			case ch == markPoint:
				points++
				if c != cols.center(2) {
					t.Errorf("selected point at column %d, want %d", c, cols.center(2))
				}
			}
		}
	}
	if dots == 0 || points != 1 {
		t.Errorf("dots %d, points %d:\n%s", dots, points, strings.Join(rows, "\n"))
	}
	// Day markers go on the axis line, so they never cut the line.
	if axis := plotCells(t, rule); axis[cols.center(3)] != markUnknown || axis[cols.center(5)] == markUnknown {
		t.Errorf("axis line %q", string(axis))
	}
	if !strings.Contains(lines[0]+strings.Join(lines, ""), accent(string(markPoint))) {
		t.Error("selected point is not highlighted")
	}
}

// A single known day is still drawn on its own.
func TestPlotLineOnePoint(t *testing.T) {
	ps := []point{pt(t, "5", true, false), {day: 2}}
	ps[0].day = 1
	for _, sel := range []int{0, 1} {
		lines, _ := plot(chartSpec{points: ps, sel: sel, line: true, unit: " min"}, 40, 6)
		rows, _, _ := body(t, lines)
		got := strings.Join(rows, "")
		if !strings.ContainsAny(got, "●⠁⠂⠄⡀⠈⠐⠠⢀") {
			t.Errorf("sel %d: the only point is missing:\n%s", sel, strings.Join(rows, "\n"))
		}
	}
}

func TestProgressIsCappedAt100(t *testing.T) {
	for in, want := range map[string]string{
		"0":     "[░░░░░░░░░░]",
		"0.1":   "[█░░░░░░░░░]", // any use shows
		"80":    "[████████░░]",
		"100":   "[██████████]",
		"112.5": "[██████████]",
	} {
		if got := progress(dec(t, in).Decimal, 10); got != want {
			t.Errorf("progress(%s) = %q, want %q", in, got, want)
		}
	}
}

// chartBox returns the lines of the first chart box on the screen: from
// its top border to its bottom border, without styles.
func chartBox(t *testing.T, s, title string) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if out == nil && !strings.Contains(l, title) {
			continue
		}
		out = append(out, l)
		if len(out) > 1 && (strings.Contains(l, "╰") || strings.Contains(l, "┗")) {
			// Cut off a list beside the chart.
			w := 0
			for _, r := range out[0] {
				w += runeWidth(r)
				if r == '╮' || r == '┓' {
					break
				}
			}
			for i, l := range out {
				col := 0
				for j, r := range l {
					if col >= w {
						l = l[:j]
						break
					}
					col += runeWidth(r)
				}
				out[i] = l
			}
			return out
		}
	}
	t.Fatalf("no chart %q:\n%s", title, s)
	return nil
}

// At every size of the matrix, in both languages, every chart has a value
// axis with units and zero, dates spread across its width and the
// selected day marked.
func TestChartsAtEverySize(t *testing.T) {
	for _, lang := range i18n.Langs() {
		cat, err := i18n.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, size := range layoutSizes {
			for _, keys := range [][]string{{"1"}, {"2"}, {"g", "2"}, {"m", "2"}, {"m", "g", "1"}, {"3", "enter"}} {
				name := fmt.Sprintf("%s %dx%d %v", lang, size[0], size[1], keys)
				m, _ := newTestModel(t, lang, size[0], size[1])
				press(m, keys...)
				s := screen(m)
				title := m.metricLabel()
				if !strings.Contains(s, title) {
					if keys[0] == "1" && size[1] < 24 {
						continue // short Overview keeps the totals and may drop the chart
					}
					t.Errorf("%s: no chart:\n%s", name, s)
					continue
				}
				box := chartBox(t, s, title)
				all := strings.Join(box, "\n")
				if !strings.Contains(box[0], cat.T("chart.selected", "date", cat.Date(time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)), "value", "")) {
					t.Errorf("%s: title lacks the selected day: %q", name, box[0])
				}
				zero := "0 " + cat.T("unit.minutes")
				if slices.Contains(keys, "m") {
					zero = "$0.00"
				}
				if !strings.Contains(all, zero) || !strings.Contains(all, "┤") {
					t.Errorf("%s: no value axis with %q:\n%s", name, zero, all)
				}
				dates := []rune(box[len(box)-2])
				caret := slices.Index(dates, markSelected)
				last := strings.LastIndex(string(dates), "30")
				if caret < 0 || last < 0 {
					t.Errorf("%s: date line %q lacks the caret or day 30", name, string(dates))
					continue
				}
				// Day 30 sits near the right edge, so the month fills the plot.
				if w := len(dates); utf8.RuneCountInString(string(dates)[:last]) < w*8/10 {
					t.Errorf("%s: day 30 at column %d of %d: %q", name, utf8.RuneCountInString(string(dates)[:last]), w, string(dates))
				}
			}
		}
	}
}

// Sorting a list never reorders the chart: it stays in date order and
// marks the same day.
func TestSortingKeepsChartOrder(t *testing.T) {
	for _, keys := range [][]string{{"2"}, {"g", "2"}, {"m", "2"}} {
		m, _ := newTestModel(t, "en", 120, 36)
		press(m, keys...)
		before := chartBox(t, screen(m), m.metricLabel())
		pointsBefore := describe(m.dayPoints())
		press(m, "s")
		if !m.sortByMetric {
			t.Fatal("s did not sort by the metric")
		}
		after := chartBox(t, screen(m), m.metricLabel())
		if got := describe(m.dayPoints()); got != pointsBefore {
			t.Errorf("%v: sorting changed the points:\n%s\n%s", keys, pointsBefore, got)
		}
		// The bars and the value axis stay; only the title and the marker
		// follow the selected day. A line also moves its selected point.
		mask := func(ls []string) string {
			return strings.Map(func(r rune) rune {
				if r == markPoint || r >= 0x2800 && r <= 0x28ff {
					return '.'
				}
				return r
			}, strings.Join(ls[1:len(ls)-3], "\n"))
		}
		if mask(before) != mask(after) || !m.cumulative && strings.Join(before[1:len(before)-3], "\n") != strings.Join(after[1:len(after)-3], "\n") {
			t.Errorf("%v: sorting changed the chart:\n%s\n---\n%s", keys, strings.Join(before, "\n"), strings.Join(after, "\n"))
		}
		// Moving the selection in the sorted list moves the marker to
		// that day, not to a position in the list.
		press(m, "home")
		sel := m.selectedDay()
		box := chartBox(t, screen(m), m.metricLabel())
		dates := []rune(box[len(box)-2])
		inner := []rune(box[1])
		pw := len(plotCells(t, string(inner[2:len(inner)-2])))
		off := len(dates) - 2 - pw // the value axis and the border
		cols := newDayColumns(30, pw)
		if got := slices.Index(dates, markSelected) - off; got != cols.center(sel) {
			t.Errorf("%v: caret at %d, want day %d at %d: %q", keys, got, sel+1, cols.center(sel), string(dates))
		}
	}
}

// describe lists points by value and state, for comparisons.
func describe(ps []point) string {
	var b strings.Builder
	for _, p := range ps {
		fmt.Fprintf(&b, "%d=%s/%t%t%t%t%t ", p.day, p.value.Value, p.value.Unknown, p.started, p.empty, p.zero, p.provisional)
	}
	return b.String()
}

// Extreme values stay within the plot: a huge value falls back to the
// compact chart, and a negative value draws nothing below zero.
func TestPlotExtremeValues(t *testing.T) {
	ps := days(t, 30, func(i int) string { return []string{"1e100", "-5", "3"}[i%3] })
	for _, line := range []bool{false, true} {
		lines, compact := plot(chartSpec{points: ps, sel: 1, line: line, unit: " min"}, 60, 8)
		if len(lines) != 8 || !compact {
			t.Errorf("line %t: compact %t, %d lines", line, compact, len(lines))
		}
		for _, l := range lines {
			if width(l) > 60 {
				t.Errorf("line %t: %q is wider than the plot", line, stripStyles(l))
			}
		}
	}
}

// A day with an unknown value never gets a bar, even when the rows that
// had values add up to more than zero.
func TestPlotUnknownDayHasNoBar(t *testing.T) {
	ps := days(t, 30, func(int) string { return "40" })
	ps[12].value = usage.Measure{Value: dec(t, "35").Decimal, Unknown: true} // a partial sum
	for _, sel := range []int{12, 3} {
		lines, _ := plot(chartSpec{points: ps, sel: sel, unit: " min"}, 70, 8)
		rows, _, _ := body(t, lines)
		cols := newDayColumns(30, len(plotCells(t, rows[0])))
		for r, row := range rows {
			got := plotCells(t, row)[cols.x(12)]
			want := ' '
			if r == len(rows)-1 {
				want = markUnknown
			}
			if got != want {
				t.Errorf("sel %d row %d: day 13 = %q, want %q", sel, r, got, want)
			}
		}
	}
}

// Under a line, the markers of days without rows, measured zeros and an
// unknown value sit on the axis line, the provisional tilde beside them,
// and the line itself stays whole on the bottom row.
func TestPlotLineMarkersOnTheAxis(t *testing.T) {
	ps := days(t, 30, func(int) string { return "0" })
	for i := 10; i < 30; i++ {
		ps[i] = point{day: i + 1}
	}
	ps[2].empty, ps[2].zero = true, false
	ps[9].provisional = true
	lines, _ := plot(chartSpec{points: ps, sel: 2, line: true, unit: " min"}, 70, 6)
	rows, rule, _ := body(t, lines)
	cols := newDayColumns(30, len(plotCells(t, rows[0])))
	bottom := plotCells(t, rows[len(rows)-1])
	for i := range 10 {
		c := bottom[cols.center(i)]
		if !(c >= 0x2800 && c <= 0x28ff) && c != markPoint {
			t.Errorf("day %d: the line is cut by %q: %q", i+1, c, string(bottom))
		}
	}
	axis := plotCells(t, rule)
	for i, want := range map[int]rune{0: markZero, 2: markEmpty, 9: markZero} {
		if axis[cols.center(i)] != want {
			t.Errorf("day %d: axis %q, want %q: %q", i+1, axis[cols.center(i)], want, string(axis))
		}
	}
	if axis[cols.center(9)+1] != markProvisional {
		t.Errorf("no tilde beside the provisional marker: %q", string(axis))
	}
	if !strings.Contains(lines[len(lines)-2], sgrCyan+string(markEmpty)) {
		t.Errorf("selected day's marker is not highlighted: %q", lines[len(lines)-2])
	}
}

// Without an axis line, a selected day's marker stays visible and is
// highlighted instead of being covered by the selected point.
func TestPlotOneRowLineKeepsSelectedMarker(t *testing.T) {
	ps := days(t, 30, func(i int) string { return strconv.Itoa(i) })
	ps[4].empty, ps[4].zero = true, false
	lines, _ := plot(chartSpec{points: ps, sel: 4, line: true, unit: " min"}, 70, 2)
	if !strings.Contains(lines[0], sgrCyan+string(markEmpty)) || strings.ContainsRune(stripStyles(lines[0]), markPoint) {
		t.Errorf("one-row line: %q", lines[0])
	}
}

// A day whose minutes are partly unknown shows ? in the Daily and Overview
// charts, not a bar of the known part.
func TestUnknownDayInCharts(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 36)
	src := sampleSource(t)
	unknown := item(t, 3, "octo-test/demo-app", 10, false)
	unknown.Quantity = usage.NullDecimal{} // the API left the quantity out
	src.Items = append(src.Items, unknown)
	f.sources[june] = src
	press(m, "r")
	if d := m.report().Days[2]; !d.Minutes.Unknown {
		t.Fatalf("fixture: Jun 3 minutes are known: %+v", d.Minutes)
	}
	for _, keys := range []string{"1", "2"} {
		press(m, keys)
		box := chartBox(t, screen(m), m.metricLabel())
		inner := func(l string) []rune { r := []rune(l); return plotCells(t, string(r[2:len(r)-2])) }
		rows := box[1 : len(box)-3]
		cols := newDayColumns(30, len(inner(rows[0])))
		for r, row := range rows {
			got := inner(row)[cols.x(2)]
			if r == len(rows)-1 && got != markUnknown || r < len(rows)-1 && got != ' ' {
				t.Errorf("tab %s row %d: Jun 3 = %q:\n%s", keys, r, got, strings.Join(box, "\n"))
			}
		}
	}
}

// A long repository name is shortened in a trend's title, so the selected
// day's value stays visible on narrow terminals.
func TestTrendTitleKeepsTheSelectedValue(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, w := range []int{60, 75, 80} {
			m, _ := newTestModel(t, lang, w, 24)
			press(m, "3", "down", "down", "enter")
			rp := m.detailRepository()
			if rp == nil || !strings.Contains(rp.Name, "a-very-long") {
				t.Fatalf("fixture: opened %+v", rp)
			}
			box := chartBox(t, screen(m), m.metricLabel())
			sel := m.report().Days[m.detailRows.cursor].Date
			want := m.cat.T("chart.selected", "date", m.cat.Date(sel), "value", "")
			if !strings.Contains(box[0], want) || !strings.Contains(box[0], "octo-test/a-") {
				t.Errorf("%s %d columns: title %q lacks %q or the name", lang, w, box[0], want)
			}
		}
	}
}

// The provisional day's ~ stays visible on the last day of the month,
// whatever marker the day has, for bars and lines, with and without an
// axis line and at one or two columns a day, selected or not.
func TestProvisionalLastDayStaysMarked(t *testing.T) {
	type state struct {
		name string
		set  func(p *point)
	}
	states := []state{
		{"value", func(p *point) {}},
		{"no rows", func(p *point) { p.value, p.empty, p.zero = usage.Measure{}, true, false }},
		{"zero", func(p *point) { p.value, p.zero = usage.Measure{}, true }},
		{"unknown", func(p *point) { p.value, p.zero = usage.Measure{Unknown: true}, false }},
	}
	for _, n := range []int{30, 31} {
		for _, st := range states {
			for _, line := range []bool{false, true} {
				for _, h := range []int{2, 6} {
					for _, perDay := range []int{1, 2} {
						for _, sel := range []int{n - 1, n - 2, 0} {
							ps := days(t, n, func(i int) string { return strconv.Itoa(i + 1) })
							st.set(&ps[n-1])
							ps[n-1].provisional = true
							spec := chartSpec{points: ps, sel: sel, line: line, unit: " min"}
							w := n*perDay + 10 // the value axis takes up to 10 columns
							lines, compact := plot(spec, w, h)
							tail := stripStyles(strings.Join(lines[len(lines)-min(2, len(lines)):], "\n"))
							if compact || !strings.ContainsRune(tail, markProvisional) {
								t.Errorf("%d days, %s, line %t, height %d, %d col/day, sel %d: no ~ (compact %t):\n%s",
									n, st.name, line, h, perDay, sel+1, compact, stripStyles(strings.Join(lines, "\n")))
							}
						}
					}
				}
			}
		}
	}
}
