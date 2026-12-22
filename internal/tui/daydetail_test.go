package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// All repositories, SKUs and amounts below are fictional.

// skuItem returns a row of sku in unit for repo on a June day.
func skuItem(t *testing.T, day int, repo, sku, unit, qty, gross, disc, net string) usage.Item {
	t.Helper()
	return usage.Item{
		Date: fmt.Sprintf("2026-06-%02dT00:00:00Z", day), Product: "actions", SKU: sku, UnitType: unit,
		RepositoryName: repo, Quantity: dec(t, qty), GrossAmount: dec(t, gross), DiscountAmount: dec(t, disc), NetAmount: dec(t, net),
	}
}

// skuSource adds to Jun 4 a repository with runner minutes on two SKUs
// and storage, a repository with n SKUs, one with a long name and SKU, and
// unattributed storage.
func skuSource(t *testing.T, n int) *usage.Source {
	src := sampleSource(t)
	src.Items = append(src.Items,
		skuItem(t, 4, "octo-test/mixed", "actions_linux", "Minutes", "50", "0.30", "0.30", "0"),
		skuItem(t, 4, "octo-test/mixed", "actions_windows", "Minutes", "10", "0.08", "0", "0.08"),
		skuItem(t, 4, "octo-test/mixed", "actions_storage", "GigabyteHours", "100", "0.03", "0", "0.03"),
		skuItem(t, 4, "", "actions_storage", "GigabyteHours", "7", "0.002", "0", "0.002"),
		skuItem(t, 4, "octo-test/"+strings.Repeat("long-name-", 8)+"end", "actions_"+strings.Repeat("very_long_sku_", 4)+"end",
			"Minutes", "3", "0.018", "0", "0.018"),
	)
	for i := range n {
		src.Items = append(src.Items, skuItem(t, 4, "octo-test/many-skus", fmt.Sprintf("actions_linux_%02d_core", i), "Minutes",
			fmt.Sprint(i+1), fmt.Sprintf("%.3f", float64(i+1)*0.01), "0", fmt.Sprintf("%.3f", float64(i+1)*0.01)))
	}
	return src
}

// openDay opens the details of a June day from Daily.
func openDay(m *Model, day int) {
	press(m, "2", "home")
	for range day - 1 {
		press(m, "down")
	}
	press(m, "enter")
}

// selectDetailRepo selects the day detail's repository named name.
func selectDetailRepo(t *testing.T, m *Model, name string) {
	t.Helper()
	for i, rt := range m.dayRepoRows() {
		if rt.Name == name {
			m.focus[screenDayDetail] = panelDayRepos
			press(m, "home")
			for range i {
				press(m, "down")
			}
			return
		}
	}
	t.Fatalf("no repository %q", name)
}

// Every layout of a detail stays inside its body: the boxes fit the
// height, and each box has room for its lines.
func TestLayoutDetailFits(t *testing.T) {
	for _, w := range []int{60, 80, 99, 100, 160, 220} {
		for h := 7; h <= 70; h++ {
			for _, listNeed := range []int{0, 1, 3, 25} {
				for _, partNeed := range []int{0, 1, 2, 8, 30} {
					l := layoutDetail(w, h, listNeed, partNeed, 0, dayCompareFull, dayCompareShort)
					name := fmt.Sprintf("%dx%d list %d part %d: %+v", w, h, listNeed, partNeed, l)
					used := l.sumH() + l.listH
					if !l.wide {
						used += l.partH
					}
					if used > h || l.partH > h {
						t.Errorf("%s: uses %d rows", name, used)
					}
					lines := 1 + min(max(1, listNeed), l.listRows())
					if l.merged {
						lines += l.sumLines
					}
					if lines > l.listH-2 {
						t.Errorf("%s: %d list lines in a box of %d", name, lines, l.listH)
					}
					if l.sumLines < 1 || l.listRows() < 1 {
						t.Errorf("%s: no summary or no list row", name)
					}
					if partNeed > 0 && l.partH > 0 {
						pl := min(partNeed, l.partRows())
						if l.partHeader {
							pl++
						}
						if pl > l.partH-2 {
							t.Errorf("%s: %d breakdown lines in a box of %d", name, pl, l.partH)
						}
					}
					if partNeed > 0 && h >= 11 && l.partH == 0 {
						t.Errorf("%s: no breakdown", name)
					}
					if partNeed == 0 && l.partH != 0 {
						t.Errorf("%s: a breakdown of nothing", name)
					}
				}
			}
		}
	}
}

