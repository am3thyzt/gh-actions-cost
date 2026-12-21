package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// focusCostRow focuses the Costs breakdown and selects the row whose key
// is key.
func focusCostRow(t *testing.T, m *Model, key string) {
	t.Helper()
	if m.tab != tabCosts {
		press(m, "4")
	}
	m.focus[screenCosts] = panelCostItems
	press(m, "home")
	for i, cr := range m.costRows() {
		if costKey(cr) == key {
			for range i {
				press(m, "down")
			}
			return
		}
	}
	t.Fatalf("no breakdown row %q", key)
}

func skuRowKey(sku, unit string) string { return skuKey(sku, unit) }

// Each breakdown row's repositories add up to the row, and the categories
// add up to the month: a group counts once for its SKU and once for its
// category, never twice.
func TestCostContribsAddUp(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 40)
	src := skuSource(t, 3)
	src.Items = append(src.Items, skuItem(t, 5, "octo-test/other", "", "Minutes", "4", "0.024", "0.024", "0"))
	f.sources[june] = src
	press(m, "r")
	var month usage.Totals
	for _, cr := range m.costRows() {
		var sum usage.Totals
		var qty usage.Measure
		for _, c := range m.costContribs(cr) {
			addTotals(&sum, c.Totals)
			qty = addMeasure(qty, c.quantity)
		}
		name := m.costRowLabel(cr)
		for _, p := range [][2]usage.Measure{{sum.Gross, cr.totals.Gross}, {sum.Discount, cr.totals.Discount}, {sum.Net, cr.totals.Net}} {
			if p[0].Value.Cmp(p[1].Value) != 0 {
				t.Errorf("%s: repositories add up to %s, want %s", name, p[0].Value, p[1].Value)
			}
		}
		switch {
		case cr.sku != nil:
			if qty.Value.Cmp(cr.sku.Quantity.Value) != 0 {
				t.Errorf("%s: quantity %s, want %s", name, qty.Value, cr.sku.Quantity.Value)
			}
		case cr.category == usage.CategoryRunner:
			if qty.Value.Cmp(cr.totals.Minutes.Value) != 0 {
				t.Errorf("%s: minutes %s, want %s", name, qty.Value, cr.totals.Minutes.Value)
			}
		}
		if cr.sku == nil {
			addTotals(&month, sum)
		}
	}
	if sum := m.report().Summary.Totals; month.Gross.Value.Cmp(sum.Gross.Value) != 0 || month.Net.Value.Cmp(sum.Net.Value) != 0 {
		t.Errorf("categories add up to %s gross, %s net; the month is %s, %s", month.Gross.Value, month.Net.Value, sum.Gross.Value, sum.Net.Value)
	}
	// Unattributed usage comes last; a SKU without a name has a label.
	rows := m.costContribs(m.costRows()[1]) // storage
	if !rows[len(rows)-1].unattributed() {
		t.Errorf("unattributed storage is not last: %+v", rows)
	}
	focusCostRow(t, m, skuRowKey("", "Minutes"))
	if s := screen(m); !strings.Contains(s, "(unnamed SKU)") || !strings.Contains(s, "(unnamed SKU) by repository") {
		t.Errorf("an unnamed SKU has no label:\n%s", s)

	}
}

