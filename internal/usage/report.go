package usage

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Item is one row of the personal monthly billing usage report. Field names
// follow the GitHub REST response so a client can decode rows directly.
// Missing or null numbers stay unknown.
type Item struct {
	Date           string      `json:"date"`
	Product        string      `json:"product"`
	SKU            string      `json:"sku"`
	Quantity       NullDecimal `json:"quantity"`
	UnitType       string      `json:"unitType"`
	PricePerUnit   NullDecimal `json:"pricePerUnit"`
	GrossAmount    NullDecimal `json:"grossAmount"`
	DiscountAmount NullDecimal `json:"discountAmount"`
	NetAmount      NullDecimal `json:"netAmount"`
	RepositoryName string      `json:"repositoryName"`
}

// Source holds the rows of one successfully fetched monthly report.
type Source struct {
	Items []Item
	// Gaps lists known failures that may have left rows out of the report,
	// for example a page that could not be read. A non-empty list makes the
	// report partial.
	Gaps []Gap
}

// Gap describes a known failure that may have omitted rows.
type Gap struct {
	// Date limits the gap to one UTC day. The zero value means that any day
	// may be affected.
	Date time.Time
	// Code is a stable, language-independent reason such as "page_failed".
	Code string
}

// ErrUnavailable is returned by Build when no report was fetched. A failed
// read must never be shown as an empty month.
var ErrUnavailable = errors.New("usage: monthly report unavailable")

// ErrFuturePeriod is returned by Build for a month that has not started.
var ErrFuturePeriod = errors.New("usage: period is in the future")

// Status tells whether every requested row was read.
type Status string

const (
	// StatusComplete means the report was read without known failures.
	StatusComplete Status = "complete"
	// StatusPartial means some rows may be missing. Affected totals count
	// the missing contributions as zero and may be understated.
	StatusPartial Status = "partial"
)

// WarningCode is a stable, language-independent warning identifier.
type WarningCode string

const (
	// WarningPartialReport reports a known failure that may have left rows
	// out. Usage and budget consumption may be understated.
	WarningPartialReport WarningCode = "partial_report"
	// WarningUnknownValue reports rows with a missing quantity or amount,
	// counted as zero in totals.
	WarningUnknownValue WarningCode = "unknown_value"
	// WarningInvalidDate reports rows whose date could not be parsed. They
	// are left out of all totals, which may be understated.
	WarningInvalidDate WarningCode = "invalid_date"
	// WarningOutOfPeriod reports rows dated outside the selected month.
	// They are left out of the report.
	WarningOutOfPeriod WarningCode = "out_of_period"
)

// Warning describes a condition that affects how totals can be read.
type Warning struct {
	Code WarningCode
	// Rows counts the affected source rows. It is zero for gaps.
	Rows int
	// Gaps lists the codes of known failures for WarningPartialReport.
	Gaps []string
}

// Category separates runner usage from storage in cost breakdowns.
type Category string

const (
	// CategoryRunner covers rows metered in minutes.
	CategoryRunner Category = "runner"
	// CategoryStorage covers rows metered in byte-based units such as
	// gigabyte-hours.
	CategoryStorage Category = "storage"
	// CategoryOther covers any other Actions unit.
	CategoryOther Category = "other"
)

// Measure is a sum of source values. Missing source values contribute zero
// and set Unknown, so the sum is known to be incomplete.
type Measure struct {
	Value   Decimal
	Unknown bool
}

func (m *Measure) add(v NullDecimal) {
	if !v.Valid {
		m.Unknown = true
		return
	}
	m.Value = m.Value.Add(v.Decimal)
}

func (m *Measure) merge(o Measure) {
	m.Value = m.Value.Add(o.Value)
	m.Unknown = m.Unknown || o.Unknown
}

