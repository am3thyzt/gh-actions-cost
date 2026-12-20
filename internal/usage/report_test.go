package usage

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"
)

// All repositories, SKUs and amounts below are fictional.

func known(t *testing.T, s string) NullDecimal {
	t.Helper()
	return NullDecimal{Decimal: dec(t, s), Valid: true}
}

// row builds an Actions report row with known values.
func row(t *testing.T, date, repo, sku, unit, qty, gross, discount, net string) Item {
	t.Helper()
	return Item{
		Date:           date,
		Product:        "Actions",
		SKU:            sku,
		UnitType:       unit,
		Quantity:       known(t, qty),
		GrossAmount:    known(t, gross),
		DiscountAmount: known(t, discount),
		NetAmount:      known(t, net),
		RepositoryName: repo,
	}
}

func mustBuild(t *testing.T, p Period, now time.Time, src *Source) *Report {
	t.Helper()
	r, err := Build(p, now, src)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return r
}

func checkDec(t *testing.T, name string, got Decimal, want string) {
	t.Helper()
	if got.Cmp(dec(t, want)) != 0 {
		t.Errorf("%s = %s, want %s", name, got, want)
	}
}

// afterJune is an instant after June 2026, so June is a closed month.
var afterJune = time.Date(2026, time.August, 15, 12, 0, 0, 0, time.UTC)

func closedMonthSource(t *testing.T) *Source {
	return &Source{Items: []Item{
		// A fully discounted public run alongside paid private usage.
		row(t, "2026-06-01", "public-demo", "Actions Linux", "Minutes", "120", "0.72", "0.72", "0"),
		row(t, "2026-06-01T00:00:00Z", "private-tool", "Actions Linux", "Minutes", "30", "0.18", "0", "0.18"),
		row(t, "2026-06-02T00:00:00Z", "private-tool", "Actions macOS", "Minutes", "10", "0.62", "0", "0.62"),
		// Fractional storage must not count as minutes.
		row(t, "2026-06-02", "private-tool", "Actions Storage", "GigabyteHours", "0.0335", "0.000083", "0", "0.000083"),
		// Unattributed usage stays in totals.
		row(t, "2026-06-03", "", "Actions Linux", "Minutes", "5", "0.03", "0", "0.03"),
		// Returned fields are summed independently even if they disagree.
		row(t, "2026-06-03", "example-org/site", "Actions Linux", "Minutes", "7", "0.10", "0.03", "0.08"),
		{Date: "2026-06-03", Product: "Copilot", SKU: "Fictional seat", UnitType: "Units",
			Quantity: known(t, "1"), GrossAmount: known(t, "10"), DiscountAmount: known(t, "0"), NetAmount: known(t, "10")},
	}}
}

func TestBuildClosedMonth(t *testing.T) {
	r := mustBuild(t, june, afterJune, closedMonthSource(t))

	if r.Status != StatusComplete || len(r.Warnings) != 0 {
		t.Errorf("Status = %s, Warnings = %+v", r.Status, r.Warnings)
	}
	if r.IgnoredRows != 1 {
		t.Errorf("IgnoredRows = %d, want 1", r.IgnoredRows)
	}
	s := r.Summary
	checkDec(t, "minutes", s.Minutes.Value, "172")
	checkDec(t, "gross", s.Gross.Value, "1.650083")
	checkDec(t, "discount", s.Discount.Value, "0.75")
	checkDec(t, "net", s.Net.Value, "0.910083")
	if s.Rows != 6 || s.Incomplete || s.Net.Unknown || s.Minutes.Unknown {
		t.Errorf("summary flags: %+v", s.Totals)
	}
	checkDec(t, "runner net", s.Runner.Net.Value, "0.91")
	checkDec(t, "storage net", s.Storage.Net.Value, "0.000083")
	checkDec(t, "storage minutes", s.Storage.Minutes.Value, "0")
	if s.Other.Rows != 0 {
		t.Errorf("other rows = %d", s.Other.Rows)
	}

	if len(r.Days) != 30 {
		t.Fatalf("len(Days) = %d", len(r.Days))
	}
	for i, d := range r.Days {
		if d.Status != DayClosed {
			t.Errorf("day %d status %s", i+1, d.Status)
		}
		if want := june.Start().AddDate(0, 0, i); !d.Date.Equal(want) {
			t.Errorf("day %d date %v", i+1, d.Date)
		}
	}
	if r.Days[0].Rows != 2 || r.Days[0].Empty() {
		t.Errorf("day 1: %+v", r.Days[0].Totals)
	}
	if !r.Days[3].Empty() || !r.Days[3].Known() {
		t.Errorf("day 4 should be an empty known day")
	}

	// Repositories: names as returned, unattributed last.
	var names []string
	for _, repo := range r.Repositories {
		names = append(names, repo.Name)
	}
	if want := []string{"example-org/site", "private-tool", "public-demo", ""}; !slices.Equal(names, want) {
		t.Errorf("repositories = %q, want %q", names, want)
	}
	last := r.Repositories[len(r.Repositories)-1]
	if !last.Unattributed() {
		t.Error("last repository is not unattributed")
	}
	checkDec(t, "unattributed minutes", last.Minutes.Value, "5")
	private := r.Repositories[1]
	checkDec(t, "private-tool minutes", private.Minutes.Value, "40")
	checkDec(t, "private-tool net", private.Net.Value, "0.800083")
	checkDec(t, "private-tool day 2 net", private.Daily[1].Net.Value, "0.620083")
	if len(private.Daily) != 30 {
		t.Errorf("len(Daily) = %d", len(private.Daily))
	}

	// SKUs keep labels and units separate.
	var skuNames []string
	for _, s := range r.SKUs {
		skuNames = append(skuNames, s.SKU+"/"+s.Unit)
	}
	if want := []string{"Actions Linux/Minutes", "Actions Storage/GigabyteHours", "Actions macOS/Minutes"}; !slices.Equal(skuNames, want) {
		t.Errorf("SKUs = %q, want %q", skuNames, want)
	}
	storage := r.SKUs[1]
	if storage.Category != CategoryStorage {
		t.Errorf("storage category = %s", storage.Category)
	}
	checkDec(t, "storage quantity", storage.Quantity.Value, "0.0335")
	checkDec(t, "storage SKU minutes", storage.Minutes.Value, "0")
	checkDec(t, "linux quantity", r.SKUs[0].Quantity.Value, "162")

	// Day drill-down lists repositories for that date.
	d3 := r.Days[2]
	if len(d3.Repositories) != 2 || d3.Repositories[0].Name != "example-org/site" || !d3.Repositories[1].Unattributed() {
		t.Errorf("day 3 repositories = %+v", d3.Repositories)
	}

	reconcile(t, r)
}

