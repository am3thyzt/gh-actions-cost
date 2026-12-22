package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// View renders the screen in the alternate screen buffer, so the terminal
// is restored on exit.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "gh actions-cost"
	return v
}

// render returns the screen as exactly m.height lines of m.width columns.
func (m *Model) render() string {
	w, h := m.width, m.height
	if w < minWidth || h < minHeight {
		// Only a resize hint, centered and wrapped to the window, so no
		// panel fragments remain from a larger size.
		lines := wrap(m.cat.T("screen.too_small",
			"width", strconv.Itoa(w), "height", strconv.Itoa(h),
			"min_width", strconv.Itoa(minWidth), "min_height", strconv.Itoa(minHeight)), max(1, w-2))
		return frame(centered(lines, w, h), w, h)
	}
	warnings := m.warningLines(w)
	bodyH := h - 4 - len(warnings)
	var body []string
	switch {
	case m.help:
		body = m.helpBody(w, bodyH)
	case m.report() == nil:
		body = m.noDataBody(w, bodyH)
	default:
		switch m.tab {
		case tabOverview:
			// Details opened from Overview stay on its tab.
			switch m.detail {
			case detailDay:
				body = m.dayDetailBody(w, bodyH)
			case detailRepo:
				body = m.repoDetailBody(w, bodyH)
			default:
				body = m.overviewBody(w, bodyH)
			}
		case tabDaily:
			body = m.dailyBody(w, bodyH)
		case tabRepos:
			body = m.reposBody(w, bodyH)
		case tabCosts:
			body = m.costsBody(w, bodyH)
		}
	}
	lines := []string{m.header(w), faint(strings.Repeat("─", w))}
	lines = append(lines, frameLines(body, w, bodyH)...)
	lines = append(lines, warnings...)
	lines = append(lines, m.statusLine(w), m.keysLine(w))
	return frame(lines, w, h)
}

// frame pads or cuts lines to exactly h lines of w columns.
func frame(lines []string, w, h int) string {
	return strings.Join(frameLines(lines, w, h), "\n")
}

func frameLines(lines []string, w, h int) []string {
	out := make([]string, h)
	for i := range out {
		if i < len(lines) {
			out[i] = fit(lines[i], w)
		} else {
			out[i] = strings.Repeat(" ", w)
		}
	}
	return out
}

// header shows the product, the selected UTC month and the tabs. The active
// tab has brackets as well as reverse video.
func (m *Model) header(w int) string {
	left := " " + bold("gh actions-cost") + "  " + m.cat.T("header.month", "month", m.cat.Month(m.period))
	var tabs []string
	for t := range tabCount {
		label := m.cat.T(tabKeys[t])
		if t == m.tab {
			tabs = append(tabs, reverse(bold("["+label+"]")))
		} else {
			tabs = append(tabs, " "+label+" ")
		}
	}
	right := strings.Join(tabs, " ")
	if width(left)+width(right)+3 > w {
		// Narrow terminals keep the month and the tabs.
		left = " " + m.cat.T("header.month", "month", m.cat.Month(m.period))
	}
	gap := w - width(left) - width(right) - 1
	if gap < 2 {
		return left + "  " + right
	}
	return left + strings.Repeat(" ", gap) + right
}

var tabKeys = [tabCount]string{"tab.overview", "tab.daily", "tab.repositories", "tab.costs"}