// Selecting a row shows its repositories, each with the row's own unit,
// the amounts and its share of the row's gross cost.
func TestCostRowSelectsItsRepositories(t *testing.T) {
	for _, lang := range i18n.Langs() {
		cat, _ := i18n.Load(lang)
		m, _ := newTestModel(t, lang, 100, 40)
		press(m, "4")
		title := func(item string) string {
			return cat.T("tui.costs.repos_title", "item", item, "month", cat.Month(june))
		}
		cases := []struct {
			key, item string
			want      []string
		}{
			{"category\x00runner", cat.T("category.runner"), []string{"octo-test/demo-app", "715 " + cat.T("unit.minutes"), "85.5%", cat.T("repo.unattributed")}},
			{"category\x00storage", cat.T("category.storage"), []string{"octo-test/sample-lib", "$0.00"}},
			{skuRowKey("actions_linux", "Minutes"), "actions_linux", []string{"700 " + cat.T("unit.minutes"), "$4.20", "$0.72", "$3.48"}},
			{skuRowKey("actions_storage", "GigabyteHours"), "actions_storage", []string{"12.5 GBh"}},
			{skuRowKey("actions_macos", "Minutes"), "actions_macos", []string{"15 " + cat.T("unit.minutes"), "$0.93", "100%"}},
		}
		for _, c := range cases {
			focusCostRow(t, m, c.key)
			s := screen(m)
			box := strings.Join(chartLines(t, s, title(c.item)), "\n")
			for _, w := range c.want {
				if !strings.Contains(box, w) {
					t.Errorf("%s %s: lacks %q:\n%s", lang, c.item, w, s)
				}
			}
			if c.item == "actions_macos" && strings.Contains(box, "sample-lib") {
				t.Errorf("%s: macOS lists a repository that did not use it:\n%s", lang, s)
			}
			if c.item == "actions_macos" && !strings.Contains(s, "›  actions_macos") {
				t.Errorf("%s: the selected row is not marked:\n%s", lang, s)
			}
		}
	}
}

// A fully discounted month keeps every repository's gross cost and share;
// a row with an unknown gross cost hides shares and flags its totals.
func TestCostRepositoriesDiscountedAndPartial(t *testing.T) {
	m, f := newTestModel(t, "en", 100, 40)
	f.sources[june] = discountedSource(t)
	press(m, "r", "4")
	focusCostRow(t, m, skuRowKey("actions_linux", "Minutes"))
	box := strings.Join(chartLines(t, screen(m), "actions_linux by repository"), "\n")
	for _, w := range []string{"Gross %", "$4.20", "82.8%"} {
		if !strings.Contains(box, w) {
			t.Errorf("fully discounted: lacks %q:\n%s", w, box)
		}
	}
	src := sampleSource(t)
	src.Items[1].GrossAmount = usage.NullDecimal{}
	src.Gaps = []usage.Gap{{Code: "page_failed"}}
	f.sources[june] = src
	press(m, "r")
	box = strings.Join(chartLines(t, screen(m), "actions_linux by repository"), "\n")
	if strings.Contains(box, "Gross %") || !strings.Contains(box, "unknown") || !strings.Contains(box, "!") {
		t.Errorf("partial: shares should be hidden and totals flagged:\n%s", box)
	}
}

// Enter on a breakdown row lists all its repositories, even on the
// smallest terminal, where they scroll; Esc returns to the same row.
func TestCostDetailOnSmallTerminals(t *testing.T) {
	for _, lang := range i18n.Langs() {
		m, f := newTestModel(t, lang, 60, 12)
		f.sources[june] = skuSource(t, 0)
		press(m, "r", "4")
		if l := m.costsLayout(m.width, m.bodyHeight()); l.reposH != 0 {
			t.Fatalf("%s: 60x12 should leave the repositories to the detail", lang)
		}
		focusCostRow(t, m, "category\x00storage")
		press(m, "enter")
		if m.detail != detailCost || m.focused() != panelCostDetail {
			t.Fatalf("%s: detail = %v, focus = %v", lang, m.detail, m.focused())
		}
		seen := map[string]bool{}
		for range m.detailLen() + 1 {
			s := screen(m)
			checkCells(t, lang, m.render(), 60, 12)
			for _, name := range []string{"sample-lib", "mixed", m.cat.T("repo.unattributed")[:4]} {
				seen[name] = seen[name] || strings.Contains(s, name)
			}
			press(m, "down")
		}
		if len(seen) != 3 || !seen["sample-lib"] || !seen["mixed"] {
			t.Errorf("%s: not every repository was reachable: %v", lang, seen)
		}
		press(m, "esc")
		if m.detail != detailNone || m.focused() != panelCostItems || costKey(m.costRows()[m.skus.cursor]) != "category\x00storage" {
			t.Errorf("%s: Esc did not return to the row", lang)
		}
	}
}

