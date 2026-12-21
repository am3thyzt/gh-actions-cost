package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/github"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

func dec(t *testing.T, s string) usage.NullDecimal {
	t.Helper()
	d, err := usage.ParseDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return usage.NullDecimal{Decimal: d, Valid: true}
}

func sampleReport(t *testing.T, p usage.Period) *usage.Report {
	t.Helper()
	day := p.Start().Format(time.DateOnly)
	src := &usage.Source{Items: []usage.Item{
		{Date: day, Product: "actions", SKU: "actions_linux", UnitType: "Minutes", RepositoryName: "demo-app",
			Quantity: dec(t, "12"), PricePerUnit: dec(t, "0.006"), GrossAmount: dec(t, "1.005"), DiscountAmount: dec(t, "0"), NetAmount: dec(t, "1.005")},
		{Date: day, Product: "actions", SKU: "actions_storage", UnitType: "GigabyteHours",
			Quantity: dec(t, "0.75"), GrossAmount: dec(t, "0.000225"), DiscountAmount: dec(t, "0"), NetAmount: dec(t, "0.000225")},
	}}
	r, err := usage.Build(p, testNow, src)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// reportLoader returns a loader that builds a synthetic report for any month.
func reportLoader(t *testing.T) *loader {
	t.Helper()
	return &loader{data: func(p usage.Period) (Data, error) {
		return Data{Report: sampleReport(t, p), FetchedAt: testNow}, nil
	}}
}

func TestReportRejectsCrossOriginReads(t *testing.T) {
	l := reportLoader(t)
	s := start(t, testConfig(l))
	for _, h := range []map[string]string{
		{"Origin": "https://attacker.example"},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		if res, body := do(t, s, request{path: "/api/report", header: h}); res.StatusCode != http.StatusForbidden || errorCode(t, body) != "cross_origin" {
			t.Errorf("%v = %d %s", h, res.StatusCode, body)
		}
	}
	if res, body := do(t, s, request{path: "/api/report", host: "attacker.example:" + strings.TrimPrefix(strings.TrimSuffix(s.URL(), "/"), "http://127.0.0.1:")}); res.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("rebound host = %d %s", res.StatusCode, body)
	}
	if len(l.Calls()) != 0 {
		t.Errorf("rejected reads reached the loader: %v", l.Calls())
	}
}

func TestRefreshNeedsThePage(t *testing.T) {
	l := reportLoader(t)
	s := start(t, testConfig(l))
	self := strings.TrimSuffix(s.URL(), "/")
	page := map[string]string{"Origin": self, requestedWith: requestedWithValue, "Sec-Fetch-Site": "same-origin"}

	for name, r := range map[string]request{
		"no origin":       {method: http.MethodPost, path: "/api/refresh", header: map[string]string{requestedWith: requestedWithValue}},
		"no header":       {method: http.MethodPost, path: "/api/refresh", header: map[string]string{"Origin": self}},
		"wrong header":    {method: http.MethodPost, path: "/api/refresh", header: map[string]string{"Origin": self, requestedWith: "XMLHttpRequest"}},
		"foreign origin":  {method: http.MethodPost, path: "/api/refresh", header: map[string]string{"Origin": "https://attacker.example", requestedWith: requestedWithValue}},
		"post the report": {method: http.MethodPost, path: "/api/report", header: map[string]string{}},
	} {
		if res, body := do(t, s, r); res.StatusCode != http.StatusForbidden {
			t.Errorf("%s = %d %s", name, res.StatusCode, body)
		}
	}
	if len(l.Calls()) != 0 {
		t.Fatalf("rejected refreshes read GitHub: %v", l.Calls())
	}

	// Browsers send a preflight before a cross-origin request with a custom
	// header. It is never approved.
	res, _ := do(t, s, request{method: http.MethodOptions, path: "/api/refresh", header: map[string]string{
		"Origin": "https://attacker.example", "Access-Control-Request-Method": "POST",
	}})
	if res.StatusCode == http.StatusOK || res.StatusCode == http.StatusNoContent || res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("preflight = %d, allow-origin %q", res.StatusCode, res.Header.Get("Access-Control-Allow-Origin"))
	}
	if res, _ := do(t, s, request{path: "/api/refresh"}); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /api/refresh = %d", res.StatusCode)
	}

	res, body := do(t, s, request{method: http.MethodPost, path: "/api/refresh?month=2026-05", header: page})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("refresh = %d %s", res.StatusCode, body)
	}
	if got := l.Calls(); len(got) != 1 || got[0] != (loadCall{usage.Period{Year: 2026, Month: time.May}, true}) {
		t.Errorf("calls = %v", got)
	}
}

