// Package github reads the personal monthly billing usage report through the
// GitHub CLI's authentication with go-gh.
//
// The regular path makes two cold requests for a single-page month (identity
// and report) and one per uncached month. Summary, repository metadata, Runs
// and Jobs are never requested. Snapshots stay in memory, keyed by host,
// numeric account ID and UTC month. Tokens, Authorization headers and
// response bodies are never logged or returned in errors.
package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
)

// requestTimeout bounds each API request.
const requestTimeout = 30 * time.Second

// Options configures a Client. The zero value uses the GitHub CLI's default
// host and stored credentials.
type Options struct {
	// Host is the GitHub host. Empty means the GitHub CLI default host.
	Host string
	// AuthToken overrides the token lookup. It is meant for tests.
	AuthToken string
	// Transport replaces the network transport. It is meant for tests.
	Transport http.RoundTripper
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
}

// Account is the authenticated GitHub user.
type Account struct {
	Host  string
	Login string
	// ID is the numeric user ID. Unlike the login, it survives renames.
	ID int64
}

// Client reads billing usage for the authenticated user. It is safe for
// concurrent use. Reads are serialized so that two views never fetch the
// same month twice.
type Client struct {
	rest *api.RESTClient
	host string
	now  func() time.Time

	mu      sync.Mutex
	account *Account
	cache   snapshotCache
}

// New returns a Client. It does not make any request.
func New(opts Options) (*Client, error) {
	host := opts.Host
	if host == "" {
		host, _ = auth.DefaultHost()
	}
	host = auth.NormalizeHostname(host)
	transport := opts.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	rest, err := api.NewRESTClient(api.ClientOptions{
		Host:      host,
		AuthToken: opts.AuthToken,
		Transport: conditionalTransport{next: transport},
		Timeout:   requestTimeout,
		// GH_DEBUG would print billing response bodies. Keep them out of
		// logs; failures are reported through errors instead.
		LogIgnoreEnv: true,
		Headers:      map[string]string{"Accept": "application/vnd.github+json"},
	})
	if err != nil {
		if strings.Contains(err.Error(), "authentication token not found") {
			return nil, &AuthError{Host: host, Err: err}
		}
		return nil, fmt.Errorf("github: %w", err)
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Client{rest: rest, host: host, now: now, cache: snapshotCache{}}, nil
}

// Host returns the normalized GitHub host.
func (c *Client) Host() string {
	return c.host
}

// Account returns the authenticated user. The first successful lookup is
// reused for the life of the client.
func (c *Client) Account(ctx context.Context) (Account, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.accountLocked(ctx)
}

func (c *Client) accountLocked(ctx context.Context) (Account, error) {
	if c.account != nil {
		return *c.account, nil
	}
	var user struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	}
	if err := c.rest.DoWithContext(ctx, http.MethodGet, "user", nil, &user); err != nil {
		return Account{}, c.classify(err, "reading the authenticated user")
	}
	if user.Login == "" || user.ID <= 0 {
		return Account{}, errors.New("github: the authenticated user response had no login or ID")
	}
	a := Account{Host: c.host, Login: user.Login, ID: user.ID}
	c.account = &a
	return a, nil
}

// AuthError reports that no usable GitHub CLI login was found.
type AuthError struct {
	Host string
	Err  error
}

func (e *AuthError) Error() string {
	return fmt.Sprintf("not logged in to %s with GitHub CLI: run 'gh auth login -h %s'", e.Host, e.Host)
}

func (e *AuthError) Unwrap() error { return e.Err }

// AccessError reports a refused or failed API request. Its message never
// contains credentials or response bodies.
type AccessError struct {
	Host string
	// Action describes what was being read, for example "reading billing
	// usage".
	Action string
	Status int
	// RateLimited reports an exhausted primary or secondary rate limit.
	RateLimited bool
	// RetryAt is when the rate limit resets, if known.
	RetryAt time.Time
	// MissingScope is "user" when the response shows that the endpoint
	// accepts the user OAuth scope and the token lacks it. It is empty
	// otherwise, including for any other missing scope.
	MissingScope string
}

