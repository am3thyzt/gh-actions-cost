package tui

import (
	"strings"
	"testing"
)

func TestWideRangesAreSorted(t *testing.T) {
	for i, r := range wideRanges {
		if r[0] > r[1] || (i > 0 && r[0] <= wideRanges[i-1][1]) {
			t.Fatalf("range %d %X-%X is not sorted or overlaps", i, r[0], r[1])
		}
	}
}

func TestWidth(t *testing.T) {
	for s, want := range map[string]int{
		"":                   0,
		"abc":                3,
		"日別":                 4,
		"ｱ":                  1, // halfwidth katakana
		"Ａ":                  2, // fullwidth Latin
		"がｶﾞ":                4, // combining voiced mark is zero width
		"e\u0301":            1, // combining acute accent
		"█▁─│":               4, // block and box drawing are narrow
		"🚀":                  2,
		"\x1b[1mbold\x1b[0m": 4, // SGR is skipped
		"（リポジトリなし）":          18,
	} {
		if got := width(s); got != want {
			t.Errorf("width(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestTruncateAndPad(t *testing.T) {
	cases := []struct {
		in   string
		w    int
		want string
	}{
		{"octo-test/demo-app", 10, "octo-test…"},
		{"short", 10, "short"},
		{"使用分数と費用", 7, "使用分…"}, // never splits a wide character
		{"使用分数と費用", 8, "使用分…"},
		{"abc", 0, ""},
	}
	for _, c := range cases {
		got := truncate(c.in, c.w)
		if got != c.want || width(got) > max(c.w, 0) {
			t.Errorf("truncate(%q, %d) = %q (width %d), want %q", c.in, c.w, got, width(got), c.want)
		}
	}
	if got := padRight("日別", 6); got != "日別  " {
		t.Errorf("padRight = %q", got)
	}
	if got := padLeft("日別", 6); got != "  日別" {
		t.Errorf("padLeft = %q", got)
	}
	if got := fit(bold("ab"), 4); width(got) != 4 || !strings.HasPrefix(got, sgrBold) {
		t.Errorf("fit kept styles wrong: %q", got)
	}
	if got := fit(bold("abcdef"), 4); width(got) != 4 || strings.Contains(got, "\x1b") {
		t.Errorf("fit of a long styled line = %q", got)
	}
}

func TestSanitize(t *testing.T) {
	for in, want := range map[string]string{
		"octo/demo":               "octo/demo",
		"evil\x1b[2J\x1b]0;x\x07": `evil\x1b[2J\x1b]0;x\x07`,
		"line\nbreak\rcr\ttab":    `line\x0abreak\x0dcr\x09tab`,
		"c1\u009b31m":             `c1\x9b31m`,
		"bidi\u202egnp.exe":       `bidi\u202egnp.exe`,
		"isolate\u2066x\u2069":    `isolate\u2066x\u2069`,
		"日本語のリポジトリ":               "日本語のリポジトリ",
		"del\x7f":                 `del\x7f`,
		"replacement\uFFFDkept":   "replacement\uFFFDkept",
	} {
		got := sanitize(in)
		if got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
		if strings.ContainsAny(got, "\x1b\n\r\t\x07\u009b\u202e") {
			t.Errorf("sanitize(%q) kept a control character", in)
		}
	}
	if got := sanitizeLines("first\r\n\n second \x1b[31m\n"); len(got) != 2 || got[1] != `second \x1b[31m` {
		t.Errorf("sanitizeLines = %q", got)
	}
}

func TestWrap(t *testing.T) {
	got := wrap("one two three four", 9)
	if strings.Join(got, "|") != "one two|three|four" {
		t.Errorf("wrap = %q", got)
	}
	for _, l := range wrap("割引後の費用は割引を引いた従量利用額です。", 10) {
		if width(l) > 10 {
			t.Errorf("wrapped line %q is %d wide", l, width(l))
		}
	}
	if got := wrap("x", 0); got != nil {
		t.Errorf("wrap at width 0 = %q", got)
	}
}

// Japanese text fills each line rather than breaking early at the only
// space.
func TestWrapFillsJapaneseLines(t *testing.T) {
	// Breaking at the only space would leave a first line of 24 of the
	// 50 columns.
	lines := wrap("手元での比較です。GitHub の予算やアラートは読み取りも変更もしません。", 50)
	if len(lines) < 2 || width(lines[0]) < 48 {
		t.Errorf("the first line is short: %q", lines)
	}
	for _, l := range lines {
		if width(l) > 50 {
			t.Errorf("%q is wider than 50", l)
		}
	}
	if got := wrap("short words stay whole here", 12); strings.Join(got, "|") != "short words|stay whole|here" {
		t.Errorf("English words were split: %q", got)
	}
}
