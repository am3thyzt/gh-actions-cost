package tui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// value returns the active metric of t.
func (m *Model) value(t usage.Totals) usage.Measure {
	if m.metric == metricNet {
		return t.Net
	}
	return t.Minutes
}

// cmpMeasure orders measures by value, largest first. Unknown values sort
// after known ones.
func cmpMeasure(a, b usage.Measure) int {
	if a.Unknown != b.Unknown {
		if a.Unknown {
			return 1
		}
		return -1
	}
	return b.Value.Cmp(a.Value)
}

// dayRows returns indexes into Report.Days in display order: by date, or by
// the active metric, largest first, with unknown values after known ones,
// days that have not started last and equal values in date order.
func (m *Model) dayRows() []int {
	r := m.report()
	if r == nil {
		return nil
	}
	rows := make([]int, len(r.Days))
	for i := range rows {
		rows[i] = i
	}
	if m.sortByMetric {
		slices.SortStableFunc(rows, func(a, b int) int {
			da, db := &r.Days[a], &r.Days[b]
			if da.Known() != db.Known() {
				if da.Known() {
					return -1
				}
				return 1
			}
			return cmpMeasure(m.value(da.Totals), m.value(db.Totals))
		})
	}
	return rows
}

func (m *Model) dayLen() int { return len(m.dayRows()) }

// dayRowOf returns the row that shows day index i.
func (m *Model) dayRowOf(_ *usage.Report, i int) int {
	for row, d := range m.dayRows() {
		if d == i {
			return row
		}
	}
	return 0
}

// selectedDay returns the index into Report.Days of the selected row, or -1.
func (m *Model) selectedDay() int {
	rows := m.dayRows()
	if len(rows) == 0 {
		return -1
	}
	return rows[clamp(m.days.cursor, 0, len(rows)-1)]
}

// canSort reports whether s reorders the current view: the Daily list of
// days and the Repositories list, but not their details or other views.
func (m *Model) canSort() bool {
	if m.report() == nil || m.detail != detailNone {
		return false
	}
	switch m.tab {
	case tabDaily:
		return m.dayLen() > 0
	case tabRepos:
		return len(m.repoRows()) > 0
	}
	return false
}

// metricOrder names the order of a list sorted by the active metric, with
// its direction: the largest value first.
func (m *Model) metricOrder() string {
	if m.metric == metricNet {
		return m.cat.T("sort.net")
	}
	return m.cat.T("sort.minutes")
}

// dayOrder names the order of the Daily list: dates, oldest first, or the
// active metric.
func (m *Model) dayOrder() string {
	if m.sortByMetric {
		return m.metricOrder()
	}
	return m.cat.T("sort.date")
}

// repoOrder names the order of the Repositories list: the active metric or
// names.
func (m *Model) repoOrder() string {
	if m.sortByName {
		return m.cat.T("sort.name")
	}
	return m.metricOrder()
}

// repoRows returns the repositories in display order: by the active metric
// or by name, with unattributed usage always last.
func (m *Model) repoRows() []*usage.Repository {
	return m.repoRowsBy(m.sortByName)
}

// repoRowsBy is repoRows sorted by name when byName is set. The order is
// sorted once per report and kept; callers must not change the slice.
func (m *Model) repoRowsBy(byName bool) []*usage.Repository {
	r := m.report()
	if r == nil {
		return nil
	}
	c := m.reportCache()
	key := repoOrderKey{metric: m.metric, byName: byName}
	if rows, ok := c.repos[key]; ok {
		return rows
	}
	rows := make([]*usage.Repository, len(r.Repositories))
	for i := range r.Repositories {
		rows[i] = &r.Repositories[i]
	}
	slices.SortStableFunc(rows, func(a, b *usage.Repository) int {
		if a.Unattributed() != b.Unattributed() {
			if a.Unattributed() {
				return 1
			}
			return -1
		}
		if !byName {
			if c := cmpMeasure(m.value(a.Totals), m.value(b.Totals)); c != 0 {
				return c
			}
		}
		return compareNames(a.Name, b.Name)
	})
	c.repos[key] = rows
	return rows
}

