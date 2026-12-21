package tui

import "slices"

// panel identifies an interactive panel: one that has a selection or
// content to scroll. Static panels, such as summaries, are never focused.
type panel int

const (
	panelNone panel = iota
	// panelDays is the Daily chart and list. They share the selected day,
	// so they are one focus stop.
	panelDays
	// panelRepos is the Repositories list.
	panelRepos
	// panelDayRepos lists the repositories of an open day detail. Its
	// selection opens nothing; it chooses the SKUs shown beside it.
	panelDayRepos
	// panelDaySKUs is the SKUs of the repository selected in a day
	// detail. It only scrolls.
	panelDaySKUs
	// panelRepoDays is a repository's chart and list of days, one focus
	// stop like panelDays.
	panelRepoDays
	// panelCostItems is the Costs breakdown. Its selected row chooses the
	// repositories shown below it, and Enter lists them at full height.
	panelCostItems
	// panelOverviewChart is the Overview chart. It selects a day in date
	// order and shares the selection with Daily.
	panelOverviewChart
	// panelOverviewDayRepos lists the repositories of the day selected on
	// Overview. A row opens the day's details.
	panelOverviewDayRepos
	// panelOverviewTop is the Overview ranking. A row opens the
	// repository's daily trend.
	panelOverviewTop
	// panelCostsChart is the Costs chart of gross and net cost. It selects
	// a day in date order like the Overview chart and shares its
	// selection.
	panelCostsChart
	// panelCostRepos is the repositories of the selected breakdown row. It
	// only scrolls.
	panelCostRepos
	// panelCostDetail is the same list in an open cost detail. It only
	// scrolls.
	panelCostDetail
)

// screenID identifies a view that remembers its own focus: a tab or a
// detail opened from it.
type screenID int

const (
	screenOverview screenID = iota
	screenDaily
	screenDayDetail
	screenRepos
	screenRepoDetail
	screenCosts
	screenCostDetail
	screenCount
)

// activeScreen returns the view on display.
func (m *Model) activeScreen() screenID {
	switch {
	case m.detail == detailDay:
		return screenDayDetail
	case m.detail == detailRepo:
		return screenRepoDetail
	case m.detail == detailCost:
		return screenCostDetail
	case m.tab == tabDaily:
		return screenDaily
	case m.tab == tabRepos:
		return screenRepos
	case m.tab == tabCosts:
		return screenCosts
	}
	return screenOverview
}

// focusTargets returns the interactive panels of the current view in
// focus order. Static, empty and hidden panels are left out, and so is a
// panel that only scrolls when all of it is visible.
func (m *Model) focusTargets() []panel {
	if m.help || m.report() == nil {
		return nil
	}
	var p panel
	switch m.activeScreen() {
	case screenOverview:
		return m.overviewTargets()
	case screenDaily:
		if m.dayLen() > 0 {
			p = panelDays
		}
	case screenDayDetail:
		return m.dayDetailTargets()
	case screenRepos:
		if len(m.repoRows()) > 0 {
			p = panelRepos
		}
	case screenRepoDetail:
		if m.detailRepository() != nil {
			p = panelRepoDays
		}
	case screenCosts:
		return m.costsTargets()
	case screenCostDetail:
		if m.detailLen() > listRows(m.costDetailH(), 0) {
			p = panelCostDetail
		}
	}
	if p == panelNone {
		return nil
	}
	return []panel{p}
}

// dayDetailTargets returns the day detail's repositories when the day has
// any, then their SKUs when the breakdown is shown and clipped.
func (m *Model) dayDetailTargets() []panel {
	var ps []panel
	if m.detailLen() > 0 {
		ps = append(ps, panelDayRepos)
	}
	if l := m.dayLayout(m.width, m.bodyHeight()); l.partH > 0 && len(m.detailSKURows()) > l.partRows() {
		ps = append(ps, panelDaySKUs)
	}
	return ps
}

// costsTargets returns the Costs chart when it is shown and a day has
// started, the breakdown, then the selected row's repositories when they
// are clipped.
func (m *Model) costsTargets() []panel {
	l := m.costsLayout(m.width, m.bodyHeight())
	var ps []panel
	if l.chartH > 0 && lastStartedDay(m.report()) >= 0 {
		ps = append(ps, panelCostsChart)
	}
	if l.tableH > 0 && m.skuLen() > 0 {
		ps = append(ps, panelCostItems)
	}
	if l.reposH > 0 && len(m.selectedCostContribs()) > listRows(l.reposH, 0) {
		ps = append(ps, panelCostRepos)
	}
	return ps
}

