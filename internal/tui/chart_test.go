package tui

import (
	"strings"
	"testing"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// dec parses a fictional amount.
func dec(t *testing.T, s string) usage.NullDecimal {
	t.Helper()
	d, err := usage.ParseDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return usage.NullDecimal{Decimal: d, Valid: true}
}

func pt(t *testing.T, v string, started, empty bool) point {
	t.Helper()
	return point{value: usage.Measure{Value: dec(t, v).Decimal}, started: started, empty: empty}
}

func TestBarsMarkEveryDayState(t *testing.T) {
	ps := []point{
		pt(t, "8", true, false),    // top of the scale
		pt(t, "0.01", true, false), // tiny but positive
		pt(t, "0", true, false),    // measured zero
		pt(t, "0", true, true),     // no rows
		{value: usage.Measure{Unknown: true}, started: true},
		pt(t, "0", false, false), // not started: blank
	}
	lines := bars(ps, 2, 6, 1)
	if len(lines) != 3 {
		t.Fatalf("lines = %d, want 2 rows and an axis", len(lines))
	}
	bottom := []rune(stripStyles(lines[1]))
	want := []rune{'█', '▁', markZero, markEmpty, markUnknown, ' '}
	for i, r := range want {
		if bottom[i] != r {
			t.Errorf("day %d bottom = %q, want %q (row %q)", i, bottom[i], r, string(bottom))
		}
	}
	if top := []rune(stripStyles(lines[0])); top[0] != '█' || top[1] != ' ' {
		t.Errorf("top row = %q", string(top))
	}
	if !strings.Contains(lines[1], accent("▁")) {
		t.Errorf("selected day is not highlighted: %q", lines[1])
	}
	if axis := []rune(stripStyles(lines[2])); len(axis) < 2 || axis[1] != '▲' {
		t.Errorf("axis = %q", axis)
	}
}

func TestBarsAllZeroDrawsNoBars(t *testing.T) {
	lines := bars([]point{pt(t, "0", true, false), pt(t, "0", true, false)}, 3, 4, -1)
	for _, l := range lines[:2] {
		if strings.TrimSpace(stripStyles(l)) != "" {
			t.Errorf("row %q should be empty", l)
		}
	}
	if got := stripStyles(lines[2]); !strings.Contains(got, "_") {
		t.Errorf("bottom row %q should mark zeros", got)
	}
}

func TestAxis(t *testing.T) {
	got := stripStyles(axis(30, 2, 9))
	for _, label := range []string{"1", "5", "15", "20", "25", "30"} {
		if !strings.Contains(got, label) {
			t.Errorf("axis %q lacks %s", got, label)
		}
	}
	if []rune(got)[18] != '▲' {
		t.Errorf("caret not under day 10: %q", got)
	}
	if strings.Contains(got, "10") {
		t.Errorf("label 10 overlaps the caret: %q", got)
	}
}

func TestProgressIsCappedAt100(t *testing.T) {
	for in, want := range map[string]string{
		"0":     "[░░░░░░░░░░]",
		"0.1":   "[█░░░░░░░░░]", // any use shows
		"80":    "[████████░░]",
		"100":   "[██████████]",
		"112.5": "[██████████]",
	} {
		if got := progress(dec(t, in).Decimal, 10); got != want {
			t.Errorf("progress(%s) = %q, want %q", in, got, want)
		}
	}
}