// reportCache holds what the views derive from one report and would
// otherwise work out again for every frame and key press: the sorted
// repository lists and the size of each day's SKU breakdown. Sorting and
// formatting exact decimals is slow for thousands of repositories. A
// report never changes once loaded, so the values stay valid until
// another report is shown.
type reportCache struct {
	report   *usage.Report
	repos    map[repoOrderKey][]*usage.Repository
	dayRepos map[dayOrderKey][]usage.RepositoryTotals
	// daySKUs is, by day index, the most SKUs any repository has that day
	// and the width that shows the day's SKU breakdown whole.
	daySKUs map[int]daySKUSize
}

type daySKUSize struct {
	most, w int
}

type repoOrderKey struct {
	metric metric
	byName bool
}

type dayOrderKey struct {
	metric metric
	day    int
}

// reportCache returns the values kept for the current report, emptied
// when the report changed.
func (m *Model) reportCache() *reportCache {
	if r := m.report(); m.derived.report != r || m.derived.repos == nil {
		m.derived = reportCache{
			report:   r,
			repos:    map[repoOrderKey][]*usage.Repository{},
			dayRepos: map[dayOrderKey][]usage.RepositoryTotals{},
			daySKUs:  map[int]daySKUSize{},
		}
	}
	return &m.derived
}