// The comparison sums the month through the selected UTC day inclusive, in
// date order whatever the order of the Daily list.
func TestDayDetailComparesMonthToDate(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, sorted := range []bool{false, true} {
			m, _ := newTestModel(t, lang, 80, 24)
			press(m, "2")
			if sorted {
				press(m, "s")
			}
			press(m, "home")
			// Select Jun 3 in whatever order the list has.
			for range 40 {
				if m.report().Days[m.selectedDay()].Date.Day() == 3 {
					break
				}
				press(m, "down")
			}
			press(m, "enter")
			s := screen(m)
			day := rowWith(s, m.dayLabel(m.report().Days[2].Date))
			mtd := rowWith(s, m.cat.T("detail.to_date"))
			// Jun 3: 60 min at $0.006. Through Jun 3: 120 discounted, 345
			// and 60 minutes.
			for _, v := range []string{"60", "$0.36", "$0.00"} {
				if !strings.Contains(day, v) {
					t.Errorf("%s sorted=%t: day row %q lacks %s:\n%s", lang, sorted, day, v, s)
				}
			}
			for _, v := range []string{"525", "$2.43", "$3.15", "$0.72"} {
				if !strings.Contains(mtd, v) {
					t.Errorf("%s sorted=%t: month-to-date row %q lacks %s:\n%s", lang, sorted, mtd, v, s)
				}
			}
		}
	}
}

// The first day of a month is its own month to date, and the last day of
// a closed month adds up to the month's totals.
func TestDayDetailAtMonthBoundaries(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	f.sources[may] = &usage.Source{Items: []usage.Item{
		{Date: "2026-05-01T00:00:00Z", Product: "actions", SKU: "actions_linux", UnitType: "Minutes", RepositoryName: "octo-test/demo-app",
			Quantity: dec(t, "100"), GrossAmount: dec(t, "0.60"), DiscountAmount: dec(t, "0.60"), NetAmount: dec(t, "0")},
		{Date: "2026-05-31T00:00:00Z", Product: "actions", SKU: "actions_linux", UnitType: "Minutes", RepositoryName: "octo-test/demo-app",
			Quantity: dec(t, "40"), GrossAmount: dec(t, "0.24"), DiscountAmount: dec(t, "0"), NetAmount: dec(t, "0.24")},
	}}
	press(m, "[", "2", "end", "enter")
	s := screen(m)
	r := m.report()
	if r.Period != may || m.selectedDay() != 30 {
		t.Fatalf("not on May 31: %v day %d", r.Period, m.selectedDay())
	}
	if mtd := rowWith(s, "Month to date"); !strings.Contains(mtd, "140") || !strings.Contains(mtd, "$0.84") ||
		!strings.Contains(mtd, "$0.60") || !strings.Contains(mtd, "$0.24") {
		t.Errorf("May 31 month to date %q:\n%s", mtd, s)
	}
	if got, want := toDate(r, 30), r.Summary.Totals; got.Minutes.Value.Cmp(want.Minutes.Value) != 0 ||
		got.Net.Value.Cmp(want.Net.Value) != 0 || got.Gross.Value.Cmp(want.Gross.Value) != 0 || got.Discount.Value.Cmp(want.Discount.Value) != 0 {
		t.Errorf("toDate(May 31) = %+v, want the month %+v", got, want)
	}
	press(m, "esc", "home", "enter")
	s = screen(m)
	if day, mtd := rowWith(s, "Fri, May 1"), rowWith(s, "Month to date"); !strings.Contains(day, "100") || !strings.Contains(mtd, "100") || !strings.Contains(mtd, "$0.60") {
		t.Errorf("May 1: day %q, to date %q:\n%s", day, mtd, s)
	}
}

