package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// discountedSource is the fictional June with every row fully discounted.
func discountedSource(t *testing.T) *usage.Source {
	t.Helper()
	src := sampleSource(t)
	for i := range src.Items {
		src.Items[i].NetAmount = dec(t, "0")
		src.Items[i].DiscountAmount = src.Items[i].GrossAmount
	}
	return src
}

// chartLines returns the lines of the Costs chart box on screen s.
func chartLines(t *testing.T, s, title string) []string {
	t.Helper()
	var out []string
	in := false
	for _, l := range strings.Split(s, "\n") {
		switch {
		case strings.Contains(l, title):
			in = true
		case in && strings.Contains(l, "┗"), in && strings.Contains(l, "╰"):
			return out
		case in:
			out = append(out, l)
		}
	}
	t.Fatalf("no chart %q:\n%s", title, s)
	return nil
}

func TestDiscountRate(t *testing.T) {
	m := func(s string) usage.Measure { return usage.Measure{Value: dec(t, s).Decimal} }
	unknown := usage.Measure{Unknown: true}
	cases := []struct {
		name            string
		gross, discount usage.Measure
		want            string
	}{
		{"some", m("6"), m("0.72"), "12%"},
		{"full", m("0.72"), m("0.72"), "100%"},
		{"none", m("1"), m("0"), "0%"},
		{"rounded", m("3"), m("1"), "33.3%"},
		{"zero gross", m("0"), m("0"), ""},
		{"unknown gross", unknown, m("1"), ""},
		{"unknown discounts", m("1"), unknown, ""},
	}
	for _, c := range cases {
		got, ok := discountRate(usage.Totals{Gross: c.gross, Discount: c.discount})
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: rate = %q, %t; want %q", c.name, got, ok, c.want)
		}
	}
}

// The summary gives the month's amounts and discount rate, with the local
// budget beside them where there is room. A month without gross cost has
// no rate.
func TestCostsSummaryAmountsBesideBudget(t *testing.T) {
	for _, lang := range i18n.Langs() {
		cat, _ := i18n.Load(lang)
		m, f := newTestModel(t, lang, 100, 30)
		f.target = decimal(t, "5")
		press(m, "r", "4")
		s := screen(m)
		rate := lineWith(s, cat.T("tui.costs.discount_rate"))
		if !strings.Contains(rate, "12%") {
			t.Errorf("%s: no discount rate:\n%s", lang, s)
		}
		if l := lineWith(s, cat.T("costs.gross")); !strings.Contains(l, cat.T("summary.budget")) {
			t.Errorf("%s: the budget is not beside the amounts: %q\n%s", lang, l, s)
		}
		// Above the target, only the bar is capped.
		over := cat.T("budget.over", "percent", "105.7%", "target", "$5.00", "excess", "$0.28")
		bar := lineWith(s, over)
		if bar == "" || !strings.Contains(bar, "["+strings.Repeat("█", strings.Count(bar, "█"))+"]") || strings.Contains(bar, "░") {
			t.Errorf("%s: the bar is not full and capped: %q\n%s", lang, bar, s)
		}
		// Narrow terminals stack them.
		m.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
		s = screen(m)
		if l := lineWith(s, cat.T("costs.gross")); l == "" || strings.Contains(l, cat.T("summary.budget")) {
			t.Errorf("%s: 60 columns should stack the budget: %q\n%s", lang, l, s)
		}
		// May has no usage, so no rate.
		press(m, "[")
		if s := screen(m); strings.Contains(s, cat.T("tui.costs.discount_rate")) {
			t.Errorf("%s: a month without gross cost shows a rate:\n%s", lang, s)
		}
	}
}

// A fully discounted month still shows its gross cost in the chart, as
// shade, with the net cost at zero: daily and cumulative.
func TestCostsChartShowsFullyDiscountedGross(t *testing.T) {
	m, f := newTestModel(t, "en", 100, 30)
	f.sources[june] = discountedSource(t)
	press(m, "r", "4")
	s := screen(m)
	for _, want := range []string{"Net cost               $0.00", "Discount rate           100%", "Jun 10: gross $0.54 · net $0.00"} {
		if !strings.Contains(s, want) {
			t.Errorf("lacks %q:\n%s", want, s)
		}
	}
	body := strings.Join(chartLines(t, s, "Daily gross and net cost")[:2], "\n")
	if !strings.Contains(body, "░") || strings.ContainsAny(body, "▁▂▃▄▅▆▇█") {
		t.Errorf("the gross shade should show without net bars:\n%s", s)
	}
	press(m, "g")
	s = screen(m)
	lines := chartLines(t, s, "Cumulative gross and net cost · Jun 10: gross $6.00 · net $0.00")
	if !strings.Contains(strings.Join(lines, "\n"), "░") || !strings.Contains(lines[len(lines)-4], "⣀") {
		t.Errorf("the cumulative chart should shade gross and draw net along zero:\n%s", s)
	}
}

