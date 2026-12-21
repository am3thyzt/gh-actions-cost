package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// sortSizes are the terminal sizes the order labels are checked at, from
// the minimum to a large terminal, including short and tall ones.
var sortSizes = [][2]int{{60, 15}, {80, 24}, {120, 36}, {180, 15}, {75, 60}, {220, 70}}

// The Daily and Repositories titles name the order and its direction from
// the first render, and follow s and m.
func TestSortLabelsShowOrderAndDirection(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, size := range sortSizes {
			m, _ := newTestModel(t, lang, size[0], size[1])
			title := func() string {
				for _, l := range strings.Split(screen(m), "\n") {
					if strings.Contains(l, m.cat.T("daily.title", "month", "2026-06")) ||
						strings.Contains(l, m.cat.T("repos.title", "count", "4")) {
						return l
					}
				}
				return ""
			}
			check := func(step, key string) {
				t.Helper()
				if l := title(); !strings.Contains(l, " · "+m.cat.T(key)+" ") {
					t.Errorf("%s %v %s: title %q lacks %q", lang, size, step, l, m.cat.T(key))
				}
			}
			press(m, "2")
			check("Daily first", "sort.date")
			press(m, "s")
			check("Daily s", "sort.minutes")
			press(m, "m")
			check("Daily s m", "sort.net")
			press(m, "s")
			check("Daily s m s", "sort.date")
			press(m, "m", "3")
			check("Repositories first", "sort.minutes")
			press(m, "m")
			check("Repositories m", "sort.net")
			press(m, "s")
			check("Repositories m s", "sort.name")
			press(m, "m")
			check("Repositories m s m", "sort.name")
		}
	}
}

// Japanese order labels use the same words as the columns: 日付順,
// 使用量順 and 追加利用額順, each with its direction, and English matches.
func TestSortLabelWords(t *testing.T) {
	want := map[string][4]string{
		"en": {"by date, oldest first", "by minutes, most first", "by net cost, highest first", "by name, A to Z"},
		"ja": {"日付順（古い順）", "使用量順（多い順）", "追加利用額順（高い順）", "名前順（A→Z）"},
	}
	for lang, w := range want {
		m, _ := newTestModel(t, lang, 80, 24)
		for i, key := range []string{"sort.date", "sort.minutes", "sort.net", "sort.name"} {
			if got := m.cat.T(key); got != w[i] {
				t.Errorf("%s %s = %q, want %q", lang, key, got, w[i])
			}
		}
	}
}

// selectDay selects day index i in the Daily list.
func selectDay(t *testing.T, m *Model, i int) {
	t.Helper()
	m.days.cursor = m.dayRowOf(m.report(), i)
	m.keepVisible()
	if m.selectedDay() != i {
		t.Fatalf("could not select day index %d", i)
	}
}

// visible reports whether the cursor of l is in a window of page rows.
func visible(l list, page int) bool {
	return l.cursor >= l.offset && l.cursor < l.offset+page
}

