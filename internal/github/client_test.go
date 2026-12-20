package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testToken = "ghp_SyntheticTokenThatMustNeverAppear"
	testLogin = "octo-test"
	testID    = 4242
)

type fakeAPI struct {
	mu       sync.Mutex
	requests []*http.Request
	handle   http.HandlerFunc
}

func (f *fakeAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, req)
	h := f.handle
	f.mu.Unlock()
	rec := httptest.NewRecorder()
	h(rec, req)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

func (f *fakeAPI) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeAPI) last() *http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1]
}

func (f *fakeAPI) set(h http.HandlerFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handle = h
}

func writeJSON(w http.ResponseWriter, status int, body []byte, headers map[string]string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	for k, v := range headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func serveUser(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, []byte(fmt.Sprintf(`{"login":%q,"id":%d}`, testLogin, testID)), nil)
}

// billingAPI serves the user and one page per month, with ETag support.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newTestClient(t *testing.T, f *fakeAPI) (*Client, *clock) {
	t.Helper()
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	clk := &clock{t: time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC)}
	c, err := New(Options{Host: "github.com", AuthToken: testToken, Transport: f, Now: clk.now})
	if err != nil {
		t.Fatal(err)
	}
	return c, clk
}

func TestAccessErrors(t *testing.T) {
	reset := time.Date(2026, time.June, 10, 13, 30, 0, 0, time.UTC)
	cases := []struct {
		name        string
		status      int
		headers     map[string]string
		wantScope   string
		wantLimited bool
		wantText    []string
		avoidText   []string
	}{
		{
			name:      "missing user scope",
			status:    http.StatusNotFound,
			headers:   map[string]string{"X-OAuth-Scopes": "gist, read:org, repo", "X-Accepted-OAuth-Scopes": "user"},
			wantScope: "user",
			wantText:  []string{"gh auth refresh -h github.com -s user", "profile"},
		},
		{
			name:      "no scopes granted",
			status:    http.StatusForbidden,
			headers:   map[string]string{"X-OAuth-Scopes": "", "X-Accepted-OAuth-Scopes": "user"},
			wantScope: "user",
			wantText:  []string{"gh auth refresh"},
		},
		{
			name:      "fine-grained token",
			status:    http.StatusNotFound,
			headers:   map[string]string{"X-Accepted-OAuth-Scopes": "user"},
			wantText:  []string{"Plan", "enhanced billing"},
			avoidText: []string{"gh auth refresh"},
		},
		{
			name:      "scope present",
			status:    http.StatusNotFound,
			headers:   map[string]string{"X-OAuth-Scopes": "repo, user", "X-Accepted-OAuth-Scopes": "user"},
			avoidText: []string{"gh auth refresh"},
		},
		{
			name:      "other accepted scope",
			status:    http.StatusNotFound,
			headers:   map[string]string{"X-OAuth-Scopes": "repo", "X-Accepted-OAuth-Scopes": "admin:org"},
			wantText:  []string{"Plan", "enhanced billing"},
			avoidText: []string{"gh auth refresh", "admin:org", "profile"},
		},
		{
			name:      "no accepted scopes listed",
			status:    http.StatusForbidden,
			headers:   map[string]string{"X-OAuth-Scopes": "repo"},
			avoidText: []string{"gh auth refresh", "profile"},
		},
		{
			name:        "primary rate limit",
			status:      http.StatusForbidden,
			headers:     map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(reset.Unix()), "X-OAuth-Scopes": "repo", "X-Accepted-OAuth-Scopes": "user"},
			wantLimited: true,
			wantText:    []string{"rate limit", "13:30 UTC"},
			avoidText:   []string{"gh auth refresh"},
		},
		{
			name:        "secondary rate limit",
			status:      http.StatusTooManyRequests,
			headers:     map[string]string{"Retry-After": "60"},
			wantLimited: true,
			wantText:    []string{"rate limit", "12:01 UTC"},
		},
		{
			name:     "unauthorized",
			status:   http.StatusUnauthorized,
			wantText: []string{"gh auth login -h github.com"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeAPI{}
			f.handle = func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, tc.status, []byte(`{"message":"Not Found"}`), tc.headers)
			}
			c, _ := newTestClient(t, f)
			_, err := c.Account(context.Background())
			var ae *AccessError
			if !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *AccessError", err)
			}
			if ae.MissingScope != tc.wantScope || ae.RateLimited != tc.wantLimited || ae.Status != tc.status {
				t.Errorf("AccessError = %+v", ae)
			}
			msg := err.Error()
			for _, s := range tc.wantText {
				if !strings.Contains(msg, s) {
					t.Errorf("message lacks %q: %s", s, msg)
				}
			}
			for _, s := range append(tc.avoidText, testToken, "/user", "Authorization") {
				if strings.Contains(msg, s) {
					t.Errorf("message contains %q: %s", s, msg)
				}
			}
		})
	}
}