// A day without rows has nothing to break down: its details show the
// comparison and say there was no usage, without a SKU box or a focus.
func TestDayDetailWithoutUsage(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, size := range layoutSizes {
			m, _ := newTestModel(t, lang, size[0], size[1])
			openDay(m, 8) // no rows
			s := screen(m)
			if m.detail != detailDay || !strings.Contains(s, m.cat.T("day.empty")) ||
				strings.Contains(s, m.cat.T("column.sku")+" ") || m.focusTargets() != nil {
				t.Errorf("%s %v: Jun 8 details:\n%s", lang, size, s)
			}
			checkPanels(t, fmt.Sprint(lang, size), s)
		}
	}
}

// Selecting a repository in a day's details shows its SKUs in place, each
// with its own unit: storage is never added to runner minutes, and usage
// without a repository has its SKUs too. The rows open nothing.
func TestDayDetailShowsTheSelectedRepositorysSKUs(t *testing.T) {
	for _, lang := range i18n.Langs() {
		m, f := newTestModel(t, lang, 160, 48)
		f.sources[june] = skuSource(t, 0)
		press(m, "r")
		openDay(m, 4)
		selectDetailRepo(t, m, "octo-test/mixed")
		s := screen(m)
		if !strings.Contains(s, m.cat.T("detail.skus_title", "name", "octo-test/mixed")) {
			t.Fatalf("%s: no SKUs of octo-test/mixed:\n%s", lang, s)
		}
		for _, want := range [][]string{
			{"actions_linux", "50 Minutes", "$0.30", "$0.00"},
			{"actions_windows", "10 Minutes", "$0.08"},
			{"actions_storage", "100 GigabyteHours", "$0.03"},
		} {
			want[1] = unitText(m, want[1])
			if l := lineWith(s, want[0]+" "); !containsAll(l, want[1:]) {
				t.Errorf("%s: SKU row %q lacks %v:\n%s", lang, l, want[1:], s)
			}
		}
		// The repository's minutes are the runner minutes only.
		if l := lineWith(s, "•octo-test/mixed"); !strings.Contains(l, " 60 ") {
			t.Errorf("%s: repository row %q:\n%s", lang, l, s)
		}
		if strings.Contains(s, "›") {
			t.Errorf("%s: a day detail row is marked as opening:\n%s", lang, s)
		}
		before := m.detail
		press(m, "enter")
		if m.detail != before || m.tab != tabDaily {
			t.Errorf("%s: Enter on a repository row changed the view", lang)
		}

		selectDetailRepo(t, m, "")
		s = screen(m)
		if !strings.Contains(s, m.cat.T("detail.skus_title", "name", m.cat.T("repo.unattributed"))) ||
			!containsAll(lineWith(s, "actions_storage "), []string{"7 GBh", "$0.00"}) ||
			strings.Contains(s, "actions_windows") {
			t.Errorf("%s: unattributed SKUs:\n%s", lang, s)
		}
		if len(f.reads) != 2 {
			t.Errorf("%s: reads = %v", lang, f.reads)
		}
	}
}

// A clipped SKU list is a focus stop that scrolls, and starts at the top
// again for another repository.
func TestDayDetailSKUsScroll(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	f.sources[june] = skuSource(t, 12)
	press(m, "r")
	openDay(m, 4)
	selectDetailRepo(t, m, "octo-test/many-skus")
	if got := m.focusTargets(); len(got) != 2 || got[1] != panelDaySKUs {
		t.Fatalf("targets = %v", got)
	}
	press(m, "tab")
	if m.focused() != panelDaySKUs {
		t.Fatalf("focus = %v", m.focused())
	}
	if k := stripStyles(m.keysLine(m.width)); !strings.Contains(k, "↑↓ "+m.cat.T("key.scroll")) || strings.Contains(k, "Enter") {
		t.Errorf("keys %q", k)
	}
	page := m.daySKUPageRows()
	press(m, "end")
	if want := 12 - page; m.daySKUs.offset != want {
		t.Errorf("offset after End = %d, want %d", m.daySKUs.offset, want)
	}
	s := screen(m)
	if r := m.rangeLabel(m.daySKUs.offset, page, 12); !strings.Contains(s, r) || !strings.Contains(s, "actions_linux_00_core") {
		t.Errorf("range %q or the smallest SKU missing:\n%s", r, s)
	}
	// The selected repository stays while the SKUs scroll.
	if rt, _ := m.detailDayRepo(); rt.Name != "octo-test/many-skus" {
		t.Errorf("selected %q", rt.Name)
	}
	press(m, "tab", "down")
	if rt, _ := m.detailDayRepo(); rt.Name == "octo-test/many-skus" || m.daySKUs.offset != 0 {
		t.Errorf("after moving to %q the SKUs start at %d", rt.Name, m.daySKUs.offset)
	}
	// A resize clamps the scroll position.
	selectDetailRepo(t, m, "octo-test/many-skus")
	press(m, "tab", "end")
	m.Update(tea.WindowSizeMsg{Width: 220, Height: 70})
	if m.daySKUs.offset != 0 || m.focused() != panelDayRepos {
		t.Errorf("at 220x70: offset %d, focus %v", m.daySKUs.offset, m.focused())
	}
}

