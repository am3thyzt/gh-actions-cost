package tui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Every screen in both languages fills the terminal exactly, at the sizes
// in the design brief and at the minimum size.
func TestEveryScreenFitsTheTerminal(t *testing.T) {
	sizes := [][2]int{{120, 36}, {80, 24}, {minWidth, minHeight}, {200, 60}, {40, 10}}
	keys := [][]string{
		{"1"}, {"2"}, {"2", "enter"}, {"3"}, {"3", "enter"}, {"4"}, {"?"},
		{"m", "g", "1"}, {"m", "g", "2"}, {"m", "3", "down", "enter"}, {"4", "down", "down", "down", "down", "down"},
	}
	for _, lang := range i18n.Langs() {
		for _, size := range sizes {
			for _, ks := range keys {
				m, f := newTestModel(t, lang, size[0], size[1])
				f.target = decimal(t, "5")
				press(m, "r")
				press(m, ks...)
				out := m.render()
				lines := strings.Split(out, "\n")
				if len(lines) != size[1] {
					t.Errorf("%s %v %v: %d lines", lang, size, ks, len(lines))
				}
				for i, l := range lines {
					if w := width(l); w != size[0] {
						t.Errorf("%s %v %v line %d is %d wide: %q", lang, size, ks, i, w, stripStyles(l))
					}
				}
				if v := m.View(); !v.AltScreen {
					t.Error("not in the alternate screen")
				}
			}
		}
	}
}

// At 80×24 the essential totals, the active tab and the help key stay on
// screen in both languages.
func TestEssentialsAt80x24(t *testing.T) {
	for _, c := range []struct{ lang, tab, minutes, help string }{
		{"en", "[Overview]", "Runner minutes  860", "? help"},
		{"ja", "[概要]", "使用量          860 分", "? ヘルプ"},
	} {
		m, _ := newTestModel(t, c.lang, 80, 24)
		s := screen(m)
		for _, want := range []string{c.tab, c.minutes, "$5.28", c.help, "2026-06"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s lacks %q:\n%s", c.lang, want, s)
			}
		}
	}
}

func TestBudgetStates(t *testing.T) {
	cases := []struct {
		name, target string
		overview     []string // lines in Overview; nil means no budget line
		costs        []string
		absent       []string
	}{
		// The discount rate is a percentage too, but not of a budget.
		{"absent", "", nil, []string{"No local budget", "config set budget 25"}, []string{"% of"}},
		{"zero", "0", []string{"Target $0.00 · $5.28 over"}, []string{"Target $0.00 · $5.28 over", "Compared locally"}, []string{"0%", "∞"}},
		{"exact", "5.28375", []string{"100% of $5.28 · $0.00 left"}, []string{"100% of $5.28 · $0.00 left"}, nil},
		// Comparisons use unrounded values: $5.28375 is over a $5.28 target.
		{"just over", "5.28", []string{"100.1% of $5.28 · $0.00 over"}, []string{"100.1% of $5.28 · $0.00 over"}, nil},
		{"under", "25", []string{"21.1% of $25.00 · $19.72 left"}, []string{"21.1% of $25.00"}, nil},
		{"exceeded", "5", []string{"105.7% of $5.00 · $0.28 over", "[████"}, []string{"105.7% of $5.00 · $0.28 over"}, nil},
	}
	for _, c := range cases {
		m, f := newTestModel(t, "en", 100, 30)
		if c.target != "" {
			f.target = decimal(t, c.target)
		}
		press(m, "r", "1")
		s := screen(m)
		if c.overview == nil && strings.Contains(s, "Local budget") {
			t.Errorf("%s: Overview shows a budget:\n%s", c.name, s)
		}
		for _, want := range c.overview {
			if !strings.Contains(s, want) {
				t.Errorf("%s: Overview lacks %q:\n%s", c.name, want, s)
			}
		}
		press(m, "4")
		s = screen(m)
		for _, want := range c.costs {
			if !strings.Contains(s, want) {
				t.Errorf("%s: Costs lacks %q:\n%s", c.name, want, s)
			}
		}
		costs := s[:strings.Index(s, "By category")]
		for _, bad := range c.absent {
			if strings.Contains(costs, bad) {
				t.Errorf("%s: Costs summary shows %q:\n%s", c.name, bad, s)
			}
		}
		// Never imply enforcement, credits or a final charge.
		for _, bad := range []string{"blocked", "credit balance", "remaining minutes", "invoice"} {
			if strings.Contains(strings.ToLower(s), bad) {
				t.Errorf("%s: Costs mentions %q", c.name, bad)
			}
		}
	}
}

func TestBudgetWithUnknownNetCost(t *testing.T) {
	m, f := newTestModel(t, "en", 100, 30)
	src := sampleSource(t)
	src.Items[1].NetAmount = usage.NullDecimal{}
	f.sources[june] = src
	f.target = decimal(t, "25")
	press(m, "r", "4")
	s := screen(m)
	// The budget beside the amounts wraps.
	for _, want := range []string{"Net cost is unknown, so the comparison with $25.00 is", "unavailable", "Net cost             unknown", "1 rows had missing"} {
		if !strings.Contains(s, want) {
			t.Errorf("lacks %q:\n%s", want, s)
		}
	}
}