// Focus cycles the chart, the breakdown and clipped repositories, and the
// repositories start at the top for another row. A refresh keeps the row
// by identity; another month starts at the first row.
func TestCostFocusAndSelectionKept(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 32)
	press(m, "4")
	want := []panel{panelCostsChart, panelCostItems, panelCostRepos}
	for i := range 4 {
		if got := m.focused(); got != want[i%3] {
			t.Errorf("after %d Tabs: focus = %v, want %v", i, got, want[i%3])
		}
		press(m, "tab")
	}
	press(m, "tab", "end") // repositories, scrolled
	if m.costRepos.offset == 0 {
		t.Fatal("the repositories did not scroll")
	}
	press(m, "shift+tab", "down")
	if m.costRepos.offset != 0 {
		t.Errorf("another row kept the scroll position %d", m.costRepos.offset)
	}
	focusCostRow(t, m, skuRowKey("actions_macos", "Minutes"))
	// A refresh that adds a SKU sorting before macOS keeps macOS.
	src := sampleSource(t)
	src.Items = append(src.Items, skuItem(t, 3, "octo-test/demo-app", "actions_arm", "Minutes", "5", "0.01", "0", "0.01"))
	f.sources[june] = src
	press(m, "r")
	if cr, _ := m.selectedCostRow(); cr.sku == nil || cr.sku.SKU != "actions_macos" {
		t.Errorf("refresh lost the row: %+v", cr)
	}
	press(m, "[", "]")
	if m.skus.cursor != 0 {
		t.Errorf("another month kept row %d", m.skus.cursor)
	}
}

// The repositories of every row are summed once per report, not on every
// key press or frame, and again after a refresh.
func TestCostContribsAreCached(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 36)
	src := sampleSource(t)
	for r := range 60 {
		for s := range 15 {
			src.Items = append(src.Items, skuItem(t, 1+r%10, fmt.Sprintf("octo-test/repo-%02d", r), fmt.Sprintf("actions_linux_%02d_core", s),
				"Minutes", "1", "0.01", "0.005", "0.005"))
		}
	}
	f.sources[june] = src
	press(m, "r", "4", "tab")
	first := *m.costContribTable()
	rows := first.rows
	press(m, "down", "down", "end", "home", "g")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.render()
	if again := m.costContribTable(); again.report != first.report || fmt.Sprintf("%p", again.rows) != fmt.Sprintf("%p", rows) {
		t.Error("the repositories were summed again without a new report")
	}
	if first.most != 64 { // the runner category: 60 repositories and 4 from the sample
		t.Errorf("most = %d, want 64", first.most)
	}
	press(m, "r")
	if m.costContribTable().report == first.report {
		t.Error("a refresh kept the old repositories")
	}
}

// A SKU whose unit comes in two spellings is one row, and its repositories
// add up to it whichever spelling each row used. The selection survives a
// refresh that returns the other spelling first.
func TestCostRowUnitSpellings(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 40)
	spell := func(first, second string) *usage.Source {
		src := sampleSource(t)
		src.Items = append(src.Items,
			skuItem(t, 2, "octo-test/one", "actions_cache", first, "10", "0.10", "0", "0.10"),
			skuItem(t, 3, "octo-test/two", "actions_cache", second, "20", "0.20", "0", "0.20"))
		return src
	}
	f.sources[june] = spell("GigabyteHours", "gigabyte-hours")
	press(m, "r")
	focusCostRow(t, m, skuRowKey("actions_cache", "gigabyte-hours"))
	cr, _ := m.selectedCostRow()
	var gross usage.Measure
	names := map[string]bool{}
	for _, c := range m.costContribs(cr) {
		gross = addMeasure(gross, c.Gross)
		names[c.name] = true
	}
	if gross.Value.Cmp(cr.totals.Gross.Value) != 0 || !names["octo-test/one"] || !names["octo-test/two"] {
		t.Errorf("repositories add up to %s of %s: %v", gross.Value, cr.totals.Gross.Value, names)
	}
	box := strings.Join(chartLines(t, screen(m), "actions_cache by repository"), "\n")
	if !strings.Contains(box, "octo-test/one") || !strings.Contains(box, "octo-test/two") {
		t.Errorf("both repositories should be listed:\n%s", box)
	}
	f.sources[june] = spell("gigabyte-hours", "GigabyteHours")
	press(m, "r")
	if cr, _ := m.selectedCostRow(); cr.sku == nil || cr.sku.SKU != "actions_cache" {
		t.Errorf("refresh lost the row: %+v", cr)
	}
}

