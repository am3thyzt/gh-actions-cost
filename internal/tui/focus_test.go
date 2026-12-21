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

// Focus cycles through any number of panels and wraps at both ends.
func TestNextFocusWrapsAround(t *testing.T) {
	three := []panel{panelDays, panelRepos, panelCostItems}
	cases := []struct {
		targets []panel
		cur     panel
		delta   int
		want    panel
	}{
		{nil, panelNone, 1, panelNone},
		{nil, panelDays, -1, panelNone},
		{[]panel{panelDays}, panelDays, 1, panelDays},
		{[]panel{panelDays}, panelDays, -1, panelDays},
		{three, panelDays, 1, panelRepos},
		{three, panelRepos, 1, panelCostItems},
		{three, panelCostItems, 1, panelDays},  // wraps forward
		{three, panelDays, -1, panelCostItems}, // wraps backward
		{three, panelRepos, -1, panelDays},
		{three, panelNone, 1, panelDays},       // nothing focused yet
		{three, panelNone, -1, panelCostItems}, // nothing focused yet
		{three, panelRepoDays, 1, panelDays},   // a panel that is gone
	}
	for _, c := range cases {
		if got := nextFocus(c.targets, c.cur, c.delta); got != c.want {
			t.Errorf("nextFocus(%v, %v, %d) = %v, want %v", c.targets, c.cur, c.delta, got, c.want)
		}
	}
}

// A remembered panel keeps the focus while it is available; otherwise the
// first panel has it.
func TestPickFocusFallsBackToTheFirstPanel(t *testing.T) {
	two := []panel{panelDays, panelRepos}
	cases := []struct {
		targets []panel
		want    panel
		got     panel
	}{
		{nil, panelDays, panelNone},
		{two, panelRepos, panelRepos},
		{two, panelNone, panelDays},
		{two, panelCostItems, panelDays},
		{[]panel{panelRepos}, panelDays, panelRepos},
		// A hidden panel passes the focus to the panel whose selection it
		// shows, not to the first one.
		{[]panel{panelCostsChart, panelCostItems}, panelCostRepos, panelCostItems},
		{[]panel{panelCostsChart}, panelCostRepos, panelCostsChart},
		{[]panel{panelDayRepos}, panelDaySKUs, panelDayRepos},
	}
	for _, c := range cases {
		if got := pickFocus(c.targets, c.want); got != c.got {
			t.Errorf("pickFocus(%v, %v) = %v, want %v", c.targets, c.want, got, c.got)
		}
	}
}

// manyReposSource adds n fictional repositories to Jun 9, so its day
// detail scrolls.
func manyReposSource(t *testing.T, n int) *usage.Source {
	src := sampleSource(t)
	for i := range n {
		src.Items = append(src.Items, item(t, 9, fmt.Sprintf("octo-test/repo-%02d", i), 10+i, false))
	}
	return src
}

// Only interactive panels take the focus: charts and lists with a
// selection, and lists that scroll while they are clipped.
func TestFocusTargetsPerView(t *testing.T) {
	cases := []struct {
		name string
		w, h int
		keys []string
		want []panel
	}{
		{"Overview", 80, 24, []string{"1"}, []panel{panelOverviewChart, panelOverviewTop}},
		{"wide Overview", 120, 36, []string{"1"}, []panel{panelOverviewChart, panelOverviewDayRepos, panelOverviewTop}},
		{"Overview on an empty day", 120, 36, []string{"1", "up", "up"}, []panel{panelOverviewChart, panelOverviewTop}},
		{"Daily", 80, 24, []string{"2"}, []panel{panelDays}},
		{"day detail", 80, 24, []string{"2", "enter"}, []panel{panelDayRepos}},
		{"Repositories", 80, 24, []string{"3"}, []panel{panelRepos}},
		{"repository detail", 80, 24, []string{"3", "enter"}, []panel{panelRepoDays}},
		{"clipped Costs", 60, 15, []string{"4"}, []panel{panelCostItems}},
		{"Costs with clipped repositories", 120, 32, []string{"4"}, []panel{panelCostsChart, panelCostItems, panelCostRepos}},
		{"Costs leaving repositories to Enter", 80, 24, []string{"4"}, []panel{panelCostsChart, panelCostItems}},
		{"Costs that fit", 220, 70, []string{"4"}, []panel{panelCostsChart, panelCostItems}},
		{"cost detail that fits", 220, 70, []string{"4", "tab", "enter"}, nil},
		{"clipped cost detail", 60, 12, []string{"4", "enter"}, []panel{panelCostDetail}},
		{"day detail from Costs", 220, 70, []string{"4", "enter"}, []panel{panelDayRepos}},
		{"help", 80, 24, []string{"2", "?"}, nil},
	}
	for _, c := range cases {
		m, _ := newTestModel(t, "en", c.w, c.h)
		press(m, c.keys...)
		if got := m.focusTargets(); !slices.Equal(got, c.want) {
			t.Errorf("%s: targets = %v, want %v", c.name, got, c.want)
		}
	}
	// Nothing to focus without a report or without repositories, except
	// the Overview chart.
	m, f := newTestModel(t, "en", 80, 24)
	press(m, "[", "3")
	if got := m.focusTargets(); got != nil {
		t.Errorf("empty month: targets = %v", got)
	}
	press(m, "1")
	if got := m.focusTargets(); !slices.Equal(got, []panel{panelOverviewChart}) {
		t.Errorf("empty month Overview: targets = %v", got)
	}
	f.err = fmt.Errorf("offline")
	m.months = map[usage.Period]*month{}
	run(m, m.Init())
	press(m, "2")
	if got := m.focusTargets(); got != nil || m.focused() != panelNone {
		t.Errorf("no report: targets = %v", got)
	}
}

