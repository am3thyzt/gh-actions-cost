package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

const (
	// maxPages stops a runaway chain of next-page links.
	maxPages = 50
	// maxPageSize bounds one response body.
	maxPageSize = 32 << 20
	// currentTTL and closedTTL are how long a snapshot is reused without a
	// request when the month was current or already closed at fetch time.
	// partialTTL applies to a snapshot with gaps, so a partial report is
	// retried soon whatever its month.
	currentTTL = 15 * time.Minute
	closedTTL  = 24 * time.Hour
	partialTTL = time.Minute
)

// Gap codes recorded in usage.Source when part of a month could not be read.
const (
	// GapPageFailed means a later page failed after the first succeeded.
	GapPageFailed = "page_failed"
	// GapInvalidRow means a page held rows that could not be decoded.
	GapInvalidRow = "invalid_row"
	// GapInvalidNextLink means a next-page link pointed outside the API
	// origin and was not followed.
	GapInvalidNextLink = "invalid_next_link"
	// GapPageLimit means more than maxPages pages were linked.
	GapPageLimit = "page_limit"
)

// Snapshot is a monthly report read for one account. Its Source must not be
// modified.
type Snapshot struct {
	Account Account
	Period  usage.Period
	Source  *usage.Source
	// FetchedAt is when the report was last read or revalidated.
	FetchedAt time.Time
	// Stale is true when the latest read failed and this snapshot is an
	// earlier read of the same host, account and month.
	Stale bool
	// Err is the failure that made the snapshot stale.
	Err error
}

type cacheKey struct {
	host   string
	id     int64
	period usage.Period
}

type page struct {
	path  string // as requested: relative for the first page
	etag  string
	next  string
	items []usage.Item
	gaps  []usage.Gap
}

type entry struct {
	account   Account
	pages     []page
	gaps      []usage.Gap // failures after the last read page
	source    *usage.Source
	fetchedAt time.Time
}

// snapshotCache holds the latest snapshot per host, account and UTC month.
// It never mixes snapshots across keys.
type snapshotCache map[cacheKey]*entry

func (e *entry) snapshot(p usage.Period) *Snapshot {
	return &Snapshot{Account: e.account, Period: p, Source: e.source, FetchedAt: e.fetchedAt}
}

// Usage returns the authenticated user's monthly report for p.
//
// A snapshot younger than its freshness window is reused without a request
// unless refresh is set. The window is 15 minutes when the month was still
// current at fetch time, 24 hours when it had already closed, and one minute
// for a partial snapshot. Otherwise the report is revalidated with the stored ETags,
// and an HTTP 304 reuses the same rows. If the read fails and an earlier
// snapshot exists for the same host, account and month, Usage returns it
// marked Stale with the failure in Err. Without one, it returns the error;
// a failed month is never reported as empty.
//
// A failure after the first page returns the rows read so far with a gap, so
// the report is partial. If ctx ends during a read, Usage returns ctx.Err(),
// caches nothing and does not fall back to a stale snapshot.
func (c *Client) Usage(ctx context.Context, p usage.Period, refresh bool) (*Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	acct, err := c.accountLocked(ctx)
	if err != nil {
		return nil, err
	}
	key := cacheKey{host: acct.Host, id: acct.ID, period: p}
	prev := c.cache[key]
	now := c.now()
	if prev != nil && !refresh && now.Sub(prev.fetchedAt) < prev.ttl(p) {
		return prev.snapshot(p), nil
	}
	e, err := c.fetch(ctx, acct, p, prev)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if prev != nil {
			s := prev.snapshot(p)
			s.Stale, s.Err = true, err
			return s, nil
		}
		return nil, err
	}
	e.fetchedAt = now
	c.cache[key] = e
	return e.snapshot(p), nil
}

// ttl is the freshness window of e as a snapshot of p. It depends on when e
// was fetched, not on the current time, so a month read while it was still
// current keeps the short window after the month ends.
func (e *entry) ttl(p usage.Period) time.Duration {
	switch {
	case len(e.source.Gaps) > 0:
		return partialTTL
	case usage.PeriodOf(e.fetchedAt.UTC()) == p:
		return currentTTL
	default:
		return closedTTL
	}
}

func (c *Client) fetch(ctx context.Context, acct Account, p usage.Period, prev *entry) (*entry, error) {
	next := fmt.Sprintf("users/%s/settings/billing/usage?year=%d&month=%d", url.PathEscape(acct.Login), p.Year, int(p.Month))
	e := &entry{account: acct}
	var origin *url.URL
	for i := 0; next != ""; i++ {
		if i == maxPages {
			e.gaps = append(e.gaps, usage.Gap{Code: GapPageLimit})
			break
		}
		var cached *page
		if prev != nil && i < len(prev.pages) && prev.pages[i].path == next {
			cached = &prev.pages[i]
		}
		pg, reqURL, err := c.readPage(ctx, next, cached)
		if err != nil {
			// A canceled read is not a partial report. Returning the
			// context error keeps the rows read so far out of the cache.
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if i == 0 {
				return nil, err
			}
			e.gaps = append(e.gaps, usage.Gap{Code: GapPageFailed})
			break
		}
		if origin == nil {
			origin = reqURL
		}
		e.pages = append(e.pages, pg)
		next = pg.next
		if next != "" && !sameOrigin(origin, next) {
			e.gaps = append(e.gaps, usage.Gap{Code: GapInvalidNextLink})
			break
		}
	}

	src := &usage.Source{}
	for _, pg := range e.pages {
		src.Items = append(src.Items, pg.items...)
		src.Gaps = append(src.Gaps, pg.gaps...)
	}
	src.Gaps = append(src.Gaps, e.gaps...)
	e.source = src
	return e, nil
}

