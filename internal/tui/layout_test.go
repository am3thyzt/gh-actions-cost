package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// layoutSizes is the terminal matrix (columns × rows) every layout is
// checked against: small, common and large terminals, and terminals that
// are wide but short or narrow but tall.
var layoutSizes = [][2]int{
	{60, 15}, {80, 24}, {100, 30}, {120, 36}, {160, 48}, {220, 70}, {180, 15}, {75, 60},
}

// layoutScreens are key sequences that reach every view and detail, with
// the metric and cumulative toggles.
var layoutScreens = [][]string{
	{"1"}, {"m", "g", "1"}, {"1", "tab"}, {"1", "shift+tab", "end"}, {"1", "enter"}, {"1", "tab", "enter"}, {"1", "shift+tab", "enter"},
	{"2"}, {"2", "up", "up", "up"}, {"2", "enter"}, {"m", "2", "enter"},
	{"3"}, {"3", "down", "down"}, {"3", "enter"}, {"3", "down", "enter", "g"},
	{"4"}, {"4", "end"}, {"4", "g", "home"}, {"4", "tab", "end"}, {"4", "enter"},
	{"4", "tab", "down", "down", "down"}, {"4", "tab", "down", "enter"}, {"4", "shift+tab", "end"},
	{"?"}, {"?", "end"},
}

// checkCells fails unless out is exactly h lines of exactly w columns.
func checkCells(t *testing.T, name, out string, w, h int) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Errorf("%s: %d lines, want %d", name, len(lines), h)
	}
	for i, l := range lines {
		if got := width(l); got != w {
			t.Errorf("%s: line %d is %d columns, want %d: %q", name, i, got, w, stripStyles(l))
		}
	}
}

// checkPanels fails if a panel is cut or overlaps another: every column
// that opens a panel must close it below, and no border is left behind.
func checkPanels(t *testing.T, name, s string) {
	t.Helper()
	open := map[int]bool{}
	for i, l := range strings.Split(s, "\n") {
		col := 0
		for _, r := range l {
			c := col
			col += runeWidth(r)
			switch r {
			case '╭', '┏':
				if open[c] {
					t.Errorf("%s: line %d column %d opens a panel inside another:\n%s", name, i, c, s)
				}
				open[c] = true
			case '╰', '┗':
				if !open[c] {
					t.Errorf("%s: line %d column %d closes a panel that was not opened:\n%s", name, i, c, s)
				}
				delete(open, c)
			}
		}
	}
	if len(open) > 0 {
		t.Errorf("%s: panels at columns %v are cut off:\n%s", name, open, s)
	}
}

// Every screen fills the terminal exactly, keeps its panels whole and
// keeps the totals, the status and the keys on screen, at every size of
// the matrix in both languages.
func TestLayoutMatrix(t *testing.T) {
	for _, lang := range i18n.Langs() {
		cat, err := i18n.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, size := range layoutSizes {
			for _, keys := range layoutScreens {
				name := fmt.Sprintf("%s %dx%d %v", lang, size[0], size[1], keys)
				m, f := newTestModel(t, lang, size[0], size[1])
				f.target = decimal(t, "5")
				press(m, "r")
				press(m, keys...)
				out := m.render()
				checkCells(t, name, out, size[0], size[1])
				s := stripStyles(out)
				checkPanels(t, name, s)
				lines := strings.Split(s, "\n")
				if !strings.Contains(lines[len(lines)-1], "q "+cat.T("key.quit")) {
					t.Errorf("%s: the key line lacks quit:\n%s", name, s)
				}
				if !strings.Contains(lines[len(lines)-2], "UTC") {
					t.Errorf("%s: the status line is missing:\n%s", name, s)
				}
				for _, want := range essentials(keys, cat, m.detail) {
					if !strings.Contains(s, want) {
						t.Errorf("%s: lacks %q:\n%s", name, want, s)
					}
				}
				// › promises details on Enter, so only lists that open
				// details show it.
				if keys[0] != "?" && keys[0] != "4" && detailKeys(keys) {
					if strings.Contains(s, "›") {
						t.Errorf("%s: shows › where Enter opens nothing:\n%s", name, s)
					}
				}
			}
		}
	}
}