// Tab and Shift+Tab move the focus within a view and never change tabs;
// with one panel or none, they change nothing.
func TestTabKeysMoveFocusNotTabs(t *testing.T) {
	for _, start := range []string{"2", "3", "4"} {
		m, _ := newTestModel(t, "en", 60, 15)
		press(m, start)
		tb, f, days, repos := m.tab, m.focused(), m.days, m.repos
		press(m, "tab", "tab", "shift+tab")
		if m.tab != tb || m.focused() != f || m.days != days || m.repos != repos {
			t.Errorf("tab %s: tab = %d, focus = %v", start, m.tab, m.focused())
		}
	}
	// Overview cycles through its panels in both directions, wrapping at
	// either end, and remembers the choice.
	m, _ := newTestModel(t, "en", 120, 36)
	press(m, "1")
	want := []panel{panelOverviewChart, panelOverviewDayRepos, panelOverviewTop}
	for i := range 4 {
		if got := m.focused(); got != want[i%3] {
			t.Errorf("after %d Tab: focus = %v, want %v", i, got, want[i%3])
		}
		press(m, "tab")
	}
	press(m, "shift+tab")
	if m.focused() != panelOverviewChart || m.tab != tabOverview {
		t.Errorf("Shift+Tab: focus = %v, tab = %d", m.focused(), m.tab)
	}
	press(m, "shift+tab", "2", "1")
	if m.focused() != panelOverviewTop {
		t.Errorf("Shift+Tab wraps and is kept: focus = %v", m.focused())
	}
	// A remembered panel that is not in the view falls back to the first.
	press(m, "2")
	m.focus[screenDaily] = panelCostItems // not a Daily panel
	if m.focused() != panelDays {
		t.Errorf("focus = %v, want the first Daily panel", m.focused())
	}
}

// Movement keys act on the focused panel only, with half pages, pages and
// both ends.
func TestMovementKeysInTheFocusedList(t *testing.T) {
	m, _ := newTestModel(t, "en", 60, 15)
	press(m, "2", "home")
	page := m.pageRows()
	if m.days.cursor != 0 || page < 2 {
		t.Fatalf("home: cursor = %d, page = %d", m.days.cursor, page)
	}
	steps := []struct {
		key  string
		want int
	}{
		{"j", 1}, {"down", 2}, {"k", 1}, {"up", 0},
		{"ctrl+d", halfPage(page)}, {"ctrl+u", 0},
		{"pgdown", page}, {"pgup", 0}, {"space", page},
		{"end", m.dayLen() - 1}, {"down", m.dayLen() - 1}, {"home", 0}, {"up", 0},
	}
	repos := m.repos
	for _, s := range steps {
		press(m, s.key)
		if m.days.cursor != s.want {
			t.Errorf("%s: cursor = %d, want %d", s.key, m.days.cursor, s.want)
		}
		if m.days.cursor < m.days.offset || m.days.cursor >= m.days.offset+page {
			t.Errorf("%s: cursor %d outside rows %d+%d", s.key, m.days.cursor, m.days.offset, page)
		}
	}
	if m.repos != repos {
		t.Error("an unfocused list moved")
	}
}