// statusLine shows when the report was read, its freshness and the result
// of the last action.
func (m *Model) statusLine(w int) string {
	st := m.current()
	var parts []string
	switch {
	case st.data != nil:
		parts = append(parts, m.cat.T("status.read_at", "time", m.cat.Clock(st.data.FetchedAt)))
		if st.data.Stale {
			parts = append(parts, warnText("! "+m.cat.T("status.stale")))
		} else {
			parts = append(parts, m.cat.T("status.fresh"))
		}
		if usage.PeriodOf(m.cfg.Now()) == m.period {
			parts = append(parts, m.cat.T("status.provisional"))
		}
	case st.err != nil:
		parts = append(parts, errText("!! "+m.cat.T("status.failed")))
	}
	if st.loading {
		parts = append(parts, accent(m.cat.T("status.loading")))
	}
	line := " " + strings.Join(parts, " · ")
	if m.notice != "" {
		// The result of the last action comes first, so it stays visible on
		// narrow terminals.
		n := m.notice
		if m.noticeErr {
			n = errText("!! " + n)
		} else {
			n = accent(n)
		}
		line = " " + n + "   " + strings.TrimPrefix(line, " ")
	}
	return line
}

// keysLine lists the shortcuts that apply to the current view and its
// focused panel.
func (m *Model) keysLine(w int) string {
	type key struct {
		text string
		prio int // keys with a lower priority are dropped first
	}
	var keys []key
	add := func(k, label string, prio int) { keys = append(keys, key{bold(k) + " " + m.cat.T(label), prio}) }
	if m.help {
		if m.helpClipped() {
			add("↑↓", "key.scroll", keyMove)
		}
		add("?", "key.close_help", keyMove)
		add("q", "key.quit", keyMove)
	} else {
		detail := m.detail != detailNone
		if !detail {
			add("←→", "key.tabs", keyTabs)
		}
		if len(m.focusTargets()) > 1 {
			add("Tab", "key.focus", keyMove)
		}
		switch f := m.focused(); {
		case f == panelNone:
		case f.scrolls():
			add("↑↓", "key.scroll", keyMove)
		default:
			add("↑↓", "key.select", keyMove)
		}
		if m.canOpen() {
			add("Enter", "key.open", keyMove)
		}
		if detail {
			add("Esc", "key.back", keyMove)
		}
		if m.canSort() {
			add("s", "key.sort", keyOther)
		}
		if !detail && m.tab == tabCosts && m.cfg.OpenBilling != nil {
			add("b", "key.billing", keyOther)
		}
		if !detail {
			add("[ ]", "key.month", keyOther)
		}
		if m.tab != tabCosts || m.detail == detailDay {
			add("m", "key.metric", keyOther) // Costs shows gross and net cost
		}
		if m.detail == detailRepo || (!detail && m.tab != tabRepos) {
			add("g", "key.cumulative", keyOther) // only views with a chart
		}
		if !detail {
			add("r", "key.refresh", keyOther)
			add("o", "key.web", keyOther)
		}
		add("?", "key.help", keyOther)
		add("q", "key.quit", keyOther)
	}
	// The last two shortcuts, help and quit, always stay visible. Others
	// are dropped rather than cut in half, the least needed first and the
	// later of equals first, so moving and opening stay listed; help lists
	// them all.
	n := len(keys)
	tail := ""
	if n >= 2 && !m.help {
		tail = keys[n-2].text + "  " + keys[n-1].text
		keys = keys[:n-2]
	} else {
		for i, k := range keys {
			if i > 0 {
				tail += "  "
			}
			tail += k.text
		}
		keys = nil
	}
	used := func() int {
		n := 1 + width(tail)
		for _, k := range keys {
			n += width(k.text) + 2
		}
		return n
	}
	for len(keys) > 0 && used() > w {
		drop := len(keys) - 1
		for i := len(keys) - 1; i >= 0; i-- {
			if keys[i].prio < keys[drop].prio {
				drop = i
			}
		}
		keys = append(keys[:drop], keys[drop+1:]...)
	}
	line := " "
	for _, k := range keys {
		line += k.text + "  "
	}
	return line + tail
}

// Priorities of shortcuts on the key line.
const (
	keyOther = iota // month, metric, refresh and other actions
	keyTabs         // switching tabs, which the header also shows
	keyMove         // moving the focus or selection, opening and going back
)