// Sorting keeps the selected day and repository by identity, including
// a day whose value equals others, and keeps it in view. The chart and
// running totals stay in date order.
func TestSortKeepsSelectionByIdentity(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, size := range sortSizes {
			m, _ := newTestModel(t, lang, size[0], size[1])
			press(m, "2")
			points := m.dayPoints()
			press(m, "g")
			running := m.dayPoints()
			press(m, "g")
			// Jun 7 and Jun 8 both have 0 minutes: a tie.
			for _, day := range []int{0, 6, 7, 9, 29} {
				selectDay(t, m, day)
				for _, keys := range [][]string{{"s"}, {"m"}, {"s"}, {"m"}} {
					press(m, keys...)
					if got := m.selectedDay(); got != day {
						t.Errorf("%s %v: day %d became %d after %v", lang, size, day, got, keys)
					}
					if !visible(m.days, m.dailyRows()) {
						t.Errorf("%s %v: day %d out of view after %v: %+v", lang, size, day, keys, m.days)
					}
					if !strings.Contains(screen(m), "›"+m.dayLabel(m.report().Days[day].Date)) &&
						!strings.Contains(screen(m), "•"+m.dayLabel(m.report().Days[day].Date)) &&
						!strings.Contains(screen(m), "›"+m.cat.Date(m.report().Days[day].Date)) &&
						!strings.Contains(screen(m), "•"+m.cat.Date(m.report().Days[day].Date)) {
						t.Errorf("%s %v: day %d not marked after %v:\n%s", lang, size, day, keys, screen(m))
					}
				}
			}
			press(m, "s") // by minutes
			if !slices.Equal(pointsOf(m.dayPoints()), pointsOf(points)) {
				t.Errorf("%s %v: sorting changed the chart", lang, size)
			}
			press(m, "g")
			if !slices.Equal(pointsOf(m.dayPoints()), pointsOf(running)) {
				t.Errorf("%s %v: sorting changed the running totals", lang, size)
			}
			press(m, "g", "3")
			rows := m.repoRows()
			for _, name := range []string{"octo-test/sample-lib", "", "octo-test/a-very-long-repository-name-for-trimming-tests"} {
				m.repos.cursor = slices.IndexFunc(rows, func(r *usage.Repository) bool { return r.Name == name })
				for _, k := range []string{"s", "m", "s", "m"} {
					press(m, k)
					rows = m.repoRows()
					if got := rows[m.repos.cursor].Name; got != name {
						t.Errorf("%s %v: repository %q became %q after %s", lang, size, name, got, k)
					}
					if !visible(m.repos, m.repoPageRows()) {
						t.Errorf("%s %v: repository %q out of view after %s", lang, size, name, k)
					}
				}
			}
		}
	}
}

// pointsOf lists chart points as text, for comparing two charts.
func pointsOf(ps []point) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.value.Value.String()
		if p.value.Unknown {
			out[i] += "?"
		}
		if !p.started {
			out[i] = "-"
		}
	}
	return out
}

// Days sorted by a metric put the largest first, equal values in date
// order, unknown values after known ones and days that have not started
// last.
func TestDayOrderWithTiesAndUnknowns(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	src := sampleSource(t)
	unknown := item(t, 3, "octo-test/demo-app", 10, false)
	unknown.Quantity = usage.NullDecimal{} // the API left the quantity out
	src.Items = append(src.Items, unknown)
	f.sources[june] = src
	press(m, "r", "2", "s")
	r := m.report()
	rows := m.dayRows()
	var days []int
	for _, i := range rows {
		days = append(days, r.Days[i].Date.Day())
	}
	// Minutes: Jun 2 345, Jun 9 200, Jun 1 120, Jun 10 90, Jun 5 30,
	// Jun 6 15, then the zeros of Jun 4, 7 and 8 in date order, then Jun 3,
	// whose minutes are unknown, then Jun 11 to 30.
	want := []int{2, 9, 1, 10, 5, 6, 4, 7, 8, 3}
	for d := 11; d <= 30; d++ {
		want = append(want, d)
	}
	if !slices.Equal(days, want) {
		t.Errorf("by minutes = %v\nwant        %v", days, want)
	}
}