// Totals sums Actions usage for one scope. Minutes count only rows metered in
// minutes. Gross, Discount and Net are USD sums of the returned fields for
// every Actions row, including storage. Each field is summed on its own and
// never derived from the others.
//
// Discount can include independently free usage, so it does not measure the
// shared allowance or credits consumed. Net is metered usage cost, not a
// final charge.
type Totals struct {
	Minutes  Measure
	Gross    Measure
	Discount Measure
	Net      Measure
	// Rows counts the source rows in this scope. A known scope with no
	// rows is empty rather than an explicit zero.
	Rows int
	// Incomplete reports that a known failure may have omitted
	// contributions, so the totals may be understated.
	Incomplete bool
}

func (t *Totals) add(it *Item, minutes bool) {
	t.Rows++
	if minutes {
		t.Minutes.add(it.Quantity)
	}
	t.Gross.add(it.GrossAmount)
	t.Discount.add(it.DiscountAmount)
	t.Net.add(it.NetAmount)
}

func (t *Totals) merge(o Totals) {
	t.Minutes.merge(o.Minutes)
	t.Gross.merge(o.Gross)
	t.Discount.merge(o.Discount)
	t.Net.merge(o.Net)
	t.Rows += o.Rows
	t.Incomplete = t.Incomplete || o.Incomplete
}

// DayStatus tells how final a day's values are.
type DayStatus string

const (
	// DayClosed is a completed UTC day.
	DayClosed DayStatus = "closed"
	// DayProvisional is the current UTC day. Its values can still grow.
	DayProvisional DayStatus = "provisional"
	// DayFuture has not started. Its values are unavailable, not zero.
	DayFuture DayStatus = "future"
)

// Day holds the totals of one UTC day.
type Day struct {
	Date   time.Time // midnight UTC
	Status DayStatus
	Totals
	// Repositories lists the day's totals per repository, sorted by name
	// with the unattributed bucket last.
	Repositories []RepositoryTotals
}

// Known reports whether the day's values can be shown. Future days without
// rows must be left blank rather than drawn as zero.
func (d *Day) Known() bool {
	return d.Status != DayFuture || d.Rows > 0
}

// Empty reports whether a started day returned no rows. Its totals are zero
// for calculations but were not measured as zero.
func (d *Day) Empty() bool {
	return d.Known() && d.Rows == 0
}

// RepositoryTotals holds totals for one repository.
type RepositoryTotals struct {
	// Name is the repository name as returned, which may be a bare name
	// or owner/name. It is empty for unattributed usage.
	Name string
	Totals
}

// Unattributed reports whether the usage has no repository.
func (r *RepositoryTotals) Unattributed() bool {
	return r.Name == ""
}

// Repository holds a repository's monthly totals and daily series.
type Repository struct {
	RepositoryTotals
	// Daily has one entry per day of the month, aligned with Report.Days.
	Daily []Totals
}

// SKU holds totals for one billing SKU and unit. Labels are kept as returned.
type SKU struct {
	SKU      string
	Unit     string
	Category Category
	// Quantity is in Unit. Quantities with different units are never
	// summed together.
	Quantity Measure
	Totals
}

// Group is the finest aggregation: one UTC day, repository, SKU and unit.
type Group struct {
	Date       time.Time
	Repository string
	SKU        string
	Unit       string
	Category   Category
	Quantity   Measure
	Totals
}

// Summary holds monthly totals.
type Summary struct {
	Totals
	// Runner, Storage and Other split the USD totals by Category.
	Runner  Totals
	Storage Totals
	Other   Totals
}

// Report is the aggregated Actions usage of one UTC month.
type Report struct {
	Period Period
	// AsOf is the instant used to classify days.
	AsOf     time.Time
	Status   Status
	Warnings []Warning
	Summary  Summary
	// Days has one entry per day of the month, in order.
	Days         []Day
	Repositories []Repository
	SKUs         []SKU
	Groups       []Group
	// IgnoredRows counts rows for products other than Actions.
	IgnoredRows int
}

