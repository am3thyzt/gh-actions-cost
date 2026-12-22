package web

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/tui"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)`)

// tuiScreens renders the terminal UI's four tabs for r.
func tuiScreens(t *testing.T, lang string, r *usage.Report, target *usage.Decimal) string {
	t.Helper()
	load := func(context.Context, usage.Period, bool) (tui.Data, error) {
		return tui.Data{Report: r, Target: target, FetchedAt: testNow}, nil
	}
	m, err := tui.New(context.Background(), tui.Config{Lang: lang, Period: r.Period, Now: func() time.Time { return testNow }, Load: load})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 60})
	for cmd := m.Init(); cmd != nil; {
		_, cmd = m.Update(cmd())
	}
	var out strings.Builder
	for tab := 0; tab < 4; tab++ {
		out.WriteString(ansi.ReplaceAllString(m.View().Content, ""))
		m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	}
	return out.String()
}

// The dashboard and the terminal UI show the same text for the same
// synthetic report in both languages: totals, the forecast, budget
// progress, repositories with their shares, and costs by category and SKU.
func TestDashboardMatchesTerminalUI(t *testing.T) {
	r := buildReport(t, june, testNow, []row{
		minutesRow(1, "demo-app", "120", "0.72", "0.72", "0"),
		minutesRow(2, "demo-app", "300.5", "1.803", "0", "1.803"),
		minutesRow(2, "sample-lib", "45", "0.27", "0", "0.27"),
		minutesRow(9, "sample-lib", "60", "0.36", "0", "0.36"),
		{day: 10, sku: "actions_storage", unit: "GigabyteHours", qty: "12.5", gross: "0.00375", disc: "0", net: "0.00375"},
		{day: 6, repo: "demo-app", sku: "actions_macos", unit: "Minutes", qty: "15", gross: "1.005", disc: "0", net: "1.005"},
	})
	target, err := usage.ParseDecimal("4")
	if err != nil {
		t.Fatal(err)
	}
	resp := display(t, r, &target)
	d := resp.Display

	for _, lang := range i18n.Langs() {
		t.Run(lang, func(t *testing.T) {
			cat, err := i18n.Load(lang)
			if err != nil {
				t.Fatal(err)
			}
			screen := tuiScreens(t, lang, r, &target)
			want := []string{
				text(d.RunnerMinutes), text(d.NetCost), text(d.GrossCost), text(d.Discounts),
				// The page builds these sentences from the same catalog.
				cat.T("forecast.value", "minutes", text(d.Forecast.Minutes), "date", cat.Date(time.Date(2026, time.June, 30, 0, 0, 0, 0, time.UTC))),
				cat.T("budget.under", "percent", text(d.Budget.Percent), "target", text(d.Budget.Target), "remaining", text(d.Budget.Remaining)),
				text(d.Categories.Runner.GrossCost), text(d.Categories.Runner.NetCost),
			}
			// Daily values, such as June 2 and the half-up June 6.
			for _, i := range []int{1, 5, 8} {
				want = append(want, text(d.Days[i].Daily.MinutesText), text(d.Days[i].Daily.NetText))
			}
			for i, repo := range resp.Report.Result.Repositories {
				rd := d.Repositories[i]
				name := cat.T("repo.unattributed")
				if repo.Name != nil {
					name = *repo.Name
				}
				want = append(want, name, text(rd.RunnerMinutes), text(rd.NetCost))
				if rd.Share.RunnerMinutes != nil {
					want = append(want, *rd.Share.RunnerMinutes)
				}
			}
			// The terminal UI shortens units and rounds storage quantities
			// to two decimal places, which these fit.
			short := map[string]string{"Minutes": cat.T("unit.minutes"), "GigabyteHours": "GBh"}
			for i, s := range resp.Report.Result.SKUs {
				unit, ok := short[s.Unit]
				if !ok {
					t.Fatalf("no short unit for %q", s.Unit)
				}
				want = append(want, s.SKU, text(d.SKUs[i].Quantity)+" "+unit, text(d.SKUs[i].GrossCost))
			}
			for _, w := range want {
				if w == "<nil>" || !strings.Contains(screen, w) {
					t.Errorf("the terminal UI does not show %q", w)
				}
			}
			if t.Failed() {
				t.Logf("terminal UI:\n%s", screen)
			}
		})
	}
	// Half-up rounding that floating point would get wrong: $1.005 → $1.01.
	if text(d.SKUs[1].NetCost) != "$1.01" {
		t.Errorf("macOS net = %s", text(d.SKUs[1].NetCost))
	}
}