// essentials lists text that must stay visible on the screen reached by
// keys, whatever the size.
func essentials(keys []string, cat *i18n.Catalog, d detail) []string {
	switch {
	case keys[0] == "?":
		return []string{cat.T("help.title")}
	case d == detailRepo:
		return []string{"•"} // the selected day of a repository's trend
	case detailKeys(keys) && (keys[0] != "4" || d != detailNone): // Costs opens a day only from its chart
		return []string{cat.T("column.repository")}
	case strings.Contains(strings.Join(keys, " "), "m"):
		return []string{"$5.28"} // the net total, also in the minutes view
	case keys[0] == "1":
		return []string{"860", "$5.28", "▲"}
	case keys[0] == "4" && (slices.Contains(keys, "end") || slices.Contains(keys, "down")):
		return []string{"$6.00", "$0.72", "$5.28"} // the breakdown may scroll past the runners
	case keys[0] == "4":
		return []string{"$6.00", "$0.72", "$5.28", cat.T("category.runner")}
	}
	return []string{"›"}
}

// detailKeys reports whether keys open a detail.
func detailKeys(keys []string) bool {
	return slices.Contains(keys, "enter")
}

// Narrow terminals keep every amount of the Costs breakdown whole.
func TestCostsKeepAmountsWhenNarrow(t *testing.T) {
	for _, lang := range i18n.Langs() {
		cat, _ := i18n.Load(lang)
		m, _ := newTestModel(t, lang, 60, 15)
		press(m, "4")
		s := screen(m)
		runners := cat.T("category.runner")
		var line string
		for _, l := range strings.Split(s, "\n") {
			if strings.Contains(l, runners) && strings.Contains(l, "$") {
				line = l
			}
		}
		if !strings.HasSuffix(strings.TrimRight(strings.TrimRight(line, "|│┃"), " "), "$5.28") {
			t.Errorf("%s: the runner row lost its net cost: %q\n%s", lang, line, s)
		}
		if strings.Contains(line, "…") {
			t.Errorf("%s: the runner row is cut: %q", lang, line)
		}
	}
}

// Short terminals leave the cost notes to the help, where they stay
// readable.
func TestCostNotesMoveToHelpWhenShort(t *testing.T) {
	m, _ := newTestModel(t, "en", 60, 15)
	press(m, "4")
	if s := screen(m); strings.Contains(s, "not a final charge") || !strings.Contains(s, "By category and SKU") {
		t.Errorf("short Costs should keep the breakdown and leave the notes out:\n%s", s)
	}
	press(m, "?", "end")
	if s := screen(m); !strings.Contains(s, "It is not a") || !strings.Contains(s, "Compared locally") {
		t.Errorf("help lacks the cost notes:\n%s", s)
	}
	m, _ = newTestModel(t, "en", 100, 30)
	press(m, "4")
	if s := screen(m); !strings.Contains(s, "not a final charge") {
		t.Errorf("Costs at 100x30 lacks the note:\n%s", s)
	}
}

// Larger terminals give the extra rows to charts and lists, so the useful
// area grows with the window and no large blank area remains.
func TestLayoutGrowsWithTheTerminal(t *testing.T) {
	for _, lang := range i18n.Langs() {
		testLayoutGrows(t, lang)
	}
}

func testLayoutGrows(t *testing.T, lang string) {
	growth := [][2]int{{80, 24}, {100, 30}, {120, 36}, {160, 48}, {220, 70}}
	prevChart, prevRows := 0, 0
	for _, size := range growth {
		m, _ := newTestModel(t, lang, size[0], size[1])
		press(m, "2")
		p := m.dailyPair(m.width, m.bodyHeight())
		rows := min(m.dailyRows(), m.dayLen())
		if rows < prevRows || p.chartH+rows <= prevChart+prevRows {
			t.Errorf("%v: Daily did not grow: chart %d (was %d), rows %d (was %d)", size, p.chartH, prevChart, rows, prevRows)
		}
		prevChart, prevRows = p.chartH, rows
		if size[1] >= 48 && rows < m.dayLen() {
			t.Errorf("%v: Daily shows %d of %d days", size, rows, m.dayLen())
		}
		for _, tab := range []string{"1", "2"} {
			press(m, tab)
			if blank := blankBodyLines(m); blank > 1 {
				t.Errorf("%v tab %s: %d blank body lines:\n%s", size, tab, blank, screen(m))
			}
		}
	}
	// The Overview chart is no longer capped at 12 rows.
	m, _ := newTestModel(t, lang, 220, 70)
	if bars := strings.Count(screen(m), "│ "); bars < 40 {
		t.Errorf("Overview at 220x70 uses only %d panel lines:\n%s", bars, screen(m))
	}
}

