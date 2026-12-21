package tui

import (
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// dayNoteMin is the fewest columns the Daily list keeps for its notes
// before it adds optional columns.
const dayNoteMin = 12

// daySideMinW is the narrowest day summary beside the Daily list.
const daySideMinW = 46

// dayTable is the layout of the Daily list: the date, with its weekday
// when it fits, the day's minutes and net cost, the month-to-date minutes
// and net cost when they fit, then notes. Widths come from every day, so
// they stay put while the list scrolls or its order changes.
type dayTable struct {
	weekday, toDate bool
	// cells holds the text of each column, header first, for every day
	// in date order.
	date, minutes, net, cumMinutes, cumNet []string
	dateW, minW, netW, cumMinW, cumNetW    int
	// noteW is the widest note.
	noteW int
}

// width is the content width of a row, from the cursor through notes of
// noteW columns.
func (c dayTable) width(noteW int) int {
	n := 1 + c.dateW + 1 + c.minW + 1 + c.netW + 2 + noteW
	if c.toDate {
		n += 1 + c.cumMinW + 1 + c.cumNetW
	}
	return n
}

// dayTableFor returns the columns of the Daily list. With toDate the
// day's columns always show the day; without it they show running totals
// in cumulative mode, as the chart does.
func (m *Model) dayTableFor(weekday, toDate bool) dayTable {
	r := m.report()
	c := dayTable{weekday: weekday, toDate: toDate}
	dayTotals := func(i int) usage.Totals { return r.Days[i].Totals }
	cum := m.cumulative && !toDate
	mins, ok := seriesOf(metricMinutes, cum, r.Days, dayTotals)
	nets, _ := seriesOf(metricNet, cum, r.Days, dayTotals)
	c.date = []string{m.cat.T("column.date")}
	c.minutes = []string{m.cat.T("tui.column.minutes")}
	c.net = []string{m.cat.T("tui.column.net")}
	if cum {
		// Running totals use the month-to-date headers. In English they
		// are as narrow as the daily ones; in Japanese they are a few
		// columns wider, which the table measures like any other header.
		c.minutes[0], c.net[0] = m.cat.T("column.cum_minutes"), m.cat.T("column.cum_net")
	}
	if toDate {
		c.cumMinutes = []string{m.cat.T("column.cum_minutes")}
		c.cumNet = []string{m.cat.T("column.cum_net")}
	}
	runMins, _ := seriesOf(metricMinutes, true, r.Days, dayTotals)
	runNets, _ := seriesOf(metricNet, true, r.Days, dayTotals)
	for i := range r.Days {
		d := &r.Days[i]
		if weekday {
			c.date = append(c.date, m.dayLabel(d.Date))
		} else {
			c.date = append(c.date, m.cat.Date(d.Date))
		}
		var mn, nt, cmn, cnt string
		if ok[i] {
			mn, nt = m.minutes(mins[i]), m.usd(nets[i])
			cmn, cnt = m.minutes(runMins[i]), m.usd(runNets[i])
		}
		c.minutes = append(c.minutes, mn)
		c.net = append(c.net, nt)
		if toDate {
			c.cumMinutes = append(c.cumMinutes, cmn)
			c.cumNet = append(c.cumNet, cnt)
		}
		c.noteW = max(c.noteW, width(m.dayNote(d)))
	}
	c.noteW = max(c.noteW, width(m.cat.T("column.note")))
	c.dateW = nameWidth(c.date, 1, 1<<20)
	c.minW = nameWidth(c.minutes, 1, 1<<20)
	c.netW = nameWidth(c.net, 1, 1<<20)
	if toDate {
		c.cumMinW = nameWidth(c.cumMinutes, 1, 1<<20)
		c.cumNetW = nameWidth(c.cumNet, 1, 1<<20)
	}
	return c
}

// dailyTable picks the richest columns that fit in inner columns while
// keeping dayNoteMin columns of notes: the weekday and the month-to-date
// columns, then the weekday, which tells weekends apart in any order, then
// the month-to-date columns.
func (m *Model) dailyTable(inner int) dayTable {
	var c dayTable
	for _, opt := range [][2]bool{{true, true}, {true, false}, {false, true}, {false, false}} {
		c = m.dayTableFor(opt[0], opt[1])
		if c.width(dayNoteMin) <= inner {
			return c
		}
	}
	return c
}

// dailyListW is the width of a Daily list box with every column and its
// widest note, and compactW the width without optional columns.
func (m *Model) dailyListW() (full, compact int) {
	f := m.dayTableFor(true, true)
	c := m.dayTableFor(false, false)
	return 4 + f.width(f.noteW), 4 + c.width(c.noteW)
}

// dailyPair lays out the Daily chart and the list of days. A short, wide
// terminal puts the chart beside the list, with all columns if the chart
// keeps a column per day and with the essential ones otherwise.
func (m *Model) dailyPair(w, h int) pair {
	if m.report() == nil {
		return pairLayout(w, h, m.dayLen()+1, dayListW)
	}
	full, compact := m.dailyListW()
	if p := pairLayout(w, h, m.dayLen()+1, full); p.beside {
		return p
	}
	return pairLayout(w, h, m.dayLen()+1, compact)
}

// dailySide returns the width of the Daily list box when the selected
// day's summary fits beside a stacked list, or 0.
func (m *Model) dailySide(p pair, w int) int {
	if p.beside {
		return 0
	}
	full, _ := m.dailyListW()
	if w-full >= daySideMinW {
		return full
	}
	return 0
}

func (m *Model) dailyBody(w, h int) []string {
	if m.detail == detailDay {
		return m.dayDetailBody(w, h)
	}
	r := m.report()
	p := m.dailyPair(w, h)
	listW := p.listW
	side := m.dailySide(p, w)
	if side > 0 {
		listW = side
	}
	c := m.dailyTable(listW - 4)
	cell := func(cells []string, j, cw int) string { return padLeft(cells[j], cw) }
	cells := func(j int) string {
		s := padRight(c.date[j], c.dateW) + " " + cell(c.minutes, j, c.minW)
		if c.toDate {
			s += " " + cell(c.cumMinutes, j, c.cumMinW)
		}
		s += " " + cell(c.net, j, c.netW)
		if c.toDate {
			s += " " + cell(c.cumNet, j, c.cumNetW)
		}
		return s + "  "
	}
	lines := []string{faint(" " + cells(0) + m.cat.T("column.note"))}
	rows := m.dayRows()
	page := listRows(p.listH, 0)
	focused := m.focused() == panelDays
	for i := m.days.offset; i < min(len(rows), m.days.offset+page); i++ {
		d := &r.Days[rows[i]]
		mark := rowPlain
		if i == m.days.cursor {
			mark = rowSelected
			if d.Known() {
				mark = rowOpens // only started days have repositories to show
			}
		}
		lines = append(lines, row(mark, focused, cells(rows[i]+1)+m.dayNote(d)))
	}
	title := m.cat.T("daily.title", "month", m.cat.Month(m.period))
	title += " · " + m.dayOrder()
	list := panelBox(title, lines, listW, focused, m.rangeLabel(m.days.offset, page, len(rows)))
	if side > 0 {
		// The selected day's summary, as on Overview, fills the room beside
		// the list.
		n := boxLines(p.listH)
		sum := padLines(m.daySummaryLines(m.selectedDay(), min(dayFull, n), w-side-4), n)
		list = beside(list, box(m.cat.T("overview.day_title"), sum, w-side), side)
	}
	return m.chartAndList(p, m.metricLabel(), "", m.dayPoints(), m.selectedDay(), list, focused)
}
