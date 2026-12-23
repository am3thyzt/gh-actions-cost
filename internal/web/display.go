package web

import (
	"cmp"
	"slices"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// The page never formats or rounds a number itself. JSON numbers become
// floating point in the browser, where 1.005 can round to $1.00, so every
// value the page shows is formatted here with the terminal UI's functions:
// USD to two decimals half up, minutes exactly, forecasts to whole minutes
// and shares to one decimal. The formats are the same in both languages.
// Numbers that the page needs only to draw charts stay unrounded.

// valuesDisplay holds the formatted totals of one scope. Unknown values,
// such as a total with a missing source amount, are null.
type valuesDisplay struct {
	RunnerMinutes *string `json:"runnerMinutes"`
	GrossCost     *string `json:"grossCost"`
	Discounts     *string `json:"discounts"`
	NetCost       *string `json:"netCost"`
}

// shareDisplay holds a scope's share of a total in each metric. A share is
// null when either value is unknown or the total is zero, since a share of
// nothing is meaningless.
type shareDisplay struct {
	RunnerMinutes *string `json:"runnerMinutes"`
	NetCost       *string `json:"netCost"`
}

// pointDisplay is one value of a chart series in both metrics.
type pointDisplay struct {
	// Minutes and Net are the values to draw: known contributions, with
	// missing ones counted as zero.
	Minutes usage.Decimal `json:"minutes"`
	Net     usage.Decimal `json:"net"`
	// MinutesText and NetText are formatted, or null when the value is
	// unknown.
	MinutesText *string `json:"minutesText"`
	NetText     *string `json:"netText"`
	// Only aggregate charts have a repository breakdown.
	Breakdown []minuteRow `json:"breakdown,omitempty"`
}

type minuteRow struct {
	Name    string  `json:"name"` // Empty for Other.
	Minutes *string `json:"minutes"`
}

// seriesDay is one day of a chart series. A series has null in place of a
// day that has not started, which must be left blank rather than drawn as
// zero.
type seriesDay struct {
	Daily      *pointDisplay `json:"daily"`
	Cumulative *pointDisplay `json:"cumulative"`
}

// repositoryDisplay formats one monthly repository row, aligned with
// report.result.repositories.
type repositoryDisplay struct {
	valuesDisplay
	// Share is the repository's share of the monthly totals.
	Share shareDisplay `json:"share"`
	// Days is the repository's daily series, aligned with
	// report.result.daily.
	Days []*seriesDay `json:"days"`
}

// skuDisplay formats one SKU row, aligned with report.result.skus. The
// quantity is in the SKU's own unit.
type skuDisplay struct {
	valuesDisplay
	Quantity *string `json:"quantity"`
}

type categoriesDisplay struct {
	Runner  valuesDisplay `json:"runner"`
	Storage valuesDisplay `json:"storage"`
	Other   valuesDisplay `json:"other"`
}

// forecastDisplay formats the month-end runner minutes forecast.
type forecastDisplay struct {
	// State is "available", "later" (the current month before its first
	// UTC day has ended) or "none" (a closed month).
	State string `json:"state"`
	// Minutes is rounded to whole minutes, or null when unknown.
	Minutes *string `json:"minutes"`
	// Date is the month's last day as YYYY-MM-DD.
	Date       string `json:"date"`
	Incomplete bool   `json:"incomplete"`
}

// budgetDisplay formats the local budget values that exist for the
// comparison's state. Absent values are null.
type budgetDisplay struct {
	Target    *string `json:"target"`
	Net       *string `json:"net"`
	Percent   *string `json:"percent"`
	Remaining *string `json:"remaining"`
	Excess    *string `json:"excess"`
}

// reportDisplay holds every formatted value of a report. The monthly totals
// are at the top level.
type reportDisplay struct {
	valuesDisplay
	Categories   categoriesDisplay   `json:"categories"`
	Forecast     forecastDisplay     `json:"forecast"`
	Budget       budgetDisplay       `json:"budget"`
	Days         []*seriesDay        `json:"days"`
	Repositories []repositoryDisplay `json:"repositories"`
	SKUs         []skuDisplay        `json:"skus"`
}

func newReportDisplay(r *usage.Report, b usage.Budget) reportDisplay {
	sum := r.Summary
	out := reportDisplay{
		valuesDisplay: newValuesDisplay(sum.Totals),
		Categories: categoriesDisplay{
			Runner:  newValuesDisplay(sum.Runner),
			Storage: newValuesDisplay(sum.Storage),
			Other:   newValuesDisplay(sum.Other),
		},
		Forecast:     newForecastDisplay(r),
		Budget:       newBudgetDisplay(b),
		Days:         newSeries(r.Days, func(i int) usage.Totals { return r.Days[i].Totals }),
		Repositories: make([]repositoryDisplay, 0, len(r.Repositories)),
		SKUs:         make([]skuDisplay, 0, len(r.SKUs)),
	}
	for i := range r.Repositories {
		repo := &r.Repositories[i]
		out.Repositories = append(out.Repositories, repositoryDisplay{
			valuesDisplay: newValuesDisplay(repo.Totals),
			Share:         newShareDisplay(repo.Totals, sum.Totals),
			Days:          newSeries(r.Days, func(i int) usage.Totals { return repo.Daily[i] }),
		})
	}
	for i, day := range out.Days {
		if day != nil {
			day.Daily.Breakdown = minuteBreakdown(r.Repositories, out.Repositories, i, false)
			day.Cumulative.Breakdown = minuteBreakdown(r.Repositories, out.Repositories, i, true)
		}
	}
	for i := range r.SKUs {
		s := &r.SKUs[i]
		out.SKUs = append(out.SKUs, skuDisplay{
			valuesDisplay: newValuesDisplay(s.Totals),
			Quantity:      format(s.Quantity, i18n.Number),
		})
	}
	return out
}

// minuteBreakdown ranks known repository totals before formatting. Unattributed
// minutes and unknown amounts stay in Other, which is unknown if any are missing.
func minuteBreakdown(repos []usage.Repository, display []repositoryDisplay, day int, cumulative bool) []minuteRow {
	type entry struct {
		name  string
		point *pointDisplay
	}
	var ranked []entry
	var other usage.Measure
	for i, repo := range repos {
		d := display[i].Days[day]
		p := d.Daily
		if cumulative {
			p = d.Cumulative
		}
		if repo.Unattributed() || p.MinutesText == nil {
			other = addMeasure(other, usage.Measure{Value: p.Minutes, Unknown: p.MinutesText == nil})
		} else if !p.Minutes.IsZero() {
			ranked = append(ranked, entry{repo.Name, p})
		}
	}
	slices.SortFunc(ranked, func(a, b entry) int {
		return cmp.Or(b.point.Minutes.Cmp(a.point.Minutes), cmp.Compare(a.name, b.name))
	})
	var rows []minuteRow
	for i, e := range ranked {
		if i < 3 {
			rows = append(rows, minuteRow{e.name, e.point.MinutesText})
		} else {
			other.Value = other.Value.Add(e.point.Minutes)
		}
	}
	if other.Unknown || !other.Value.IsZero() {
		rows = append(rows, minuteRow{"", format(other, i18n.Number)})
	}
	return rows
}

func newValuesDisplay(t usage.Totals) valuesDisplay {
	return valuesDisplay{
		RunnerMinutes: format(t.Minutes, i18n.Number),
		GrossCost:     format(t.Gross, i18n.USD),
		Discounts:     format(t.Discount, i18n.USD),
		NetCost:       format(t.Net, i18n.USD),
	}
}

func newShareDisplay(part, total usage.Totals) shareDisplay {
	return shareDisplay{
		RunnerMinutes: share(part.Minutes, total.Minutes),
		NetCost:       share(part.Net, total.Net),
	}
}

// share formats part as a percentage of total, like the terminal UI.
func share(part, total usage.Measure) *string {
	if part.Unknown || total.Unknown {
		return nil
	}
	p, ok := usage.Share(part.Value, total.Value)
	if !ok {
		return nil
	}
	s := i18n.Percent(p)
	return &s
}

// newSeries returns the daily and running totals of a series, like the
// terminal UI's charts. Days that have not started are null. A running
// total stays unknown after the first unknown day.
func newSeries(days []usage.Day, totals func(i int) usage.Totals) []*seriesDay {
	out := make([]*seriesDay, len(days))
	var runMin, runNet usage.Measure
	for i := range days {
		if !days[i].Known() {
			continue
		}
		t := totals(i)
		runMin = addMeasure(runMin, t.Minutes)
		runNet = addMeasure(runNet, t.Net)
		out[i] = &seriesDay{
			Daily:      newPoint(t.Minutes, t.Net),
			Cumulative: newPoint(runMin, runNet),
		}
	}
	return out
}

func addMeasure(a, b usage.Measure) usage.Measure {
	return usage.Measure{Value: a.Value.Add(b.Value), Unknown: a.Unknown || b.Unknown}
}

func newPoint(minutes, net usage.Measure) *pointDisplay {
	return &pointDisplay{
		Minutes:     minutes.Value,
		Net:         net.Value,
		MinutesText: format(minutes, i18n.Number),
		NetText:     format(net, i18n.USD),
	}
}

func newForecastDisplay(r *usage.Report) forecastDisplay {
	out := forecastDisplay{State: "none", Date: r.Period.Start().AddDate(0, 0, r.Period.Days()-1).Format(time.DateOnly)}
	f := r.Forecast()
	switch {
	case f.Available:
		out.State = "available"
		out.Minutes = format(f.Minutes, i18n.Rounded)
		out.Incomplete = f.Incomplete
	case usage.PeriodOf(r.AsOf) == r.Period:
		out.State = "later"
	}
	return out
}

func newBudgetDisplay(b usage.Budget) budgetDisplay {
	var out budgetDisplay
	if b.State == usage.BudgetNone {
		return out
	}
	out.Target = str(i18n.USD(b.Target))
	if b.State == usage.BudgetUnknown {
		return out
	}
	out.Net = str(i18n.USD(b.Net))
	if b.HasPercent {
		out.Percent = str(i18n.Percent(b.Percent))
	}
	switch b.State {
	case usage.BudgetUnder, usage.BudgetAt:
		out.Remaining = str(i18n.USD(b.Remaining))
	case usage.BudgetOver:
		out.Excess = str(i18n.USD(b.Excess))
	}
	return out
}

func str(s string) *string { return &s }
