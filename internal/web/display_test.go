package web

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// row is a synthetic Actions usage row. Empty amounts are missing.
type row struct {
	day                    int
	repo, sku, unit        string
	qty, gross, disc, net  string
	missingNet, missingQty bool
}

func buildReport(t *testing.T, p usage.Period, now time.Time, rows []row, gaps ...usage.Gap) *usage.Report {
	t.Helper()
	src := &usage.Source{Gaps: gaps}
	for _, r := range rows {
		it := usage.Item{
			Date:           p.Start().AddDate(0, 0, r.day-1).Format(time.DateOnly),
			Product:        "actions",
			SKU:            r.sku,
			UnitType:       r.unit,
			RepositoryName: r.repo,
			GrossAmount:    dec(t, r.gross),
			DiscountAmount: dec(t, r.disc),
		}
		if !r.missingQty {
			it.Quantity = dec(t, r.qty)
		}
		if !r.missingNet {
			it.NetAmount = dec(t, r.net)
		}
		src.Items = append(src.Items, it)
	}
	r, err := usage.Build(p, now, src)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func minutesRow(day int, repo, qty, gross, disc, net string) row {
	return row{day: day, repo: repo, sku: "actions_linux", unit: "Minutes", qty: qty, gross: gross, disc: disc, net: net}
}

func text(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func display(t *testing.T, r *usage.Report, target *usage.Decimal) reportResponse {
	t.Helper()
	resp, err := newReportResponse(Data{Report: r, Target: target, FetchedAt: testNow})
	if err != nil {
		t.Fatal(err)
	}
	// The page reads the JSON form, so check that it survives encoding.
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var back reportResponse
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	return back
}

// Amounts that floating point rounds the wrong way are formatted exactly,
// half up, like the terminal UI.
func TestDisplayRoundsLikeTheTerminal(t *testing.T) {
	r := buildReport(t, june, testNow, []row{
		minutesRow(1, "alpha", "0.1", "1.005", "0", "1.005"),
		minutesRow(2, "alpha", "0.2", "2.675", "1.115", "1.56"),
		minutesRow(2, "beta", "1234", "0.125", "0", "0.125"),
	})
	d := display(t, r, nil).Display

	if text(d.RunnerMinutes) != "1,234.3" || text(d.GrossCost) != "$3.81" || text(d.Discounts) != "$1.12" || text(d.NetCost) != "$2.69" {
		t.Errorf("month = %s %s %s %s", text(d.RunnerMinutes), text(d.GrossCost), text(d.Discounts), text(d.NetCost))
	}
	day1, day2 := d.Days[0], d.Days[1]
	if text(day1.Daily.NetText) != "$1.01" || text(day1.Daily.MinutesText) != "0.1" {
		t.Errorf("day 1 = %s %s", text(day1.Daily.NetText), text(day1.Daily.MinutesText))
	}
	// 0.1 + 0.2 is 0.30000000000000004 in floating point.
	if text(day2.Cumulative.MinutesText) != "1,234.3" || text(day2.Cumulative.NetText) != "$2.69" {
		t.Errorf("day 2 cumulative = %s %s", text(day2.Cumulative.MinutesText), text(day2.Cumulative.NetText))
	}
	if day2.Cumulative.Net.String() != "2.69" || day2.Daily.Minutes.String() != "1234.2" {
		t.Errorf("unrounded values = %s %s", day2.Cumulative.Net, day2.Daily.Minutes)
	}
	alpha := d.Repositories[0]
	if text(alpha.GrossCost) != "$3.68" || text(alpha.NetCost) != "$2.57" {
		t.Errorf("alpha = %s %s", text(alpha.GrossCost), text(alpha.NetCost))
	}
	if text(alpha.Days[1].Cumulative.NetText) != "$2.57" {
		t.Errorf("alpha day 2 cumulative = %s", text(alpha.Days[1].Cumulative.NetText))
	}
}

func TestDisplaySeries(t *testing.T) {
	// Day 3 has a row with a missing net amount; today is June 10.
	r := buildReport(t, june, testNow, []row{
		minutesRow(1, "alpha", "10", "0.08", "0.08", "0"),
		{day: 3, repo: "alpha", sku: "actions_linux", unit: "Minutes", qty: "5", gross: "0.04", disc: "0", missingNet: true},
		minutesRow(10, "alpha", "2", "0.016", "0", "0.016"),
	})
	resp := display(t, r, nil)
	days := resp.Display.Days
	if len(days) != 30 {
		t.Fatalf("days = %d", len(days))
	}
	// An empty day is a known zero, drawn but not measured.
	if days[1].Daily == nil || days[1].Daily.Minutes.String() != "0" || text(days[1].Cumulative.MinutesText) != "10" {
		t.Errorf("empty day = %+v", days[1])
	}
	// An unknown amount is shown as unknown, and the running total stays
	// unknown afterwards. Known contributions are still drawn.
	if days[2].Daily.NetText != nil || text(days[2].Daily.MinutesText) != "5" {
		t.Errorf("unknown day = %+v", days[2].Daily)
	}
	if days[9].Cumulative.NetText != nil || days[9].Cumulative.Net.String() != "0.016" || text(days[9].Cumulative.MinutesText) != "17" {
		t.Errorf("today cumulative = %+v", days[9].Cumulative)
	}
	// Today is provisional and included; later days are blank, not zero.
	if resp.Report.Result.Daily[9].Status != "provisional" || days[9].Daily == nil {
		t.Errorf("today = %s %+v", resp.Report.Result.Daily[9].Status, days[9])
	}
	for i := 10; i < 30; i++ {
		if days[i] != nil || resp.Display.Repositories[0].Days[i] != nil {
			t.Fatalf("future day %d = %+v", i+1, days[i])
		}
	}
}

func TestDisplaySharesAndRepositories(t *testing.T) {
	r := buildReport(t, june, testNow, []row{
		minutesRow(1, "alpha", "30", "0.24", "0.24", "0"),
		minutesRow(1, "beta", "10", "0.08", "0.08", "0"),
		{day: 1, sku: "actions_storage", unit: "GigabyteHours", qty: "0.5", gross: "0.0001", disc: "0", net: "0.0001"},
	})
	resp := display(t, r, nil)
	repos := resp.Display.Repositories
	if len(repos) != 3 || resp.Report.Result.Repositories[2].Name != nil {
		t.Fatalf("repositories = %+v", resp.Report.Result.Repositories)
	}
	if text(repos[0].Share.RunnerMinutes) != "75%" || text(repos[1].Share.RunnerMinutes) != "25%" || text(repos[2].Share.RunnerMinutes) != "0%" {
		t.Errorf("minute shares = %s %s %s", text(repos[0].Share.RunnerMinutes), text(repos[1].Share.RunnerMinutes), text(repos[2].Share.RunnerMinutes))
	}
	if text(repos[2].Share.NetCost) != "100%" || text(repos[0].Share.NetCost) != "0%" {
		t.Errorf("net shares = %s %s", text(repos[0].Share.NetCost), text(repos[2].Share.NetCost))
	}
	day := resp.DayRepositories[0].Repositories
	if len(day) != 3 || text(day[0].Display.RunnerMinutes) != "30" || text(day[0].Share.RunnerMinutes) != "75%" || text(day[2].Display.NetCost) != "$0.00" {
		t.Errorf("day repositories = %+v", day)
	}

	// With a zero total, shares are hidden rather than shown as 0%.
	free := buildReport(t, june, testNow, []row{minutesRow(1, "alpha", "30", "0.24", "0.24", "0")})
	resp = display(t, free, nil)
	if resp.Display.Repositories[0].Share.NetCost != nil || resp.DayRepositories[0].Repositories[0].Share.NetCost != nil {
		t.Errorf("share of a zero total is shown")
	}
	if text(resp.Display.Repositories[0].Share.RunnerMinutes) != "100%" {
		t.Errorf("minute share = %s", text(resp.Display.Repositories[0].Share.RunnerMinutes))
	}
}

func TestDisplayCostsBreakdown(t *testing.T) {
	r := buildReport(t, june, testNow, []row{
		minutesRow(1, "alpha", "1500.5", "12.004", "12.004", "0"),
		{day: 1, repo: "alpha", sku: "actions_storage", unit: "GigabyteHours", qty: "12.25", gross: "0.003675", disc: "0", net: "0.003675"},
	})
	d := display(t, r, nil).Display
	if text(d.Categories.Runner.GrossCost) != "$12.00" || text(d.Categories.Storage.NetCost) != "$0.00" || text(d.Categories.Runner.RunnerMinutes) != "1,500.5" {
		t.Errorf("categories = %+v", d.Categories)
	}
	if len(d.SKUs) != 2 || text(d.SKUs[0].Quantity) != "1,500.5" || text(d.SKUs[1].Quantity) != "12.25" || text(d.SKUs[1].GrossCost) != "$0.00" {
		t.Errorf("skus = %+v", d.SKUs)
	}
	// Storage quantities are never added to runner minutes.
	if text(d.RunnerMinutes) != "1,500.5" {
		t.Errorf("minutes = %s", text(d.RunnerMinutes))
	}
}

func TestDisplayBudget(t *testing.T) {
	rows := []row{minutesRow(1, "alpha", "100", "1.005", "0", "1.005")}
	cases := []struct {
		target                               string
		missingNet                           bool
		tgt, net, percent, remaining, excess string
	}{
		{target: "", tgt: "<nil>", net: "<nil>", percent: "<nil>", remaining: "<nil>", excess: "<nil>"},
		{target: "4", tgt: "$4.00", net: "$1.01", percent: "25.1%", remaining: "$3.00", excess: "<nil>"},
		{target: "1.005", tgt: "$1.01", net: "$1.01", percent: "100%", remaining: "$0.00", excess: "<nil>"},
		{target: "0.5", tgt: "$0.50", net: "$1.01", percent: "201%", remaining: "<nil>", excess: "$0.51"},
		{target: "0", tgt: "$0.00", net: "$1.01", percent: "<nil>", remaining: "<nil>", excess: "$1.01"},
		{target: "5", missingNet: true, tgt: "$5.00", net: "<nil>", percent: "<nil>", remaining: "<nil>", excess: "<nil>"},
	}
	for _, c := range cases {
		rs := rows
		if c.missingNet {
			rs = []row{{day: 1, repo: "alpha", sku: "actions_linux", unit: "Minutes", qty: "100", gross: "1", disc: "0", missingNet: true}}
		}
		var target *usage.Decimal
		if c.target != "" {
			d, err := usage.ParseDecimal(c.target)
			if err != nil {
				t.Fatal(err)
			}
			target = &d
		}
		b := display(t, buildReport(t, june, testNow, rs), target).Display.Budget
		got := []string{text(b.Target), text(b.Net), text(b.Percent), text(b.Remaining), text(b.Excess)}
		want := []string{c.tgt, c.net, c.percent, c.remaining, c.excess}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("target %q: budget = %v, want %v", c.target, got, want)
				break
			}
		}
	}
}