// reconcile checks that every breakdown sums to the monthly summary.
func reconcile(t *testing.T, r *Report) {
	t.Helper()
	var days, repos, skus, groups, categories, repoDaily Totals
	for _, d := range r.Days {
		days.merge(d.Totals)
		var dr Totals
		for _, rt := range d.Repositories {
			dr.merge(rt.Totals)
		}
		sameTotals(t, "day "+d.Date.Format(time.DateOnly)+" repositories", dr, d.Totals)
	}
	for _, repo := range r.Repositories {
		repos.merge(repo.Totals)
		var daily Totals
		for _, d := range repo.Daily {
			daily.merge(d)
		}
		sameTotals(t, "repository "+repo.Name+" daily", daily, repo.Totals)
		repoDaily.merge(daily)
	}
	for _, s := range r.SKUs {
		skus.merge(s.Totals)
	}
	for _, g := range r.Groups {
		groups.merge(g.Totals)
	}
	categories.merge(r.Summary.Runner)
	categories.merge(r.Summary.Storage)
	categories.merge(r.Summary.Other)
	for name, got := range map[string]Totals{
		"days": days, "repositories": repos, "repository daily": repoDaily,
		"SKUs": skus, "groups": groups, "categories": categories,
	} {
		sameTotals(t, name, got, r.Summary.Totals)
	}
}

func sameTotals(t *testing.T, name string, got, want Totals) {
	t.Helper()
	if got.Minutes.Value.Cmp(want.Minutes.Value) != 0 ||
		got.Gross.Value.Cmp(want.Gross.Value) != 0 ||
		got.Discount.Value.Cmp(want.Discount.Value) != 0 ||
		got.Net.Value.Cmp(want.Net.Value) != 0 ||
		got.Rows != want.Rows {
		t.Errorf("%s do not reconcile: minutes %s/%s gross %s/%s discount %s/%s net %s/%s rows %d/%d",
			name, got.Minutes.Value, want.Minutes.Value, got.Gross.Value, want.Gross.Value,
			got.Discount.Value, want.Discount.Value, got.Net.Value, want.Net.Value, got.Rows, want.Rows)
	}
}