func TestCostsSeparateCategoriesAndSKUs(t *testing.T) {
	m, _ := newTestModel(t, "en", 120, 36)
	press(m, "4")
	s := screen(m)
	for _, want := range []string{
		"Gross cost             $6.00", "Discounts              $0.72", "Net cost               $5.28",
		"Runners", "860 min", "Storage", "actions_linux", "845 min", "actions_storage", "12.5 GBh",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("Costs lacks %q:\n%s", want, s)
		}
	}
	// The billing shortcut is on the key line, and in the breakdown when
	// every row and the hint fit.
	if !strings.Contains(s, "b billing") {
		t.Errorf("Costs lacks the billing key:\n%s", s)
	}
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 48})
	if s := screen(m); !strings.Contains(s, "b: open GitHub Billing") {
		t.Errorf("Costs at 160x48 lacks the billing hint:\n%s", s)
	}
}

func TestUSDRoundsHalfUpInBothLanguages(t *testing.T) {
	src := &usage.Source{Items: []usage.Item{{
		Date: "2026-06-01", Product: "actions", SKU: "actions_linux", UnitType: "Minutes", RepositoryName: "octo-test/demo-app",
		Quantity: dec(t, "1"), GrossAmount: dec(t, "0.125"), DiscountAmount: dec(t, "0"), NetAmount: dec(t, "0.125"),
	}}}
	for _, lang := range i18n.Langs() {
		m, f := newTestModel(t, lang, 80, 24)
		f.sources[june] = src
		press(m, "r", "4")
		if s := screen(m); !strings.Contains(s, "$0.13") || strings.Contains(s, "$0.12") {
			t.Errorf("%s:\n%s", lang, s)
		}
	}
}

func TestDayStatesInDaily(t *testing.T) {
	m, _ := newTestModel(t, "en", 120, 36)
	press(m, "2")
	s := screen(m)
	for _, want := range []string{"Wed, Jun 10      90             860    $0.54       $5.28  today, provisional", "Thu, Jun 11                                               not started", "Mon, Jun 8        0             570    $0.00       $3.54  no usage"} {
		if !strings.Contains(s, want) {
			t.Errorf("Daily lacks %q:\n%s", want, s)
		}
	}
	// Future days are blank in the chart, never zero.
	rows := 0
	for _, l := range strings.Split(s, "\n") {
		if !strings.Contains(l, " │") && !strings.Contains(l, " ┤") {
			continue
		}
		r := []rune(l)
		cells := plotCells(t, string(r[2:len(r)-2])) // inside the border
		cols := newDayColumns(30, len(cells))
		if rest := strings.TrimSpace(string(cells[cols.x(10):])); rest != "" {
			t.Errorf("future columns drawn: %q", l)
		}
		rows++
	}
	if rows < 4 {
		t.Errorf("only %d chart rows:\n%s", rows, s)
	}
}

func TestPartialReportWarning(t *testing.T) {
	m, f := newTestModel(t, "ja", 80, 24)
	src := sampleSource(t)
	src.Gaps = []usage.Gap{{Code: "page_failed"}}
	f.sources[june] = src
	press(m, "r")
	s := screen(m)
	if !strings.Contains(s, "! 月の一部を取得できませんでした") {
		t.Errorf("partial warning missing:\n%s", s)
	}
	if !strings.Contains(s, "860 分 !") {
		t.Errorf("understated totals not marked:\n%s", s)
	}
	// The warning stays visible while scrolling a table.
	press(m, "2", "up", "up", "up", "up", "up", "up", "up", "up")
	if !strings.Contains(screen(m), "! 月の一部を取得できませんでした") {
		t.Error("warning scrolled away")
	}
}

func TestExternalTextIsEscaped(t *testing.T) {
	m, f := newTestModel(t, "en", 120, 36)
	src := sampleSource(t)
	src.Items[0].RepositoryName = "octo-test/\x1b]52;c;ZXZpbA==\x07evil\u202e"
	src.Items[0].SKU = "sku\x1b[2J"
	f.sources[june] = src
	press(m, "r")
	for _, ks := range [][]string{{"3"}, {"4"}, {"3", "s", "home", "enter"}, {"1"}} {
		press(m, ks...)
		plain := stripStyles(m.render())
		if strings.ContainsAny(plain, "\x1b\x07\u202e") {
			t.Errorf("%v: control characters reached the terminal: %q", ks, plain)
		}
		if ks[0] == "3" && !strings.Contains(plain, `\x1b]52;c;`) {
			t.Errorf("%v: escaped name not shown:\n%s", ks, plain)
		}
		press(m, "esc")
	}
}

func TestTooSmall(t *testing.T) {
	m, _ := newTestModel(t, "ja", 50, 12)
	if s := screen(m); !strings.Contains(s, "50×12") || !strings.Contains(s, "q") {
		t.Errorf("small screen:\n%s", s)
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if s := screen(m); !strings.Contains(s, "[概要]") {
		t.Errorf("after resize:\n%s", s)
	}
}

// Every message key used by the TUI exists in the catalogs.
func TestCatalogHasEveryKey(t *testing.T) {
	cat, err := i18n.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, k := range cat.Keys() {
		have[k] = true
	}
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`"((?:budget|category|chart|column|costs|daily|day|detail|forecast|header|help|key|metric|notice|overview|repo|repos|screen|scroll|sort|state|status|summary|tab|unit|value|warn)\.[a-z_]+)"`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if !have[m[1]] {
				t.Errorf("%s: key %q is not in the catalog", f, m[1])
			}
		}
	}
	for _, c := range []usage.Category{usage.CategoryRunner, usage.CategoryStorage, usage.CategoryOther} {
		if !have["category."+string(c)] {
			t.Errorf("category %s has no label", c)
		}
	}
}
