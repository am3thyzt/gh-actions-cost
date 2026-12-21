// Package config reads and writes optional local settings for
// gh-actions-cost.
//
// Settings live in gh-actions-cost/config.json under os.UserConfigDir(),
// separate from GitHub CLI settings and from GitHub budgets. The language and
// the dashboard port and browser choice are global. A budget belongs to one
// host and numeric GitHub user ID, so switching accounts never reuses another
// account's target. Only explicit configuration changes write the file.
// Credentials and usage reports are never stored.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Version is the settings file format written by this build. It is
// versioned independently of the CLI.
const Version = 1

// maxFileSize bounds how much of a settings file is read.
const maxFileSize = 1 << 20

// Account identifies whose budget a setting belongs to.
type Account struct {
	// Host is the GitHub host, such as "github.com".
	Host string
	// UserID is the numeric GitHub user ID, which survives login renames.
	UserID int64
}

func (a Account) keys() (host, id string, err error) {
	host = strings.ToLower(strings.TrimSpace(a.Host))
	if host == "" || a.UserID <= 0 {
		return "", "", errors.New("config: account needs a host and a positive user ID")
	}
	return host, strconv.FormatInt(a.UserID, 10), nil
}

// Settings holds saved values. The zero value has no saved settings.
type Settings struct {
	lang    string
	port    *int                                // nil when not saved
	noOpen  *bool                               // nil when not saved
	budgets map[string]map[string]usage.Decimal // host → user ID → USD
}

// fileFormat is the JSON layout of config.json.
type fileFormat struct {
	Version int                          `json:"version"`
	Lang    string                       `json:"lang,omitempty"`
	Port    *int                         `json:"port,omitempty"`
	NoOpen  *bool                        `json:"noOpen,omitempty"`
	Budgets map[string]map[string]string `json:"budgets,omitempty"`
}

// Lang returns the saved language and whether one is saved.
func (s *Settings) Lang() (string, bool) {
	return s.lang, s.lang != ""
}

// SetLang saves the language after validating it.
func (s *Settings) SetLang(lang string) error {
	l, err := ParseLang(lang)
	if err != nil {
		return err
	}
	s.lang = l
	return nil
}

// UnsetLang removes the saved language.
func (s *Settings) UnsetLang() {
	s.lang = ""
}

// Port returns the saved dashboard port and whether one is saved. Zero lets
// the OS choose a free port.
func (s *Settings) Port() (int, bool) {
	if s.port == nil {
		return 0, false
	}
	return *s.port, true
}

// SetPort saves the dashboard port after validating it.
func (s *Settings) SetPort(port int) error {
	if err := checkPort(port); err != nil {
		return err
	}
	s.port = &port
	return nil
}

// UnsetPort removes the saved dashboard port.
func (s *Settings) UnsetPort() {
	s.port = nil
}

// NoOpen returns the saved choice not to open a browser when the dashboard
// starts, and whether one is saved.
func (s *Settings) NoOpen() (bool, bool) {
	if s.noOpen == nil {
		return false, false
	}
	return *s.noOpen, true
}

// SetNoOpen saves whether the dashboard skips opening a browser.
func (s *Settings) SetNoOpen(noOpen bool) {
	s.noOpen = &noOpen
}

// UnsetNoOpen removes the saved browser choice.
func (s *Settings) UnsetNoOpen() {
	s.noOpen = nil
}

// Budget returns the account's saved budget and whether one is saved.
func (s *Settings) Budget(a Account) (usage.Decimal, bool) {
	host, id, err := a.keys()
	if err != nil {
		return usage.Decimal{}, false
	}
	d, ok := s.budgets[host][id]
	return d, ok
}

// SetBudget saves the account's budget. Other accounts are unchanged.
func (s *Settings) SetBudget(a Account, usd usage.Decimal) error {
	host, id, err := a.keys()
	if err != nil {
		return err
	}
	if usd.Sign() < 0 {
		return usage.ErrNegativeBudget
	}
	if s.budgets == nil {
		s.budgets = map[string]map[string]usage.Decimal{}
	}
	if s.budgets[host] == nil {
		s.budgets[host] = map[string]usage.Decimal{}
	}
	s.budgets[host][id] = usd
	return nil
}

// UnsetBudget removes the account's budget. Other accounts are unchanged.
func (s *Settings) UnsetBudget(a Account) error {
	host, id, err := a.keys()
	if err != nil {
		return err
	}
	delete(s.budgets[host], id)
	if len(s.budgets[host]) == 0 {
		delete(s.budgets, host)
	}
	return nil
}

// HasBudgets reports whether any account has a saved budget. Callers can
// skip an account lookup when it is false.
func (s *Settings) HasBudgets() bool {
	return len(s.budgets) > 0
}