// Esc from a day's details returns to the tab, day, row, scroll position
// and focus it was opened from, whatever was selected or scrolled inside.
func TestDayDetailEscRestoresContext(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	f.sources[june] = skuSource(t, 12)
	press(m, "r", "2", "end")
	for range 26 {
		press(m, "up") // Jun 4, scrolled
	}
	days := m.days
	if m.selectedDay() != 3 || days.offset == 0 {
		t.Fatalf("days %+v", days)
	}
	press(m, "enter")
	selectDetailRepo(t, m, "octo-test/many-skus")
	press(m, "tab", "end", "esc")
	if m.detail != detailNone || m.tab != tabDaily || m.days != days || m.focused() != panelDays {
		t.Errorf("Daily after Esc: tab %d days %+v want %+v focus %v", m.tab, m.days, days, m.focused())
	}

	m, f = newTestModel(t, "en", 160, 48)
	f.sources[june] = skuSource(t, 12)
	press(m, "r", "1")
	for range 6 {
		press(m, "k") // Jun 4
	}
	press(m, "tab")
	if m.focused() != panelOverviewDayRepos {
		t.Fatalf("focus %v", m.focused())
	}
	press(m, "down", "down")
	dayRepos, want := m.dayRepos, m.dayRepoRows()[m.dayRepos.cursor].Name
	press(m, "enter")
	if rt, _ := m.detailDayRepo(); rt.Name != want || m.tab != tabOverview {
		t.Errorf("detail opened on %q, want %q", rt.Name, want)
	}
	press(m, "home", "down")
	press(m, "esc")
	if m.tab != tabOverview || m.detail != detailNone || m.selectedDay() != 3 || m.dayRepos != dayRepos ||
		m.focused() != panelOverviewDayRepos {
		t.Errorf("Overview after Esc: day %d dayRepos %+v want %+v focus %v", m.selectedDay(), m.dayRepos, dayRepos, m.focused())
	}
}

// Many repositories, many SKUs and long names keep every day detail inside
// the terminal at every size, during the resize sequence too, with the
// selected repository kept.
func TestDayDetailLayoutMatrix(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, size := range layoutSizes {
			for _, keys := range [][]string{{}, {"end"}, {"tab"}, {"tab", "end"}, {"m"}} {
				m, f := newTestModel(t, lang, size[0], size[1])
				f.sources[june] = skuSource(t, 30)
				press(m, "r")
				openDay(m, 4)
				press(m, keys...)
				name := fmt.Sprintf("%s %v %v", lang, size, keys)
				out := m.render()
				checkCells(t, name, out, size[0], size[1])
				s := stripStyles(out)
				checkPanels(t, name, s)
				if !strings.Contains(s, "•") {
					t.Errorf("%s: no selected repository:\n%s", name, s)
				}
				if rt, ok := m.detailDayRepo(); ok && !strings.Contains(s, m.cat.T("detail.skus_title", "name", "")) {
					t.Errorf("%s: no SKUs of %q:\n%s", name, rt.Name, s)
				}
			}
		}
		m, f := newTestModel(t, lang, 220, 70)
		f.sources[june] = skuSource(t, 30)
		press(m, "r")
		openDay(m, 4)
		selectDetailRepo(t, m, "octo-test/mixed")
		for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 15}, {220, 70}} {
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			out := m.render()
			checkCells(t, fmt.Sprint(lang, size), out, size[0], size[1])
			checkPanels(t, fmt.Sprint(lang, size), stripStyles(out))
			if rt, _ := m.detailDayRepo(); rt.Name != "octo-test/mixed" || !strings.Contains(stripStyles(out), "•octo-test/mixed") {
				t.Errorf("%s %v: selected %q:\n%s", lang, size, rt.Name, stripStyles(out))
			}
		}
	}
}

