package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

func TestParseBudget(t *testing.T) {
	valid := map[string]string{
		"0":            "0",
		"0.00":         "0",
		"25":           "25",
		"25.5":         "25.5",
		"25.50":        "25.5",
		"0.01":         "0.01",
		"999999999999": "999999999999",
	}
	for in, want := range valid {
		d, err := ParseBudget(in)
		if err != nil {
			t.Errorf("ParseBudget(%q) error: %v", in, err)
			continue
		}
		if got := d.String(); got != want {
			t.Errorf("ParseBudget(%q) = %s, want %s", in, got, want)
		}
	}
	invalid := []string{
		"", " ", "-1", "+1", "$25", "25$", "1,000", "1_000", "1e3", "2.5E1",
		"25.", ".5", "25.555", "025", "00", "0x10", "NaN", "Inf", "25 ", "２５",
		"1000000000000",
	}
	for _, in := range invalid {
		if _, err := ParseBudget(in); err == nil {
			t.Errorf("ParseBudget(%q) succeeded, want error", in)
		}
	}
}

func TestParseLang(t *testing.T) {
	for _, in := range []string{"en", "ja"} {
		if got, err := ParseLang(in); err != nil || got != in {
			t.Errorf("ParseLang(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "EN", "jp", "fr", "en-US"} {
		if _, err := ParseLang(in); err == nil {
			t.Errorf("ParseLang(%q) succeeded, want error", in)
		}
	}
}

func newStore(t *testing.T) Store {
	t.Helper()
	return Store{Path: filepath.Join(t.TempDir(), "gh-actions-cost", "config.json")}
}

func dec(t *testing.T, s string) usage.Decimal {
	t.Helper()
	d, err := usage.ParseDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

var (
	alice = Account{Host: "github.com", UserID: 1001}
	bob   = Account{Host: "github.com", UserID: 1002}
	ghes  = Account{Host: "ghes.example.test", UserID: 1001}
)

func TestLoadMissingFile(t *testing.T) {
	st := newStore(t)
	s, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Lang(); ok {
		t.Error("missing file has a language")
	}
	if _, ok := s.Budget(alice); ok {
		t.Error("missing file has a budget")
	}
	if _, err := os.Stat(filepath.Dir(st.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load created the directory: %v", err)
	}
}

func TestUpdateRoundTrip(t *testing.T) {
	st := newStore(t)
	err := st.Update(func(s *Settings) error {
		if err := s.SetLang("ja"); err != nil {
			return err
		}
		if err := s.SetBudget(alice, dec(t, "25.50")); err != nil {
			return err
		}
		if err := s.SetBudget(bob, dec(t, "0")); err != nil {
			return err
		}
		return s.SetBudget(ghes, dec(t, "7"))
	})
	if err != nil {
		t.Fatal(err)
	}

	s, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if lang, ok := s.Lang(); !ok || lang != "ja" {
		t.Errorf("Lang = %q, %v", lang, ok)
	}
	for a, want := range map[Account]string{alice: "25.5", bob: "0", ghes: "7"} {
		d, ok := s.Budget(a)
		if !ok || d.String() != want {
			t.Errorf("Budget(%v) = %s, %v; want %s", a, d, ok, want)
		}
	}
	if _, ok := s.Budget(Account{Host: "github.com", UserID: 9999}); ok {
		t.Error("unknown account has a budget")
	}

	b, err := os.ReadFile(st.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"version": 1`, `"lang": "ja"`, `"1001": "25.5"`, `"1002": "0"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("file lacks %s:\n%s", want, b)
		}
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(st.Path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Errorf("file mode = %o, want 600", perm)
		}
		di, err := os.Stat(filepath.Dir(st.Path))
		if err != nil {
			t.Fatal(err)
		}
		if perm := di.Mode().Perm(); perm != 0o700 {
			t.Errorf("directory mode = %o, want 700", perm)
		}
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(st.Path), ".config-*"))
	if len(leftovers) > 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}
}

func TestUpdatePreservesOtherAccounts(t *testing.T) {
	st := newStore(t)
	must(t, st.Update(func(s *Settings) error {
		must(t, s.SetBudget(alice, dec(t, "10")))
		return s.SetBudget(bob, dec(t, "20"))
	}))
	must(t, st.Update(func(s *Settings) error { return s.SetBudget(alice, dec(t, "11")) }))
	must(t, st.Update(func(s *Settings) error { return s.UnsetBudget(ghes) }))

	s, err := st.Load()
	must(t, err)
	if d, _ := s.Budget(alice); d.String() != "11" {
		t.Errorf("alice = %s, want 11", d)
	}
	if d, ok := s.Budget(bob); !ok || d.String() != "20" {
		t.Errorf("bob = %s, %v; want 20", d, ok)
	}

	must(t, st.Update(func(s *Settings) error { return s.UnsetBudget(alice) }))
	s, err = st.Load()
	must(t, err)
	if _, ok := s.Budget(alice); ok {
		t.Error("alice budget still set after unset")
	}
	if _, ok := s.Budget(bob); !ok {
		t.Error("bob budget removed by unsetting alice")
	}
}

func TestUpdateNoChangeWritesNothing(t *testing.T) {
	st := newStore(t)
	must(t, st.Update(func(s *Settings) error {
		s.UnsetLang()
		return s.UnsetBudget(alice)
	}))
	if _, err := os.Stat(st.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no-op update created a file: %v", err)
	}

	sentinel := errors.New("stop")
	err := st.Update(func(s *Settings) error {
		_ = s.SetLang("ja")
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(st.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("failed update created a file: %v", err)
	}
}

func TestSettingsValidation(t *testing.T) {
	var s Settings
	if err := s.SetLang("fr"); err == nil {
		t.Error("SetLang(fr) succeeded")
	}
	if err := s.SetBudget(Account{Host: "github.com"}, dec(t, "1")); err == nil {
		t.Error("SetBudget without user ID succeeded")
	}
	if err := s.SetBudget(Account{UserID: 1}, dec(t, "1")); err == nil {
		t.Error("SetBudget without host succeeded")
	}
	if err := s.SetBudget(alice, dec(t, "-1")); !errors.Is(err, usage.ErrNegativeBudget) {
		t.Errorf("negative budget error = %v", err)
	}
	must(t, s.SetBudget(Account{Host: "GitHub.com", UserID: 1001}, dec(t, "3")))
	if d, ok := s.Budget(alice); !ok || d.String() != "3" {
		t.Errorf("host keys should be case-insensitive: %s, %v", d, ok)
	}
}

func TestInvalidFilesAreNotOverwritten(t *testing.T) {
	cases := map[string]string{
		"not JSON":       `{`,
		"empty":          ``,
		"array":          `[]`,
		"no version":     `{"lang":"ja"}`,
		"future version": `{"version":2}`,
		"unknown field":  `{"version":1,"theme":"dark"}`,
		"bad language":   `{"version":1,"lang":"fr"}`,
		"bad budget":     `{"version":1,"budgets":{"github.com":{"1001":"-5"}}}`,
		"numeric budget": `{"version":1,"budgets":{"github.com":{"1001":25}}}`,
		"bad user ID":    `{"version":1,"budgets":{"github.com":{"alice":"5"}}}`,
		"zero user ID":   `{"version":1,"budgets":{"github.com":{"0":"5"}}}`,
		"padded user ID": `{"version":1,"budgets":{"github.com":{"01001":"5"}}}`,
		"upper host":     `{"version":1,"budgets":{"GitHub.com":{"1001":"5"}}}`,
		"trailing data":  `{"version":1} {}`,
		"string version": `{"version":"1"}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			st := newStore(t)
			must(t, os.MkdirAll(filepath.Dir(st.Path), 0o700))
			must(t, os.WriteFile(st.Path, []byte(content), 0o600))

			_, err := st.Load()
			var inv *InvalidError
			if !errors.As(err, &inv) {
				t.Fatalf("Load error = %v, want *InvalidError", err)
			}
			if !strings.Contains(err.Error(), st.Path) || !strings.Contains(err.Error(), "config reset") {
				t.Errorf("error lacks path or hint: %v", err)
			}

			err = st.Update(func(s *Settings) error { return s.SetLang("ja") })
			if !errors.As(err, &inv) {
				t.Fatalf("Update error = %v, want *InvalidError", err)
			}
			b, err := os.ReadFile(st.Path)
			must(t, err)
			if string(b) != content {
				t.Errorf("invalid file was modified: %q", b)
			}
		})
	}
}

func TestLoadHostWithoutBudgets(t *testing.T) {
	st := newStore(t)
	must(t, os.MkdirAll(filepath.Dir(st.Path), 0o700))
	must(t, os.WriteFile(st.Path, []byte(`{"version":1,"budgets":{"github.com":null}}`), 0o600))
	s, err := st.Load()
	must(t, err)
	if _, ok := s.Budget(alice); ok {
		t.Error("empty host entry has a budget")
	}
}

func TestLoadTooLarge(t *testing.T) {
	st := newStore(t)
	must(t, os.MkdirAll(filepath.Dir(st.Path), 0o700))
	big := `{"version":1,"lang":"en"}` + strings.Repeat(" ", maxFileSize)
	must(t, os.WriteFile(st.Path, []byte(big), 0o600))
	var inv *InvalidError
	if _, err := st.Load(); !errors.As(err, &inv) {
		t.Fatalf("err = %v, want *InvalidError", err)
	}
}

func TestReset(t *testing.T) {
	st := newStore(t)
	removed, err := st.Reset()
	if err != nil || removed {
		t.Fatalf("Reset on missing file = %v, %v", removed, err)
	}
	must(t, st.Update(func(s *Settings) error {
		must(t, s.SetBudget(alice, dec(t, "1")))
		return s.SetBudget(ghes, dec(t, "2"))
	}))
	removed, err = st.Reset()
	if err != nil || !removed {
		t.Fatalf("Reset = %v, %v", removed, err)
	}
	s, err := st.Load()
	must(t, err)
	if _, ok := s.Budget(ghes); ok {
		t.Error("reset kept another account's budget")
	}

	// Reset also clears a file that cannot be parsed.
	must(t, os.WriteFile(st.Path, []byte("{"), 0o600))
	if removed, err := st.Reset(); err != nil || !removed {
		t.Fatalf("Reset invalid file = %v, %v", removed, err)
	}
}

func TestDefaultPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
	p, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "config.json" || filepath.Base(filepath.Dir(p)) != "gh-actions-cost" {
		t.Errorf("DefaultPath = %s", p)
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("DefaultPath created a file: %v", err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestParsePort(t *testing.T) {
	for in, want := range map[string]int{"0": 0, "1": 1, "8080": 8080, "65535": 65535} {
		if got, err := ParsePort(in); err != nil || got != want {
			t.Errorf("ParsePort(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", " ", "-1", "+1", "65536", "99999", "100000", "080", "00", "1.0", "1e3", "0x50", "８０", "80 "} {
		if _, err := ParsePort(in); err == nil {
			t.Errorf("ParsePort(%q) succeeded, want error", in)
		}
	}
}

func TestParseBool(t *testing.T) {
	for in, want := range map[string]bool{"true": true, "false": false} {
		if got, err := ParseBool(in); err != nil || got != want {
			t.Errorf("ParseBool(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "TRUE", "1", "yes", "on", "t"} {
		if _, err := ParseBool(in); err == nil {
			t.Errorf("ParseBool(%q) succeeded, want error", in)
		}
	}
}

func TestDashboardSettingsRoundTrip(t *testing.T) {
	st := newStore(t)
	must(t, st.Update(func(s *Settings) error {
		s.SetNoOpen(true)
		return s.SetPort(9876)
	}))
	s, err := st.Load()
	must(t, err)
	if port, ok := s.Port(); !ok || port != 9876 {
		t.Errorf("Port = %d, %v", port, ok)
	}
	if noOpen, ok := s.NoOpen(); !ok || !noOpen {
		t.Errorf("NoOpen = %v, %v", noOpen, ok)
	}
	b, err := os.ReadFile(st.Path)
	must(t, err)
	for _, want := range []string{`"port": 9876`, `"noOpen": true`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("file lacks %s:\n%s", want, b)
		}
	}

	// Zero and false are saved values, distinct from unset ones.
	must(t, st.Update(func(s *Settings) error {
		s.SetNoOpen(false)
		return s.SetPort(0)
	}))
	s, err = st.Load()
	must(t, err)
	if port, ok := s.Port(); !ok || port != 0 {
		t.Errorf("zero Port = %d, %v", port, ok)
	}
	if noOpen, ok := s.NoOpen(); !ok || noOpen {
		t.Errorf("false NoOpen = %v, %v", noOpen, ok)
	}

	must(t, st.Update(func(s *Settings) error {
		s.UnsetPort()
		s.UnsetNoOpen()
		return nil
	}))
	s, err = st.Load()
	must(t, err)
	if _, ok := s.Port(); ok {
		t.Error("port still saved after unset")
	}
	if _, ok := s.NoOpen(); ok {
		t.Error("no-open still saved after unset")
	}
}

func TestDashboardSettingsNoChangeWritesNothing(t *testing.T) {
	st := newStore(t)
	must(t, st.Update(func(s *Settings) error {
		s.UnsetPort()
		s.UnsetNoOpen()
		return nil
	}))
	if _, err := os.Stat(st.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no-op update created a file: %v", err)
	}
	var s Settings
	if err := s.SetPort(65536); err == nil {
		t.Error("SetPort(65536) succeeded")
	}
	if err := s.SetPort(-1); err == nil {
		t.Error("SetPort(-1) succeeded")
	}
	if _, ok := s.Port(); ok {
		t.Error("an invalid port was saved")
	}
}

func TestInvalidDashboardSettings(t *testing.T) {
	for name, content := range map[string]string{
		"port too high":   `{"version":1,"port":65536}`,
		"negative port":   `{"version":1,"port":-1}`,
		"string port":     `{"version":1,"port":"8080"}`,
		"fraction port":   `{"version":1,"port":80.5}`,
		"string no-open":  `{"version":1,"noOpen":"true"}`,
		"numeric no-open": `{"version":1,"noOpen":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			st := newStore(t)
			must(t, os.MkdirAll(filepath.Dir(st.Path), 0o700))
			must(t, os.WriteFile(st.Path, []byte(content), 0o600))
			var inv *InvalidError
			if _, err := st.Load(); !errors.As(err, &inv) {
				t.Fatalf("Load error = %v, want *InvalidError", err)
			}
		})
	}
}