// s does nothing in details, on Overview and in Costs, and the key line
// lists it only where it sorts. Leaving a detail keeps the order and the
// selected day.
func TestSortOnlyWhereSupported(t *testing.T) {
	for _, lang := range i18n.Langs() {
		m, _ := newTestModel(t, lang, 120, 36)
		hint := "s " + m.cat.T("key.sort")
		hasHint := func() bool { return strings.Contains(stripStyles(m.keysLine(m.width)), hint) }
		for _, c := range []struct {
			keys []string
			want bool
		}{
			{[]string{"1"}, false},
			{[]string{"2"}, true},
			{[]string{"3"}, true},
			{[]string{"4"}, false},
			{[]string{"2", "enter"}, false},
			{[]string{"esc", "3", "enter"}, false},
			{[]string{"esc", "1", "enter"}, false},
			{[]string{"esc", "?"}, false},
		} {
			press(m, c.keys...)
			if got := hasHint(); got != c.want {
				t.Errorf("%s %v: sort hint %t", lang, c.keys, got)
			}
			if !c.want && !m.help { // any key, s too, closes the help
				before := [2]bool{m.sortByMetric, m.sortByName}
				detail, tab := m.detail, m.tab
				press(m, "s")
				if [2]bool{m.sortByMetric, m.sortByName} != before || m.detail != detail || m.tab != tab {
					t.Errorf("%s %v: s changed the view", lang, c.keys)
				}
			}
		}
		press(m, "esc") // close the help

		// Daily sorted by net cost: open a day, try to sort, and return.
		press(m, "2", "m", "s")
		selectDay(t, m, 8)
		row, offset := m.days.cursor, m.days.offset
		press(m, "enter")
		if m.detail != detailDay {
			t.Fatalf("%s: no day detail", lang)
		}
		press(m, "s", "esc")
		if !m.sortByMetric || m.selectedDay() != 8 || m.days.cursor != row || m.days.offset != offset {
			t.Errorf("%s: after the detail: by metric %t, day %d, row %d/%d, offset %d/%d",
				lang, m.sortByMetric, m.selectedDay(), m.days.cursor, row, m.days.offset, offset)
		}
		if !strings.Contains(screen(m), m.cat.T("sort.net")) {
			t.Errorf("%s: order label lost after the detail:\n%s", lang, screen(m))
		}
	}
}

// At the minimum width the Japanese Daily list keeps the order with its
// direction in the title, the weekday beside each date and the minute
// unit in the header.
func TestNarrowJapaneseDaily(t *testing.T) {
	m, _ := newTestModel(t, "ja", 60, 15)
	press(m, "2", "m", "s")
	s := screen(m)
	for _, want := range []string{"追加利用額順（高い順）", "6月10日（水）", "使用量（分）", "追加利用額"} {
		if !strings.Contains(s, want) {
			t.Errorf("lacks %q:\n%s", want, s)
		}
	}
}

// The terminal UI uses 使用量 with minute units and 追加利用額 for net
// cost in Japanese, and never the older terms.
func TestJapaneseTerms(t *testing.T) {
	m, f := newTestModel(t, "ja", 160, 48)
	f.sources[june] = skuSource(t, 0)
	press(m, "r")
	budget := decimal(t, "5")
	m.current().data.Target = budget
	for _, keys := range [][]string{{"1"}, {"2"}, {"2", "g"}, {"2", "enter"}, {"esc", "3"}, {"3", "enter"}, {"esc", "4"}, {"?"}} {
		press(m, keys...)
		s := screen(m)
		for _, old := range []string{"割引後利用額", "使用分数", "累計利用額"} {
			if strings.Contains(s, old) {
				t.Errorf("%v: %q is still shown:\n%s", keys, old, s)
			}
		}
		if keys[0] != "?" && !strings.Contains(s, "追加利用額") {
			t.Errorf("%v: no 追加利用額:\n%s", keys, s)
		}
	}
	press(m, "?", "1")
	if s := screen(m); !strings.Contains(s, "使用量          923 分") {
		t.Errorf("monthly minutes lack their unit:\n%s", s)
	}
}