// compareNames orders repository names alphabetically regardless of case,
// then by their bytes, so the order is stable.
func compareNames(a, b string) int {
	if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// dayRepoRows returns the selected day's repositories sorted by the active
// metric, with unattributed usage last. Like repoRowsBy, the order is kept
// per report and callers must not change the slice.
func (m *Model) dayRepoRows() []usage.RepositoryTotals {
	r := m.report()
	i := m.selectedDay()
	if r == nil || i < 0 {
		return nil
	}
	c := m.reportCache()
	key := dayOrderKey{metric: m.metric, day: i}
	if rows, ok := c.dayRepos[key]; ok {
		return rows
	}
	rows := slices.Clone(r.Days[i].Repositories)
	slices.SortStableFunc(rows, func(a, b usage.RepositoryTotals) int {
		if a.Unattributed() != b.Unattributed() {
			if a.Unattributed() {
				return 1
			}
			return -1
		}
		if c := cmpMeasure(m.value(a.Totals), m.value(b.Totals)); c != 0 {
			return c
		}
		return compareNames(a.Name, b.Name)
	})
	c.dayRepos[key] = rows
	return rows
}

// detailDayRepo returns the repository selected in an open day detail.
func (m *Model) detailDayRepo() (usage.RepositoryTotals, bool) {
	rows := m.dayRepoRows()
	if m.detail != detailDay || len(rows) == 0 {
		return usage.RepositoryTotals{}, false
	}
	return rows[clamp(m.detailRows.cursor, 0, len(rows)-1)], true
}

// daySKURows returns the SKU groups of repository repo on day index i, the
// largest gross cost first, then by SKU and unit. Each group keeps its own
// unit, so runner minutes and storage quantities are never summed.
func (m *Model) daySKURows(i int, repo string) []*usage.Group {
	groups := m.dayGroups(i)
	var rows []*usage.Group
	for j := range groups {
		if groups[j].Repository == repo {
			rows = append(rows, &groups[j])
		}
	}
	slices.SortStableFunc(rows, func(a, b *usage.Group) int {
		if c := cmpMeasure(a.Gross, b.Gross); c != 0 {
			return c
		}
		return cmp.Or(strings.Compare(a.SKU, b.SKU), strings.Compare(a.Unit, b.Unit))
	})
	return rows
}

// dayGroups returns the SKU groups of day index i, which are one run of
// Report.Groups because they are sorted by date first.
func (m *Model) dayGroups(i int) []usage.Group {
	r := m.report()
	if r == nil || i < 0 || i >= len(r.Days) {
		return nil
	}
	date := r.Days[i].Date
	cmpDate := func(g usage.Group, t time.Time) int { return g.Date.Compare(t) }
	start, _ := slices.BinarySearchFunc(r.Groups, date, cmpDate)
	end, _ := slices.BinarySearchFunc(r.Groups, date.AddDate(0, 0, 1), cmpDate)
	return r.Groups[start:end]
}

// busiestRepoSKUs is the most SKU groups any repository has on day index i.
func (m *Model) busiestRepoSKUs(i int) int {
	n := map[string]int{}
	most := 0
	for _, g := range m.dayGroups(i) {
		n[g.Repository]++
		most = max(most, n[g.Repository])
	}
	return most
}

// detailSKURows returns the SKU groups of the repository selected in an
// open day detail.
func (m *Model) detailSKURows() []*usage.Group {
	rt, ok := m.detailDayRepo()
	if !ok {
		return nil
	}
	return m.daySKURows(m.selectedDay(), rt.Name)
}

// detailRepository returns the repository of an open repository detail.
func (m *Model) detailRepository() *usage.Repository {
	r := m.report()
	if r == nil || m.detail != detailRepo {
		return nil
	}
	for i := range r.Repositories {
		if r.Repositories[i].Name == m.detailRepo {
			return &r.Repositories[i]
		}
	}
	return nil
}

func (m *Model) detailLen() int {
	switch m.detail {
	case detailDay:
		return len(m.dayRepoRows())
	case detailRepo:
		if r := m.report(); r != nil {
			return len(r.Days)
		}
	case detailCost:
		return len(m.selectedCostContribs())
	}
	return 0
}

// costRow is one row of the Costs breakdown: a category or a SKU.
type costRow struct {
	category usage.Category // set for category rows
	sku      *usage.SKU     // set for SKU rows
	totals   usage.Totals
}

// costRows returns the runner, storage and other categories that have rows,
// followed by the SKUs. Runner and storage are always listed.
func (m *Model) costRows() []costRow {
	r := m.report()
	if r == nil {
		return nil
	}
	rows := []costRow{
		{category: usage.CategoryRunner, totals: r.Summary.Runner},
		{category: usage.CategoryStorage, totals: r.Summary.Storage},
	}
	if r.Summary.Other.Rows > 0 {
		rows = append(rows, costRow{category: usage.CategoryOther, totals: r.Summary.Other})
	}
	for i := range r.SKUs {
		rows = append(rows, costRow{sku: &r.SKUs[i], totals: r.SKUs[i].Totals})
	}
	return rows
}

func (m *Model) skuLen() int { return len(m.costRows()) }

// series returns the active metric for each day of totals, running when
// cumulative is set. ok is false for days that have not started, which
// must be left blank rather than drawn as zero.
func (m *Model) series(days []usage.Day, totals func(i int) usage.Totals) (vals []usage.Measure, ok []bool) {
	return seriesOf(m.metric, m.cumulative, days, totals)
}

// seriesOf is series for metric met, running when cumulative is set.
func seriesOf(met metric, cumulative bool, days []usage.Day, totals func(i int) usage.Totals) (vals []usage.Measure, ok []bool) {
	return runningSeries(cumulative, days, func(i int) usage.Measure {
		if met == metricNet {
			return totals(i).Net
		}
		return totals(i).Minutes
	})
}

// runningSeries returns value(i) for each day, running when cumulative is
// set. ok is false for days that have not started.
func runningSeries(cumulative bool, days []usage.Day, value func(i int) usage.Measure) (vals []usage.Measure, ok []bool) {
	vals = make([]usage.Measure, len(days))
	ok = make([]bool, len(days))
	var run usage.Measure
	for i := range days {
		if !days[i].Known() {
			continue
		}
		v := value(i)
		if cumulative {
			run.Value = run.Value.Add(v.Value)
			run.Unknown = run.Unknown || v.Unknown
			v = run
		}
		vals[i], ok[i] = v, true
	}
	return vals, ok
}

// chartPoints returns the chart points of days in the active metric, daily
// or running. totals gives a day's totals and empty reports a day without
// rows. Points stay in date order whatever the list order.
func (m *Model) chartPoints(days []usage.Day, totals func(i int) usage.Totals, empty func(i int) bool) []point {
	vals, ok := m.series(days, totals)
	own, _ := seriesOf(m.metric, false, days, totals)
	ps := make([]point, len(days))
	for i := range days {
		ps[i].day = days[i].Date.UTC().Day()
		if !ok[i] {
			continue
		}
		e := empty(i)
		ps[i].value, ps[i].started, ps[i].empty = vals[i], true, e
		ps[i].zero = !e && !own[i].Unknown && own[i].Value.Sign() == 0
		ps[i].provisional = days[i].Status == usage.DayProvisional
	}
	return ps
}