// blankBodyLines counts the blank lines at the end of the body.
func blankBodyLines(m *Model) int {
	lines := strings.Split(screen(m), "\n")
	body := lines[2 : 2+m.bodyHeight()]
	n := 0
	for i := len(body) - 1; i >= 0 && strings.TrimSpace(body[i]) == ""; i-- {
		n++
	}
	return n
}

// Wide but short terminals put the chart beside the list, so the list
// keeps the full height; narrow but tall ones stack them.
func TestChartBesideListWhenWideAndShort(t *testing.T) {
	cases := []struct {
		w, h   int
		beside bool
	}{
		{180, 15, true}, {120, 15, true}, {220, 70, false}, {75, 60, false}, {80, 15, false}, {119, 15, false},
	}
	for _, c := range cases {
		for _, keys := range [][]string{{"2"}, {"3", "enter"}} {
			m, _ := newTestModel(t, "en", c.w, c.h)
			press(m, keys...)
			s := screen(m)
			var beside bool
			for _, l := range strings.Split(s, "\n") {
				if strings.Contains(l, "Jun 10") && (strings.Contains(l, "││") || strings.Contains(l, "┃┃")) {
					beside = true
				}
			}
			if beside != c.beside {
				t.Errorf("%dx%d %v: beside = %t, want %t:\n%s", c.w, c.h, keys, beside, c.beside, s)
			}
			mark := "›Wed, " // Enter opens the day, and Daily shows the weekday
			if keys[0] == "3" {
				mark = "•" // the day of a trend only moves the chart marker
			}
			if !strings.Contains(s, mark+"Jun 10") {
				t.Errorf("%dx%d %v: the selected day is not visible:\n%s", c.w, c.h, keys, s)
			}
		}
	}
}

// Wide terminals put the Costs chart beside the summary and the
// breakdown, so a short window keeps all three.
func TestCostsSideBySideWhenWide(t *testing.T) {
	m, _ := newTestModel(t, "en", 180, 15)
	press(m, "4")
	s := screen(m)
	top, item := false, false
	for _, l := range strings.Split(s, "\n") {
		top = top || strings.Contains(l, "Costs · ") && strings.Contains(l, "gross $0.54 · net $0.54")
		item = item || strings.Contains(l, "Item") && strings.Contains(l, "┤")
	}
	if !top || !item {
		t.Errorf("Costs at 180x15 is not side by side:\n%s", s)
	}
}

// Amounts stay next to the names on wide terminals, and tables only take
// the rows they need.
func TestTablesStayCompactOnWideTerminals(t *testing.T) {
	m, _ := newTestModel(t, "en", 220, 70)
	press(m, "3")
	s := screen(m)
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, "octo-test/demo-app") {
			if col := strings.Index(l, "715"); col > 100 {
				t.Errorf("minutes are %d columns from the name: %q", col, l)
			}
		}
	}
	lines := strings.Split(s, "\n")
	top, bottom := -1, -1
	for i, l := range lines {
		if strings.HasPrefix(l, "┏") && top < 0 { // the focused list
			top = i
		}
		if strings.HasPrefix(l, "┗") && bottom < 0 {
			bottom = i
		}
	}
	// A border, the header, four repositories and the selected name.
	if got := bottom - top + 1; got != 8 {
		t.Errorf("Repositories box is %d lines, want 8:\n%s", got, s)
	}
}