func getReport(t *testing.T, s *Server, path string) reportJSON {
	t.Helper()
	res, body := do(t, s, request{path: path})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, res.StatusCode, body)
	}
	var r reportJSON
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatal(err)
	}
	r.raw = string(body)
	return r
}

// reportJSON decodes the parts of a report response that tests check.
type reportJSON struct {
	raw        string
	Month      string  `json:"month"`
	FetchedAt  *string `json:"fetchedAt"`
	Stale      bool    `json:"stale"`
	StaleError *apiError
	Report     struct {
		Meta struct {
			Period string `json:"period"`
			Status string `json:"status"`
		} `json:"meta"`
		Result struct {
			Summary struct {
				NetAmount *json.Number `json:"netAmount"`
			} `json:"summary"`
			Daily []struct {
				Date   string `json:"date"`
				Status string `json:"status"`
			} `json:"daily"`
		} `json:"result"`
	} `json:"report"`
	DayRepositories []struct {
		Date         string `json:"date"`
		Repositories []struct {
			Name          *string      `json:"name"`
			RunnerMinutes *json.Number `json:"runnerMinutes"`
		} `json:"repositories"`
	} `json:"dayRepositories"`
	Budget struct {
		State     string       `json:"state"`
		Target    *json.Number `json:"target"`
		Percent   *json.Number `json:"percent"`
		Remaining *json.Number `json:"remaining"`
		Excess    *json.Number `json:"excess"`
	} `json:"budget"`
	Display summaryDisplay `json:"display"`
}

func TestReportPayload(t *testing.T) {
	l := reportLoader(t)
	s := start(t, testConfig(l))
	r := getReport(t, s, "/api/report")

	if r.Month != "2026-06" || r.Report.Meta.Period != "2026-06" || r.Report.Meta.Status != "complete" {
		t.Errorf("month = %s, %s, %s", r.Month, r.Report.Meta.Period, r.Report.Meta.Status)
	}
	if r.FetchedAt == nil || *r.FetchedAt != "2026-06-10T12:00:00Z" || r.Stale {
		t.Errorf("fetchedAt = %v, stale = %v", r.FetchedAt, r.Stale)
	}
	// Amounts keep their full precision.
	if r.Report.Result.Summary.NetAmount == nil || r.Report.Result.Summary.NetAmount.String() != "1.005225" {
		t.Errorf("net = %v", r.Report.Result.Summary.NetAmount)
	}
	// Formatted like the terminal UI: half up, not floating point.
	if d := r.Display; d.NetCost == nil || *d.NetCost != "$1.01" || *d.RunnerMinutes != "12" || *d.Discounts != "$0.00" {
		t.Errorf("display = %+v", d)
	}
	if len(r.DayRepositories) != 30 || len(r.Report.Result.Daily) != 30 {
		t.Fatalf("days = %d, %d", len(r.DayRepositories), len(r.Report.Result.Daily))
	}
	first := r.DayRepositories[0]
	if first.Date != "2026-06-01" || len(first.Repositories) != 2 {
		t.Fatalf("first day = %+v", first)
	}
	if first.Repositories[0].Name == nil || *first.Repositories[0].Name != "demo-app" || first.Repositories[0].RunnerMinutes.String() != "12" {
		t.Errorf("first repository = %+v", first.Repositories[0])
	}
	if first.Repositories[1].Name != nil {
		t.Errorf("unattributed usage has a name: %q", *first.Repositories[1].Name)
	}
	if last := r.DayRepositories[29]; last.Date != "2026-06-30" || len(last.Repositories) != 0 || r.Report.Result.Daily[29].Status != "future" {
		t.Errorf("future day = %+v", last)
	}
	if r.Budget.State != "none" || r.Budget.Target != nil || r.Budget.Percent != nil {
		t.Errorf("budget without target = %+v", r.Budget)
	}
	// Only aggregated display data: no raw rows, prices or credentials.
	for _, leak := range []string{"pricePerUnit", "0.006", "product", "Authorization", "token", "octo"} {
		if strings.Contains(r.raw, leak) {
			t.Errorf("response contains %q", leak)
		}
	}
}

