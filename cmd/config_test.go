package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/am3thyzt/gh-actions-cost/internal/config"
	"github.com/am3thyzt/gh-actions-cost/internal/github"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

func (h *harness) ok(args ...string) string {
	h.t.Helper()
	if code := h.run(args...); code != exitOK {
		h.t.Fatalf("%v exit = %d: %s", args, code, h.stderr.String())
	}
	return h.stdout.String()
}

func TestConfigLangNeedsNoAuth(t *testing.T) {
	h := newHarness(t)
	if code := h.run("config", "get", "lang"); code != exitError || !strings.Contains(h.stderr.String(), "not set") {
		t.Errorf("get unset lang exit = %d, stderr = %q", code, h.stderr.String())
	}
	h.noFile()
	h.ok("config", "unset", "lang")
	h.noFile()

	h.ok("config", "set", "lang", "ja")
	if got := h.ok("config", "get", "lang"); got != "ja\n" {
		t.Errorf("get lang = %q", got)
	}
	if got := h.ok("config", "list"); got != "lang=ja\n" {
		t.Errorf("list = %q", got)
	}
	h.ok("config", "unset", "lang")
	if got := h.ok("config", "list"); got != "" {
		t.Errorf("list after unset = %q", got)
	}
	if h.clients != 0 {
		t.Errorf("language commands created %d API clients", h.clients)
	}
}

func TestConfigBudgetPerAccount(t *testing.T) {
	h := newHarness(t)
	// Another account's budget is already saved.
	other := config.Account{Host: "github.com", UserID: 7}
	must(t, config.Store{Path: h.configPath}.Update(func(s *config.Settings) error {
		return s.SetBudget(other, usage.NewDecimal(99))
	}))

	if code := h.run("config", "get", "budget"); code != exitError {
		t.Errorf("get unset budget exit = %d", code)
	}
	h.ok("config", "set", "budget", "25.50")
	if got := h.ok("config", "get", "budget"); got != "25.5\n" {
		t.Errorf("get budget = %q", got)
	}
	h.ok("config", "set", "lang", "en")
	if got := h.ok("config", "list"); got != "lang=en\nbudget=25.5\n" {
		t.Errorf("list = %q", got)
	}
	h.ok("config", "set", "budget", "0")
	if got := h.ok("config", "get", "budget"); got != "0\n" {
		t.Errorf("zero budget = %q", got)
	}

	s, err := config.Store{Path: h.configPath}.Load()
	must(t, err)
	if d, ok := s.Budget(other); !ok || d.String() != "99" {
		t.Errorf("other account budget = %s, %v", d, ok)
	}

	h.ok("config", "unset", "budget")
	if code := h.run("config", "get", "budget"); code != exitError {
		t.Errorf("get after unset exit = %d", code)
	}
	s, err = config.Store{Path: h.configPath}.Load()
	must(t, err)
	if _, ok := s.Budget(other); !ok {
		t.Error("unset removed another account's budget")
	}
}

func TestConfigBudgetAccountFailure(t *testing.T) {
	h := newHarness(t)
	h.client.err = &github.AuthError{Host: "github.com"}
	if code := h.run("config", "set", "budget", "5"); code != exitError {
		t.Errorf("exit = %d", code)
	}
	if !strings.Contains(h.stderr.String(), "gh auth login") {
		t.Errorf("stderr = %q", h.stderr.String())
	}
	h.noFile()
}

func TestConfigListSkipsLookupWithoutBudgets(t *testing.T) {
	h := newHarness(t)
	h.client.err = errors.New("no network")
	if got := h.ok("config", "list"); got != "" {
		t.Errorf("list = %q", got)
	}
	h.ok("config", "unset", "budget")
	if h.client.accounts != 0 {
		t.Errorf("account lookups = %d, want 0", h.client.accounts)
	}
}

func TestConfigPathAndReset(t *testing.T) {
	h := newHarness(t)
	if got := h.ok("config", "path"); got != h.configPath+"\n" {
		t.Errorf("path = %q", got)
	}
	h.noFile()

	h.ok("config", "reset")
	if !strings.Contains(h.stderr.String(), "No settings file") {
		t.Errorf("reset stderr = %q", h.stderr.String())
	}
	h.ok("config", "set", "lang", "ja")
	h.ok("config", "set", "budget", "3")
	h.ok("config", "reset")
	if !strings.Contains(h.stderr.String(), "Removed") {
		t.Errorf("reset stderr = %q", h.stderr.String())
	}
	h.noFile()
}

func TestConfigInvalidFileIsKept(t *testing.T) {
	h := newHarness(t)
	must(t, os.MkdirAll(filepath.Dir(h.configPath), 0o700))
	const bad = `{"version":1,"lang":"fr"}`
	must(t, os.WriteFile(h.configPath, []byte(bad), 0o600))

	for _, args := range [][]string{
		{"config", "set", "lang", "ja"},
		{"config", "set", "budget", "5"},
		{"config", "get", "lang"},
		{"config", "list"},
		{"config", "unset", "budget"},
		{}, // the interactive views read settings too
	} {
		if code := h.run(args...); code != exitError {
			t.Errorf("%v exit = %d", args, code)
		}
		if !strings.Contains(h.stderr.String(), "config reset") {
			t.Errorf("%v stderr = %q", args, h.stderr.String())
		}
		b, err := os.ReadFile(h.configPath)
		must(t, err)
		if string(b) != bad {
			t.Fatalf("%v modified the invalid file", args)
		}
	}
	if h.client.accounts != 0 {
		t.Errorf("account lookups = %d, want 0", h.client.accounts)
	}
	h.ok("config", "reset")
	h.noFile()
}
