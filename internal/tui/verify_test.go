package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// These tests check the terminal UI as a whole, as #43 to #49 left it:
// every view and detail with unusual synthetic reports at every size of
// the matrix, totals that agree between views and with the report, no
// reads while navigating, and nothing from the API that reaches the
// terminal as a control sequence. All names and amounts are fictional.

// scenario is a synthetic month and how the model reaches it.
type scenario struct {
	name string
	now  time.Time
	src  func(t *testing.T) *usage.Source
	// target is the local budget, "" for none.
	target string
	// stale makes the refresh after the first read fail, so the report
	// on screen is stale.
	stale bool
}

// edgeItem is a row of the given SKU, unit and amounts on a June day.
func edgeItem(t *testing.T, day int, repo, sku, unit, qty, gross, disc, net string) usage.Item {
	t.Helper()
	return usage.Item{
		Date: fmt.Sprintf("2026-06-%02dT00:00:00Z", day), Product: "actions", SKU: sku, UnitType: unit,
		RepositoryName: repo, Quantity: dec(t, qty), PricePerUnit: dec(t, "0.006"),
		GrossAmount: dec(t, gross), DiscountAmount: dec(t, disc), NetAmount: dec(t, net),
	}
}

func scenarios() []scenario {
	june1 := time.Date(2026, time.June, 1, 9, 0, 0, 0, time.UTC)
	return []scenario{
		{name: "sample with budget over", now: juneNow, src: sampleSource, target: "1"},
		{name: "zero usage", now: juneNow, target: "0", src: func(t *testing.T) *usage.Source {
			return &usage.Source{Items: []usage.Item{
				edgeItem(t, 2, "octo-test/idle", "actions_linux", "Minutes", "0", "0", "0", "0"),
				edgeItem(t, 4, "octo-test/idle", "actions_storage", "GigabyteHours", "0", "0", "0", "0"),
			}}
		}},
		{name: "no rows", now: juneNow, target: "5", src: func(*testing.T) *usage.Source { return &usage.Source{} }},
		{name: "partial", now: juneNow, target: "5", src: func(t *testing.T) *usage.Source {
			src := sampleSource(t)
			src.Gaps = []usage.Gap{{Code: "page_failed"}}
			return src
		}},
		{name: "stale", now: juneNow, src: sampleSource, stale: true},
		{name: "provisional first day", now: june1, target: "5", src: func(t *testing.T) *usage.Source {
			return &usage.Source{Items: []usage.Item{
				edgeItem(t, 1, "octo-test/demo-app", "actions_linux", "Minutes", "12", "0.072", "0.072", "0"),
			}}
		}},
		{name: "unattributed only", now: juneNow, src: func(t *testing.T) *usage.Source {
			return &usage.Source{Items: []usage.Item{
				edgeItem(t, 3, "", "actions_linux", "Minutes", "40", "0.24", "0", "0.24"),
				edgeItem(t, 6, "", "actions_storage", "GigabyteHours", "3.25", "0.000975", "0", "0.000975"),
			}}
		}},
		{name: "small costs", now: juneNow, target: "0.01", src: func(t *testing.T) *usage.Source {
			// Every amount rounds to $0.00 alone; together they are $0.01.
			var items []usage.Item
			for day := 1; day <= 4; day++ {
				items = append(items, edgeItem(t, day, "octo-test/tiny", "actions_linux", "Minutes", "1", "0.004", "0.0015", "0.0025"))
			}
			return &usage.Source{Items: items}
		}},
		{name: "multiple SKUs", now: juneNow, target: "20", src: func(t *testing.T) *usage.Source {
			src := sampleSource(t)
			for i, sku := range []string{"actions_linux_4_core", "actions_windows_8_core", "actions_linux_arm", "actions_macos_12_core", "actions_custom_gpu"} {
				unit := "Minutes"
				if i == 4 {
					unit = "FictionalUnits"
				}
				src.Items = append(src.Items, edgeItem(t, 2+i, "octo-test/demo-app", sku, unit, "33", "0.66", "0.11", "0.55"))
			}
			return src
		}},
		{name: "long and hostile names", now: juneNow, src: func(t *testing.T) *usage.Source {
			src := sampleSource(t)
			for i, name := range []string{
				"octo-test/\x1b]52;c;ZXZpbA==\x07clipboard",
				"octo-test/\x1b[2J\x1b[Hclear-screen",
				"octo-test/\u009b31mc1-csi\u202eright-to-left",
				"octo-test/日本語の" + strings.Repeat("とても長い", 6) + "名前",
				"octo-test/" + strings.Repeat("very-long-repository-name-", 5),
				"octo-test/tab\there\x7fdelete",
			} {
				it := item(t, 1+i, name, 25+i, false)
				if i%2 == 0 {
					it.SKU = "actions_\x1b[5mblink_" + fmt.Sprint(i)
					it.UnitType = "Min\x1b[0mutes"
				}
				src.Items = append(src.Items, it)
			}
			return src
		}},
		{name: "many rows", now: juneNow, target: "3", src: func(t *testing.T) *usage.Source {
			src := manySource(t)
			for i := range 120 {
				src.Items = append(src.Items, item(t, 1+i%10, fmt.Sprintf("octo-test/bulk-%03d", i), 1+i, i%4 == 0))
			}
			return src
		}},
	}
}

