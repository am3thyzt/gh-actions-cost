package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// selectedDate is the day of the month of the shared day selection.
func selectedDate(m *Model) int {
	return m.report().Days[m.selectedDay()].Date.Day()
}

// boxLine returns the index of the first line of s that contains title, or
// -1.
func boxLine(s, title string) int {
	for i, l := range strings.Split(s, "\n") {
		if strings.Contains(l, title) {
			return i
		}
	}
	return -1
}

// Overview starts on the chart at today and moves through the days that
// have started in date order, whatever the Daily order.
func TestOverviewMovesThroughStartedDays(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 36)
	if m.focused() != panelOverviewChart || selectedDate(m) != 10 {
		t.Fatalf("start: focus = %v, Jun %d", m.focused(), selectedDate(m))
	}
	reads := len(f.reads)
	steps := []struct {
		key  string
		want int
	}{
		{"k", 9}, {"up", 8}, {"j", 9}, {"down", 10},
		{"down", 10}, {"end", 10}, {"pgdown", 10}, // never a future day
		{"home", 1}, {"up", 1}, {"pgdown", 8}, {"ctrl+u", 5}, {"ctrl+d", 8}, {"pgup", 1}, {"end", 10},
	}
	for _, s := range steps {
		press(m, s.key)
		if got := selectedDate(m); got != s.want {
			t.Errorf("%s: Jun %d, want Jun %d", s.key, got, s.want)
		}
	}
	// Daily sorted by minutes shares the day, and Overview still moves by
	// date.
	press(m, "2", "s", "home", "1")
	if selectedDate(m) != 2 {
		t.Fatalf("Daily's first day by minutes is Jun %d", selectedDate(m))
	}
	press(m, "down")
	if selectedDate(m) != 3 {
		t.Errorf("Overview after sorting: Jun %d, want Jun 3", selectedDate(m))
	}
	press(m, "2")
	if d := m.report().Days[m.dayRows()[m.days.cursor]].Date.Day(); d != 3 {
		t.Errorf("Daily lost the day: Jun %d", d)
	}
	// A future day chosen in Daily moves to today on Overview.
	press(m, "s", "end", "1")
	if selectedDate(m) != 10 {
		t.Errorf("Overview shows Jun %d, a day that has not started", selectedDate(m))
	}
	if s := screen(m); !strings.Contains(s, "Wed, Jun 10") {
		t.Errorf("the day summary is not today:\n%s", s)
	}
	if len(f.reads) != reads {
		t.Errorf("moving read GitHub: %v", f.reads[reads:])
	}
	// A closed month starts on its last day.
	press(m, "[")
	if m.focused() != panelOverviewChart || selectedDate(m) != 31 {
		t.Errorf("May: focus = %v, May %d", m.focused(), selectedDate(m))
	}
	press(m, "]")
	if selectedDate(m) != 10 {
		t.Errorf("back in June: Jun %d", selectedDate(m))
	}
}

// The chart marker, its title, the day summary and the day's repositories
// follow the selection together.
func TestOverviewDayValuesFollowTheSelection(t *testing.T) {
	for _, lang := range i18n.Langs() {
		m, _ := newTestModel(t, lang, 120, 36)
		cat := m.cat
		press(m, "k") // Jun 9: 200 minutes of demo-app
		s := screen(m)
		jun9 := m.report().Days[8].Date
		for _, want := range []string{
			cat.T("chart.selected", "date", cat.Date(jun9), "value", "200"),
			m.dayLabel(jun9),
			cat.T("overview.to_date", "value", "770"),
			cat.T("overview.to_date", "value", "$4.74"),
			cat.T("detail.day_title", "date", cat.Date(jun9), "metric", cat.T("tui.metric.minutes")),
			"$1.20", "100%",
			"+200 " + cat.T("unit.minutes"), // from an empty Jun 8, so no percentage
		} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: Jun 9 lacks %q:\n%s", lang, want, s)
			}
		}
		if strings.Contains(s, "+200 "+cat.T("unit.minutes")+" (") {
			t.Errorf("%s: a change from zero has a percentage:\n%s", lang, s)
		}
		press(m, "j") // Jun 10 changes from 200 to 90 minutes
		if s := screen(m); !strings.Contains(s, "-110 "+cat.T("unit.minutes")+" (-55%)") {
			t.Errorf("%s: Jun 10 lacks the change:\n%s", lang, s)
		}
		press(m, "home") // Jun 1 has no previous day in this month
		if s := screen(m); strings.Contains(s, cat.T("overview.previous_day")) {
			t.Errorf("%s: Jun 1 compares with another month:\n%s", lang, s)
		}
	}
}

