package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// largeSource is a fictional June with repos repositories, each using two
// runner SKUs and storage on most days.
func largeSource(tb testing.TB, repos int) *usage.Source {
	tb.Helper()
	var items []usage.Item
	d := func(s string) usage.NullDecimal {
		v, err := usage.ParseDecimal(s)
		if err != nil {
			tb.Fatal(err)
		}
		return usage.NullDecimal{Decimal: v, Valid: true}
	}
	for r := range repos {
		name := fmt.Sprintf("octo-test/Repo-%04d-sample", r)
		for day := 1; day <= 10; day++ {
			if (r+day)%3 == 0 {
				continue
			}
			date := fmt.Sprintf("2026-06-%02dT00:00:00Z", day)
			mins := (r*7+day*13)%400 + 1
			items = append(items,
				usage.Item{Date: date, Product: "actions", SKU: "actions_linux", UnitType: "Minutes", RepositoryName: name,
					Quantity: d(fmt.Sprint(mins)), PricePerUnit: d("0.006"), GrossAmount: d(fmt.Sprintf("%.3f", float64(mins)*0.006)),
					DiscountAmount: d("0"), NetAmount: d(fmt.Sprintf("%.3f", float64(mins)*0.006))},
				usage.Item{Date: date, Product: "actions", SKU: "actions_windows", UnitType: "Minutes", RepositoryName: name,
					Quantity: d(fmt.Sprint(mins / 2)), PricePerUnit: d("0.010"), GrossAmount: d(fmt.Sprintf("%.3f", float64(mins/2)*0.010)),
					DiscountAmount: d(fmt.Sprintf("%.3f", float64(mins/2)*0.010)), NetAmount: d("0")},
				usage.Item{Date: date, Product: "actions", SKU: "actions_storage", UnitType: "GigabyteHours", RepositoryName: name,
					Quantity: d("1.5"), PricePerUnit: d("0.0003"), GrossAmount: d("0.00045"), DiscountAmount: d("0"), NetAmount: d("0.00045")},
			)
		}
	}
	return &usage.Source{Items: items}
}

func largeModel(tb testing.TB, repos, w, h int) *Model {
	tb.Helper()
	src := largeSource(tb, repos)
	load := func(_ context.Context, p usage.Period, _ bool) (Data, error) {
		r, err := usage.Build(p, juneNow, src)
		if err != nil {
			return Data{}, err
		}
		return Data{Report: r, FetchedAt: juneNow}, nil
	}
	m, err := New(context.Background(), Config{Lang: "en", Period: june, Now: func() time.Time { return juneNow }, Load: load})
	if err != nil {
		tb.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	run(m, m.Init())
	return m
}

// Sorted lists are kept per report and metric: drawing and moving the
// selection reuse them, and a metric switch or a new report sorts again.
func TestSortedRowsKeptPerReport(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 36)
	same := func(a, b []*usage.Repository) bool { return len(a) > 0 && &a[0] == &b[0] }
	first := m.repoRows()
	if !same(first, m.repoRows()) || !same(m.repoRowsBy(true), m.repoRowsBy(true)) {
		t.Fatal("the repository order is sorted again for the same report")
	}
	if day := m.dayRepoRows(); len(day) == 0 || &day[0] != &m.dayRepoRows()[0] {
		t.Fatal("the day's repositories are sorted again for the same report")
	}
	press(m, "2", "enter")
	screen(m)
	if _, ok := m.derived.daySKUs[m.selectedDay()]; !ok || len(m.derived.daySKUs) != 1 {
		t.Errorf("day SKU sizes kept: %v", m.derived.daySKUs)
	}
	press(m, "esc", "3")

	press(m, "m")
	if same(first, m.repoRows()) {
		t.Error("the minutes order is reused for net cost")
	}
	press(m, "m")
	if !same(first, m.repoRows()) {
		t.Error("switching back sorts again")
	}

	// A refresh brings a new report, whose order is its own.
	src := sampleSource(t)
	src.Items = append(src.Items, item(t, 8, "octo-test/sample-lib", 5000, false))
	f.sources[june] = src
	press(m, "r")
	if got := m.repoRows()[0].Name; got != "octo-test/sample-lib" {
		t.Errorf("after refresh the first repository is %q", got)
	}
	if len(m.derived.daySKUs) != 0 {
		t.Errorf("day SKU sizes of the old report kept: %v", m.derived.daySKUs)
	}
}