func TestUserLookupFailure(t *testing.T) {
	f := &fakeAPI{}
	f.handle = func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusUnauthorized, []byte(`{"message":"Bad credentials"}`), nil)
	}
	c, _ := newTestClient(t, f)
	_, err := c.Account(context.Background())
	var ae *AccessError
	if !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Error("error contains the token")
	}
	if f.count() != 1 {
		t.Errorf("requests = %d, want 1", f.count())
	}
}

func TestMissingTokenIsAuthError(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GH_HOST"} {
		t.Setenv(k, "")
	}
	t.Setenv("GH_PATH", t.TempDir()+"/no-gh")
	_, err := New(Options{Host: "github.com"})
	var ae *AuthError
	if !errors.As(err, &ae) || !strings.Contains(err.Error(), "gh auth login") {
		t.Fatalf("err = %v, want *AuthError", err)
	}
}

func TestMissingScope(t *testing.T) {
	cases := []struct {
		granted, accepted string
		known             bool
		want              string
	}{
		{"repo", "user", true, "user"},
		{"repo, user", "user", true, ""},
		{"", "user", true, "user"},
		{"repo", "user", false, ""},
		{"repo", "", true, ""},
		{"repo", "read:user, user", true, "user"},
		{"read:user", "read:user, user", true, ""},
		{"repo", "admin:org", true, ""},
		{"", "admin:org", true, ""},
		{"repo", "read:org, admin:org", true, ""},
	}
	for _, tc := range cases {
		if got := missingScope(tc.granted, tc.accepted, tc.known); got != tc.want {
			t.Errorf("missingScope(%q, %q, %v) = %q, want %q", tc.granted, tc.accepted, tc.known, got, tc.want)
		}
	}
}

func TestAccountIsResolvedOnce(t *testing.T) {
	f := &fakeAPI{}
	f.handle = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		serveUser(w)
	}
	c, _ := newTestClient(t, f)
	for range 3 {
		a, err := c.Account(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if a != (Account{Host: "github.com", Login: testLogin, ID: testID}) {
			t.Errorf("Account = %+v", a)
		}
	}
	if f.count() != 1 {
		t.Errorf("requests = %d, want 1", f.count())
	}
	r := f.last()
	if got := r.Header.Get("Authorization"); got != "token "+testToken {
		t.Errorf("Authorization = %q", got)
	}
	if r.URL.Host != "api.github.com" || c.Host() != "github.com" {
		t.Errorf("request host = %s, client host = %s", r.URL.Host, c.Host())
	}
}

func TestAccountWithoutIdentity(t *testing.T) {
	for _, body := range []string{`{"login":"x"}`, `{"id":5}`, `{"login":"x","id":0}`} {
		f := &fakeAPI{}
		f.handle = func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, []byte(body), nil)
		}
		c, _ := newTestClient(t, f)
		if _, err := c.Account(context.Background()); err == nil {
			t.Errorf("Account(%s) succeeded", body)
		}
	}
}