// The repositories of a Costs breakdown row open nothing, so they scroll
// without a cursor and show the visible range when clipped.
func TestScrollingPanelsHaveNoCursor(t *testing.T) {
	for _, lang := range i18n.Langs() {
		m, _ := newTestModel(t, lang, 120, 32)
		press(m, "4", "tab", "tab")
		page, n := m.costReposPageRows(), len(m.selectedCostContribs())
		if m.focused() != panelCostRepos || n <= page {
			t.Fatalf("%s: focus = %v, %d rows in %d", lang, m.focused(), n, page)
		}
		title := m.cat.T("tui.costs.repos_title", "item", m.cat.T("category.runner"), "month", m.cat.Month(june))
		check := func(key string, offset int) {
			t.Helper()
			s := screen(m)
			box := strings.Join(chartLines(t, s, title), "\n")
			if m.costRepos.offset != offset {
				t.Errorf("%s %s: offset = %d, want %d", lang, key, m.costRepos.offset, offset)
			}
			if strings.ContainsAny(box, "›•") {
				t.Errorf("%s %s: a scrolling list shows a cursor:\n%s", lang, key, s)
			}
			if want := m.rangeLabel(offset, page, n); !strings.Contains(s, want) {
				t.Errorf("%s %s: lacks %q:\n%s", lang, key, want, s)
			}
		}
		check("start", 0)
		press(m, "j")
		check("j", 1)
		press(m, "end")
		check("end", n-page)
		press(m, "down")
		check("down at the end", n-page)
		press(m, "home")
		check("home", 0)
		if !strings.Contains(stripStyles(m.keysLine(m.width)), "↑↓ "+m.cat.T("key.scroll")) {
			t.Errorf("%s: key line lacks scrolling: %q", lang, stripStyles(m.keysLine(m.width)))
		}
	}
}

// A day's repositories open nothing, so their selection is marked • and
// the list shows its visible range when clipped.
func TestDayDetailSelectsWithoutOpening(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	f.sources[june] = manyReposSource(t, 20)
	press(m, "r", "2", "up", "enter")
	if m.detail != detailDay || m.focused() != panelDayRepos || m.detailRows.cursor != 0 {
		t.Fatalf("detail = %d, focus = %v, cursor = %d", m.detail, m.focused(), m.detailRows.cursor)
	}
	page := m.detailPageRows()
	press(m, "ctrl+d")
	if m.detailRows.cursor != halfPage(page) {
		t.Errorf("ctrl+d: cursor = %d, want %d", m.detailRows.cursor, halfPage(page))
	}
	press(m, "end")
	if m.detailRows.cursor != 20 || m.detailRows.offset != 21-page {
		t.Errorf("end: %+v", m.detailRows)
	}
	s := screen(m)
	if strings.Contains(s, "›") || !strings.Contains(s, "•") || !strings.Contains(s, "of 21") {
		t.Errorf("day detail:\n%s", s)
	}
	press(m, "enter")
	if m.detail != detailDay {
		t.Error("Enter in a day detail changed it")
	}
}

// Esc returns to the same row, scroll position and focus, and a detail
// opens at its own start each time.
func TestEscRestoresFocusAndScroll(t *testing.T) {
	m, f := newTestModel(t, "en", 60, 15)
	f.sources[june] = manyReposSource(t, 20)
	press(m, "r", "2", "end")
	for range 21 {
		press(m, "up") // Jun 9 at the top of a scrolled page
	}
	if d := m.report().Days[m.selectedDay()]; d.Date.Day() != 9 {
		t.Fatalf("selected %v", d.Date)
	}
	days := m.days
	press(m, "enter", "pgdown")
	if m.detailRows.offset == 0 {
		t.Fatal("the day detail did not scroll")
	}
	press(m, "esc")
	if m.detail != detailNone || m.days != days || m.focused() != panelDays {
		t.Errorf("after Esc: days = %+v, want %+v, focus = %v", m.days, days, m.focused())
	}
	press(m, "enter")
	if m.detailRows.offset != 0 {
		t.Errorf("reopened detail starts at %d", m.detailRows.offset)
	}

	m, _ = newTestModel(t, "en", 60, 15)
	press(m, "3", "down", "down")
	repos := m.repos
	press(m, "enter", "home", "esc")
	if m.repos != repos || m.focused() != panelRepos {
		t.Errorf("repositories after Esc: %+v, want %+v", m.repos, repos)
	}
}

