package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

const usagePath = "/users/octo-test/settings/billing/usage"

var (
	june = usage.Period{Year: 2026, Month: time.June}
	may  = usage.Period{Year: 2026, Month: time.May}
)

// fakeAPI is an in-memory GitHub API. It records every request.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func billingAPI(t *testing.T) http.HandlerFunc {
	page := fixture(t, "usage-2026-06.json")
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			serveUser(w)
		case usagePath:
			etag := `"etag-` + r.URL.Query().Get("year") + "-" + r.URL.Query().Get("month") + `"`
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			body := page
			if r.URL.Query().Get("month") != "6" {
				body = []byte(`{"usageItems":[]}`)
			}
			writeJSON(w, http.StatusOK, body, map[string]string{"ETag": etag})
		default:
			http.NotFound(w, r)
		}
	}
}

func TestColdReadsAndReuse(t *testing.T) {
	f := &fakeAPI{handle: billingAPI(t)}
	c, _ := newTestClient(t, f)
	ctx := context.Background()

	s, err := c.Usage(ctx, june, false)
	if err != nil {
		t.Fatal(err)
	}
	if n := f.count(); n != 2 {
		t.Fatalf("cold read made %d requests, want 2", n)
	}
	if s.Stale || s.Err != nil || s.Account.ID != testID || s.Account.Login != testLogin || s.Account.Host != "github.com" {
		t.Errorf("snapshot = %+v", s)
	}
	if len(s.Source.Items) != 3 || len(s.Source.Gaps) != 0 {
		t.Errorf("items = %d, gaps = %v", len(s.Source.Items), s.Source.Gaps)
	}
	for _, r := range f.requests {
		if got := r.Header.Get("Authorization"); got != "token "+testToken {
			t.Errorf("%s Authorization = %q", r.URL.Path, got)
		}
		if r.URL.Host != "api.github.com" {
			t.Errorf("request host = %s", r.URL.Host)
		}
	}
	q := f.last().URL.Query()
	if q.Get("year") != "2026" || q.Get("month") != "6" {
		t.Errorf("query = %v", q)
	}

	// Local selections and view switches reuse the snapshot.
	for range 3 {
		if _, err := c.Usage(ctx, june, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Account(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.count(); n != 2 {
		t.Errorf("reuse made %d requests, want 2", n)
	}

	// A new month costs one more read and no identity lookup.
	if _, err := c.Usage(ctx, may, false); err != nil {
		t.Fatal(err)
	}
	if n := f.count(); n != 3 {
		t.Errorf("new month made %d requests total, want 3", n)
	}

	for _, r := range f.requests {
		if r.URL.Path != "/user" && r.URL.Path != usagePath {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}

	r, err := usage.Build(june, time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC), s.Source)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != usage.StatusComplete || r.IgnoredRows != 1 || r.Summary.Minutes.Value.String() != "12" {
		t.Errorf("report status=%s ignored=%d minutes=%s", r.Status, r.IgnoredRows, r.Summary.Minutes.Value)
	}
}

func TestRefreshRevalidates(t *testing.T) {
	f := &fakeAPI{handle: billingAPI(t)}
	c, clk := newTestClient(t, f)
	ctx := context.Background()
	first, err := c.Usage(ctx, june, false)
	if err != nil {
		t.Fatal(err)
	}

	clk.advance(time.Minute)
	s, err := c.Usage(ctx, june, true)
	if err != nil {
		t.Fatal(err)
	}
	if n := f.count(); n != 3 {
		t.Fatalf("refresh made %d requests total, want 3", n)
	}
	if got := f.last().Header.Get("If-None-Match"); got != `"etag-2026-6"` {
		t.Errorf("If-None-Match = %q", got)
	}
	if len(s.Source.Items) != len(first.Source.Items) || s.Stale {
		t.Errorf("304 snapshot = %+v", s)
	}
	if !s.FetchedAt.Equal(clk.now()) {
		t.Errorf("FetchedAt = %v, want %v", s.FetchedAt, clk.now())
	}
}

func TestFreshnessWindows(t *testing.T) {
	f := &fakeAPI{handle: billingAPI(t)}
	c, clk := newTestClient(t, f)
	ctx := context.Background()
	mustUsage(t, c, june)
	mustUsage(t, c, may)
	base := f.count()

	clk.advance(14 * time.Minute)
	mustUsage(t, c, june)
	mustUsage(t, c, may)
	if f.count() != base {
		t.Fatalf("requests within freshness window: %d", f.count()-base)
	}

	clk.advance(2 * time.Minute) // current month is now older than 15 minutes
	mustUsage(t, c, june)
	mustUsage(t, c, may)
	if f.count() != base+1 {
		t.Fatalf("after 16 minutes: %d requests, want 1", f.count()-base)
	}

	clk.advance(24 * time.Hour) // closed month expires too
	if _, err := c.Usage(ctx, may, false); err != nil {
		t.Fatal(err)
	}
	if f.count() != base+2 {
		t.Fatalf("after a day: %d requests, want 2", f.count()-base)
	}
}

func mustUsage(t *testing.T, c *Client, p usage.Period) *Snapshot {
	t.Helper()
	s, err := c.Usage(context.Background(), p, false)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func pagedAPI(t *testing.T, next string, page2 http.HandlerFunc) http.HandlerFunc {
	p1 := fixture(t, "usage-2026-06.json")
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/user":
			serveUser(w)
		case r.URL.Path == usagePath && r.URL.Query().Get("page") == "":
			writeJSON(w, http.StatusOK, p1, map[string]string{
				"Link": `<` + next + `>; rel="next", <` + next + `>; rel="last"`,
			})
		default:
			page2(w, r)
		}
	}
}

func TestPagination(t *testing.T) {
	next := "https://api.github.com" + usagePath + "?year=2026&month=6&page=2"
	p2 := fixture(t, "usage-2026-06-page2.json")
	f := &fakeAPI{}
	f.handle = pagedAPI(t, next, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, p2, nil)
	})
	c, _ := newTestClient(t, f)
	s := mustUsage(t, c, june)
	if n := f.count(); n != 3 {
		t.Fatalf("requests = %d, want 3", n)
	}
	if got := f.last().URL.Query().Get("page"); got != "2" {
		t.Errorf("second page query = %q", got)
	}
	if got := f.last().Header.Get("Authorization"); got != "token "+testToken {
		t.Errorf("second page Authorization = %q", got)
	}
	if len(s.Source.Items) != 4 || len(s.Source.Gaps) != 0 {
		t.Errorf("items = %d, gaps = %v", len(s.Source.Items), s.Source.Gaps)
	}
}