// readPage requests one page. With a cached page, it sends If-None-Match and
// reuses the cached rows on HTTP 304.
func (c *Client) readPage(ctx context.Context, path string, cached *page) (page, *url.URL, error) {
	const action = "reading billing usage"
	rctx := ctx
	if cached != nil && cached.etag != "" {
		rctx = context.WithValue(ctx, etagKey{}, cached.etag)
	}
	resp, err := c.rest.RequestWithContext(rctx, http.MethodGet, path, nil)
	if err != nil {
		var he *api.HTTPError
		if errors.As(err, &he) && he.StatusCode == http.StatusNotModified && cached != nil {
			return *cached, he.RequestURL, nil
		}
		return page{}, nil, c.classify(err, action)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPageSize+1))
	if err != nil {
		return page{}, nil, fmt.Errorf("github: %s failed: %w", action, err)
	}
	if len(b) > maxPageSize {
		return page{}, nil, fmt.Errorf("github: %s failed: the response is larger than %d bytes", action, maxPageSize)
	}
	items, invalid, err := decodePage(b)
	if err != nil {
		return page{}, nil, fmt.Errorf("github: %s failed: %w", action, err)
	}
	pg := page{
		path:  path,
		etag:  resp.Header.Get("ETag"),
		next:  nextLink(resp.Header),
		items: items,
	}
	if invalid > 0 {
		pg.gaps = []usage.Gap{{Code: GapInvalidRow}}
	}
	return pg, resp.Request.URL, nil
}

// decodePage decodes a report page. A row that is not an object, lacks a
// product or has a non-string text field is skipped and counted as invalid.
// A numeric field that is missing, null or not a JSON number (for example a
// number sent as a string) is kept as an unknown value, so the row still
// counts and its totals are marked unknown rather than guessed.
func decodePage(b []byte) (items []usage.Item, invalid int, err error) {
	var body struct {
		UsageItems *[]json.RawMessage `json:"usageItems"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		return nil, 0, errors.New("the response is not a usage report")
	}
	if body.UsageItems == nil {
		return nil, 0, errors.New("the response has no usageItems")
	}
	items = make([]usage.Item, 0, len(*body.UsageItems))
	for _, raw := range *body.UsageItems {
		it, ok := decodeItem(raw)
		if !ok {
			invalid++
			continue
		}
		items = append(items, it)
	}
	return items, invalid, nil
}

func decodeItem(raw json.RawMessage) (usage.Item, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return usage.Item{}, false
	}
	ok := true
	str := func(k string) string {
		v, found := m[k]
		if !found || string(v) == "null" {
			return ""
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			ok = false
		}
		return s
	}
	num := func(k string) usage.NullDecimal {
		var n usage.NullDecimal
		if v, found := m[k]; found && n.UnmarshalJSON(v) != nil {
			return usage.NullDecimal{}
		}
		return n
	}
	it := usage.Item{
		Date:           str("date"),
		Product:        str("product"),
		SKU:            str("sku"),
		UnitType:       str("unitType"),
		RepositoryName: str("repositoryName"),
		Quantity:       num("quantity"),
		PricePerUnit:   num("pricePerUnit"),
		GrossAmount:    num("grossAmount"),
		DiscountAmount: num("discountAmount"),
		NetAmount:      num("netAmount"),
	}
	if strings.TrimSpace(it.Product) == "" {
		ok = false
	}
	return it, ok
}

// nextLink returns the rel="next" target of a Link header, or "".
func nextLink(h http.Header) string {
	for _, v := range h.Values("Link") {
		for _, part := range strings.Split(v, ",") {
			segs := strings.Split(part, ";")
			target := strings.TrimSpace(segs[0])
			if !strings.HasPrefix(target, "<") || !strings.HasSuffix(target, ">") {
				continue
			}
			for _, param := range segs[1:] {
				k, val, _ := strings.Cut(strings.TrimSpace(param), "=")
				if strings.EqualFold(strings.TrimSpace(k), "rel") && strings.Trim(strings.TrimSpace(val), `"`) == "next" {
					return target[1 : len(target)-1]
				}
			}
		}
	}
	return ""
}

// sameOrigin reports whether raw is an absolute URL with the scheme and host
// of origin and no user information. Only such links are followed, so the
// token is never sent elsewhere.
func sameOrigin(origin *url.URL, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || origin == nil {
		return false
	}
	return u.IsAbs() && u.User == nil && u.Scheme == origin.Scheme && strings.EqualFold(u.Host, origin.Host)
}