// The panels stay put while the selection moves, and an empty day says so
// in words.
func TestOverviewLayoutIsStableAcrossDays(t *testing.T) {
	m, _ := newTestModel(t, "en", 120, 36)
	first := screen(m)
	at := boxLine(first, m.cat.T("overview.day_title"))
	if at < 0 {
		t.Fatalf("no day summary:\n%s", first)
	}
	for range 9 {
		press(m, "k")
		s := screen(m)
		if got := boxLine(s, m.cat.T("overview.day_title")); got != at {
			t.Errorf("Jun %d: the day summary moved from line %d to %d", selectedDate(m), at, got)
		}
		if selectedDate(m) == 8 && !strings.Contains(s, m.cat.T("day.empty")) {
			t.Errorf("Jun 8 is not marked as without usage:\n%s", s)
		}
	}
	// A day without repositories is not a focus stop.
	press(m, "end", "up", "up")
	if selectedDate(m) != 8 || slices.Contains(m.focusTargets(), panelOverviewDayRepos) {
		t.Errorf("Jun %d: targets = %v", selectedDate(m), m.focusTargets())
	}
}

// Ratios with a zero or unknown base are left out rather than shown as
// zero.
func TestOverviewHidesUndefinedRatios(t *testing.T) {
	// Every minute is discounted, so net cost is zero all month.
	m, f := newTestModel(t, "en", 120, 36)
	f.sources[june] = &usage.Source{Items: []usage.Item{
		item(t, 9, "octo-test/free-minutes", 100, true),
		item(t, 10, "octo-test/free-minutes", 50, true),
	}}
	press(m, "r", "m")
	s := screen(m)
	if strings.Contains(s, "%") || strings.Contains(s, m.cat.T("overview.month_share")) {
		t.Errorf("shares of a zero net cost are shown:\n%s", s)
	}
	if !strings.Contains(s, m.cat.T("overview.previous_day")+" $0.00") {
		t.Errorf("an unchanged zero lacks its change:\n%s", s)
	}
	press(m, "m")
	if s := screen(m); !strings.Contains(s, "-50 min (-50%)") || !strings.Contains(s, "33.3%") {
		t.Errorf("minutes lack the change and share:\n%s", s)
	}

	// An unknown value hides the change but keeps the day.
	unknown := item(t, 9, "octo-test/demo-app", 100, false)
	unknown.Quantity = usage.NullDecimal{}
	f.sources[june] = &usage.Source{Items: []usage.Item{unknown, item(t, 10, "octo-test/demo-app", 50, false)}}
	press(m, "r")
	if s := screen(m); strings.Contains(s, m.cat.T("overview.previous_day")) || !strings.Contains(s, "Wed, Jun 10") {
		t.Errorf("a change from an unknown value is shown:\n%s", s)
	}
}

