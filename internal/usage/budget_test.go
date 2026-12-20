package usage

import (
	"errors"
	"testing"
	"time"
)

func netTotals(t *testing.T, net string) Totals {
	return Totals{Net: Measure{Value: dec(t, net)}}
}

func TestCompareBudget(t *testing.T) {
	tests := []struct {
		name      string
		net       string
		target    string // empty means no target
		state     BudgetState
		percent   string // empty means no percentage
		remaining string
		excess    string
	}{
		{name: "absent", net: "20", state: BudgetNone},
		// The fictional example from the specification: $40 gross, $20
		// discounted, $25 target.
		{name: "under", net: "20", target: "25", state: BudgetUnder, percent: "80", remaining: "5"},
		{name: "exact", net: "25", target: "25", state: BudgetAt, percent: "100", remaining: "0"},
		{name: "over", net: "12.5", target: "10", state: BudgetOver, percent: "125", excess: "2.5"},
		{name: "zero target unused", net: "0", target: "0", state: BudgetAt, remaining: "0"},
		{name: "zero target exceeded", net: "0.03", target: "0", state: BudgetOver, excess: "0.03"},
		// Unrounded values decide: both display as 10.00, but net is over.
		{name: "over by less than a cent", net: "10.004", target: "10", state: BudgetOver, percent: "100.04", excess: "0.004"},
		{name: "fractional percent", net: "1", target: "3", state: BudgetUnder, percent: "33.333333333333333333", remaining: "2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var target *Decimal
			if tt.target != "" {
				target = ptr(dec(t, tt.target))
			}
			b, err := CompareBudget(netTotals(t, tt.net), target)
			if err != nil {
				t.Fatal(err)
			}
			if b.State != tt.state {
				t.Errorf("State = %s, want %s", b.State, tt.state)
			}
			if tt.state == BudgetNone {
				if b.HasPercent || !b.Target.IsZero() || !b.Net.IsZero() {
					t.Errorf("no target should leave values empty: %+v", b)
				}
				return
			}
			checkDec(t, "Net", b.Net, tt.net)
			checkDec(t, "Target", b.Target, tt.target)
			if (tt.percent != "") != b.HasPercent {
				t.Fatalf("HasPercent = %v, want %v", b.HasPercent, tt.percent != "")
			}
			if tt.percent != "" {
				if tt.name == "fractional percent" {
					if got := b.Percent.String(); got != tt.percent {
						t.Errorf("Percent = %s, want %s", got, tt.percent)
					}
				} else {
					checkDec(t, "Percent", b.Percent, tt.percent)
				}
			}
			checkDec(t, "Remaining", b.Remaining, orZero(tt.remaining))
			checkDec(t, "Excess", b.Excess, orZero(tt.excess))
			if b.Understated {
				t.Error("complete totals reported as understated")
			}
		})
	}
}

func orZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

func TestCompareBudgetUnknownNet(t *testing.T) {
	net := Totals{Net: Measure{Value: dec(t, "5"), Unknown: true}}
	b, err := CompareBudget(net, ptr(NewDecimal(25)))
	if err != nil {
		t.Fatal(err)
	}
	if b.State != BudgetUnknown || b.HasPercent || !b.Net.IsZero() || !b.Remaining.IsZero() || !b.Excess.IsZero() {
		t.Errorf("unknown net should leave dependent values unavailable: %+v", b)
	}
	checkDec(t, "Target", b.Target, "25")

	// Without a target, there is nothing to compare even if net is unknown.
	if b, _ := CompareBudget(net, nil); b.State != BudgetNone {
		t.Errorf("State = %s, want none", b.State)
	}
}

func TestCompareBudgetRejectsNegativeTarget(t *testing.T) {
	if _, err := CompareBudget(netTotals(t, "1"), ptr(dec(t, "-0.01"))); !errors.Is(err, ErrNegativeBudget) {
		t.Errorf("err = %v, want ErrNegativeBudget", err)
	}
}

func TestReportBudgetKeepsReportUnchanged(t *testing.T) {
	src := &Source{Items: []Item{
		row(t, "2026-06-01", "demo-app", "Actions Linux", "Minutes", "100", "40", "20", "20"),
	}}
	r := mustBuild(t, june, time.Date(2026, time.July, 2, 0, 0, 0, 0, time.UTC), src)
	before := r.Summary.Net.Value.String()
	for _, target := range []*Decimal{nil, ptr(NewDecimal(0)), ptr(NewDecimal(25))} {
		if _, err := r.Budget(target); err != nil {
			t.Fatal(err)
		}
	}
	if r.Summary.Net.Value.String() != before {
		t.Error("budget comparison changed the report")
	}
	b, err := r.Budget(ptr(NewDecimal(25)))
	if err != nil {
		t.Fatal(err)
	}
	if b.State != BudgetUnder || b.Percent.StringFixed(0) != "80" || b.Remaining.StringFixed(2) != "5.00" {
		t.Errorf("budget = %+v", b)
	}
}

func TestReportBudgetPartialReport(t *testing.T) {
	src := dailyMinutes(t, map[int]string{2: "10"})
	src.Gaps = []Gap{{Code: "page_failed"}}
	r := mustBuild(t, june, time.Date(2026, time.June, 10, 9, 0, 0, 0, time.UTC), src)
	b, err := r.Budget(ptr(NewDecimal(1)))
	if err != nil || b.State != BudgetUnder || !b.Understated {
		t.Errorf("budget = %+v, %v", b, err)
	}
}

func ptr[T any](v T) *T { return &v }