// Build aggregates the Actions rows of src for period p as of now.
//
// Rows are filtered to the Actions product and grouped by UTC day,
// repository, SKU and unit. Today's provisional rows are included. A nil src
// means the report could not be read, and Build returns ErrUnavailable.
func Build(p Period, now time.Time, src *Source) (*Report, error) {
	if src == nil {
		return nil, ErrUnavailable
	}
	if p.Month < time.January || p.Month > time.December {
		return nil, fmt.Errorf("usage: invalid month %d", p.Month)
	}
	now = now.UTC()
	current := PeriodOf(now)
	if current.Before(p) {
		return nil, ErrFuturePeriod
	}

	days := p.Days()
	r := &Report{
		Period: p,
		AsOf:   now,
		Status: StatusComplete,
		Days:   make([]Day, days),
	}
	for i := range r.Days {
		d := &r.Days[i]
		d.Date = p.Start().AddDate(0, 0, i)
		switch {
		case p != current || i+1 < now.Day():
			d.Status = DayClosed
		case i+1 == now.Day():
			d.Status = DayProvisional
		default:
			d.Status = DayFuture
		}
	}

	type groupKey struct {
		day             int
		repo, sku, unit string
	}
	groups := map[groupKey]*Group{}
	var unknownRows, invalidRows, outRows int
	for i := range src.Items {
		it := &src.Items[i]
		if !strings.EqualFold(strings.TrimSpace(it.Product), "actions") {
			r.IgnoredRows++
			continue
		}
		date, err := ParseDate(it.Date)
		if err != nil {
			invalidRows++
			continue
		}
		if !p.Contains(date) {
			outRows++
			continue
		}
		if !it.Quantity.Valid || !it.GrossAmount.Valid || !it.DiscountAmount.Valid || !it.NetAmount.Valid {
			unknownRows++
		}
		k := groupKey{day: date.Day() - 1, repo: it.RepositoryName, sku: it.SKU, unit: normalizeUnit(it.UnitType)}
		g := groups[k]
		if g == nil {
			g = &Group{
				Date:       date,
				Repository: it.RepositoryName,
				SKU:        it.SKU,
				Unit:       it.UnitType,
				Category:   categoryOf(it.UnitType),
			}
			groups[k] = g
		}
		g.Quantity.add(it.Quantity)
		g.add(it, g.Category == CategoryRunner)
	}

	// Mark scopes that a known failure may have shortened.
	var gapCodes []string
	anyDay := false
	gapDays := map[int]bool{}
	for _, gap := range src.Gaps {
		if !slices.Contains(gapCodes, gap.Code) {
			gapCodes = append(gapCodes, gap.Code)
		}
		if gap.Date.IsZero() {
			anyDay = true
			continue
		}
		if gd := gap.Date.UTC(); p.Contains(gd) {
			gapDays[gd.Day()-1] = true
		}
	}
	incomplete := len(src.Gaps) > 0 || invalidRows > 0
	dayIncomplete := func(i int) bool {
		return invalidRows > 0 || anyDay || gapDays[i]
	}

	// Build the per-group list in a stable order.
	r.Groups = make([]Group, 0, len(groups))
	for _, g := range groups {
		r.Groups = append(r.Groups, *g)
	}
	slices.SortFunc(r.Groups, func(a, b Group) int {
		return cmp.Or(
			a.Date.Compare(b.Date),
			compareRepo(a.Repository, b.Repository),
			cmp.Compare(a.SKU, b.SKU),
			cmp.Compare(normalizeUnit(a.Unit), normalizeUnit(b.Unit)),
		)
	})

	repos := map[string]*Repository{}
	type skuKey struct{ sku, unit string }
	skus := map[skuKey]*SKU{}
	dayRepos := make([]map[string]*RepositoryTotals, days)
	for i := range r.Groups {
		g := &r.Groups[i]
		di := g.Date.Day() - 1
		g.Incomplete = dayIncomplete(di)

		r.Days[di].merge(g.Totals)
		if dayRepos[di] == nil {
			dayRepos[di] = map[string]*RepositoryTotals{}
		}
		drt := dayRepos[di][g.Repository]
		if drt == nil {
			drt = &RepositoryTotals{Name: g.Repository}
			dayRepos[di][g.Repository] = drt
		}
		drt.merge(g.Totals)

		repo := repos[g.Repository]
		if repo == nil {
			repo = &Repository{
				RepositoryTotals: RepositoryTotals{Name: g.Repository},
				Daily:            make([]Totals, days),
			}
			repos[g.Repository] = repo
		}
		repo.merge(g.Totals)
		repo.Daily[di].merge(g.Totals)

		sk := skuKey{g.SKU, normalizeUnit(g.Unit)}
		s := skus[sk]
		if s == nil {
			s = &SKU{SKU: g.SKU, Unit: g.Unit, Category: g.Category}
			skus[sk] = s
		}
		s.Quantity.merge(g.Quantity)
		s.merge(g.Totals)

		r.Summary.merge(g.Totals)
		switch g.Category {
		case CategoryRunner:
			r.Summary.Runner.merge(g.Totals)
		case CategoryStorage:
			r.Summary.Storage.merge(g.Totals)
		default:
			r.Summary.Other.merge(g.Totals)
		}
	}

	for i := range r.Days {
		d := &r.Days[i]
		if d.Known() && dayIncomplete(i) {
			d.Incomplete = true
		}
		for _, rt := range dayRepos[i] {
			r.Days[i].Repositories = append(r.Days[i].Repositories, *rt)
		}
		slices.SortFunc(d.Repositories, func(a, b RepositoryTotals) int { return compareRepo(a.Name, b.Name) })
	}
	for _, repo := range repos {
		repo.Incomplete = repo.Incomplete || incomplete
		for i := range repo.Daily {
			if r.Days[i].Known() && dayIncomplete(i) {
				repo.Daily[i].Incomplete = true
			}
		}
		r.Repositories = append(r.Repositories, *repo)
	}
	slices.SortFunc(r.Repositories, func(a, b Repository) int { return compareRepo(a.Name, b.Name) })
	for _, s := range skus {
		s.Incomplete = s.Incomplete || incomplete
		r.SKUs = append(r.SKUs, *s)
	}
	slices.SortFunc(r.SKUs, func(a, b SKU) int {
		return cmp.Or(cmp.Compare(a.SKU, b.SKU), cmp.Compare(normalizeUnit(a.Unit), normalizeUnit(b.Unit)))
	})
	if incomplete {
		r.Status = StatusPartial
		r.Summary.Incomplete = true
		for _, t := range []*Totals{&r.Summary.Runner, &r.Summary.Storage, &r.Summary.Other} {
			t.Incomplete = true
		}
	}

	if len(src.Gaps) > 0 {
		r.Warnings = append(r.Warnings, Warning{Code: WarningPartialReport, Gaps: gapCodes})
	}
	if invalidRows > 0 {
		r.Warnings = append(r.Warnings, Warning{Code: WarningInvalidDate, Rows: invalidRows})
	}
	if unknownRows > 0 {
		r.Warnings = append(r.Warnings, Warning{Code: WarningUnknownValue, Rows: unknownRows})
	}
	if outRows > 0 {
		r.Warnings = append(r.Warnings, Warning{Code: WarningOutOfPeriod, Rows: outRows})
	}

	return r, nil
}

// normalizeUnit maps unit labels such as "GigabyteHours" and
// "gigabyte-hours" to one comparison key.
func normalizeUnit(u string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(u) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func categoryOf(unit string) Category {
	switch u := normalizeUnit(unit); {
	case u == "minutes" || u == "minute":
		return CategoryRunner
	case strings.Contains(u, "byte"):
		return CategoryStorage
	default:
		return CategoryOther
	}
}

// compareRepo orders repository names with unattributed usage last.
func compareRepo(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	return strings.Compare(a, b)
}

// Share returns part as a percentage of total. It reports false when total
// is zero, in which case shares should be hidden.
func Share(part, total Decimal) (Decimal, bool) {
	q, ok := part.Quo(total)
	if !ok {
		return Decimal{}, false
	}
	return q.Mul(NewDecimal(100)), true
}