// Tab cycles chart, day repositories and ranking; Enter opens the day's
// details or a repository's trend, and Esc comes back to the same panel
// and row.
func TestOverviewDrillDown(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 36)
	f.sources[june] = manyReposSource(t, 3)
	press(m, "r", "k") // Jun 9 with four repositories
	reads := len(f.reads)

	// Chart → the day's details.
	press(m, "enter")
	if m.detail != detailDay || m.tab != tabOverview || selectedDate(m) != 9 || m.detailRows.cursor != 0 {
		t.Fatalf("chart Enter: detail = %d, tab = %d, Jun %d", m.detail, m.tab, selectedDate(m))
	}
	press(m, "s") // nothing to sort here; the details stay open
	if m.detail != detailDay {
		t.Error("s closed the details")
	}
	press(m, "esc")
	if m.detail != detailNone || m.focused() != panelOverviewChart || selectedDate(m) != 9 {
		t.Errorf("chart Esc: focus = %v, Jun %d", m.focused(), selectedDate(m))
	}

	// A day's repository → the day's details with it selected.
	press(m, "tab", "down", "down")
	name := m.dayRepoRows()[m.dayRepos.cursor].Name
	press(m, "enter")
	if m.detail != detailDay || m.dayRepoRows()[m.detailRows.cursor].Name != name {
		t.Fatalf("day row Enter: detail = %d, row %d", m.detail, m.detailRows.cursor)
	}
	if s := screen(m); !strings.Contains(s, "•"+name) {
		t.Errorf("%s is not selected in the details:\n%s", name, s)
	}
	press(m, "down", "esc")
	if m.focused() != panelOverviewDayRepos || m.dayRepoRows()[m.dayRepos.cursor].Name != name {
		t.Errorf("day row Esc: focus = %v, row %d", m.focused(), m.dayRepos.cursor)
	}

	// The ranking → the repository's trend at the selected day.
	press(m, "tab", "down")
	name = m.topRepoRows()[m.topRepos.cursor].Name
	press(m, "enter")
	if m.detail != detailRepo || m.detailRepo != name || m.detailRows.cursor != 8 {
		t.Fatalf("ranking Enter: detail = %d, %q at day %d", m.detail, m.detailRepo, m.detailRows.cursor)
	}
	press(m, "esc")
	if m.focused() != panelOverviewTop || m.topRepos.cursor != 1 || m.tab != tabOverview {
		t.Errorf("ranking Esc: focus = %v, row %d", m.focused(), m.topRepos.cursor)
	}
	// Shift+Tab goes back through the panels.
	press(m, "shift+tab")
	if m.focused() != panelOverviewDayRepos {
		t.Errorf("Shift+Tab: focus = %v", m.focused())
	}
	if len(f.reads) != reads {
		t.Errorf("drilling down read GitHub: %v", f.reads[reads:])
	}
}

// Narrow or short terminals leave the day's repositories out of the focus
// order, and Enter on the chart still shows them.
func TestOverviewCompactReachesTheDayThroughEnter(t *testing.T) {
	for _, size := range [][2]int{{60, 15}, {80, 24}, {180, 15}} {
		m, _ := newTestModel(t, "en", size[0], size[1])
		if slices.Contains(m.focusTargets(), panelOverviewDayRepos) {
			t.Errorf("%v: the day's repositories are a stop: %v", size, m.focusTargets())
		}
		press(m, "k", "enter")
		if s := screen(m); m.detail != detailDay || !strings.Contains(s, "octo-test/demo-app") {
			t.Errorf("%v: Enter on the chart:\n%s", size, s)
		}
	}
}

// Switching the metric or the cumulative view, refreshing and resizing
// keep the day and the repositories selected on Overview.
func TestOverviewKeepsSelections(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 36)
	f.sources[june] = rankSource(t) // free-minutes leads by minutes only
	press(m, "r", "end", "tab")     // today has no usage, so Tab skips its list
	if m.focused() != panelOverviewTop {
		t.Fatalf("focus = %v", m.focused())
	}
	press(m, "down") // paid-minutes
	top := func() string { return m.topRepoRows()[m.topRepos.cursor].Name }
	if top() != "octo-test/paid-minutes" {
		t.Fatalf("selected %q", top())
	}
	press(m, "m")
	if top() != "octo-test/paid-minutes" || m.topRepos.cursor != 0 || selectedDate(m) != 10 {
		t.Errorf("by net cost: row %d is %q, Jun %d", m.topRepos.cursor, top(), selectedDate(m))
	}
	press(m, "g", "r")
	if top() != "octo-test/paid-minutes" || selectedDate(m) != 10 || m.focused() != panelOverviewTop {
		t.Errorf("after g and r: %q, Jun %d, focus = %v", top(), selectedDate(m), m.focused())
	}
	if s := screen(m); !strings.Contains(s, m.cat.T("chart.cumulative", "metric", m.cat.T("tui.metric.net"))) || !strings.Contains(s, "▲") {
		t.Errorf("cumulative chart lacks the marker:\n%s", s)
	}
	for _, size := range [][2]int{{60, 15}, {220, 70}, {120, 36}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if top() != "octo-test/paid-minutes" || selectedDate(m) != 10 {
			t.Errorf("%v: %q, Jun %d", size, top(), selectedDate(m))
		}
	}
	if m.focused() != panelOverviewTop {
		t.Errorf("focus did not come back: %v", m.focused())
	}
}