// load returns a model showing sc at w×h and its loader.
func (sc scenario) load(t *testing.T, lang string, w, h int) (*Model, *fakeLoader) {
	t.Helper()
	f := &fakeLoader{t: t, now: sc.now, sources: map[usage.Period]*usage.Source{june: sc.src(t), may: {}}}
	if sc.target != "" {
		f.target = decimal(t, sc.target)
	}
	m, err := New(context.Background(), Config{
		Lang: lang, Period: june, Now: func() time.Time { return sc.now }, Load: f.load,
		OpenBilling: func(io.Writer, io.Writer) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	run(m, m.Init())
	if sc.stale {
		f.err = errors.New("HTTP 502 from api.github.com\nfictional failure")
		press(m, "r")
		f.err = nil
		if d := m.current().data; d == nil || !d.Stale {
			t.Fatalf("%s: the report is not stale", sc.name)
		}
	}
	return m, f
}

// sgr matches the only escape sequences the UI writes: colors and styles.
var sgr = regexp.MustCompile(`^\x1b\[[0-9;]*m`)

// checkTerminalSafe fails if out holds anything a terminal would act on
// other than a style or a line break: another escape sequence, a C0 or C1
// control character or a bidirectional override.
func checkTerminalSafe(t *testing.T, name, out string) {
	t.Helper()
	for i := 0; i < len(out); {
		if out[i] == 0x1b {
			n := len(sgr.FindString(out[i:]))
			if n == 0 {
				t.Errorf("%s: escape sequence %q reached the terminal", name, out[i:min(len(out), i+12)])
				return
			}
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(out[i:])
		if (unicode.IsControl(r) && r != '\n') || isBidiControl(r) {
			t.Errorf("%s: control character %U reached the terminal", name, r)
			return
		}
		i += size
	}
}

// Every view and detail, with every unusual report, at every size of the
// matrix in both languages: the screen fills the terminal exactly, panels
// are whole, the status and key lines stay, a focused panel is marked and
// nothing from the report reaches the terminal as a control sequence.
func TestEveryScenarioAtEverySize(t *testing.T) {
	for _, sc := range scenarios() {
		for _, lang := range i18n.Langs() {
			cat, err := i18n.Load(lang)
			if err != nil {
				t.Fatal(err)
			}
			for _, size := range layoutSizes {
				for _, keys := range layoutScreens {
					m, f := sc.load(t, lang, size[0], size[1])
					press(m, keys...)
					name := fmt.Sprintf("%s %s %dx%d %v", sc.name, lang, size[0], size[1], keys)
					out := m.render()
					checkCells(t, name, out, size[0], size[1])
					checkTerminalSafe(t, name, out)
					s := stripStyles(out)
					checkPanels(t, name, s)
					lines := strings.Split(s, "\n")
					if !strings.Contains(lines[len(lines)-1], "q "+cat.T("key.quit")) {
						t.Errorf("%s: the key line lacks quit:\n%s", name, s)
					}
					if !strings.Contains(lines[len(lines)-2], "UTC") {
						t.Errorf("%s: the status line is missing:\n%s", name, s)
					}
					if p := m.focused(); p != panelNone && !strings.ContainsAny(s, "┏") {
						t.Errorf("%s: %v has the focus but no panel is marked:\n%s", name, p, s)
					}
					if sc.stale && !m.help && !strings.Contains(s, cat.T("status.stale")) {
						t.Errorf("%s: the stale state is not shown:\n%s", name, s)
					}
					if len(f.reads) != 1+btoi(sc.stale) {
						t.Errorf("%s: reads = %v", name, f.reads)
					}
				}
			}
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// sameTotals reports whether two totals have the same values and the same
// unknown flags. Rows are left out: categories and SKUs count a row once
// each, like the report.
func sameTotals(a, b usage.Totals) bool {
	same := func(x, y usage.Measure) bool { return x.Unknown == y.Unknown && x.Value.Cmp(y.Value) == 0 }
	return same(a.Minutes, b.Minutes) && same(a.Gross, b.Gross) && same(a.Discount, b.Discount) && same(a.Net, b.Net)
}

// Totals agree between every view and with the report that exports use:
// repositories, days, categories, SKUs and each breakdown row's
// repositories add up to the month, a day's repositories to the day, and
// each view shows the month's amounts as the report has them.
func TestTotalsReconcileAcrossViews(t *testing.T) {
	for _, sc := range scenarios() {
		for _, lang := range i18n.Langs() {
			m, _ := sc.load(t, lang, 160, 48)
			r := m.report()
			name := sc.name + " " + lang
			sum := r.Summary.Totals

			var repos, days, cats, skus usage.Totals
			for i := range r.Repositories {
				addTotals(&repos, r.Repositories[i].Totals)
			}
			for i := range r.Days {
				addTotals(&days, r.Days[i].Totals)
				var dayRepos usage.Totals
				for _, rt := range r.Days[i].Repositories {
					addTotals(&dayRepos, rt.Totals)
				}
				if !sameTotals(dayRepos, r.Days[i].Totals) {
					t.Errorf("%s: day %d repositories %+v, day %+v", name, i+1, dayRepos, r.Days[i].Totals)
				}
			}
			for _, c := range []usage.Totals{r.Summary.Runner, r.Summary.Storage, r.Summary.Other} {
				addTotals(&cats, c)
			}
			for i := range r.SKUs {
				addTotals(&skus, r.SKUs[i].Totals)
			}
			// Minutes count only runner rows, so categories and SKUs are
			// compared on amounts.
			for what, got := range map[string]usage.Totals{"repositories": repos, "days": days, "categories": cats, "SKUs": skus} {
				if what == "categories" || what == "SKUs" {
					got.Minutes = sum.Minutes
				}
				if !sameTotals(got, sum) {
					t.Errorf("%s: %s add up to %+v, the month is %+v", name, what, got, sum)
				}
			}
			for _, cr := range m.costRows() {
				var parts usage.Totals
				var qty usage.Measure
				for _, c := range m.costContribs(cr) {
					addTotals(&parts, c.Totals)
					qty = addMeasure(qty, c.quantity)
				}
				if !sameTotals(parts, cr.totals) {
					t.Errorf("%s: %s repositories add up to %+v, the row is %+v", name, costKey(cr), parts, cr.totals)
				}
				if cr.sku != nil && (qty.Unknown != cr.sku.Quantity.Unknown || qty.Value.Cmp(cr.sku.Quantity.Value) != 0) {
					t.Errorf("%s: %s quantities add up to %v, the SKU has %v", name, costKey(cr), qty, cr.sku.Quantity)
				}
			}

			// Each view shows the month's amounts as the report has them.
			net, gross, disc := m.usd(sum.Net), m.usd(sum.Gross), m.usd(sum.Discount)
			views := []struct {
				keys []string
				want []string
			}{
				{[]string{"1"}, []string{net, m.minutes(sum.Minutes)}},
				{[]string{"4"}, []string{net, gross, disc}},
				{[]string{"m", "1"}, []string{net}},
			}
			if top := m.repoRowsBy(false); len(top) > 0 {
				// The Repositories list in net cost shows the first
				// repository's own net cost.
				views = append(views, struct {
					keys []string
					want []string
				}{[]string{"3", "home"}, []string{m.usd(top[0].Net)}})
			}
			for _, v := range views {
				press(m, v.keys...)
				s := screen(m)
				for _, want := range v.want {
					if !strings.Contains(s, want) {
						t.Errorf("%s %v: lacks %q:\n%s", name, v.keys, want, s)
					}
				}
			}
			press(m, "m") // back to minutes
		}
	}
}

// navKeys are keys that only move around the report in memory.
var navKeys = []string{
	"1", "2", "3", "4", "left", "right", "h", "l", "tab", "shift+tab", "up", "down", "j", "k",
	"ctrl+u", "ctrl+d", "pgup", "pgdown", "space", "home", "end", "enter", "esc", "m", "g", "s", "?",
}

// Rapid, random keys and resizes, including sizes below the minimum, never
// read the report again, never leave the terminal, keep the focus on a
// panel of the view and keep every selection within its rows.
func TestRapidInputAndResize(t *testing.T) {
	sizes := append(slices.Clone(layoutSizes), [2]int{40, 10}, [2]int{59, 30}, [2]int{140, 14}, [2]int{61, 12})
	for _, sc := range scenarios() {
		if sc.name != "sample with budget over" && sc.name != "many rows" && sc.name != "long and hostile names" && sc.name != "stale" {
			continue
		}
		for _, lang := range i18n.Langs() {
			rng := rand.New(rand.NewPCG(50, uint64(len(sc.name))))
			m, f := sc.load(t, lang, 120, 36)
			reads := len(f.reads)
			for step := range 800 {
				var what string
				if rng.IntN(6) == 0 {
					size := sizes[rng.IntN(len(sizes))]
					m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
					what = fmt.Sprintf("resize %v", size)
				} else {
					k := navKeys[rng.IntN(len(navKeys))]
					_, cmd := m.Update(keyMsg(k))
					if cmd != nil {
						t.Fatalf("%s %s step %d: %q returned a command", sc.name, lang, step, k)
					}
					what = k
				}
				name := fmt.Sprintf("%s %s step %d (%s) at %dx%d", sc.name, lang, step, what, m.width, m.height)
				out := m.render()
				checkCells(t, name, out, m.width, m.height)
				checkTerminalSafe(t, name, out)
				if m.width >= minWidth && m.height >= minHeight {
					checkPanels(t, name, stripStyles(out))
				}
				if targets := m.focusTargets(); len(targets) > 0 && !slices.Contains(targets, m.focused()) {
					t.Fatalf("%s: focus %v is not one of %v", name, m.focused(), targets)
				}
				if n := m.dayLen(); m.days.cursor < 0 || m.days.cursor >= max(1, n) {
					t.Fatalf("%s: day cursor %d of %d", name, m.days.cursor, n)
				}
				if n := len(m.repoRows()); m.repos.cursor < 0 || m.repos.cursor >= max(1, n) {
					t.Fatalf("%s: repository cursor %d of %d", name, m.repos.cursor, n)
				}
				if n := m.skuLen(); m.skus.cursor < 0 || m.skus.cursor >= max(1, n) {
					t.Fatalf("%s: breakdown cursor %d of %d", name, m.skus.cursor, n)
				}
				if t.Failed() {
					return
				}
			}
			if len(f.reads) != reads {
				t.Errorf("%s %s: navigation read the report: %v", sc.name, lang, f.reads[reads:])
			}
		}
	}
}