func TestNextLinkToAnotherOriginIsNotFollowed(t *testing.T) {
	for _, next := range []string{
		"https://attacker.example/steal?page=2",
		"http://api.github.com" + usagePath + "?page=2",
		"https://user:pass@api.github.com" + usagePath + "?page=2",
		"/relative?page=2",
	} {
		f := &fakeAPI{}
		f.handle = pagedAPI(t, next, func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("followed %s", r.URL)
		})
		c, _ := newTestClient(t, f)
		s := mustUsage(t, c, june)
		if f.count() != 2 {
			t.Errorf("%s: requests = %d", next, f.count())
		}
		if len(s.Source.Gaps) != 1 || s.Source.Gaps[0].Code != GapInvalidNextLink {
			t.Errorf("%s: gaps = %v", next, s.Source.Gaps)
		}
	}
}

func TestLaterPageFailureIsPartial(t *testing.T) {
	next := "https://api.github.com" + usagePath + "?year=2026&month=6&page=2"
	f := &fakeAPI{}
	f.handle = pagedAPI(t, next, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusBadGateway, []byte(`{"message":"Server Error"}`), nil)
	})
	c, _ := newTestClient(t, f)
	s := mustUsage(t, c, june)
	if len(s.Source.Items) != 3 || len(s.Source.Gaps) != 1 || s.Source.Gaps[0].Code != GapPageFailed {
		t.Fatalf("items = %d, gaps = %v", len(s.Source.Items), s.Source.Gaps)
	}
	r, err := usage.Build(june, time.Date(2026, time.June, 10, 0, 0, 0, 0, time.UTC), s.Source)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != usage.StatusPartial || len(r.Warnings) == 0 || r.Warnings[0].Code != usage.WarningPartialReport {
		t.Errorf("status = %s, warnings = %+v", r.Status, r.Warnings)
	}
}