// signed shows an explicit sign, and none for a value that rounds to zero.
func TestSigned(t *testing.T) {
	cases := []struct {
		in   string
		f    func(usage.Decimal) string
		want string
	}{
		{"40", i18n.Number, "+40"},
		{"-110", i18n.Number, "-110"},
		{"0", i18n.Number, "0"},
		{"-0.12", i18n.USD, "-$0.12"},
		{"0.004", i18n.USD, "$0.00"},
		{"-0.004", i18n.USD, "$0.00"},
		{"-100", i18n.Percent, "-100%"},
	}
	for _, c := range cases {
		if got := signed(dec(t, c.in).Decimal, c.f); got != c.want {
			t.Errorf("signed(%s) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A day's details start with the day compared with the month to date, so a
// terminal too short for the Overview day summary still shows the weekday,
// minutes, net cost, gross cost and discounts of both, from Overview and
// from Daily alike.
func TestDayDetailShowsTheDaySummary(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, size := range [][2]int{{60, 15}, {180, 15}} {
			m, f := newTestModel(t, lang, size[0], size[1])
			f.sources[june] = manyReposSource(t, 20)
			press(m, "r", "k") // Jun 9
			if l := m.overviewLayout(m.width, m.bodyHeight()); l.dayLines != 0 {
				t.Fatalf("%s %v: the day panels are shown", lang, size)
			}
			cat := m.cat
			jun9 := m.report().Days[8].Date
			// Each row holds minutes, net cost, gross cost and discounts.
			want := map[string][]string{
				m.dayLabel(jun9):        {"590", "$3.54", "$3.54", "$0.00"},
				cat.T("detail.to_date"): {"1,160", "$7.08", "$7.80", "$0.72"},
			}
			press(m, "enter")
			overview := screen(m)
			for label, values := range want {
				line := lineWith(overview, label+" ")
				for _, v := range values {
					if !strings.Contains(line, v) {
						t.Errorf("%s %v: details from Overview lack %q in %q:\n%s", lang, size, v, label, overview)
					}
				}
			}
			if r := m.rangeLabel(m.detailRows.offset, m.detailPageRows(), m.detailLen()); r == "" || !strings.Contains(overview, r) {
				t.Errorf("%s %v: the clipped list lacks its range %q:\n%s", lang, size, r, overview)
			}
			press(m, "esc", "2", "enter")
			if daily := screen(m); m.detail != detailDay || bodyOf(daily) != bodyOf(overview) {
				t.Errorf("%s %v: details from Daily differ:\n%s\n%s", lang, size, daily, overview)
			}
		}
	}
}

// bodyOf returns a screen without its header, which names the tab.
func bodyOf(s string) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[2:], "\n")
}

// On a narrow terminal the key line drops other shortcuts before the
// ones that move and open, so Enter stays listed for the Overview chart.
func TestKeysLineKeepsEnterWhenNarrow(t *testing.T) {
	for _, lang := range i18n.Langs() {
		m, _ := newTestModel(t, lang, 60, 15)
		k := stripStyles(m.keysLine(m.width))
		for _, want := range []string{"Enter " + m.cat.T("key.open"), "↑↓ " + m.cat.T("key.select"), "q " + m.cat.T("key.quit")} {
			if !strings.Contains(k, want) {
				t.Errorf("%s: %q lacks %q", lang, k, want)
			}
		}
		if width(k) > m.width {
			t.Errorf("%s: %q is wider than %d", lang, k, m.width)
		}
	}
}
