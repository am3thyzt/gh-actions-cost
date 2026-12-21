package tui

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

func TestStartsOnOverviewWithOneRead(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	if m.tab != tabOverview || len(f.reads) != 1 || f.reads[0] != "2026-06 refresh=false" {
		t.Fatalf("tab = %d, reads = %v", m.tab, f.reads)
	}
	// Today is selected in Daily.
	if d := m.report().Days[m.selectedDay()]; d.Status != usage.DayProvisional {
		t.Errorf("selected day = %v", d.Date)
	}
}

func TestTabs(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "right")
	if m.tab != tabDaily {
		t.Errorf("right: tab = %d", m.tab)
	}
	press(m, "left", "left")
	if m.tab != tabCosts {
		t.Errorf("left wraps: tab = %d", m.tab)
	}
	press(m, "3")
	if m.tab != tabRepos {
		t.Errorf("3: tab = %d", m.tab)
	}
	// Tab moves the focus, not the tab.
	press(m, "tab", "shift+tab")
	if m.tab != tabRepos {
		t.Errorf("tab key: tab = %d", m.tab)
	}
	press(m, "h", "l", "l")
	if m.tab != tabCosts {
		t.Errorf("h/l: tab = %d", m.tab)
	}
}

// Local navigation never reads GitHub again.
func TestLocalNavigationDoesNotRead(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	press(m, "2", "up", "enter", "m", "g", "s", "esc", "3", "down", "enter", "esc", "s", "4", "down", "?", "?", "1", "right", "left")
	if len(f.reads) != 1 {
		t.Errorf("reads = %v, want only the first", f.reads)
	}
	press(m, "r")
	if len(f.reads) != 2 || f.reads[1] != "2026-06 refresh=true" {
		t.Errorf("after r: reads = %v", f.reads)
	}
}

func TestMonthSwitching(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	press(m, "]")
	if m.period != june || m.notice == "" || len(f.reads) != 1 {
		t.Errorf("future month: period = %v, notice = %q, reads = %v", m.period, m.notice, f.reads)
	}
	press(m, "[")
	if m.period != may || f.reads[len(f.reads)-1] != "2026-05 refresh=false" {
		t.Fatalf("previous month: period = %v, reads = %v", m.period, f.reads)
	}
	if s := screen(m); !strings.Contains(s, "2026-05 UTC") || strings.Contains(s, "Forecast") {
		t.Errorf("May screen:\n%s", s)
	}
	// Closed months select their last day.
	if d := m.report().Days[m.selectedDay()]; d.Date.Day() != 31 {
		t.Errorf("selected %v", d.Date)
	}
	// Back to June shows the report already in memory at once.
	press(m, "]")
	if m.period != june || m.report() == nil || m.report().Period != june {
		t.Errorf("back to June: %v", m.period)
	}
}

func TestMonthSwitchShowsCachedReportBeforeTheReadReturns(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "[")
	_, cmd := m.Update(keyMsg("]")) // the read has not run yet
	if m.report() == nil || m.report().Period != june || !m.current().loading {
		t.Fatalf("June not shown while reading")
	}
	run(m, cmd)
	if m.current().loading {
		t.Error("still loading")
	}
}

func TestDailyDetailRestoresRowAndScroll(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "2", "up", "up")
	before := m.days
	day := m.selectedDay()
	press(m, "enter")
	if m.detail != detailDay {
		t.Fatal("Enter did not open the day")
	}
	s := screen(m)
	if !strings.Contains(s, "Repositories on Jun 8") {
		t.Errorf("day detail:\n%s", s)
	}
	press(m, "down", "esc")
	if m.detail != detailNone || m.days != before || m.selectedDay() != day {
		t.Errorf("after Esc: detail = %d, days = %+v, want %+v", m.detail, m.days, before)
	}
}

func TestDayDetailSortsByMetricAndShares(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "2", "up", "up", "up", "up", "up", "up", "up", "up") // Jun 2
	press(m, "enter")
	rows := m.dayRepoRows()
	if len(rows) != 2 || rows[0].Name != "octo-test/demo-app" {
		t.Fatalf("rows = %+v", rows)
	}
	s := screen(m)
	if !strings.Contains(s, "Share") || !strings.Contains(s, "87%") {
		t.Errorf("shares missing:\n%s", s)
	}
}