// Switching tabs and back keeps each tab's selection, scroll position and
// focus.
func TestTabReturnKeepsFocusAndPosition(t *testing.T) {
	m, _ := newTestModel(t, "en", 60, 15)
	press(m, "3", "down", "down", "4", "j", "j")
	repos, skus := m.repos, m.skus
	press(m, "1", "right", "2", "l", "4")
	if m.skus != skus || m.focused() != panelCostItems {
		t.Errorf("Costs after return: %+v, want %+v", m.skus, skus)
	}
	press(m, "h")
	if m.repos != repos || m.focused() != panelRepos {
		t.Errorf("Repositories after return: %+v, want %+v", m.repos, repos)
	}
}

// A panel that disappears on resize gives up the focus, and gets it back
// with a clamped position when it returns.
func TestFocusAcrossResize(t *testing.T) {
	m, _ := newTestModel(t, "en", 60, 15)
	press(m, "4", "end")
	if m.focused() != panelCostItems || m.skus.offset == 0 {
		t.Fatalf("focus = %v, offset = %d", m.focused(), m.skus.offset)
	}
	m.Update(tea.WindowSizeMsg{Width: 220, Height: 70})
	if m.focused() != panelCostsChart || m.skus.offset != 0 {
		t.Errorf("everything fits: focus = %v, offset = %d", m.focused(), m.skus.offset)
	}
	if k := stripStyles(m.keysLine(m.width)); strings.Contains(k, "scroll") {
		t.Errorf("nothing to scroll, yet the key line offers it: %q", k)
	}
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 15})
	if m.focused() != panelCostItems {
		t.Errorf("focus did not return: %v", m.focused())
	}
	for _, size := range [][2]int{{220, 70}, {120, 36}, {80, 24}, {60, 15}, {220, 70}, {60, 12}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if max := max(0, m.skuLen()-m.costPageRows()); m.skus.offset < 0 || m.skus.offset > max {
			t.Errorf("%v: offset %d outside 0..%d", size, m.skus.offset, max)
		}
	}
}