func TestDisplayForecast(t *testing.T) {
	rows := []row{minutesRow(1, "alpha", "10", "0", "0", "0"), minutesRow(2, "alpha", "20.4", "0", "0", "0")}
	cases := []struct {
		now     time.Time
		state   string
		minutes string
	}{
		// 30.4 so far, 30.4 / 9 completed days × 20 remaining days.
		{now: testNow, state: "available", minutes: "98"},
		{now: time.Date(2026, time.June, 1, 8, 0, 0, 0, time.UTC), state: "later", minutes: "<nil>"},
		{now: time.Date(2026, time.July, 3, 0, 0, 0, 0, time.UTC), state: "none", minutes: "<nil>"},
	}
	for _, c := range cases {
		f := display(t, buildReport(t, june, c.now, rows), nil).Display.Forecast
		if f.State != c.state || text(f.Minutes) != c.minutes || f.Date != "2026-06-30" {
			t.Errorf("now %s: forecast = %+v (%s)", c.now, f, text(f.Minutes))
		}
	}
}

func TestMinuteBreakdown(t *testing.T) {
	missing := minutesRow(3, "alpha", "", "0", "0", "0")
	missing.missingQty = true
	r := buildReport(t, june, testNow, []row{
		minutesRow(1, "delta", "1", "0", "0", "0"),
		minutesRow(1, "alpha", "10", "0", "0", "0"),
		minutesRow(1, "gamma", "0.1", "0", "0", "0"),
		minutesRow(1, "beta", "1", "0", "0", "0"),
		minutesRow(1, "epsilon", "0.2", "0", "0", "0"),
		minutesRow(2, "gamma", "12", "0", "0", "0"),
		minutesRow(2, "", "3", "0", "0", "0"),
		missing,
	})
	days := display(t, r, nil).Display.Days
	check := func(p *pointDisplay, want ...string) {
		t.Helper()
		if len(p.Breakdown) != len(want) {
			t.Fatalf("got %d rows, want %v", len(p.Breakdown), want)
		}
		for i, item := range p.Breakdown {
			if got := item.Name + "=" + text(item.Minutes); got != want[i] {
				t.Errorf("row %d = %q, want %q", i, got, want[i])
			}
		}
	}
	check(days[0].Daily, "alpha=10", "beta=1", "delta=1", "=0.3")
	check(days[1].Daily, "gamma=12", "=3")
	check(days[1].Cumulative, "gamma=12.1", "alpha=10", "beta=1", "=4.2")
	check(days[2].Daily, "=<nil>")
	check(days[3].Daily)
}