func TestBuildFromJSON(t *testing.T) {
	// Field names follow the REST response. Absent and null numbers stay unknown.
	const body = `{"usageItems": [
		{"date": "2026-06-04T00:00:00Z", "product": "actions", "sku": "actions_linux", "quantity": 12,
		 "unitType": "minutes", "pricePerUnit": 0.006, "grossAmount": 0.072, "discountAmount": 0.072,
		 "netAmount": 0, "repositoryName": "demo-app"},
		{"date": "2026-06-04", "product": "Actions", "sku": "actions_storage", "quantity": 1.75,
		 "unitType": "gigabyte-hours", "grossAmount": 0.0004, "discountAmount": 0, "netAmount": null}
	]}`
	var resp struct {
		UsageItems []Item `json:"usageItems"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	r := mustBuild(t, june, afterJune, &Source{Items: resp.UsageItems})
	checkDec(t, "minutes", r.Summary.Minutes.Value, "12")
	checkDec(t, "gross", r.Summary.Gross.Value, "0.0724")
	if !r.Summary.Net.Unknown || r.Summary.Gross.Unknown || r.Summary.Minutes.Unknown {
		t.Errorf("unknown flags: %+v", r.Summary.Totals)
	}
	if !r.Summary.Storage.Net.Unknown || r.Summary.Runner.Net.Unknown {
		t.Error("unknown net should only mark storage")
	}
	if len(r.Repositories) != 2 || !r.Repositories[1].Unattributed() {
		t.Errorf("missing repositoryName should be unattributed: %+v", r.Repositories)
	}
	if len(r.Warnings) != 1 || r.Warnings[0].Code != WarningUnknownValue || r.Warnings[0].Rows != 1 {
		t.Errorf("warnings = %+v", r.Warnings)
	}
	if r.Status != StatusComplete {
		t.Errorf("unknown values alone should not make the report partial")
	}
}

func TestBuildExplicitZeroAndEmptyDay(t *testing.T) {
	src := &Source{Items: []Item{
		row(t, "2026-06-05", "demo-app", "Actions Linux", "Minutes", "0", "0", "0", "0"),
	}}
	r := mustBuild(t, june, afterJune, src)
	d5, d6 := r.Days[4], r.Days[5]
	if d5.Empty() || d5.Rows != 1 || !d5.Minutes.Value.IsZero() {
		t.Errorf("day 5 should be an explicit zero: %+v", d5.Totals)
	}
	if !d6.Empty() || d6.Rows != 0 {
		t.Errorf("day 6 should be empty: %+v", d6.Totals)
	}
}

func TestBuildFailedAndEmptyReads(t *testing.T) {
	if _, err := Build(june, afterJune, nil); !errors.Is(err, ErrUnavailable) {
		t.Errorf("nil source: err = %v, want ErrUnavailable", err)
	}
	// A successful read without rows is a real zero month.
	r := mustBuild(t, june, afterJune, &Source{})
	if r.Status != StatusComplete || r.Summary.Rows != 0 || !r.Summary.Net.Value.IsZero() {
		t.Errorf("empty month: %+v", r.Summary)
	}
	for _, d := range r.Days {
		if !d.Empty() {
			t.Fatalf("day %s not empty", d.Date)
		}
	}
	if len(r.Repositories) != 0 || len(r.SKUs) != 0 {
		t.Error("empty month has breakdowns")
	}
}

func TestBuildRejectsInvalidPeriods(t *testing.T) {
	if _, err := Build(Period{2026, time.September}, afterJune, &Source{}); !errors.Is(err, ErrFuturePeriod) {
		t.Errorf("future month: err = %v", err)
	}
	if _, err := Build(Period{2027, time.January}, afterJune, &Source{}); !errors.Is(err, ErrFuturePeriod) {
		t.Errorf("future year: err = %v", err)
	}
	if _, err := Build(Period{2026, 13}, afterJune, &Source{}); err == nil {
		t.Error("month 13 accepted")
	}
	if _, err := Build(Period{2026, 0}, afterJune, &Source{}); err == nil {
		t.Error("month 0 accepted")
	}
}

func TestBuildPartialReport(t *testing.T) {
	now := time.Date(2026, time.June, 10, 9, 0, 0, 0, time.UTC)
	items := []Item{
		row(t, "2026-06-02", "demo-app", "Actions Linux", "Minutes", "10", "0.06", "0", "0.06"),
	}

	t.Run("unknown days", func(t *testing.T) {
		r := mustBuild(t, june, now, &Source{Items: items, Gaps: []Gap{{Code: "page_failed"}, {Code: "page_failed"}}})
		if r.Status != StatusPartial || !r.Summary.Incomplete {
			t.Errorf("status = %s incomplete = %v", r.Status, r.Summary.Incomplete)
		}
		if len(r.Warnings) != 1 || r.Warnings[0].Code != WarningPartialReport || !slices.Equal(r.Warnings[0].Gaps, []string{"page_failed"}) {
			t.Errorf("warnings = %+v", r.Warnings)
		}
		for i, d := range r.Days {
			if want := d.Known(); d.Incomplete != want {
				t.Errorf("day %d incomplete = %v, want %v", i+1, d.Incomplete, want)
			}
		}
		// Missing contributions count as zero.
		checkDec(t, "minutes", r.Summary.Minutes.Value, "10")
		if !r.Repositories[0].Incomplete || !r.SKUs[0].Incomplete {
			t.Error("breakdowns should be incomplete")
		}
	})

	t.Run("one day", func(t *testing.T) {
		gapDay := time.Date(2026, time.June, 4, 0, 0, 0, 0, time.UTC)
		r := mustBuild(t, june, now, &Source{Items: items, Gaps: []Gap{{Date: gapDay, Code: "day_failed"}}})
		for i, d := range r.Days {
			if want := i == 3; d.Incomplete != want {
				t.Errorf("day %d incomplete = %v, want %v", i+1, d.Incomplete, want)
			}
		}
		if !r.Summary.Incomplete || r.Status != StatusPartial {
			t.Error("summary should be incomplete")
		}
		if !r.Repositories[0].Daily[3].Incomplete || r.Repositories[0].Daily[1].Incomplete {
			t.Error("repository daily flags should follow the gap day")
		}
	})

	t.Run("invalid dates", func(t *testing.T) {
		bad := row(t, "June 3", "demo-app", "Actions Linux", "Minutes", "99", "1", "0", "1")
		r := mustBuild(t, june, now, &Source{Items: append(slices.Clone(items), bad)})
		if r.Status != StatusPartial || len(r.Warnings) != 1 || r.Warnings[0].Code != WarningInvalidDate || r.Warnings[0].Rows != 1 {
			t.Errorf("status = %s warnings = %+v", r.Status, r.Warnings)
		}
		checkDec(t, "minutes", r.Summary.Minutes.Value, "10")
	})
}

func TestBuildOutOfPeriodRows(t *testing.T) {
	src := &Source{Items: []Item{
		row(t, "2026-05-31", "demo-app", "Actions Linux", "Minutes", "3", "0.018", "0", "0.018"),
		row(t, "2026-06-30T23:30:00-02:00", "demo-app", "Actions Linux", "Minutes", "4", "0.024", "0", "0.024"),
		row(t, "2026-06-30T23:30:00Z", "demo-app", "Actions Linux", "Minutes", "5", "0.03", "0", "0.03"),
	}}
	r := mustBuild(t, june, afterJune, src)
	checkDec(t, "minutes", r.Summary.Minutes.Value, "5")
	if r.Status != StatusComplete || len(r.Warnings) != 1 || r.Warnings[0].Code != WarningOutOfPeriod || r.Warnings[0].Rows != 2 {
		t.Errorf("status = %s warnings = %+v", r.Status, r.Warnings)
	}
	if r.Days[29].Rows != 1 {
		t.Errorf("day 30 rows = %d", r.Days[29].Rows)
	}
}

func dailyMinutes(t *testing.T, minutes map[int]string) *Source {
	src := &Source{}
	for day, m := range minutes {
		src.Items = append(src.Items, row(t, june.Start().AddDate(0, 0, day-1).Format(time.DateOnly),
			"demo-app", "Actions Linux", "Minutes", m, "0", "0", "0"))
	}
	return src
}

func TestBuildCurrentMonthDays(t *testing.T) {
	// Days 1–9 are complete (day 3 has no rows), day 10 is provisional.
	src := dailyMinutes(t, map[int]string{1: "10", 2: "20", 4: "15", 5: "5", 6: "10", 7: "10", 8: "10", 9: "10", 10: "50"})
	now := time.Date(2026, time.June, 10, 15, 0, 0, 0, time.UTC)
	r := mustBuild(t, june, now, src)

	for i, d := range r.Days {
		want := DayClosed
		switch {
		case i == 9:
			want = DayProvisional
		case i > 9:
			want = DayFuture
		}
		if d.Status != want {
			t.Errorf("day %d status = %s, want %s", i+1, d.Status, want)
		}
		if d.Status == DayFuture && (d.Known() || d.Empty()) {
			t.Errorf("future day %d must be blank, not zero", i+1)
		}
	}
	if !r.Days[2].Empty() {
		t.Error("day 3 should be empty")
	}
	// Provisional today is included in totals.
	checkDec(t, "minutes", r.Summary.Minutes.Value, "140")
}

func TestCategoryOf(t *testing.T) {
	for unit, want := range map[string]Category{
		"Minutes": CategoryRunner, "minutes": CategoryRunner, "minute": CategoryRunner,
		"GigabyteHours": CategoryStorage, "gigabyte-hours": CategoryStorage,
		"Requests": CategoryOther, "": CategoryOther,
	} {
		if got := categoryOf(unit); got != want {
			t.Errorf("categoryOf(%q) = %s, want %s", unit, got, want)
		}
	}
}

func TestShare(t *testing.T) {
	if _, ok := Share(NewDecimal(1), Decimal{}); ok {
		t.Error("share of zero total should be hidden")
	}
	s, ok := Share(dec(t, "1.5"), NewDecimal(6))
	if !ok {
		t.Fatal("share not ok")
	}
	checkDec(t, "share", s, "25")
}