// The Costs layout is kept for one size and one read: a resize, a failed
// refresh that marks the report stale and a new report each lay out again.
func TestCostsLayoutFollowsSizeAndData(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 36)
	press(m, "4")
	if l := m.costsLayout(m.width, m.bodyHeight()); l.chartW != 120 {
		t.Fatalf("chart width %d at 120 columns", l.chartW)
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if got, want := m.costsLayout(m.width, m.bodyHeight()), m.layoutCosts(m.width, m.bodyHeight()); got.tableH != want.tableH ||
		got.chartH != want.chartH || got.chartW != 80 {
		t.Errorf("after resize: %+v, want %+v", got, want)
	}

	// A new SKU adds a breakdown row, which the next layout makes room for.
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 60})
	rows := m.costsLayout(m.width, m.bodyHeight()).tableH
	src := sampleSource(t)
	src.Items = append(src.Items, usage.Item{Date: "2026-06-08T00:00:00Z", Product: "actions", SKU: "actions_linux_arm", UnitType: "Minutes",
		RepositoryName: "octo-test/demo-app", Quantity: dec(t, "10"), PricePerUnit: dec(t, "0.004"),
		GrossAmount: dec(t, "0.04"), DiscountAmount: dec(t, "0"), NetAmount: dec(t, "0.04")})
	f.sources[june] = src
	press(m, "r")
	if got := m.costsLayout(m.width, m.bodyHeight()).tableH; got != rows+1 {
		t.Errorf("breakdown box after a new SKU: %d lines, want %d", got, rows+1)
	}

	// A failed refresh keeps the report but marks it stale, with a warning
	// that takes a line from the body.
	f.err = errors.New("fictional network failure")
	h := m.bodyHeight()
	press(m, "r")
	if m.bodyHeight() == h {
		t.Fatal("the stale warning takes no line")
	}
	if got, want := m.costsLayout(m.width, m.bodyHeight()), m.layoutCosts(m.width, m.bodyHeight()); got.height() != want.height() {
		t.Errorf("stale layout height %d, want %d", got.height(), want.height())
	}
	if s := screen(m); strings.Count(s, "\n")+1 != m.height {
		t.Errorf("stale screen has %d lines", strings.Count(s, "\n")+1)
	}
}

// Formatted repository tables are kept for a few widths only, so a run of
// resizes does not keep every width it passed through.
func TestCostTablesBounded(t *testing.T) {
	m, _ := newTestModel(t, "en", 120, 60)
	press(m, "4")
	for w := 60; w <= 220; w++ {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 60})
		screen(m)
		if n := len(m.costCache.tables); n > maxCostTables {
			t.Fatalf("%d tables kept at width %d", n, w)
		}
	}
}

func BenchmarkRenderLarge(b *testing.B) {
	for _, tc := range []struct {
		name string
		keys []string
	}{
		{"overview", nil},
		{"daily", []string{"2"}},
		{"repos", []string{"3"}},
		{"costs", []string{"4"}},
		{"day-detail", []string{"2", "enter"}},
		{"repo-detail", []string{"3", "enter"}},
		{"cost-detail", []string{"4", "enter"}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			m := largeModel(b, 2000, 220, 70)
			press(m, tc.keys...)
			b.ReportAllocs()
			for b.Loop() {
				m.render()
			}
		})
	}
}

func BenchmarkKeyLarge(b *testing.B) {
	for _, tc := range []struct {
		name string
		tab  string
		key  string
	}{
		{"overview-down", "1", "down"},
		{"repos-down", "3", "down"},
		{"costs-down", "4", "down"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			m := largeModel(b, 2000, 220, 70)
			press(m, tc.tab)
			msg := keyMsg(tc.key)
			up := keyMsg("up")
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				if i%2 == 0 {
					m.Update(msg)
				} else {
					m.Update(up)
				}
				m.render()
				i++
			}
		})
	}
}