// The chart draws net cost over the gross shade, so a partly discounted
// day shows both, and its value axis covers the larger series.
func TestCostsChartDrawsBothSeries(t *testing.T) {
	ps := func(vals ...string) []point {
		var out []point
		for i, v := range vals {
			out = append(out, point{day: i + 1, started: true, value: usage.Measure{Value: dec(t, v).Decimal}})
		}
		return out
	}
	spec := chartSpec{points: ps("1", "0", "4"), back: ps("2", "3", "4"), sel: -1, usd: true}
	lines, _ := plot(spec, 30, 6)
	s := stripStyles(strings.Join(lines, "\n"))
	if !strings.Contains(s, "$4.00") || !strings.Contains(s, "░") || !strings.Contains(s, "█") {
		t.Errorf("both series should show on one axis:\n%s", s)
	}
	// Day 3 is not discounted: its net bar covers the shade.
	for _, l := range lines[:len(lines)-2] {
		if r := []rune(stripStyles(l)); len(r) > 0 && r[len(r)-1] == markShade {
			t.Errorf("an undiscounted day shows shade:\n%s", s)
		}
	}
}

// The chart selects the day Overview and Daily select and shows its gross
// and net cost, or the running totals, while the summary keeps the month.
func TestCostsChartSelectsTheSharedDay(t *testing.T) {
	m, _ := newTestModel(t, "en", 100, 30)
	press(m, "2", "end", "4") // a future day on Daily moves to the latest started day
	if m.focused() != panelCostsChart || m.selectedDay() != 9 {
		t.Fatalf("focus = %v, day = %d", m.focused(), m.selectedDay())
	}
	press(m, "up")
	s := screen(m)
	for _, want := range []string{"Jun 9: gross $1.20 · net $1.20", "$6.00", "$5.28"} {
		if !strings.Contains(s, want) {
			t.Errorf("lacks %q:\n%s", want, s)
		}
	}
	press(m, "g")
	if s := screen(m); !strings.Contains(s, "Jun 9: gross $5.46 · net $4.74") || !strings.Contains(s, "Gross cost             $6.00") {
		t.Errorf("cumulative values or month totals are wrong:\n%s", s)
	}
	press(m, "home")
	if m.selectedDay() != 0 {
		t.Errorf("Home: day %d", m.selectedDay())
	}
	press(m, "pgdown")
	if m.selectedDay() != 7 {
		t.Errorf("PgDn: day %d", m.selectedDay())
	}
	press(m, "end", "2")
	if m.selectedDay() != 9 || m.focused() != panelDays {
		t.Errorf("Daily should share the day: %d", m.selectedDay())
	}
}

// Enter on the chart opens the selected day's details, and Esc returns to
// the chart.
func TestCostsChartOpensTheDay(t *testing.T) {
	m, _ := newTestModel(t, "en", 100, 30)
	press(m, "4", "up", "enter")
	if m.detail != detailDay || m.selectedDay() != 8 {
		t.Fatalf("detail = %v, day = %d", m.detail, m.selectedDay())
	}
	if s := screen(m); !strings.Contains(s, "Repositories on Jun 9") || !strings.Contains(s, "[Costs]") {
		t.Errorf("the day detail is not shown on Costs:\n%s", s)
	}
	press(m, "esc")
	if m.detail != detailNone || m.focused() != panelCostsChart || m.selectedDay() != 8 {
		t.Errorf("Esc: detail = %v, focus = %v, day = %d", m.detail, m.focused(), m.selectedDay())
	}
}

// Moving through Costs, switching charts, opening a day and resizing
// read nothing from GitHub.
func TestCostsKeysReadNothing(t *testing.T) {
	m, f := newTestModel(t, "en", 100, 30)
	before := len(f.reads)
	press(m, "4", "up", "g", "pgup", "home", "end", "tab", "down", "end", "enter", "down", "esc", "tab", "down",
		"shift+tab", "shift+tab", "enter", "esc", "g", "m")
	for _, size := range layoutSizes {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.render()
	}
	if len(f.reads) != before {
		t.Errorf("local navigation read GitHub: %v", f.reads[before:])
	}
}

// A day with unknown net cost is marked ? and its title says so; a
// storage-only day keeps its small cost in both series.
func TestCostsChartPartialAndStorageDays(t *testing.T) {
	m, f := newTestModel(t, "en", 100, 30)
	src := sampleSource(t)
	src.Items[1].NetAmount = usage.NullDecimal{} // June 2
	f.sources[june] = src
	press(m, "r", "4")
	for range 8 {
		press(m, "up")
	}
	s := screen(m)
	if !strings.Contains(s, "Jun 2: gross $2.07 · net unknown") || !strings.Contains(strings.Join(chartLines(t, s, "Jun 2"), "\n"), "?") {
		t.Errorf("an unknown day is not marked:\n%s", s)
	}
	gross, net := m.costPoints()
	for _, p := range []point{gross[3], net[3]} {
		if p.zero || p.empty || p.value.Value.Sign() <= 0 {
			t.Errorf("the storage day reads as no cost: %+v", p)
		}
	}
}

// Under a cumulative line the gross shade stops at the latest day that has
// started, which is selected here.
func TestCostsShadeStopsAtTheLatestDay(t *testing.T) {
	m, _ := newTestModel(t, "en", 100, 30)
	press(m, "4", "g")
	s := screen(m)
	lines := chartLines(t, s, "Cumulative gross and net cost")
	caret := width(lines[len(lines)-2][:strings.Index(lines[len(lines)-2], "▲")])
	for _, l := range lines[:len(lines)-3] {
		if i := strings.LastIndex(l, "░"); i >= 0 && width(l[:i]) > caret {
			t.Errorf("the shade runs past June 10 at column %d: %q\n%s", caret, l, s)
		}
	}
}