func TestPageLimit(t *testing.T) {
	f := &fakeAPI{}
	f.handle = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			serveUser(w)
			return
		}
		n := 0
		fmt.Sscan(r.URL.Query().Get("page"), &n)
		next := fmt.Sprintf("https://api.github.com%s?page=%d", usagePath, n+1)
		writeJSON(w, http.StatusOK, []byte(`{"usageItems":[]}`), map[string]string{"Link": `<` + next + `>; rel="next"`})
	}
	c, _ := newTestClient(t, f)
	s := mustUsage(t, c, june)
	if f.count() != 1+maxPages {
		t.Errorf("requests = %d, want %d", f.count(), 1+maxPages)
	}
	if len(s.Source.Gaps) != 1 || s.Source.Gaps[0].Code != GapPageLimit {
		t.Errorf("gaps = %v", s.Source.Gaps)
	}
}

func TestFailureWithoutSnapshotIsAnError(t *testing.T) {
	f := &fakeAPI{}
	f.handle = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			serveUser(w)
			return
		}
		writeJSON(w, http.StatusInternalServerError, []byte(`{"message":"boom"}`), nil)
	}
	c, _ := newTestClient(t, f)
	s, err := c.Usage(context.Background(), june, false)
	if err == nil || s != nil {
		t.Fatalf("Usage = %+v, %v; want error", s, err)
	}
}

func TestStaleFallbackSameKeyOnly(t *testing.T) {
	f := &fakeAPI{handle: billingAPI(t)}
	c, clk := newTestClient(t, f)
	ctx := context.Background()
	good := mustUsage(t, c, june)

	f.set(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusServiceUnavailable, []byte(`{"message":"unavailable"}`), nil)
	})
	clk.advance(time.Minute)
	s, err := c.Usage(ctx, june, true)
	if err != nil {
		t.Fatalf("refresh with a snapshot returned error %v", err)
	}
	if !s.Stale || s.Err == nil {
		t.Errorf("snapshot not marked stale: %+v", s)
	}
	if len(s.Source.Items) != len(good.Source.Items) || !s.FetchedAt.Equal(good.FetchedAt) {
		t.Errorf("stale snapshot differs from the earlier read")
	}

	// Another month has no snapshot, so its failure is an error.
	if s, err := c.Usage(ctx, may, false); err == nil {
		t.Errorf("other month returned %+v without error", s)
	}

	// A snapshot of another account is never used for this one.
	c.cache[cacheKey{host: "github.com", id: testID + 1, period: may}] = &entry{source: &usage.Source{}}
	c.cache[cacheKey{host: "ghes.example.test", id: testID, period: may}] = &entry{source: &usage.Source{}}
	if s, err := c.Usage(ctx, may, false); err == nil {
		t.Errorf("other account's snapshot was used: %+v", s)
	}
}

func TestConcurrentReadsShareOneFetch(t *testing.T) {
	f := &fakeAPI{handle: billingAPI(t)}
	c, _ := newTestClient(t, f)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := c.Usage(context.Background(), june, false); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if f.count() != 2 {
		t.Errorf("requests = %d, want 2", f.count())
	}
}