// Quantities show short units, storage rounded to two decimal places for
// display, while the report keeps the exact value.
func TestQuantityUnits(t *testing.T) {
	cases := []struct {
		qty, unit, en, ja string
	}{
		{"845", "Minutes", "845 min", "845 分"},
		{"1234.5", "minutes", "1,234.5 min", "1,234.5 分"},
		{"125.753421", "GigabyteHours", "125.75 GBh", "125.75 GBh"},
		{"12.5", "gigabyte-hours", "12.5 GBh", "12.5 GBh"},
		{"0.004", "GigabyteHours", "<0.01 GBh", "<0.01 GBh"},
		{"0", "GigabyteHours", "0 GBh", "0 GBh"},
		{"2.345", "Gigabytes", "2.35 GB", "2.35 GB"},
		{"3", "Widgets\x1b[2J", `3 Widgets\x1b[2J`, `3 Widgets\x1b[2J`},
	}
	for _, lang := range i18n.Langs() {
		m, _ := newTestModel(t, lang, 80, 24)
		for _, c := range cases {
			d := dec(t, c.qty).Decimal
			want := c.en
			if lang == "ja" {
				want = c.ja
			}
			if got := m.quantity(usage.Measure{Value: d}, c.unit); got != want {
				t.Errorf("%s %s %s = %q, want %q", lang, c.qty, c.unit, got, want)
			}
			if d.String() != dec(t, c.qty).Decimal.String() {
				t.Errorf("formatting changed %s", c.qty)
			}
		}
		if got, want := m.quantity(usage.Measure{Unknown: true}, "GigabyteHours"), m.cat.T("value.unknown")+" GBh"; got != want {
			t.Errorf("%s unknown = %q, want %q", lang, got, want)
		}
	}
}

// Names sort alphabetically regardless of case, with a stable order for
// names that differ only in case.
func TestCompareNamesIgnoresCase(t *testing.T) {
	names := []string{"octo-test/beta", "Octo-Test/Zeta", "octo-test/alpha", "OCTO-TEST/Beta"}
	slices.SortFunc(names, compareNames)
	want := []string{"octo-test/alpha", "OCTO-TEST/Beta", "octo-test/beta", "Octo-Test/Zeta"}
	if !slices.Equal(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
}

func TestTruncateMiddle(t *testing.T) {
	for _, c := range []struct {
		s    string
		w    int
		want string
	}{
		{"actions_linux", 13, "actions_linux"},
		{"actions_linux", 12, "action…linux"},
		{"actions_linux_4_core", 12, "action…_core"},
		{"  actions_linux_4_core", 14, "  action…_core"},
		{"actions_linux_4_core", 16, "actions_…_4_core"},
		{"使用量と追加利用額", 9, "使用…用額"},
		{"使用量と追加利用額", 8, "使用…額"}, // never splits a wide character
		{"abcdef", 2, "a…"},
	} {
		got := truncateMiddle(c.s, c.w)
		if got != c.want || width(got) > c.w {
			t.Errorf("truncateMiddle(%q, %d) = %q, want %q", c.s, c.w, got, c.want)
		}
	}
}

// At 60×15 a day's SKUs, scrolled one by one, keep names that tell
// actions_linux and actions_linux_4_core apart in both languages.
func TestDayDetailSKUNamesApartAt60x15(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, size := range [][2]int{{60, 15}, {61, 15}, {62, 15}, {60, 24}} {
			m, f := newTestModel(t, lang, size[0], size[1])
			f.sources[june] = skuNamesSource(t)
			press(m, "r")
			openDay(m, 4)
			selectDetailRepo(t, m, "octo-test/similar")
			// A clipped breakdown is a focus stop that scrolls.
			scrolls := slices.Contains(m.focusTargets(), panelDaySKUs)
			for scrolls && m.focused() != panelDaySKUs {
				press(m, "tab")
			}
			seen := map[string]bool{}
			for range len(m.detailSKURows()) {
				for _, l := range strings.Split(screen(m), "\n") {
					if i := strings.Index(l, "  action"); i >= 0 {
						seen[strings.Fields(l[i:])[0]] = true
					}
				}
				if !scrolls {
					break
				}
				press(m, "down")
			}
			if len(seen) != 4 {
				t.Errorf("%s %v: %d distinct names for 4 SKUs: %v\n%s", lang, size, len(seen), seen, screen(m))
			}
		}
	}
}