// overviewTargets returns the Overview panels that are shown and have
// rows: the chart, the day's repositories, then the ranking.
func (m *Model) overviewTargets() []panel {
	l := m.overviewLayout(m.width, m.bodyHeight())
	var ps []panel
	if l.chartH > 0 && lastStartedDay(m.report()) >= 0 {
		ps = append(ps, panelOverviewChart)
	}
	if l.dayLines > 0 && l.dayRows > 0 && len(m.dayRepoRows()) > 0 {
		ps = append(ps, panelOverviewDayRepos)
	}
	if l.topRows > 0 && len(m.topRepoRows()) > 0 {
		ps = append(ps, panelOverviewTop)
	}
	return ps
}

// focused returns the panel that receives movement keys, or panelNone.
func (m *Model) focused() panel {
	return pickFocus(m.focusTargets(), m.focus[m.activeScreen()])
}

// cycleFocus moves the focus delta stops through the current view's
// panels, wrapping at either end, and remembers the choice for the view.
func (m *Model) cycleFocus(delta int) {
	targets := m.focusTargets()
	if len(targets) == 0 {
		return
	}
	m.focus[m.activeScreen()] = nextFocus(targets, m.focused(), delta)
}

// pickFocus returns want when it is one of targets. A hidden or empty
// panel that shows the selection of another passes the focus to that
// panel, so hiding the Costs repositories focuses the breakdown they
// belong to. Otherwise the first target has the focus, so a view falls
// back predictably. The view keeps want and gets it back when it
// reappears.
func pickFocus(targets []panel, want panel) panel {
	if len(targets) == 0 {
		return panelNone
	}
	for p := want; p != panelNone; p = p.owner() {
		if slices.Contains(targets, p) {
			return p
		}
	}
	return targets[0]
}

// owner is the panel whose selection p shows, or panelNone.
func (p panel) owner() panel {
	switch p {
	case panelCostRepos:
		return panelCostItems
	case panelDaySKUs:
		return panelDayRepos
	}
	return panelNone
}

// nextFocus returns the target delta stops from cur, wrapping around.
func nextFocus(targets []panel, cur panel, delta int) panel {
	n := len(targets)
	if n == 0 {
		return panelNone
	}
	i := slices.Index(targets, cur)
	if i < 0 {
		if delta < 0 {
			return targets[n-1]
		}
		return targets[0]
	}
	return targets[((i+delta)%n+n)%n]
}

// scrolls reports whether p moves its content rather than a selection.
func (p panel) scrolls() bool {
	return p == panelCostRepos || p == panelCostDetail || p == panelDaySKUs
}

// moveFocused moves the selection of the focused panel by delta rows, or
// scrolls it when it has no selection. Other panels never move.
func (m *Model) moveFocused(delta int) {
	h := m.pageRows()
	switch m.focused() {
	case panelDays:
		m.days.move(delta, m.dayLen(), h)
	case panelRepos:
		m.repos.move(delta, len(m.repoRows()), h)
	case panelRepoDays, panelDayRepos:
		m.detailRows.move(delta, m.detailLen(), h)
	case panelOverviewChart, panelCostsChart:
		m.moveDay(delta)
	case panelOverviewDayRepos:
		m.dayRepos.move(delta, len(m.dayRepoRows()), h)
	case panelOverviewTop:
		m.topRepos.move(delta, len(m.topRepoRows()), h)
	case panelCostItems:
		m.skus.move(delta, m.skuLen(), h)
	case panelCostRepos:
		m.costRepos.scroll(delta, len(m.selectedCostContribs()), h)
	case panelCostDetail:
		m.detailRows.scroll(delta, m.detailLen(), h)
	case panelDaySKUs:
		m.daySKUs.scroll(delta, len(m.detailSKURows()), h)
	}
}

// canOpen reports whether Enter opens details for the focused panel's
// selected row.
func (m *Model) canOpen() bool {
	if m.detail != detailNone {
		return false
	}
	r := m.report()
	switch m.focused() {
	case panelDays:
		d := m.selectedDay()
		return d >= 0 && r.Days[d].Known() // a future day has nothing to break down
	case panelOverviewChart, panelCostsChart:
		return m.overviewDay() >= 0
	case panelCostItems:
		return m.skuLen() > 0
	case panelRepos:
		return len(m.repoRows()) > 0
	case panelOverviewDayRepos:
		return len(m.dayRepoRows()) > 0
	case panelOverviewTop:
		return len(m.topRepoRows()) > 0
	}
	return false
}