func TestReportBudget(t *testing.T) {
	cases := []struct {
		target                       string
		state, percent, rest, excess string
	}{
		{target: "4", state: "under", percent: "25.130625", rest: "2.994775"},
		{target: "1.005225", state: "at", percent: "100", rest: "0"},
		{target: "0.5", state: "over", percent: "201.045", excess: "0.505225"},
		{target: "0", state: "over", excess: "1.005225"},
	}
	for _, c := range cases {
		l := reportLoader(t)
		target, err := usage.ParseDecimal(c.target)
		if err != nil {
			t.Fatal(err)
		}
		l.data = func(p usage.Period) (Data, error) {
			return Data{Report: sampleReport(t, p), Target: &target}, nil
		}
		s := start(t, testConfig(l))
		b := getReport(t, s, "/api/report").Budget
		str := func(n *json.Number) string {
			if n == nil {
				return ""
			}
			return n.String()
		}
		if b.State != c.state || str(b.Target) != c.target || str(b.Percent) != c.percent || str(b.Remaining) != c.rest || str(b.Excess) != c.excess {
			t.Errorf("target %s: budget = %s target=%s percent=%s remaining=%s excess=%s", c.target, b.State, str(b.Target), str(b.Percent), str(b.Remaining), str(b.Excess))
		}
	}
}

func TestReportMonthsAreIsolated(t *testing.T) {
	l := reportLoader(t)
	may := usage.Period{Year: 2026, Month: time.May}
	l.data = func(p usage.Period) (Data, error) {
		if p == may {
			return Data{}, &github.AccessError{Host: "github.com", Action: "reading billing usage", Status: 403, RateLimited: true}
		}
		return Data{Report: sampleReport(t, p)}, nil
	}
	s := start(t, testConfig(l))

	if r := getReport(t, s, "/api/report?month=2026-04"); r.Month != "2026-04" || r.DayRepositories[0].Date != "2026-04-01" {
		t.Errorf("April = %s, %s", r.Month, r.DayRepositories[0].Date)
	}
	// A failed month is an error, never another month or an empty report.
	res, body := do(t, s, request{path: "/api/report?month=2026-05"})
	if res.StatusCode != http.StatusBadGateway || errorCode(t, body) != "rate_limited" {
		t.Errorf("failed May = %d %s", res.StatusCode, body)
	}
	if strings.Contains(string(body), "2026-04") || strings.Contains(string(body), "demo-app") {
		t.Errorf("failed month shows other data: %s", body)
	}
	want := []loadCall{{usage.Period{Year: 2026, Month: time.April}, false}, {may, false}}
	if got := l.Calls(); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("calls = %v", got)
	}
}

func TestReportRejectsInvalidMonths(t *testing.T) {
	l := reportLoader(t)
	s := start(t, testConfig(l))
	for path, code := range map[string]string{
		"/api/report?month=2026-13":               "invalid_month",
		"/api/report?month=2026-6":                "invalid_month",
		"/api/report?month=":                      "invalid_month",
		"/api/report?month=2026-06&month=2026-05": "invalid_month",
		"/api/report?month=0000-01":               "future_month",
		"/api/report?month=2026-07":               "future_month",
		"/api/report?month=%E2%80%AE2026-06":      "invalid_month",
	} {
		res, body := do(t, s, request{path: path})
		if res.StatusCode != http.StatusBadRequest || errorCode(t, body) != code {
			t.Errorf("%s = %d %s", path, res.StatusCode, body)
		}
	}
	if len(l.Calls()) != 0 {
		t.Errorf("invalid months read GitHub: %v", l.Calls())
	}
}