// Beside the chart, rows the left column has left go to the selected
// row's repositories and then to the breakdown, so no blank area remains
// while either is clipped.
func TestCostsWideLeftColumnHasNoGap(t *testing.T) {
	m, f := newTestModel(t, "en", 160, 48)
	src := sampleSource(t)
	for i := range 25 {
		src.Items = append(src.Items, item(t, 1+i%9, fmt.Sprintf("octo-test/repo-%02d", i), 5, false))
	}
	f.sources[june] = src
	press(m, "r", "4")
	h := m.bodyHeight()
	l := m.costsLayout(m.width, h)
	left := len(l.summary) + 2 + l.tableH + l.reposH
	need := m.mostCostContribs() + 3
	if l.reposH <= 7 || (left < h && l.reposH < need) {
		t.Errorf("left column %d of %d rows, repositories %d of %d", left, h, l.reposH, need)
	}
	if left != h {
		t.Errorf("the left column ends %d rows early", h-left)
	}
	checkPanels(t, "160x48", screen(m))
}

// The chart keeps a readable height before the repositories take rows, so
// a partly discounted day shows its gross shade above its net bar.
func TestCostsChartStaysReadable(t *testing.T) {
	m, f := newTestModel(t, "en", 100, 30)
	src := sampleSource(t)
	src.Items[0].DiscountAmount = dec(t, "0.36") // June 1: half discounted
	src.Items[0].NetAmount = dec(t, "0.36")
	f.sources[june] = src
	press(m, "r", "4")
	l := m.costsLayout(m.width, m.bodyHeight())
	if l.chartH < 9 { // what #63 gave this size
		t.Errorf("chart is %d lines", l.chartH)
	}
	lines := chartLines(t, screen(m), "Daily gross and net cost")
	if body := strings.Join(lines[:len(lines)-3], "\n"); !strings.Contains(body, "░") {
		t.Errorf("the partly discounted day has no gross shade:\n%s", strings.Join(lines, "\n"))
	}
}

// A cost detail of a row with a long name keeps its repositories box whole
// on short terminals: the totals shorten to the row and its net cost, and
// then to the lines that fit.
func TestCostDetailTotalsLeaveRoomForTheList(t *testing.T) {
	for _, lang := range i18n.Langs() {
		cat, _ := i18n.Load(lang)
		for _, size := range [][2]int{{60, 12}, {61, 12}, {60, 13}, {75, 14}, {60, 15}, {120, 36}} {
			m, f := newTestModel(t, lang, size[0], size[1])
			src := sampleSource(t)
			src.Items[0].SKU = "actions_" + strings.Repeat("fictional_long_sku_", 3) + "name"
			f.sources[june] = src
			press(m, "r", "4", "tab", "end")
			for m.selectedCostRow(); ; {
				cr, _ := m.selectedCostRow()
				if cr.sku != nil && strings.Contains(cr.sku.SKU, "fictional_long") {
					break
				}
				before := m.skus.cursor
				press(m, "up")
				if m.skus.cursor == before {
					t.Fatalf("%s %v: the long SKU row is not in the breakdown", lang, size)
				}
			}
			press(m, "enter")
			if m.detail != detailCost {
				t.Fatalf("%s %v: detail = %d", lang, size, m.detail)
			}
			name := fmt.Sprintf("%s %v", lang, size)
			out := m.render()
			checkCells(t, name, out, size[0], size[1])
			s := stripStyles(out)
			checkPanels(t, name, s)
			for _, want := range []string{cat.T("column.repository"), "octo-test/demo", "$0.72"} {
				if !strings.Contains(s, want) {
					t.Errorf("%s: lacks %q:\n%s", name, want, s)
				}
			}
			if size[1] >= 13 && !strings.Contains(s, cat.T("tui.costs.net")) {
				t.Errorf("%s: the net cost is gone:\n%s", name, s)
			}
		}
	}
}