// Resizing keeps the selection, clamps scrolling and leaves no fragments:
// after the sequence, each screen equals the first one at the same size.
func TestResizeSequence(t *testing.T) {
	seq := [][2]int{{220, 70}, {120, 36}, {80, 24}, {60, 15}, {220, 70}}
	for _, lang := range i18n.Langs() {
		for _, keys := range [][]string{
			{"1"}, {"1", "up", "up"}, {"1", "tab", "down"}, {"1", "shift+tab", "down"}, {"1", "tab", "enter", "down"},
			{"2", "up", "up", "up", "up"}, {"2", "enter", "down"}, {"3", "down", "down"},
			{"3", "enter", "up", "up"}, {"4", "end"}, {"4", "up", "up"}, {"4", "g", "tab", "end"},
			{"4", "tab", "down", "down"}, {"4", "shift+tab", "end"}, {"4", "tab", "down", "enter", "down"}, {"?", "down", "down"},
		} {
			m, _ := newTestModel(t, lang, seq[0][0], seq[0][1])
			press(m, keys...)
			first := m.render()
			day, repo, detail := m.selectedDay(), m.repos.cursor, m.detailRows.cursor
			top, dayRepo, cost := m.topRepos.cursor, m.dayRepos.cursor, m.skus.cursor
			for _, size := range seq[1:] {
				m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				name := fmt.Sprintf("%s %v at %v", lang, keys, size)
				out := m.render()
				checkCells(t, name, out, size[0], size[1])
				checkPanels(t, name, stripStyles(out))
				if m.selectedDay() != day || m.repos.cursor != repo || m.detailRows.cursor != detail ||
					m.topRepos.cursor != top || m.dayRepos.cursor != dayRepo || m.skus.cursor != cost {
					t.Errorf("%s: the selection changed", name)
				}
				s := stripStyles(out)
				switch f := m.focused(); {
				case f == panelOverviewChart || f == panelCostsChart:
					if !strings.Contains(s, "▲") {
						t.Errorf("%s: the selected day is not marked:\n%s", name, s)
					}
				case f == panelDays || f == panelRepos || f == panelOverviewDayRepos || f == panelOverviewTop:
					if !strings.Contains(s, "›") {
						t.Errorf("%s: the selected row is not visible:\n%s", name, s)
					}
				case f == panelRepoDays || f == panelDayRepos:
					if !strings.Contains(s, "•") {
						t.Errorf("%s: the selected day is not visible:\n%s", name, s)
					}
				case f == panelCostItems:
					if !strings.Contains(s, "›") {
						t.Errorf("%s: the selected row is not visible:\n%s", name, s)
					}
				case f == panelCostRepos:
					// A clipped list shows which rows are visible.
					want := m.rangeLabel(m.costRepos.offset, m.costReposPageRows(), len(m.selectedCostContribs()))
					if want == "" || !strings.Contains(s, want) {
						t.Errorf("%s: the scroll position %q is not shown:\n%s", name, want, s)
					}
				}
			}
			if got := m.render(); got != first {
				t.Errorf("%s %v: the screen differs after the resize sequence:\n%s\nwant:\n%s", lang, keys, stripStyles(got), stripStyles(first))
			}
		}
	}
}

// Very small terminals show only a centered resize hint, and the views
// come back when the terminal grows.
func TestResizeHintBelowTheMinimum(t *testing.T) {
	for _, size := range [][2]int{{59, 15}, {60, 11}, {20, 5}, {1, 1}, {0, 0}} {
		m, _ := newTestModel(t, "en", size[0], size[1])
		press(m, "2")
		out := m.render()
		if size[1] > 0 {
			checkCells(t, fmt.Sprint(size), out, size[0], size[1])
		}
		if s := stripStyles(out); strings.ContainsAny(s, "╭│╰") {
			t.Errorf("%v: panels drawn below the minimum:\n%s", size, s)
		}
		if size[0] >= 40 {
			s := stripStyles(out)
			if !strings.Contains(s, "60×12") || strings.HasPrefix(s, "The") {
				t.Errorf("%v: the hint is missing or not centered:\n%s", size, s)
			}
		}
		m.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
		checkCells(t, "minimum", m.render(), minWidth, minHeight)
		if s := screen(m); !strings.Contains(s, "›Wed, Jun 10") {
			t.Errorf("%v: Daily did not come back at the minimum:\n%s", size, s)
		}
	}
}