// A day that a known failure may have shortened is marked in the day row
// and in every month-to-date row from then on.
func TestDayDetailMarksPartialDays(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	src := sampleSource(t)
	src.Gaps = []usage.Gap{{Date: juneNow.AddDate(0, 0, -7), Code: "timeout"}} // Jun 3
	f.sources[june] = src
	press(m, "r")
	for _, c := range []struct {
		day       int
		dayMarked bool
	}{{2, false}, {3, true}, {9, false}} {
		press(m, "esc")
		openDay(m, c.day)
		s := screen(m)
		day := rowWith(s, m.dayLabel(m.report().Days[c.day-1].Date))
		mtd := rowWith(s, "Month to date")
		if strings.Contains(day, " !") != c.dayMarked || strings.Contains(mtd, " !") != (c.day >= 3) {
			t.Errorf("Jun %d: day %q, to date %q", c.day, day, mtd)
		}
	}
}

// SKU quantities keep their whole unit whenever the breakdown is shown,
// beside the repositories or below them, with long SKU names too: a name
// is shortened before a quantity.
func TestDayDetailSKUsKeepWholeQuantities(t *testing.T) {
	cases := map[string][][]string{
		"octo-test/mixed": {{"actions_linux", "50 Minutes"}, {"actions_windows", "10 Minutes"}, {"actions_storage", "100 GigabyteHours"}},
		"octo-test/" + strings.Repeat("long-name-", 8) + "end": {{"actions_very", "3 Minutes"}},
	}
	for _, lang := range i18n.Langs() {
		// At 60 columns a name keeps its characters before a unit does;
		// shorter units are #48's.
		for _, size := range [][2]int{{120, 36}, {124, 36}, {133, 36}, {138, 36}, {160, 48}, {220, 70}, {80, 24}, {100, 30}} {
			for repo, rows := range cases {
				m, f := newTestModel(t, lang, size[0], size[1])
				f.sources[june] = skuSource(t, 3)
				press(m, "r")
				openDay(m, 4)
				selectDetailRepo(t, m, repo)
				s := screen(m)
				if m.dayLayout(m.width, m.bodyHeight()).partRows() < len(rows) {
					continue // the rows scroll; the shown ones are checked elsewhere
				}
				for _, r := range rows {
					if q := unitText(m, r[1]); !strings.Contains(s, " "+q+" ") {
						t.Errorf("%s %v %s: the %s row lacks %q:\n%s", lang, size, repo, r[0], q, s)
					}
				}
			}
		}
	}
}

// amountColumns gives a quantity its whole width before an item its whole
// name, down to ten columns for the item.
func TestAmountColumnsKeepQuantities(t *testing.T) {
	names := []string{"Item", "actions_" + strings.Repeat("very_long_sku_", 4)}
	qtys := []string{"Quantity", "100 GigabyteHours"}
	amounts := [3][]string{{"Gross", "$0.03"}, {"Discounts", "$0.00"}, {"Net cost", "$0.03"}}
	for inner := amountTableW(names, qtys, amounts) - 4; inner <= 120; inner++ {
		itemW, qtyW, amtW := amountColumns(inner, names, qtys, amounts)
		if qtyW < width(qtys[1]) || itemW < 10 {
			t.Errorf("inner %d: item %d, quantity %d", inner, itemW, qtyW)
		}
		if used := 1 + itemW + 1 + qtyW + 3 + amtW[0] + amtW[1] + amtW[2] + 2; used > inner {
			t.Errorf("inner %d: row of %d columns", inner, used)
		}
	}
}