func TestDecodePage(t *testing.T) {
	body := `{"usageItems":[
		{"date":"2026-06-01","product":"actions","sku":"actions_linux","unitType":"Minutes","quantity":"12","grossAmount":0.1,"discountAmount":0,"netAmount":0.1},
		{"date":"2026-06-01","product":"actions","sku":"actions_linux","unitType":"Minutes","quantity":3,"grossAmount":null,"discountAmount":0,"netAmount":{}},
		[1,2,3],
		"row",
		{"date":"2026-06-01","sku":"actions_linux","unitType":"Minutes","quantity":1},
		{"date":"2026-06-01","product":"actions","sku":7,"unitType":"Minutes","quantity":1},
		{"date":"2026-06-01","product":"actions","sku":"actions_linux","unitType":"Minutes","quantity":1,"grossAmount":0,"discountAmount":0,"netAmount":0,"repositoryName":null}
	]}`
	items, invalid, err := decodePage([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || invalid != 4 {
		t.Fatalf("items = %d, invalid = %d", len(items), invalid)
	}
	if items[0].Quantity.Valid {
		t.Error("string quantity should be unknown")
	}
	if !items[0].GrossAmount.Valid || items[0].GrossAmount.Decimal.String() != "0.1" {
		t.Errorf("gross = %+v", items[0].GrossAmount)
	}
	if items[1].GrossAmount.Valid || items[1].NetAmount.Valid || !items[1].Quantity.Valid {
		t.Errorf("null/object amounts should be unknown: %+v", items[1])
	}
	if items[2].RepositoryName != "" {
		t.Errorf("null repository = %q", items[2].RepositoryName)
	}

	for _, bad := range []string{`{`, `[]`, `{}`, `{"usageItems":null}`, `{"usageItems":{}}`} {
		if _, _, err := decodePage([]byte(bad)); err == nil {
			t.Errorf("decodePage(%s) succeeded", bad)
		}
	}
}

func TestInvalidRowsMakeReportPartial(t *testing.T) {
	f := &fakeAPI{}
	f.handle = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			serveUser(w)
			return
		}
		writeJSON(w, http.StatusOK, []byte(`{"usageItems":[{"date":"2026-06-01","product":"actions","sku":"a","unitType":"Minutes","quantity":"5","grossAmount":0,"discountAmount":0,"netAmount":0},42]}`), nil)
	}
	c, _ := newTestClient(t, f)
	s := mustUsage(t, c, june)
	r, err := usage.Build(june, time.Date(2026, time.June, 10, 0, 0, 0, 0, time.UTC), s.Source)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != usage.StatusPartial || !r.Summary.Minutes.Unknown {
		t.Errorf("status = %s, minutes unknown = %v", r.Status, r.Summary.Minutes.Unknown)
	}
	codes := map[usage.WarningCode]bool{}
	for _, w := range r.Warnings {
		codes[w.Code] = true
	}
	if !codes[usage.WarningPartialReport] || !codes[usage.WarningUnknownValue] {
		t.Errorf("warnings = %+v", r.Warnings)
	}
}

func TestNextLinkParsing(t *testing.T) {
	cases := map[string]string{
		``: "",
		`<https://api.github.com/x?page=2>; rel="next"`:                      "https://api.github.com/x?page=2",
		`<https://a/x?page=1>; rel="prev", <https://a/x?page=3>; rel="next"`: "https://a/x?page=3",
		`<https://a/x?page=9>; rel="last"`:                                   "",
		`<https://a/x?page=2>;rel=next`:                                      "https://a/x?page=2",
		`https://a/x?page=2; rel="next"`:                                     "",
		`<https://a/x?page=2>; rel="nextish"`:                                "",
	}
	for in, want := range cases {
		h := http.Header{}
		if in != "" {
			h.Set("Link", in)
		}
		if got := nextLink(h); got != want {
			t.Errorf("nextLink(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBillingAccessError(t *testing.T) {
	f := &fakeAPI{}
	f.handle = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			serveUser(w)
			return
		}
		writeJSON(w, http.StatusNotFound, []byte(`{"message":"Not Found"}`), map[string]string{
			"X-OAuth-Scopes": "repo", "X-Accepted-OAuth-Scopes": "user",
		})
	}
	c, _ := newTestClient(t, f)
	_, err := c.Usage(context.Background(), june, false)
	var ae *AccessError
	if !errors.As(err, &ae) || ae.MissingScope != "user" || ae.Action != "reading billing usage" {
		t.Fatalf("err = %v", err)
	}
	for _, s := range []string{testToken, usagePath, testLogin} {
		if strings.Contains(err.Error(), s) {
			t.Errorf("message contains %q", s)
		}
	}
}

func TestCanceledLaterPageCachesNothing(t *testing.T) {
	next := "https://api.github.com" + usagePath + "?year=2026&month=6&page=2"
	p2 := fixture(t, "usage-2026-06-page2.json")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fakeAPI{}
	f.handle = pagedAPI(t, next, func(w http.ResponseWriter, r *http.Request) {
		cancel() // the caller gives up while page 2 is loading
		writeJSON(w, http.StatusBadGateway, []byte(`{"message":"Server Error"}`), nil)
	})
	c, _ := newTestClient(t, f)
	s, err := c.Usage(ctx, june, false)
	if !errors.Is(err, context.Canceled) || s != nil {
		t.Fatalf("Usage = %+v, %v; want context.Canceled", s, err)
	}
	if n := len(c.cache); n != 0 {
		t.Fatalf("cache entries after cancel = %d, want 0", n)
	}

	// The next read starts over and returns the whole month.
	f.set(pagedAPI(t, next, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, p2, nil)
	}))
	got := mustUsage(t, c, june)
	if len(got.Source.Items) != 4 || len(got.Source.Gaps) != 0 {
		t.Errorf("items = %d, gaps = %v; want the whole month", len(got.Source.Items), got.Source.Gaps)
	}
}