// Short terminals fold warnings into one line, so totals keep their rows.
func TestWarningsFoldInShortTerminals(t *testing.T) {
	src := sampleSource(t)
	src.Gaps = []usage.Gap{{Code: "page_failed"}}
	src.Items[1].NetAmount = usage.NullDecimal{}
	for _, c := range []struct {
		w, h, want int
	}{{60, 15, 1}, {180, 15, 1}, {80, 24, 3}, {220, 70, 2}} {
		m, f := newTestModel(t, "en", c.w, c.h)
		f.sources[june] = src
		press(m, "r")
		if got := len(m.warningLines(m.width)); got != c.want {
			t.Errorf("%dx%d: %d warning lines, want %d:\n%s", c.w, c.h, got, c.want, screen(m))
		}
		if s := screen(m); !strings.Contains(s, "860") {
			t.Errorf("%dx%d: minutes are not shown:\n%s", c.w, c.h, s)
		}
	}
	// One long warning is shortened rather than replaced by a count.
	m, f := newTestModel(t, "en", 60, 15)
	one := sampleSource(t)
	one.Gaps = []usage.Gap{{Code: "page_failed"}}
	f.sources[june] = one
	press(m, "r")
	if w := m.warningLines(m.width); len(w) != 1 || !strings.Contains(stripStyles(w[0]), "! Part of the month") {
		t.Errorf("one warning: %q", w)
	}
}

// The help scrolls when it does not fit and shows which lines are visible.
func TestHelpScrollsWhenShort(t *testing.T) {
	m, _ := newTestModel(t, "en", 60, 15)
	press(m, "?")
	s := screen(m)
	if !strings.Contains(s, "Keys · 1–9 of") || !strings.Contains(s, "↑↓ scroll") {
		t.Fatalf("help is not marked as scrolling:\n%s", s)
	}
	press(m, "down", "j")
	if s := screen(m); !strings.Contains(s, "Keys · 3–11 of") {
		t.Errorf("help did not scroll:\n%s", s)
	}
	press(m, "end", "down")
	if s := screen(m); !strings.Contains(s, "or changed.") {
		t.Errorf("help end does not show the last note:\n%s", s)
	}
	press(m, "home")
	if s := screen(m); !strings.Contains(s, "Keys · 1–9 of") {
		t.Errorf("home did not return to the top:\n%s", s)
	}
	press(m, "x")
	if m.help {
		t.Error("another key did not close the help")
	}
	m, _ = newTestModel(t, "en", 220, 70)
	press(m, "?")
	if s := screen(m); strings.Contains(s, "↑↓ scroll") || strings.Contains(s, " of ") && strings.Contains(s, "Keys ·") {
		t.Errorf("help scrolls although it fits:\n%s", s)
	}
}

func TestSplit(t *testing.T) {
	for _, c := range []struct{ h, need, chart, list int }{
		{7, 10, 0, 7},    // too short for both: the list keeps the rows
		{8, 10, 4, 4},    // the smallest chart and list
		{20, 32, 8, 12},  // two fifths for the chart
		{66, 32, 32, 34}, // the list takes only what it needs
		{32, 32, 12, 20}, // two fifths when the list cannot fit
		{10, 1, 6, 4},    // a list box is never smaller than listBoxMin
		{44, 31, 11, 33}, // the whole list beside a readable chart
	} {
		chart, list := split(c.h, c.need)
		if chart != c.chart || list != c.list || chart+list != c.h {
			t.Errorf("split(%d, %d) = %d, %d, want %d, %d", c.h, c.need, chart, list, c.chart, c.list)
		}
	}
}

func TestNameWidthAndBeside(t *testing.T) {
	if got := nameWidth([]string{"ab", "日本語"}, 4, 20); got != 6 {
		t.Errorf("nameWidth = %d, want 6", got)
	}
	if got := nameWidth([]string{strings.Repeat("x", 50)}, 4, 20); got != 20 {
		t.Errorf("nameWidth = %d, want 20", got)
	}
	got := beside([]string{"a", "b"}, []string{"1", "2", "3"}, 3)
	want := []string{"a  1", "b  2", "   3"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("beside = %q, want %q", got, want)
	}
}

// manySource is a fictional month with many repositories, long and
// Japanese names and several SKUs.
func manySource(t *testing.T) *usage.Source {
	t.Helper()
	src := sampleSource(t)
	for i := range 40 {
		name := fmt.Sprintf("octo-test/repo-%02d", i)
		switch i % 4 {
		case 1:
			name = fmt.Sprintf("octo-test/日本語のとても長いリポジトリ名-%02d", i)
		case 2:
			name = fmt.Sprintf("octo-test/%s-%02d", strings.Repeat("long-name-", 8), i)
		}
		it := item(t, 1+i%10, name, 5+i*3, i%3 == 0)
		if i%5 == 0 {
			it.SKU = fmt.Sprintf("actions_linux_%d_core", 2+i%8)
		}
		src.Items = append(src.Items, it)
	}
	return src
}