func TestSharesHiddenAtZeroTotal(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "2", "up", "up", "up", "enter") // Jun 7: one row of zero minutes
	if d := m.report().Days[m.selectedDay()]; d.Date.Day() != 7 {
		t.Fatalf("selected %v", d.Date)
	}
	if s := screen(m); strings.Contains(s, "Share") || strings.Contains(s, "%") {
		t.Errorf("shares shown for a zero total:\n%s", s)
	}
}

func TestFutureDayHasNoDetail(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "2", "down", "enter")
	if m.detail != detailNone {
		t.Error("a future day opened a detail")
	}
}

func TestDailySortByMetric(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "2", "s")
	r := m.report()
	rows := m.dayRows()
	if r.Days[rows[0]].Date.Day() != 2 || r.Days[rows[len(rows)-1]].Known() {
		t.Errorf("first %v, last known %v", r.Days[rows[0]].Date, r.Days[rows[len(rows)-1]].Known())
	}
	press(m, "m") // by net cost: Jun 2 still first ($2.07)
	if r.Days[m.dayRows()[0]].Date.Day() != 2 {
		t.Errorf("net cost order starts with %v", r.Days[m.dayRows()[0]].Date)
	}
}

func TestRepositoriesRankAndOpenTrend(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "3")
	names := func() []string {
		var out []string
		for _, r := range m.repoRows() {
			out = append(out, r.Name)
		}
		return out
	}
	want := []string{"octo-test/demo-app", "octo-test/sample-lib", "octo-test/a-very-long-repository-name-for-trimming-tests", ""}
	if got := names(); !slices.Equal(got, want) {
		t.Errorf("by minutes = %q", got)
	}
	press(m, "s")
	want = []string{"octo-test/a-very-long-repository-name-for-trimming-tests", "octo-test/demo-app", "octo-test/sample-lib", ""}
	if got := names(); !slices.Equal(got, want) {
		t.Errorf("by name = %q (unattributed must stay last)", got)
	}
	// Sorting keeps the selected repository.
	if rows := m.repoRows(); rows[m.repos.cursor].Name != "octo-test/demo-app" {
		t.Errorf("selected after sorting = %q", rows[m.repos.cursor].Name)
	}
	press(m, "home", "enter")
	if m.detail != detailRepo || m.detailRepo != want[0] {
		t.Fatalf("detail = %d %q", m.detail, m.detailRepo)
	}
	s := screen(m)
	if !strings.Contains(s, "Days · octo-test/a-very-long-repository-name-for-trimming-tests") {
		t.Errorf("repository trend:\n%s", s)
	}
	press(m, "esc")
	if m.detail != detailNone || m.repos.cursor != 0 {
		t.Error("Esc did not return to the same row")
	}
}

func TestFullNameOfTrimmedRepository(t *testing.T) {
	m, _ := newTestModel(t, "en", 60, 16)
	press(m, "3", "down", "down")
	s := screen(m)
	if !strings.Contains(s, "…") {
		t.Errorf("long name was not trimmed:\n%s", s)
	}
	if !strings.Contains(s, "Selected:") || !strings.Contains(s, "octo-test/a-very-long-repository-name-for-trimming-tests") {
		t.Errorf("selected full name missing:\n%s", s)
	}
}