// When a resize hides the Costs repositories, the breakdown they belong to
// takes the focus, and the repositories get it back when they reappear.
func TestCostsFocusStaysWithTheBreakdownOnResize(t *testing.T) {
	m, _ := newTestModel(t, "en", 120, 36)
	m.costCache = costContribCache{} // fewer rows than the box: add some
	f := &fakeLoader{t: t, now: juneNow, sources: map[usage.Period]*usage.Source{june: manyReposSource(t, 40)}}
	m.cfg.Load = f.load
	press(m, "r", "4", "tab", "tab")
	if m.focused() != panelCostRepos {
		t.Fatalf("focus = %v, targets %v", m.focused(), m.focusTargets())
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if l := m.costsLayout(m.width, m.bodyHeight()); l.reposH != 0 {
		t.Fatalf("the repositories still show at 80x24: %+v", l)
	}
	if m.focused() != panelCostItems {
		t.Errorf("focus after the repositories hid = %v, want the breakdown", m.focused())
	}
	if s := screen(m); !strings.Contains(s, "┏") {
		t.Errorf("no focused panel:\n%s", s)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	if m.focused() != panelCostRepos {
		t.Errorf("focus did not come back: %v", m.focused())
	}
}

// A refresh keeps the selected repository and day by identity, and closes
// a repository detail whose repository is gone.
func TestRefreshKeepsSelection(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	press(m, "3", "down") // octo-test/sample-lib, second by minutes
	if name := m.repoRows()[m.repos.cursor].Name; name != "octo-test/sample-lib" {
		t.Fatalf("selected %q", name)
	}
	src := sampleSource(t)
	src.Items = append(src.Items, item(t, 8, "octo-test/sample-lib", 5000, false))
	f.sources[june] = src
	press(m, "r")
	if name := m.repoRows()[m.repos.cursor].Name; name != "octo-test/sample-lib" || m.repos.cursor != 0 {
		t.Errorf("after refresh: row %d is %q", m.repos.cursor, name)
	}

	// Daily sorted by the metric keeps the same day when the order changes.
	press(m, "2", "s", "down", "down")
	day := m.report().Days[m.selectedDay()].Date
	src = sampleSource(t)
	src.Items = append(src.Items, item(t, day.Day(), "octo-test/demo-app", 9000, false))
	f.sources[june] = src
	press(m, "r")
	if got := m.report().Days[m.selectedDay()].Date; !got.Equal(day) || m.days.cursor != 0 {
		t.Errorf("after refresh: %v at row %d, want %v", got, m.days.cursor, day)
	}

	// The repository of an open detail disappears: back to the list.
	press(m, "3", "home", "enter")
	name := m.detailRepo
	src = &usage.Source{}
	for _, it := range sampleSource(t).Items {
		if it.RepositoryName != name {
			src.Items = append(src.Items, it)
		}
	}
	f.sources[june] = src
	press(m, "r")
	if m.detail != detailNone || m.focused() != panelRepos || m.repos.cursor != 0 {
		t.Errorf("detail = %d, focus = %v, cursor = %d", m.detail, m.focused(), m.repos.cursor)
	}
	if s := screen(m); strings.Contains(s, name) {
		t.Errorf("%q is still shown:\n%s", name, s)
	}
}

// The key line lists only actions that apply to the view and its focused
// panel.
func TestKeysLineShowsRelevantActions(t *testing.T) {
	cases := []struct {
		name       string
		keys       []string
		want, deny []string
	}{
		{"Overview", []string{"1"}, []string{"←→", "g ", "↑↓ select", "Enter", "Tab"}, []string{"Esc", "s sort"}},
		{"Overview detail", []string{"1", "enter"}, []string{"Esc", "↑↓ select"}, []string{"←→", "Enter", "g "}},
		{"Daily today", []string{"2"}, []string{"↑↓ select", "Enter", "s sort"}, []string{"Esc", "Tab"}},
		{"Daily future", []string{"2", "end"}, []string{"↑↓ select"}, []string{"Enter"}},
		{"Repositories", []string{"3"}, []string{"↑↓ select", "Enter"}, []string{"g "}},
		{"repository detail", []string{"3", "enter"}, []string{"↑↓ select", "Esc", "g "}, []string{"Enter", "←→"}},
		{"day detail", []string{"2", "enter"}, []string{"Esc", "m ", "↑↓ select"}, []string{"Enter", "g "}},
		{"Costs", []string{"4"}, []string{"b billing", "↑↓ select", "Enter", "g ", "Tab"}, []string{"s sort", "m ", "Esc"}},
		{"cost detail", []string{"4", "tab", "enter"}, []string{"Esc"}, []string{"←→", "Enter", "m ", "g ", "↑↓"}},
		{"day detail from Costs", []string{"4", "enter"}, []string{"Esc", "m "}, []string{"←→", "b billing"}},
	}
	for _, c := range cases {
		m, _ := newTestModel(t, "en", 220, 70)
		press(m, c.keys...)
		k := stripStyles(m.keysLine(m.width))
		for _, w := range c.want {
			if !strings.Contains(k, w) {
				t.Errorf("%s: %q lacks %q", c.name, k, w)
			}
		}
		for _, d := range c.deny {
			if strings.Contains(k, d) {
				t.Errorf("%s: %q offers %q", c.name, k, d)
			}
		}
	}
}

// Enter opens details only where a row shows ›.
func TestEnterOnlyWhereMarked(t *testing.T) {
	m, _ := newTestModel(t, "en", 120, 32)
	press(m, "4", "tab", "tab", "enter")
	if m.focused() != panelCostRepos || m.detail != detailNone {
		t.Error("Enter on a breakdown row's repositories opened a detail")
	}
	press(m, "2", "end")
	if s := screen(m); strings.Contains(s, "›") || !strings.Contains(s, "•Tue, Jun 30") {
		t.Errorf("a future day is marked as opening:\n%s", s)
	}
	press(m, "enter")
	if m.detail != detailNone {
		t.Error("a future day opened a detail")
	}
	press(m, "3", "enter", "enter")
	if m.detail != detailRepo {
		t.Errorf("Enter in a repository detail changed it: %d", m.detail)
	}
}

// The help lists the focus and movement keys in both languages and scrolls
// by half pages too.
func TestHelpListsFocusKeys(t *testing.T) {
	for _, lang := range i18n.Langs() {
		m, _ := newTestModel(t, lang, 120, 60)
		press(m, "?")
		s := screen(m)
		for _, want := range []string{"Tab / Shift+Tab", "← → / h l", "↑ ↓ / j k", "Ctrl+D / Ctrl+U", "PgDn PgUp / Space", "Home / End",
			m.cat.T("help.focus")[:6], "›", "•"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: help lacks %q:\n%s", lang, want, s)
			}
		}
	}
	m, _ := newTestModel(t, "en", 60, 15)
	press(m, "?", "ctrl+d")
	if want := halfPage(boxLines(m.height - 4)); m.helpOffset != want || !m.help {
		t.Errorf("ctrl+d in help: offset = %d, want %d", m.helpOffset, want)
	}
	press(m, "ctrl+u")
	if m.helpOffset != 0 {
		t.Errorf("ctrl+u in help: offset = %d", m.helpOffset)
	}
}

// Focused panels have a heavy border and others a light one, so focus
// does not rely on color; a clipped list shows its range on the border.
func TestPanelBorders(t *testing.T) {
	for _, focused := range []bool{false, true} {
		for _, pos := range []string{"", "3–12 of 31", "31 行中 3–12"} {
			out := panelBox("タイトル", []string{"a"}, 30, focused, pos)
			for i, l := range out {
				if width(l) != 30 {
					t.Errorf("focused=%t pos=%q line %d is %d columns: %q", focused, pos, i, width(l), stripStyles(l))
				}
			}
			s := stripStyles(strings.Join(out, "\n"))
			heavy := strings.HasPrefix(s, "┏") && strings.Contains(s, "┃ a") && strings.Contains(s, "┗")
			light := strings.HasPrefix(s, "╭") && strings.Contains(s, "│ a") && strings.Contains(s, "╰")
			if heavy != focused || light == focused {
				t.Errorf("focused=%t:\n%s", focused, s)
			}
			if !strings.Contains(s, pos) {
				t.Errorf("pos %q missing:\n%s", pos, s)
			}
		}
	}
	// A range that does not fit is left out rather than overflowing.
	if s := stripStyles(panelBox("t", nil, 8, true, "100–200 of 300")[1]); width(s) != 8 || strings.Contains(s, "of") {
		t.Errorf("narrow box bottom = %q", s)
	}
}

// Selected rows carry a text marker that says whether Enter opens them.
func TestRowMarks(t *testing.T) {
	cases := []struct {
		mark    rowMark
		focused bool
		want    string
		rev     bool
	}{
		{rowPlain, true, " x", false},
		{rowOpens, true, "›x", true},
		{rowOpens, false, "›x", false},
		{rowSelected, true, "•x", true},
		{rowSelected, false, "•x", false},
	}
	for _, c := range cases {
		got := row(c.mark, c.focused, "x")
		if stripStyles(got) != c.want || strings.Contains(got, sgrReverse) != c.rev {
			t.Errorf("row(%d, %t) = %q", c.mark, c.focused, got)
		}
	}
}

// rankSource has a repository and a day that lead by minutes but trail by
// net cost, because their minutes are fully discounted.
func rankSource(t *testing.T) *usage.Source {
	return &usage.Source{Items: []usage.Item{
		item(t, 3, "octo-test/free-minutes", 1000, true),
		item(t, 4, "octo-test/paid-minutes", 100, false),
	}}
}

// Switching the metric reorders lists sorted by it, but keeps the same
// repository and day selected, and an open day detail on the same day.
func TestMetricSwitchKeepsSelection(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	f.sources[june] = rankSource(t)
	press(m, "r", "3", "home")
	selected := func() string { return m.repoRows()[m.repos.cursor].Name }
	if got := selected(); got != "octo-test/free-minutes" {
		t.Fatalf("by minutes, first = %q", got)
	}
	press(m, "m")
	if got := selected(); got != "octo-test/free-minutes" || m.repos.cursor != 1 {
		t.Errorf("by net cost: row %d is %q", m.repos.cursor, got)
	}
	press(m, "m")
	if got := selected(); got != "octo-test/free-minutes" || m.repos.cursor != 0 {
		t.Errorf("back to minutes: row %d is %q", m.repos.cursor, got)
	}

	press(m, "2", "s", "home") // Daily by minutes: Jun 3 first
	day := func() int { return m.report().Days[m.selectedDay()].Date.Day() }
	if day() != 3 {
		t.Fatalf("by minutes, first day = Jun %d", day())
	}
	press(m, "enter", "m")
	if m.detail != detailDay || day() != 3 {
		t.Errorf("after m: detail = %d, day = Jun %d", m.detail, day())
	}
	if s := screen(m); !strings.Contains(s, "Repositories on Jun 3") {
		t.Errorf("detail switched day:\n%s", s)
	}
	press(m, "esc")
	if day() != 3 || m.dayRows()[m.days.cursor] != 2 || m.days.cursor == 0 {
		t.Errorf("after Esc: row %d is Jun %d", m.days.cursor, day())
	}
	if s := screen(m); !strings.Contains(s, "›Wed, Jun 3") {
		t.Errorf("Jun 3 is not the selected row:\n%s", s)
	}
}