// skuNamesSource gives a repository four SKUs on Jun 4 whose names share
// prefixes, with runner minutes and storage.
func skuNamesSource(t *testing.T) *usage.Source {
	src := sampleSource(t)
	repo := "octo-test/similar"
	src.Items = append(src.Items,
		skuItem(t, 4, repo, "actions_linux", "Minutes", "200", "1.20", "0", "1.20"),
		skuItem(t, 4, repo, "actions_linux_4_core", "Minutes", "20", "0.24", "0", "0.24"),
		skuItem(t, 4, repo, "actions_windows", "Minutes", "10", "0.08", "0", "0.08"),
		skuItem(t, 4, repo, "actions_storage", "GigabyteHours", "100.5", "0.03", "0", "0.03"),
	)
	return src
}

// The SKUs beside the repositories keep whole names as well as whole
// quantities; when both do not fit there, the panels stack.
func TestDayDetailSKUsKeepWholeNames(t *testing.T) {
	want := [][2]string{
		{"actions_linux ", "200 Minutes"}, {"actions_linux_4_core ", "20 Minutes"},
		{"actions_windows ", "10 Minutes"}, {"actions_storage ", "100.5 GigabyteHours"},
	}
	for _, lang := range i18n.Langs() {
		for _, w := range []int{100, 120, 124, 128, 133, 160} {
			m, f := newTestModel(t, lang, w, 36)
			f.sources[june] = skuNamesSource(t)
			press(m, "r")
			openDay(m, 4)
			selectDetailRepo(t, m, "octo-test/similar")
			s := screen(m)
			for _, r := range want {
				if l, q := lineWith(s, r[0]), unitText(m, r[1]); !strings.Contains(l, q) {
					t.Errorf("%s %d: %q lacks %q:\n%s", lang, w, l, q, s)
				}
			}
		}
	}
}

// The Costs breakdown keeps SKU names apart at the minimum width, and
// shows every name and quantity whole from 80 columns.
func TestCostsKeepSKUNamesApart(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, size := range [][2]int{{60, 15}, {80, 24}, {120, 36}} {
			m, f := newTestModel(t, lang, size[0], size[1])
			f.sources[june] = skuSource(t, 0) // runner, macOS, Windows, storage and a long name
			press(m, "r", "4")
			if m.focused() == panelCostsChart {
				press(m, "tab")
			}
			seen := map[string]bool{}
			for range m.skuLen() {
				for _, l := range strings.Split(strings.ReplaceAll(screen(m), "›", " "), "\n") {
					if i := strings.Index(l, "    action"); i >= 0 {
						seen[strings.Fields(l[i:])[0]] = true
					}
				}
				press(m, "down")
			}
			r := m.report()
			if len(seen) != len(r.SKUs) {
				t.Errorf("%s %v: %d distinct SKU names for %d SKUs: %v", lang, size, len(seen), len(r.SKUs), seen)
			}
			if size[0] < 80 {
				continue
			}
			for _, sku := range r.SKUs {
				qty := m.quantity(sku.Quantity, sku.Unit)
				// A name too long for any column is shortened; the rest
				// stay whole.
				name := sku.SKU
				if width(name) > maxItemW {
					name = name[:12]
				} else if !seen[name] {
					t.Errorf("%s %v: %s is not shown whole: %v", lang, size, name, seen)
				}
				found := false
				press(m, "home")
				for range m.skuLen() {
					if strings.Contains(lineWith(screen(m), "  "+name), qty) {
						found = true
					}
					press(m, "down")
				}
				if !found {
					t.Errorf("%s %v: %s lacks %q", lang, size, sku.SKU, qty)
				}
			}
		}
	}
}

// unitText replaces the unit labels of the report in s, Minutes and
// GigabyteHours, with the short labels m shows.
func unitText(m *Model, s string) string {
	return strings.NewReplacer(" Minutes", " "+m.cat.T("unit.minutes"), " GigabyteHours", " GBh").Replace(s)
}