func TestQuit(t *testing.T) {
	for _, k := range []string{"q", "ctrl+c"} {
		m, _ := newTestModel(t, "en", 80, 24)
		_, cmd := m.Update(keyMsg(k))
		if cmd == nil {
			t.Fatalf("%s returned no command", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s did not quit", k)
		}
	}
	m, _ := newTestModel(t, "en", 80, 24)
	press(m, "?")
	_, cmd := m.Update(keyMsg("q"))
	if cmd == nil {
		t.Fatal("q in help returned no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("q in help did not quit")
	}
}

func TestBillingAndDashboardKeys(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	// b runs through Bubble Tea's exec path, which releases the terminal
	// before the browser starts. The model itself never opens it.
	opened := 0
	m.cfg.OpenBilling = func(io.Writer, io.Writer) error { opened++; return nil }
	_, cmd := m.Update(keyMsg("b"))
	if cmd == nil || opened != 0 {
		t.Fatalf("b: cmd = %v, opened before release = %d", cmd != nil, opened)
	}
	// TestBillingRunsWithTheTerminalReleased runs it in a real program.
	m.Update(m.billingDone(nil))
	if m.notice != "Opened GitHub Billing" || m.noticeErr {
		t.Errorf("b: notice = %q", m.notice)
	}

	// Without a dashboard, o says so.
	press(m, "o")
	if m.notice != "The web dashboard is not available yet" {
		t.Errorf("o without dashboard: %q", m.notice)
	}

	// With --no-open, o starts or reuses the server and only shows its URL.
	starts := 0
	m.cfg.StartDashboard = func() (string, error) { starts++; return "http://127.0.0.1:9876/", nil }
	press(m, "o", "o")
	if starts != 2 || m.notice != "Dashboard: http://127.0.0.1:9876/" || m.noticeErr {
		t.Errorf("o without a browser: starts = %d, notice = %q", starts, m.notice)
	}

	// Otherwise the browser opens through the exec path, after the
	// terminal is released, never from the model itself.
	opened = 0
	m.cfg.OpenDashboard = func(string, io.Writer, io.Writer) error { opened++; return nil }
	_, cmd = m.Update(keyMsg("o"))
	if cmd == nil {
		t.Fatal("o returned no command")
	}
	_, cmd = m.Update(cmd())
	if cmd == nil || opened != 0 {
		t.Fatalf("o: exec cmd = %v, opened before release = %d", cmd != nil, opened)
	}
	m.Update(m.dashboardOpened("http://127.0.0.1:9876/", nil))
	if m.notice != "Opened the dashboard: http://127.0.0.1:9876/" || m.noticeErr {
		t.Errorf("opened: notice = %q", m.notice)
	}
	m.Update(m.dashboardOpened("http://127.0.0.1:9876/", errors.New("no browser")))
	if !m.noticeErr || !strings.Contains(m.notice, "Dashboard: http://127.0.0.1:9876/") || !strings.Contains(m.notice, "no browser") {
		t.Errorf("browser failure: %q", m.notice)
	}

	// A failed start, such as a taken port, opens nothing.
	opened = 0
	m.cfg.StartDashboard = func() (string, error) { return "", errors.New("port in use") }
	press(m, "o")
	if !m.noticeErr || !strings.Contains(m.notice, "Could not open the dashboard: port in use") || opened != 0 {
		t.Errorf("failed o: %q, opened %d", m.notice, opened)
	}
}

func TestLoadingAndFailure(t *testing.T) {
	f := &fakeLoader{t: t, now: juneNow, err: errors.New("reading billing usage failed (HTTP 404)\nsecond line")}
	m, err := New(context.Background(), Config{Lang: "en", Period: june, Now: func() time.Time { return juneNow }, Load: f.load})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	cmd := m.Init()
	if s := screen(m); !strings.Contains(s, "Reading usage for 2026-06") {
		t.Errorf("loading screen:\n%s", s)
	}
	run(m, cmd)
	s := screen(m)
	for _, want := range []string{"!! Could not read usage for 2026-06", "HTTP 404", "second line", "Press r to try again"} {
		if !strings.Contains(s, want) {
			t.Errorf("failure screen lacks %q:\n%s", want, s)
		}
	}
	// A failed month is never shown as zero usage.
	if strings.Contains(s, "$0.00") || strings.Contains(s, "Runner minutes") {
		t.Errorf("failure drawn as an empty month:\n%s", s)
	}
	f.err = nil
	f.sources = map[usage.Period]*usage.Source{june: sampleSource(t)}
	press(m, "r")
	if m.report() == nil {
		t.Error("retry did not load the report")
	}
}

func TestStaleAfterFailedRefresh(t *testing.T) {
	m, f := newTestModel(t, "en", 80, 24)
	f.err = errors.New("reading billing usage failed (HTTP 502)")
	press(m, "r")
	d := m.current().data
	if d == nil || !d.Stale {
		t.Fatal("report not kept as stale")
	}
	s := screen(m)
	if !strings.Contains(s, "! stale") || !strings.Contains(s, "Showing the report read at 11:55 UTC") || !strings.Contains(s, "860") {
		t.Errorf("stale screen:\n%s", s)
	}
}

func TestReadAfterQuitIsIgnored(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := &fakeLoader{t: t, now: juneNow, sources: map[usage.Period]*usage.Source{june: sampleSource(t)}}
	m, _ := New(ctx, Config{Lang: "en", Period: june, Now: func() time.Time { return juneNow }, Load: f.load})
	cancel()
	m.Update(loadedMsg{period: june, err: context.Canceled})
	if st := m.current(); st.err != nil {
		t.Errorf("canceled read stored as a failure: %v", st.err)
	}
}

func TestResizeKeepsSelectionVisible(t *testing.T) {
	m, _ := newTestModel(t, "en", 120, 36)
	press(m, "2")
	for range 9 {
		press(m, "up")
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	rows := m.dailyRows()
	if c := m.days.cursor; c < m.days.offset || c >= m.days.offset+rows {
		t.Errorf("cursor %d outside %d+%d", c, m.days.offset, rows)
	}
	if !strings.Contains(screen(m), "›Mon, Jun 1") {
		t.Errorf("selected row not drawn:\n%s", screen(m))
	}
}

// In a running program, b releases the terminal and hands the opener the
// program's output, so nothing is written over the UI.
func TestBillingRunsWithTheTerminalReleased(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	var out syncBuffer
	got := make(chan io.Writer, 1)
	m.cfg.OpenBilling = func(stdout, stderr io.Writer) error {
		got <- stdout
		return nil
	}
	in, inW := io.Pipe()
	defer inW.Close()
	p := tea.NewProgram(m, tea.WithInput(in), tea.WithOutput(&out), tea.WithoutSignals(),
		tea.WithWindowSize(80, 24), tea.WithEnvironment([]string{"TERM=dumb"}))
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	p.Send(keyMsg("b"))
	select {
	case w := <-got:
		if w != &out {
			t.Errorf("opener got stdout %T, want the program's output", w)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the opener did not run")
	}
	p.Quit()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the program did not quit")
	}
}

// syncBuffer is a bytes.Buffer safe for the renderer and the test.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

// A failed launch says so in both languages, never with the success text,
// and escapes the error.
func TestBillingFailureNotice(t *testing.T) {
	for _, c := range []struct{ lang, failed, success string }{
		{"en", "Could not open GitHub Billing: ", "Opened GitHub Billing"},
		{"ja", "GitHub の請求ページを開けませんでした: ", "GitHub の請求ページを開きました"},
	} {
		m, _ := newTestModel(t, c.lang, 80, 24)
		m.Update(m.billingDone(errors.New("no browser\x1b[2J\nsecond line")))
		if !m.noticeErr || !strings.HasPrefix(m.notice, c.failed) || strings.Contains(m.notice, c.success) {
			t.Errorf("%s: notice = %q", c.lang, m.notice)
		}
		if strings.ContainsAny(m.notice, "\x1b\n") || !strings.Contains(m.notice, `no browser\x1b[2J`) {
			t.Errorf("%s: error not escaped: %q", c.lang, m.notice)
		}
		if s := screen(m); !strings.Contains(s, "!! "+strings.TrimSuffix(c.failed, ": ")) {
			t.Errorf("%s: failure not shown:\n%s", c.lang, s)
		}
	}
}

func TestDashboardOpensWithTheTerminalReleased(t *testing.T) {
	m, _ := newTestModel(t, "en", 80, 24)
	var out syncBuffer
	type call struct {
		url    string
		stdout io.Writer
	}
	got := make(chan call, 1)
	m.cfg.StartDashboard = func() (string, error) { return "http://127.0.0.1:9876/", nil }
	m.cfg.OpenDashboard = func(url string, stdout, _ io.Writer) error {
		got <- call{url, stdout}
		return nil
	}
	in, inW := io.Pipe()
	defer inW.Close()
	p := tea.NewProgram(m, tea.WithInput(in), tea.WithOutput(&out), tea.WithoutSignals(),
		tea.WithWindowSize(80, 24), tea.WithEnvironment([]string{"TERM=dumb"}))
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	p.Send(keyMsg("o"))
	select {
	case c := <-got:
		if c.url != "http://127.0.0.1:9876/" || c.stdout != &out {
			t.Errorf("opener got %q and stdout %T, want the URL and the program's output", c.url, c.stdout)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the opener did not run")
	}
	p.Quit()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the program did not quit")
	}
}
