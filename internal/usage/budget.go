package usage

import "errors"

// ErrNegativeBudget is returned for a negative local budget target.
var ErrNegativeBudget = errors.New("usage: budget target must not be negative")

// BudgetState is the outcome of a local budget comparison.
type BudgetState string

const (
	// BudgetNone means no local target is configured. Costs are still shown.
	BudgetNone BudgetState = "none"
	// BudgetUnknown means net cost is unknown, so dependent values are
	// unavailable.
	BudgetUnknown BudgetState = "unknown"
	// BudgetUnder means net cost is below the target.
	BudgetUnder BudgetState = "under"
	// BudgetAt means net cost equals the target exactly.
	BudgetAt BudgetState = "at"
	// BudgetOver means net cost exceeds the target.
	BudgetOver BudgetState = "over"
)

// Budget compares monthly net cost with an optional local USD target. It is a
// display-only comparison. It says nothing about GitHub budgets, blocked
// workflows, credits, remaining included usage or final payments.
type Budget struct {
	State BudgetState
	// Target is the local target. It is meaningful unless State is
	// BudgetNone.
	Target Decimal
	// Net is the unrounded monthly net cost used for the comparison.
	Net Decimal
	// Percent is 100 × Net / Target. HasPercent is false for a zero
	// target or unknown net cost. Percent can exceed 100.
	Percent    Decimal
	HasPercent bool
	// Remaining is Target − Net when State is BudgetUnder or BudgetAt.
	Remaining Decimal
	// Excess is Net − Target when State is BudgetOver.
	Excess Decimal
	// Understated reports that net cost may be understated because the
	// report is partial.
	Understated bool
}

// CompareBudget compares net cost with target. A nil target means no local
// budget, which is different from a zero target. Net cost is unknown when
// any contributing net amount was missing. The comparison uses unrounded
// values.
func CompareBudget(net Totals, target *Decimal) (Budget, error) {
	if target == nil {
		return Budget{State: BudgetNone}, nil
	}
	if target.Sign() < 0 {
		return Budget{}, ErrNegativeBudget
	}
	b := Budget{Target: *target}
	if net.Net.Unknown {
		b.State = BudgetUnknown
		return b, nil
	}
	b.Net = net.Net.Value
	b.Understated = net.Incomplete
	switch c := b.Net.Cmp(b.Target); {
	case c < 0:
		b.State = BudgetUnder
		b.Remaining = b.Target.Sub(b.Net)
	case c == 0:
		b.State = BudgetAt
	default:
		b.State = BudgetOver
		b.Excess = b.Net.Sub(b.Target)
	}
	if p, ok := Share(b.Net, b.Target); ok {
		b.Percent, b.HasPercent = p, true
	}
	return b, nil
}

// Budget compares the report's monthly net cost with target. The result is
// not stored in the report, so the report can be cached and exported without
// any target.
func (r *Report) Budget(target *Decimal) (Budget, error) {
	return CompareBudget(r.Summary.Totals, target)
}