// warningLines lists warnings that stay visible outside scrolling tables.
func (m *Model) warningLines(w int) []string {
	st := m.current()
	if st.data == nil || m.help {
		return nil
	}
	var msgs []string
	if st.data.Stale {
		msgs = append(msgs, m.cat.T("warn.stale", "time", m.cat.Clock(st.data.FetchedAt), "error", firstLine(st.data.StaleErr)))
	}
	for _, wn := range st.data.Report.Warnings {
		switch wn.Code {
		case usage.WarningPartialReport:
			msgs = append(msgs, m.cat.T("warn.partial"))
		case usage.WarningUnknownValue:
			msgs = append(msgs, m.cat.T("warn.unknown_value", "rows", strconv.Itoa(wn.Rows)))
		case usage.WarningInvalidDate:
			msgs = append(msgs, m.cat.T("warn.invalid_date", "rows", strconv.Itoa(wn.Rows)))
		case usage.WarningOutOfPeriod:
			msgs = append(msgs, m.cat.T("warn.out_of_period", "rows", strconv.Itoa(wn.Rows)))
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	// Short terminals keep one line, so the totals keep their rows.
	maxLines := 3
	if m.height < shortHeight {
		maxLines = 1
	}
	var lines []string
	for _, msg := range msgs {
		for _, l := range wrap("! "+msg, w-2) {
			lines = append(lines, " "+warnText(l))
		}
	}
	if len(lines) <= maxLines {
		return lines
	}
	if len(msgs) == 1 && maxLines == 1 {
		return []string{" " + warnText(truncate("! "+msgs[0], w-2))}
	}
	return append(lines[:maxLines-1], " "+warnText(truncate(m.cat.T("warn.more", "count", strconv.Itoa(len(msgs))), w-2)))
}

// noDataBody shows loading or a failure when no report is available.
func (m *Model) noDataBody(w, h int) []string {
	st := m.current()
	if st.err == nil {
		return []string{"", " " + accent(m.cat.T("state.loading", "month", m.cat.Month(m.period)))}
	}
	lines := []string{"", " " + errText("!! "+m.cat.T("state.failed", "month", m.cat.Month(m.period))), ""}
	for _, l := range sanitizeLines(st.err.Error()) {
		for _, wl := range wrap(l, w-4) {
			lines = append(lines, "   "+wl)
		}
	}
	lines = append(lines, "", " "+m.cat.T("state.retry"))
	return lines
}

// helpBody shows the keys in a box of at most h rows. When the list does
// not fit, it scrolls and the title shows the visible range.
func (m *Model) helpBody(w, h int) []string {
	inner := m.helpLines(w)
	page := boxLines(h)
	if len(inner) <= page {
		return box(m.cat.T("help.title"), inner, w)
	}
	off := clamp(m.helpOffset, 0, len(inner)-page)
	title := m.cat.T("help.title") + " · " + m.cat.T("scroll.range",
		"first", strconv.Itoa(off+1), "last", strconv.Itoa(off+page), "total", strconv.Itoa(len(inner)))
	return box(title, inner[off:off+page], w)
}

// helpClipped reports whether the help needs scrolling at the current size.
func (m *Model) helpClipped() bool {
	return len(m.helpLines(m.width)) > boxLines(m.height-4)
}

// helpLines lists every key, then the text markers and notes on time
// zones, reads and costs.
// The cost notes also appear in Costs, which leaves them out of short
// terminals.
func (m *Model) helpLines(w int) []string {
	rows := [][2]string{
		{"← → / h l", "help.tabs"},
		{"1-4", "help.tab_number"},
		{"Tab / Shift+Tab", "help.focus"},
		{"↑ ↓ / j k", "help.select"},
		{"Ctrl+D / Ctrl+U", "help.half_page"},
		{"PgDn PgUp / Space", "help.page"},
		{"Home / End", "help.ends"},
		{"Enter", "help.open"},
		{"Esc", "help.back"},
		{"[ ]", "help.month"},
		{"m", "help.metric"},
		{"g", "help.cumulative"},
		{"s", "help.sort"},
		{"r", "help.refresh"},
		{"b", "help.billing"},
		{"o", "help.web"},
		{"?", "help.help"},
		{"q / Ctrl+C", "help.quit"},
	}
	const keyW = 18
	inner := make([]string, 0, len(rows)+2)
	for _, r := range rows {
		for i, l := range wrap(m.cat.T(r[1]), w-4-keyW) {
			k := ""
			if i == 0 {
				k = r[0]
			}
			inner = append(inner, bold(padRight(k, keyW))+l)
		}
	}
	for _, key := range []string{"help.marks", "help.chart", "help.range", "help.units", "help.note", "tui.help.costs", "tui.costs.note", "budget.local_only"} {
		inner = append(inner, "")
		inner = append(inner, wrap(m.cat.T(key), w-4)...)
	}
	return inner
}

// box draws a bordered panel w columns wide around lines.
func box(title string, lines []string, w int) []string {
	return panelBox(title, lines, w, false, "")
}

// border is the set of characters of a panel border.
type border struct {
	h, v, tl, tr, bl, br string
	style                func(string) string
}

var (
	// lightBorder surrounds panels without focus.
	lightBorder = border{"─", "│", "╭", "╮", "╰", "╯", faint}
	// heavyBorder surrounds the focused panel. The heavier lines mark the
	// focus without relying on color.
	heavyBorder = border{"━", "┃", "┏", "┓", "┗", "┛", func(s string) string { return s }}
)

// panelBox draws a bordered panel w columns wide around lines. A focused
// panel has a heavy border. pos, the visible range of a clipped list,
// goes on the bottom border when it fits.
func panelBox(title string, lines []string, w int, focused bool, pos string) []string {
	b := lightBorder
	if focused {
		b = heavyBorder
	}
	inner := w - 4
	t := truncate(title, max(0, inner-2))
	top := b.style(b.tl+b.h+" ") + bold(t) + b.style(" "+strings.Repeat(b.h, max(0, w-5-width(t)))+b.tr)
	out := []string{top}
	for _, l := range lines {
		out = append(out, b.style(b.v)+" "+fit(l, inner)+" "+b.style(b.v))
	}
	bottom := b.style(b.bl + strings.Repeat(b.h, max(0, w-2)) + b.br)
	if pos != "" && w-5-width(pos) >= 1 {
		bottom = b.style(b.bl+strings.Repeat(b.h, w-5-width(pos))+" ") + pos + b.style(" "+b.h+b.br)
	}
	return append(out, bottom)
}

// rangeLabel shows which of n rows a window of page rows starting at
// offset shows, or "" when all of them are visible.
func (m *Model) rangeLabel(offset, page, n int) string {
	if n <= page || page < 1 {
		return ""
	}
	offset = clamp(offset, 0, n-page)
	return m.cat.T("scroll.range", "first", strconv.Itoa(offset+1), "last", strconv.Itoa(offset+page), "total", strconv.Itoa(n))
}

// boxLines returns how many content lines fit in a box of total height h.
func boxLines(h int) int { return max(0, h-2) }

// measure formats a measure with f, or the unknown label.
func (m *Model) measure(v usage.Measure, f func(usage.Decimal) string) string {
	if v.Unknown {
		return m.cat.T("value.unknown")
	}
	return f(v.Value)
}

// minutes formats runner minutes exactly.
func (m *Model) minutes(v usage.Measure) string {
	return m.measure(v, i18n.Number)
}

// minutesUnit formats runner minutes exactly, followed by their unit, for
// places without a column header that gives it.
func (m *Model) minutesUnit(v usage.Measure) string {
	if v.Unknown {
		return m.cat.T("value.unknown")
	}
	return i18n.Number(v.Value) + " " + m.cat.T("unit.minutes")
}

// quantity formats a SKU quantity with a short label for its unit: min or
// 分 for minutes and GBh for gigabyte-hours. Storage quantities are rounded
// to two decimal places for display only; minutes and quantities in other
// units stay exact, and an unfamiliar unit keeps its own label.
func (m *Model) quantity(v usage.Measure, unit string) string {
	label, storage := sanitize(unit), false
	switch unitKey(unit) {
	case "minute", "minutes":
		label = m.cat.T("unit.minutes")
	case "gigabytehour", "gigabytehours", "gbh":
		label, storage = "GBh", true
	case "gigabyte", "gigabytes", "gb":
		label, storage = "GB", true
	}
	if storage {
		return m.measure(v, compactQuantity) + " " + label
	}
	return m.measure(v, i18n.Number) + " " + label
}

// unitKey reduces a unit label such as "GigabyteHours" or "gigabyte-hours"
// to lower-case letters and digits, as the report does to compare units.
func unitKey(u string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(u) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// compactQuantity rounds d half up to two decimal places for display. A
// value that would round to zero shows as below 0.01, so it does not read
// as no usage.
func compactQuantity(d usage.Decimal) string {
	r := d.RoundHalfUp(2)
	switch {
	case r.Sign() == 0 && d.Sign() > 0:
		return "<0.01"
	case r.Sign() == 0 && d.Sign() < 0:
		return ">-0.01"
	}
	return i18n.Number(r)
}

// usd formats an amount in USD.
func (m *Model) usd(v usage.Measure) string {
	return m.measure(v, i18n.USD)
}

// metricValue formats v in the active metric, for a column whose header
// gives the unit.
func (m *Model) metricValue(v usage.Measure) string {
	if m.metric == metricNet {
		return m.usd(v)
	}
	return m.minutes(v)
}

// metricValueUnit formats v in the active metric with minutes followed by
// their unit, for places without a header.
func (m *Model) metricValueUnit(v usage.Measure) string {
	if m.metric == metricNet {
		return m.usd(v)
	}
	return m.minutesUnit(v)
}

// metricLabel names the active metric, daily or cumulative.
func (m *Model) metricLabel() string {
	key := "tui.metric.minutes"
	if m.metric == metricNet {
		key = "tui.metric.net"
	}
	if m.cumulative {
		return m.cat.T("chart.cumulative", "metric", m.cat.T(key))
	}
	return m.cat.T("chart.daily", "metric", m.cat.T(key))
}

// incompleteMark flags totals that may be understated.
func incompleteMark(t usage.Totals) string {
	if t.Incomplete {
		return warnText(" !")
	}
	return ""
}

// repoName is the display name of a repository, with a label for usage
// without a repository.
func (m *Model) repoName(name string) string {
	if name == "" {
		return m.cat.T("repo.unattributed")
	}
	return sanitize(name)
}

// share formats part as a share of total, or "" when total is zero or
// unknown, since a share of nothing is meaningless.
func share(part, total usage.Measure) string {
	if part.Unknown || total.Unknown {
		return ""
	}
	p, ok := usage.Share(part.Value, total.Value)
	if !ok {
		return ""
	}
	return i18n.Percent(p)
}

// rowMark is how a list row shows the selection.
type rowMark int

const (
	rowPlain    rowMark = iota // not selected
	rowSelected                // selected; Enter opens nothing
	rowOpens                   // selected; Enter opens its details
)

// row renders a table row. A selected row starts with a text marker, ›
// when Enter opens its details and • otherwise, so neither relies on
// color. It is in reverse video while its panel has the focus.
func row(mark rowMark, focused bool, cells string) string {
	var s string
	switch mark {
	case rowOpens:
		s = "›" + cells
	case rowSelected:
		s = "•" + cells
	default:
		return " " + cells
	}
	if focused {
		return reverse(s)
	}
	return s
}
