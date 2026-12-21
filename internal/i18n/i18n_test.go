package i18n

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

func load(t *testing.T, lang string) *Catalog {
	t.Helper()
	c, err := Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCatalogsMatch(t *testing.T) {
	en, ja := load(t, English), load(t, Japanese)
	if !slices.Equal(en.Keys(), ja.Keys()) {
		t.Fatalf("catalog keys differ:\nen: %v\nja: %v", en.Keys(), ja.Keys())
	}
	for _, k := range en.Keys() {
		if e, j := Placeholders(en.T(k)), Placeholders(ja.T(k)); !slices.Equal(e, j) {
			t.Errorf("%s: placeholders en %v, ja %v", k, e, j)
		}
		if ja.T(k) == "" || en.T(k) == "" {
			t.Errorf("%s: empty message", k)
		}
	}
}

func TestFilesAreValidJSON(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range Langs() {
		var m map[string]string
		if err := json.Unmarshal(files[l], &m); err != nil || len(m) == 0 {
			t.Errorf("%s: %v (%d keys)", l, err, len(m))
		}
	}
}

func TestLoadRejectsUnknownLanguage(t *testing.T) {
	if _, err := Load("fr"); err == nil {
		t.Error("Load(fr) succeeded")
	}
}

func TestT(t *testing.T) {
	c := &Catalog{lang: English, msgs: map[string]string{"k": "{a} of {b}, {a}"}}
	if got := c.T("k", "a", "1", "b", "2"); got != "1 of 2, 1" {
		t.Errorf("T = %q", got)
	}
	if got := c.T("missing"); got != "missing" {
		t.Errorf("missing key = %q", got)
	}
	// A value that looks like a placeholder is not expanded again.
	if got := c.T("k", "a", "{b}", "b", "x"); got != "{b} of x, {b}" {
		t.Errorf("T = %q", got)
	}
}

func TestPlaceholders(t *testing.T) {
	if got := Placeholders("{b} {a} {b} {"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Placeholders = %v", got)
	}
}

func d(t *testing.T, s string) usage.Decimal {
	t.Helper()
	v, err := usage.ParseDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestUSD(t *testing.T) {
	for in, want := range map[string]string{
		"0":          "$0.00",
		"0.125":      "$0.13", // half up
		"0.124999":   "$0.12",
		"0.000225":   "$0.00",
		"-0.125":     "-$0.13",
		"-0.001":     "$0.00",
		"1234.5":     "$1,234.50",
		"1234567.89": "$1,234,567.89",
		"999.995":    "$1,000.00",
	} {
		if got := USD(d(t, in)); got != want {
			t.Errorf("USD(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestNumberAndPercent(t *testing.T) {
	for in, want := range map[string]string{"0": "0", "12.5": "12.5", "1234": "1,234", "-1234567.25": "-1,234,567.25"} {
		if got := Number(d(t, in)); got != want {
			t.Errorf("Number(%s) = %q, want %q", in, got, want)
		}
	}
	if got := Rounded(d(t, "2570.5")); got != "2,571" {
		t.Errorf("Rounded = %q", got)
	}
	for in, want := range map[string]string{"80": "80%", "105.66": "105.7%", "0.04": "0%", "1250": "1,250%", "33.35": "33.4%"} {
		if got := Percent(d(t, in)); got != want {
			t.Errorf("Percent(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestDateAndClock(t *testing.T) {
	day := time.Date(2026, time.June, 7, 23, 5, 0, 0, time.UTC)
	if got := load(t, English).Date(day); got != "Jun 7" {
		t.Errorf("en Date = %q", got)
	}
	if got := load(t, Japanese).Date(day); got != "6月7日" {
		t.Errorf("ja Date = %q", got)
	}
	// Times are always shown in UTC.
	jst := day.In(time.FixedZone("JST", 9*3600))
	if got := load(t, Japanese).Clock(jst); got != "23:05 UTC" {
		t.Errorf("Clock = %q", got)
	}
	if got := load(t, English).Month(usage.Period{Year: 2026, Month: time.June}); got != "2026-06" {
		t.Errorf("Month = %q", got)
	}
}