func (s *Settings) marshal() ([]byte, error) {
	f := fileFormat{Version: Version, Lang: s.lang, Port: clonePtr(s.port), NoOpen: clonePtr(s.noOpen)}
	if len(s.budgets) > 0 {
		f.Budgets = map[string]map[string]string{}
		for host, ids := range s.budgets {
			f.Budgets[host] = map[string]string{}
			for id, d := range ids {
				f.Budgets[host][id] = d.String()
			}
		}
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func (s *Settings) clone() *Settings {
	c := &Settings{lang: s.lang, port: clonePtr(s.port), noOpen: clonePtr(s.noOpen)}
	if s.budgets != nil {
		c.budgets = map[string]map[string]usage.Decimal{}
		for host, ids := range s.budgets {
			c.budgets[host] = maps.Clone(ids)
		}
	}
	return c
}

func (s *Settings) equal(o *Settings) bool {
	if s.lang != o.lang || !equalPtr(s.port, o.port) || !equalPtr(s.noOpen, o.noOpen) || len(s.budgets) != len(o.budgets) {
		return false
	}
	for host, ids := range s.budgets {
		oids, ok := o.budgets[host]
		if !ok || !maps.EqualFunc(ids, oids, func(a, b usage.Decimal) bool { return a.Cmp(b) == 0 }) {
			return false
		}
	}
	return true
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// InvalidError reports a settings file that cannot be used. The file is left
// untouched so that it can be repaired or removed with reset.
type InvalidError struct {
	Path string
	Err  error
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("invalid settings file %s: %v (fix it or run 'gh actions-cost config reset')", e.Path, e.Err)
}

func (e *InvalidError) Unwrap() error { return e.Err }

func parse(b []byte) (*Settings, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var f fileFormat
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after the settings object")
	}
	if f.Version != Version {
		return nil, fmt.Errorf("unsupported version %d (this build reads version %d)", f.Version, Version)
	}
	s := &Settings{}
	if f.Lang != "" {
		if err := s.SetLang(f.Lang); err != nil {
			return nil, err
		}
	}
	if f.Port != nil {
		if err := s.SetPort(*f.Port); err != nil {
			return nil, err
		}
	}
	if f.NoOpen != nil {
		s.SetNoOpen(*f.NoOpen)
	}
	for host, ids := range f.Budgets {
		if host == "" || host != strings.ToLower(strings.TrimSpace(host)) {
			return nil, fmt.Errorf("invalid host key %q", host)
		}
		for id, v := range ids {
			uid, err := strconv.ParseInt(id, 10, 64)
			if err != nil || uid <= 0 || strconv.FormatInt(uid, 10) != id {
				return nil, fmt.Errorf("invalid user ID key %q", id)
			}
			d, err := ParseBudget(v)
			if err != nil {
				return nil, err
			}
			if err := s.SetBudget(Account{Host: host, UserID: uid}, d); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}

// DefaultPath returns gh-actions-cost/config.json under the OS user
// configuration directory.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: cannot locate the user configuration directory: %w", err)
	}
	return filepath.Join(dir, "gh-actions-cost", "config.json"), nil
}

// Store reads and writes one settings file.
type Store struct {
	Path string
}

// Load reads the settings. A missing file means no saved settings and is not
// an error. An unusable file returns an *InvalidError.
func (st Store) Load() (*Settings, error) {
	f, err := os.Open(st.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Settings{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if len(b) > maxFileSize {
		return nil, &InvalidError{Path: st.Path, Err: errors.New("file is too large")}
	}
	s, err := parse(b)
	if err != nil {
		return nil, &InvalidError{Path: st.Path, Err: err}
	}
	return s, nil
}

// Update loads the settings, applies fn and saves the result. Nothing is
// written when fn fails or leaves the settings unchanged, so a no-op never
// creates a file. An invalid file is never overwritten.
func (st Store) Update(fn func(*Settings) error) error {
	s, err := st.Load()
	if err != nil {
		return err
	}
	before := s.clone()
	if err := fn(s); err != nil {
		return err
	}
	if s.equal(before) {
		return nil
	}
	b, err := s.marshal()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return writeFile(st.Path, b)
}

// Reset removes the settings file, clearing the language and every account's
// budget. It reports whether a file was removed. It also removes an invalid
// file.
func (st Store) Reset() (bool, error) {
	err := os.Remove(st.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("config: %w", err)
	}
	return true, nil
}

// writeFile atomically replaces path with b. os.CreateTemp creates the file
// with mode 0600, so only the user can read it.
func writeFile(path string, b []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(b); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return nil
}