func TestReportErrorsAndStaleData(t *testing.T) {
	cases := map[string]struct {
		err  error
		code string
	}{
		"auth":          {&github.AuthError{Host: "github.com"}, "auth"},
		"missing scope": {&github.AccessError{Host: "github.com", Action: "reading billing usage", Status: 404, MissingScope: "user"}, "missing_scope"},
		"access":        {&github.AccessError{Host: "github.com", Action: "reading billing usage", Status: 404}, "access"},
		"network":       {errors.New("github: reading billing usage failed: connection refused"), "read_failed"},
		"timeout":       {context.DeadlineExceeded, "timeout"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			l := reportLoader(t)
			l.data = func(usage.Period) (Data, error) { return Data{}, c.err }
			s := start(t, testConfig(l))
			res, body := do(t, s, request{path: "/api/report"})
			if res.StatusCode != http.StatusBadGateway || errorCode(t, body) != c.code {
				t.Errorf("= %d %s", res.StatusCode, body)
			}
			var e errorResponse
			_ = json.Unmarshal(body, &e)
			if strings.Contains(e.Error.Message, "\n") {
				t.Errorf("message has several lines: %q", e.Error.Message)
			}

			// The same failure on a refresh keeps the earlier report.
			l.data = func(p usage.Period) (Data, error) {
				return Data{Report: sampleReport(t, p), FetchedAt: testNow.Add(-time.Hour), Stale: true, StaleErr: c.err}, nil
			}
			r := getReport(t, s, "/api/report")
			if !r.Stale || r.StaleError == nil || r.StaleError.Code != c.code || *r.FetchedAt != "2026-06-10T11:00:00Z" {
				t.Errorf("stale = %v %+v %v", r.Stale, r.StaleError, r.FetchedAt)
			}
		})
	}
}

func TestReportReadsThroughTheLoaderEachTime(t *testing.T) {
	// The server keeps no report cache of its own: every read goes through
	// the loader, which shares the GitHub client's snapshots with the TUI,
	// and a plain read never asks for a refresh.
	n := 0
	l := reportLoader(t)
	l.data = func(p usage.Period) (Data, error) {
		n++
		r := sampleReport(t, p)
		return Data{Report: r, FetchedAt: testNow.Add(time.Duration(n) * time.Minute)}, nil
	}
	s := start(t, testConfig(l))
	a := getReport(t, s, "/api/report")
	b := getReport(t, s, "/api/report")
	if *a.FetchedAt == *b.FetchedAt {
		t.Errorf("the second read did not reach the loader")
	}
	for _, c := range l.Calls() {
		if c.refresh {
			t.Errorf("a plain read asked for a refresh: %v", l.Calls())
		}
	}
}

func TestShutdownCancelsReadsInProgress(t *testing.T) {
	l := reportLoader(t)
	l.block = make(chan struct{})
	l.seen = make(chan error, 1)
	ln, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Serve(testConfig(l), ln)
	if err != nil {
		t.Fatal(err)
	}
	port := s.Port()

	done := make(chan struct{})
	go func() {
		defer close(done)
		res, err := http.Get(s.URL() + "api/report")
		if err == nil {
			res.Body.Close()
		}
	}()
	for len(l.Calls()) == 0 {
		time.Sleep(5 * time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown = %v", err)
	}
	select {
	case err := <-l.seen:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("read ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the read in progress was not canceled")
	}
	<-done
	select {
	case <-s.Done():
	default:
		t.Error("Done is open after Shutdown")
	}

	again, err := Listen(port)
	if err != nil {
		t.Fatalf("port %d was not released: %v", port, err)
	}
	again.Close()
	if _, err := http.Get(s.URL()); err == nil {
		t.Error("the server still answers after Shutdown")
	}
}
