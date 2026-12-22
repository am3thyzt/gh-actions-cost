package tui

import (
	"strings"
	"testing"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
)

// lineWith returns the first line of s that contains sub, or "".
func lineWith(s, sub string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			return l
		}
	}
	return ""
}

// rowWith returns the first line of s with label and an amount, which
// tells a table row from a heading that names the same day.
func rowWith(s, label string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, label) && strings.Contains(l, "$") {
			return l
		}
	}
	return ""
}

func containsAll(s string, subs []string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return s != ""
}

// Daily adds the weekday and month-to-date columns when they fit. The
// running totals are in date order whatever the list's order, and the
// day's columns stay daily in cumulative mode; without the extra columns
// they follow it, as the chart does.
func TestDailyColumns(t *testing.T) {
	for _, lang := range i18n.Langs() {
		m, _ := newTestModel(t, lang, 120, 36)
		cat := m.cat
		press(m, "2", "s", "g")
		s := screen(m)
		jun9 := rowWith(s, m.dayLabel(m.report().Days[8].Date))
		if !strings.Contains(s, cat.T("column.cum_minutes")) || !strings.Contains(s, cat.T("column.cum_net")) ||
			!containsAll(jun9, []string{" 200 ", " 770 ", "$1.20", "$4.74"}) {
			t.Errorf("%s 120x36: Jun 9 is %q:\n%s", lang, jun9, s)
		}
		m, _ = newTestModel(t, lang, 60, 15)
		press(m, "2", "home")
		for range 8 {
			press(m, "down")
		}
		press(m, "g")
		s = screen(m)
		jun9 = rowWith(s, m.cat.Date(m.report().Days[8].Date)+" ")
		// The day's columns hold running totals under the month-to-date
		// headers.
		if !strings.Contains(s, cat.T("column.cum_minutes")) || !strings.Contains(s, cat.T("column.cum_net")) ||
			!containsAll(jun9, []string{" 770 ", "$4.74"}) {
			t.Errorf("%s 60x15: Jun 9 is %q:\n%s", lang, jun9, s)
		}
	}
}

// The cumulative Daily list keeps the weekday beside each date where the
// daily list does: its headers are no wider than the daily ones.
func TestCumulativeDailyKeepsTheWeekday(t *testing.T) {
	for _, c := range []struct {
		lang string
		w    int
	}{{"en", 60}, {"ja", 64}, {"ja", 70}, {"ja", 71}, {"en", 80}, {"ja", 100}} {
		m, _ := newTestModel(t, c.lang, c.w, 15)
		press(m, "2")
		daily := strings.Contains(screen(m), m.dayLabel(m.report().Days[8].Date))
		press(m, "g")
		s := screen(m)
		if !strings.Contains(s, m.dayLabel(m.report().Days[8].Date)) {
			t.Errorf("%s %dx15: no weekday in the cumulative list (daily list: %t):\n%s", c.lang, c.w, daily, s)
		}
	}
}

// A wide Daily view shows the selected day's summary, as on Overview,
// beside the list, and it follows the selection.
func TestDailyShowsTheDaySummaryBesideTheList(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, size := range [][2]int{{160, 48}, {220, 70}} {
			m, _ := newTestModel(t, lang, size[0], size[1])
			press(m, "2", "up")
			s := screen(m)
			title := m.cat.T("overview.day_title")
			label := m.dayLabel(m.report().Days[8].Date)
			if l := lineWith(s, label+"  "); !strings.Contains(s, title) || !strings.Contains(l, "│ "+label) {
				t.Errorf("%s %v: no summary of Jun 9:\n%s", lang, size, s)
			}
			if m.focusTargets()[0] != panelDays || len(m.focusTargets()) != 1 {
				t.Errorf("%s %v: the summary takes the focus: %v", lang, size, m.focusTargets())
			}
		}
		for _, size := range [][2]int{{80, 24}, {120, 36}, {180, 15}} {
			m, _ := newTestModel(t, lang, size[0], size[1])
			press(m, "2")
			if s := screen(m); strings.Contains(s, m.cat.T("overview.day_title")) {
				t.Errorf("%s %v: a summary without room:\n%s", lang, size, s)
			}
		}
	}
}