func (e *AccessError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s failed (HTTP %d)", e.Action, e.Status)
	switch {
	case e.RateLimited:
		b.WriteString(": the GitHub API rate limit is exhausted")
		if !e.RetryAt.IsZero() {
			fmt.Fprintf(&b, "; try again after %s", e.RetryAt.UTC().Format("15:04 UTC"))
		}
	case e.Status == http.StatusUnauthorized:
		fmt.Fprintf(&b, ": the GitHub CLI login for %s is invalid or expired; run 'gh auth login -h %s'", e.Host, e.Host)
	case e.MissingScope != "":
		fmt.Fprintf(&b, ": the GitHub CLI login lacks the %q OAuth scope that this endpoint accepts.\n", e.MissingScope)
		fmt.Fprintf(&b, "To grant it yourself, run: gh auth refresh -h %s -s %s\n", e.Host, e.MissingScope)
		b.WriteString("Note: the \"user\" scope also allows changing your GitHub profile. gh-actions-cost never changes credentials on its own.")
	case e.Status == http.StatusNotFound || e.Status == http.StatusForbidden:
		b.WriteString(": the account may not use the enhanced billing platform, or the token may lack billing read access (fine-grained and GitHub App user tokens need \"Plan\" read permission)")
	}
	return b.String()
}

// classify turns a go-gh error into an AccessError without exposing the
// request URL or body.
func (c *Client) classify(err error, action string) error {
	var he *api.HTTPError
	if !errors.As(err, &he) {
		if strings.Contains(err.Error(), "authentication token not found") {
			return &AuthError{Host: c.host, Err: err}
		}
		return fmt.Errorf("github: %s failed: %w", action, err)
	}
	ae := &AccessError{Host: c.host, Action: action, Status: he.StatusCode}
	h := he.Headers
	if (he.StatusCode == http.StatusForbidden || he.StatusCode == http.StatusTooManyRequests) && rateLimited(h) {
		ae.RateLimited = true
		ae.RetryAt = retryAt(h, c.now())
		return ae
	}
	if he.StatusCode == http.StatusForbidden || he.StatusCode == http.StatusNotFound {
		ae.MissingScope = missingScope(h.Get("X-OAuth-Scopes"), h.Get("X-Accepted-OAuth-Scopes"), h.Values("X-OAuth-Scopes") != nil)
	}
	return ae
}

// rateLimited reports whether response headers show an exhausted limit.
func rateLimited(h http.Header) bool {
	return h.Get("X-RateLimit-Remaining") == "0" || h.Get("Retry-After") != ""
}

func retryAt(h http.Header, now time.Time) time.Time {
	if s := h.Get("Retry-After"); s != "" {
		var secs int64
		if _, err := fmt.Sscan(s, &secs); err == nil && secs >= 0 {
			return now.Add(time.Duration(secs) * time.Second)
		}
	}
	if s := h.Get("X-RateLimit-Reset"); s != "" {
		var unix int64
		if _, err := fmt.Sscan(s, &unix); err == nil && unix > 0 {
			return time.Unix(unix, 0).UTC()
		}
	}
	return time.Time{}
}

// missingScope returns "user" when there is evidence that the token lacks
// the user OAuth scope: the token's scopes are known (the header is present,
// even if empty), the endpoint lists "user" among its accepted scopes, and
// the token holds none of the accepted scopes. Otherwise it returns "", so no
// re-authorization is suggested for any other scope.
func missingScope(granted, accepted string, grantedKnown bool) string {
	if !grantedKnown {
		return ""
	}
	acc := splitScopes(accepted)
	if !slices.Contains(acc, "user") {
		return ""
	}
	for _, g := range splitScopes(granted) {
		if slices.Contains(acc, g) {
			return ""
		}
	}
	return "user"
}

func splitScopes(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type etagKey struct{}

// conditionalTransport adds If-None-Match from the request context. It sits
// innermost, after go-gh has added its own headers.
type conditionalTransport struct {
	next http.RoundTripper
}

func (t conditionalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if etag, ok := req.Context().Value(etagKey{}).(string); ok && etag != "" {
		req = req.Clone(req.Context())
		req.Header.Set("If-None-Match", etag)
	}
	return t.next.RoundTrip(req)
}