// Many rows, long names, Japanese names, an empty month and a failed read
// keep every screen inside the terminal.
func TestLayoutMatrixWithUnusualData(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *fakeLoader)
		keys  [][]string
	}{
		{"many rows", func(f *fakeLoader) { f.sources[june] = manySource(t) },
			[][]string{{"1"}, {"2", "enter"}, {"3", "end"}, {"3", "down", "enter"}, {"4", "end"}}},
		{"empty month", func(f *fakeLoader) { f.sources[june] = &usage.Source{} },
			[][]string{{"1"}, {"2"}, {"2", "enter"}, {"3"}, {"3", "enter"}, {"4"}}},
		{"failed read", func(f *fakeLoader) { f.err = fmt.Errorf("HTTP 502 from api.github.com\nretry later") },
			[][]string{{"1"}, {"2"}, {"4"}}},
	}
	for _, c := range cases {
		for _, lang := range i18n.Langs() {
			for _, size := range layoutSizes {
				for _, keys := range c.keys {
					m, f := newTestModel(t, lang, size[0], size[1])
					c.setup(f)
					f.target = decimal(t, "0")
					m.months = map[usage.Period]*month{}
					run(m, m.Init())
					press(m, keys...)
					name := fmt.Sprintf("%s %s %v %v", c.name, lang, size, keys)
					out := m.render()
					checkCells(t, name, out, size[0], size[1])
					checkPanels(t, name, stripStyles(out))
				}
			}
		}
	}
}

// Costs keeps the breakdown, its first row and the net cost at every
// supported height, with or without a warning line, and offers scrolling
// while the breakdown is clipped.
func TestCostsBreakdownAtShortHeights(t *testing.T) {
	warned := sampleSource(t)
	warned.Gaps = []usage.Gap{{Code: "page_failed"}}
	for _, lang := range i18n.Langs() {
		cat, _ := i18n.Load(lang)
		for _, size := range [][2]int{{60, 12}, {60, 13}, {60, 14}, {149, 13}, {149, 12}, {100, 12}} {
			for _, warn := range []bool{false, true} {
				for _, target := range []string{"", "5"} {
					m, f := newTestModel(t, lang, size[0], size[1])
					if warn {
						f.sources[june] = warned
					}
					if target != "" {
						f.target = decimal(t, target)
					}
					press(m, "r", "4")
					name := fmt.Sprintf("%s %v warning=%t budget=%q", lang, size, warn, target)
					if warn && len(m.warningLines(m.width)) != 1 {
						t.Fatalf("%s: want one warning line", name)
					}
					out := m.render()
					checkCells(t, name, out, size[0], size[1])
					s := stripStyles(out)
					checkPanels(t, name, s)
					// The first row is selected and opens its repositories.
					if !strings.Contains(s, cat.T("costs.breakdown")) || !strings.Contains(s, "›"+cat.T("category.runner")) {
						t.Errorf("%s: the breakdown or its selected first row is missing:\n%s", name, s)
					}
					if !strings.Contains(s, "$5.28") {
						t.Errorf("%s: the net cost is missing:\n%s", name, s)
					}
					keys := strings.Split(s, "\n")[size[1]-1]
					if !strings.Contains(keys, "↑↓") {
						t.Errorf("%s: the key line lacks moving: %q", name, keys)
					}
				}
			}
		}
	}
}

// The key line offers scrolling in Costs only while the breakdown is on
// screen.
func TestCostsKeysWithoutBreakdown(t *testing.T) {
	m, _ := newTestModel(t, "en", 60, 12)
	press(m, "4")
	if l := m.costsLayout(m.width, 6); l.tableH != 0 {
		t.Fatalf("a 6-row body should leave no room for the breakdown, got %d rows", l.tableH)
	}
	if !strings.Contains(m.keysLine(m.width), "↑↓") {
		t.Error("the breakdown fits at 60x12, so scrolling should be offered")
	}
	// No report: nothing to scroll.
	m, f := newTestModel(t, "en", 60, 12)
	f.err = fmt.Errorf("offline")
	m.months = map[usage.Period]*month{}
	run(m, m.Init())
	press(m, "4")
	if strings.Contains(stripStyles(m.keysLine(m.width)), "↑↓") {
		t.Errorf("no report, yet scrolling is offered: %q", stripStyles(m.keysLine(m.width)))
	}
}