func TestCanceledRefreshIsNotStale(t *testing.T) {
	f := &fakeAPI{handle: billingAPI(t)}
	c, _ := newTestClient(t, f)
	good := mustUsage(t, c, june)

	ctx, cancel := context.WithCancel(context.Background())
	f.set(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		writeJSON(w, http.StatusBadGateway, []byte(`{"message":"Server Error"}`), nil)
	})
	s, err := c.Usage(ctx, june, true)
	if !errors.Is(err, context.Canceled) || s != nil {
		t.Fatalf("Usage = %+v, %v; want context.Canceled", s, err)
	}
	f.set(billingAPI(t))
	again := mustUsage(t, c, june)
	if again.Stale || !again.FetchedAt.Equal(good.FetchedAt) {
		t.Errorf("cached snapshot changed after a canceled refresh: %+v", again)
	}
}

func TestPartialSnapshotHasShortWindow(t *testing.T) {
	next := "https://api.github.com" + usagePath + "?year=2026&month=6&page=2"
	f := &fakeAPI{}
	f.handle = pagedAPI(t, next, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusBadGateway, []byte(`{"message":"Server Error"}`), nil)
	})
	c, clk := newTestClient(t, f)
	mustUsage(t, c, june)
	base := f.count()

	clk.advance(30 * time.Second)
	mustUsage(t, c, june)
	if f.count() != base {
		t.Fatalf("partial snapshot re-read within a minute: %d requests", f.count()-base)
	}
	clk.advance(time.Minute)
	mustUsage(t, c, june)
	if f.count() == base {
		t.Fatal("partial snapshot was reused after a minute")
	}
}

func TestWindowFollowsFetchMonth(t *testing.T) {
	f := &fakeAPI{handle: billingAPI(t)}
	c, clk := newTestClient(t, f)
	// June 30, 23:50 UTC: June is still the current month.
	clk.advance(20*24*time.Hour + 11*time.Hour + 50*time.Minute)
	mustUsage(t, c, june)
	base := f.count()

	// July 1, 00:10 UTC. June has closed, but this snapshot was read while it
	// was current, so it keeps the 15-minute window rather than 24 hours.
	clk.advance(20 * time.Minute)
	mustUsage(t, c, june)
	if f.count() != base+1 {
		t.Fatalf("requests after the month closed = %d, want 1", f.count()-base)
	}

	// The new read happened after June closed, so it is kept for a day.
	clk.advance(time.Hour)
	mustUsage(t, c, june)
	if f.count() != base+1 {
		t.Fatalf("closed-month snapshot re-read after an hour: %d", f.count()-base-1)
	}
}
