package tui

import (
	"fmt"
	"strings"
	"unicode"
)

// ellipsis marks trimmed text. It is one column wide.
const ellipsis = "…"

// wideRanges lists East Asian Wide and Fullwidth code points, which take two
// terminal columns. Ambiguous-width characters, such as box drawing and
// block elements, are treated as one column, as most terminals do.
var wideRanges = [][2]rune{
	{0x1100, 0x115F},   // Hangul Jamo initials
	{0x231A, 0x231B},   // watch, hourglass
	{0x2329, 0x232A},   // angle brackets
	{0x23E9, 0x23EC},   // media symbols
	{0x23F0, 0x23F0},   // alarm clock
	{0x23F3, 0x23F3},   // hourglass
	{0x25FD, 0x25FE},   // small squares
	{0x2614, 0x2615},   // umbrella, hot beverage
	{0x2648, 0x2653},   // zodiac
	{0x267F, 0x267F},   // wheelchair
	{0x2693, 0x2693},   // anchor
	{0x26A1, 0x26A1},   // high voltage
	{0x26AA, 0x26AB},   // circles
	{0x26BD, 0x26BE},   // balls
	{0x26C4, 0x26C5},   // snowman, sun
	{0x26CE, 0x26CE},   // ophiuchus
	{0x26D4, 0x26D4},   // no entry
	{0x26EA, 0x26EA},   // church
	{0x26F2, 0x26F5},   // fountain to sailboat
	{0x26FA, 0x26FD},   // tent to fuel pump
	{0x2705, 0x2705},   // check mark
	{0x270A, 0x270B},   // fists
	{0x2728, 0x2728},   // sparkles
	{0x274C, 0x274C},   // cross mark
	{0x274E, 0x274E},   // cross mark
	{0x2753, 0x2755},   // question marks
	{0x2757, 0x2757},   // exclamation mark
	{0x2795, 0x2797},   // plus, minus, division
	{0x27B0, 0x27B0},   // curly loop
	{0x27BF, 0x27BF},   // double curly loop
	{0x2B1B, 0x2B1C},   // large squares
	{0x2B50, 0x2B50},   // star
	{0x2B55, 0x2B55},   // circle
	{0x2E80, 0x303E},   // CJK radicals, symbols and punctuation
	{0x3041, 0x33FF},   // kana, CJK compatibility
	{0x3400, 0x4DBF},   // CJK extension A
	{0x4E00, 0x9FFF},   // CJK unified ideographs
	{0xA000, 0xA4CF},   // Yi
	{0xA960, 0xA97F},   // Hangul Jamo extended A
	{0xAC00, 0xD7A3},   // Hangul syllables
	{0xF900, 0xFAFF},   // CJK compatibility ideographs
	{0xFE10, 0xFE19},   // vertical forms
	{0xFE30, 0xFE6F},   // CJK compatibility forms, small forms
	{0xFF00, 0xFF60},   // fullwidth forms
	{0xFFE0, 0xFFE6},   // fullwidth signs
	{0x16FE0, 0x18CFF}, // Tangut and other ideographic scripts
	{0x1B000, 0x1B2FF}, // kana supplement and extensions
	{0x1F004, 0x1F004}, // mahjong tile
	{0x1F0CF, 0x1F0CF}, // playing card
	{0x1F18E, 0x1F18E}, // AB button
	{0x1F191, 0x1F19A}, // squared words
	{0x1F200, 0x1F2FF}, // enclosed ideographic supplement
	{0x1F300, 0x1F64F}, // pictographs, emoticons
	{0x1F680, 0x1F6FF}, // transport and map symbols
	{0x1F7E0, 0x1F7EB}, // colored shapes
	{0x1F90C, 0x1F9FF}, // supplemental pictographs
	{0x1FA70, 0x1FAFF}, // symbols and pictographs extended A
	{0x20000, 0x3FFFD}, // CJK extensions B and later
}

// runeWidth returns the number of terminal columns r occupies.
func runeWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 0x300:
		return 1
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), unicode.Is(unicode.Cf, r):
		return 0
	case r >= 0xFE00 && r <= 0xFE0F: // variation selectors
		return 0
	}
	lo, hi := 0, len(wideRanges)
	for lo < hi {
		m := (lo + hi) / 2
		switch {
		case r < wideRanges[m][0]:
			hi = m
		case r > wideRanges[m][1]:
			lo = m + 1
		default:
			return 2
		}
	}
	return 1
}

// width returns the number of columns s occupies. SGR escape sequences
// written by this package are skipped.
func width(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i += escLen(s[i:])
			continue
		}
		r, size := decodeRune(s[i:])
		n += runeWidth(r)
		i += size
	}
	return n
}

// escLen returns the length of the CSI sequence at the start of s, or 1 if
// s does not start with one.
func escLen(s string) int {
	if len(s) < 2 || s[1] != '[' {
		return 1
	}
	for j := 2; j < len(s); j++ {
		if s[j] >= 0x40 && s[j] <= 0x7e {
			return j + 1
		}
	}
	return len(s)
}

func decodeRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 0
}

// truncate shortens plain text s to at most w columns, ending with an
// ellipsis when text was removed.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if width(s) <= w {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		rw := runeWidth(r)
		if n+rw > w-1 {
			break
		}
		b.WriteRune(r)
		n += rw
	}
	b.WriteString(ellipsis)
	return b.String()
}

// truncateMiddle shortens plain text s to at most w columns by replacing
// its middle with an ellipsis. Keeping both ends tells apart names that
// differ only at the end, such as actions_linux and actions_linux_4_core.
// Leading spaces, an indent, are kept whole.
func truncateMiddle(s string, w int) string {
	if width(s) <= w {
		return s
	}
	body := strings.TrimLeft(s, " ")
	indent := s[:len(s)-len(body)]
	room := w - len(indent)
	if room < 3 {
		return truncate(s, w)
	}
	tailW := (room - 1) / 2
	head := truncateExact(body, room-1-tailW)
	if width(head) > room-1-tailW {
		head = "" // a wide character does not fit
	}
	tail := suffixExact(body, room-1-width(head))
	return indent + head + ellipsis + tail
}

// suffixExact returns the longest suffix of s that fits in w columns.
func suffixExact(s string, w int) string {
	n := 0
	start := len(s)
	for start > 0 {
		r, size := lastRune(s[:start])
		if n+runeWidth(r) > w {
			break
		}
		n += runeWidth(r)
		start -= size
	}
	return s[start:]
}

func lastRune(s string) (rune, int) {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i]&0xC0 != 0x80 { // the first byte of a UTF-8 sequence
			r, _ := decodeRune(s[i:])
			return r, len(s) - i
		}
	}
	return 0, len(s)
}

// padMiddle shortens plain text s in the middle to w columns, as
// truncateMiddle does, and fills the rest with spaces.
func padMiddle(s string, w int) string {
	s = truncateMiddle(s, w)
	return s + strings.Repeat(" ", max(0, w-width(s)))
}

// padRight truncates plain text s to w columns and fills the rest with
// spaces.
func padRight(s string, w int) string {
	s = truncate(s, w)
	return s + strings.Repeat(" ", max(0, w-width(s)))
}

// padLeft truncates plain text s to w columns and right-aligns it.
func padLeft(s string, w int) string {
	s = truncate(s, w)
	return strings.Repeat(" ", max(0, w-width(s))) + s
}

// fit pads or cuts a styled line to exactly w columns. Styled lines are
// built to fit, so cutting only happens on very narrow terminals; it drops
// styles to keep escape sequences intact.
func fit(s string, w int) string {
	if n := width(s); n <= w {
		return s + strings.Repeat(" ", w-n)
	}
	return padRight(stripStyles(s), w)
}

// stripStyles removes SGR escape sequences from s.
func stripStyles(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i += escLen(s[i:])
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// sanitize makes external text, such as repository names, SKU labels and
// error messages, safe to print. Control characters, including escape
// sequences and line breaks, and bidirectional formatting characters are
// shown as visible escapes, so data cannot move the cursor, change colors
// or reorder text.
func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\uFFFD':
			b.WriteRune(r)
		case unicode.IsControl(r), isBidiControl(r):
			if r < 0x100 {
				fmt.Fprintf(&b, `\x%02x`, r)
			} else {
				fmt.Fprintf(&b, `\u%04x`, r)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isBidiControl(r rune) bool {
	return r == 0x061C || r == 0x200E || r == 0x200F ||
		(r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
}

// sanitizeLines splits external multi-line text, such as an error message,
// into sanitized lines.
func sanitizeLines(s string) []string {
	parts := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, sanitize(p))
		}
	}
	return out
}

// wrap breaks plain text into lines of at most w columns, at spaces where
// possible. Words with wide characters, such as Japanese, fill the line
// and are broken anywhere, so a short word before them does not end a
// line early.
func wrap(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	var lines []string
	var line strings.Builder
	n := 0
	flush := func() {
		lines = append(lines, line.String())
		line.Reset()
		n = 0
	}
	for _, word := range strings.Fields(s) {
		ww := width(word)
		sep := 0
		if n > 0 {
			sep = 1
		}
		if n+sep+ww <= w {
			if sep == 1 {
				line.WriteByte(' ')
			}
			line.WriteString(word)
			n += sep + ww
			continue
		}
		if ww <= w && !hasWide(word) { // the word fits on a line of its own
			flush()
			line.WriteString(word)
			n = ww
			continue
		}
		// A word longer than a line fills the current line and continues.
		for word != "" {
			sep = 0
			if n > 0 {
				sep = 1
			}
			if n+sep >= w {
				flush()
				continue
			}
			head := truncateExact(word, w-n-sep)
			if width(head) > w-n-sep { // a wide character does not fit
				flush()
				continue
			}
			if sep == 1 {
				line.WriteByte(' ')
			}
			line.WriteString(head)
			n += sep + width(head)
			word = word[len(head):]
			if word != "" {
				flush()
			}
		}
	}
	if n > 0 {
		flush()
	}
	return lines
}

// hasWide reports whether s has a wide character, such as Japanese, which
// may be broken anywhere rather than moved whole to the next line.
func hasWide(s string) bool {
	for _, r := range s {
		if runeWidth(r) == 2 {
			return true
		}
	}
	return false
}

// truncateExact returns the longest prefix of s that fits in w columns,
// without an ellipsis.
func truncateExact(s string, w int) string {
	n := 0
	for i, r := range s {
		rw := runeWidth(r)
		if n+rw > w {
			if i == 0 {
				return string(r) // never return an empty prefix
			}
			return s[:i]
		}
		n += rw
	}
	return s
}

// Text styles use basic SGR attributes and the standard palette, so the
// terminal's own theme decides the colors in light and dark mode. Every
// state also has a text marker, so nothing depends on color alone.
const (
	sgrReset   = "\x1b[0m"
	sgrBold    = "\x1b[1m"
	sgrFaint   = "\x1b[2m"
	sgrReverse = "\x1b[7m"
	sgrYellow  = "\x1b[33m"
	sgrRed     = "\x1b[31m"
	sgrCyan    = "\x1b[36m"
)

func style(s, sgr string) string {
	if s == "" {
		return s
	}
	return sgr + s + sgrReset
}

func bold(s string) string     { return style(s, sgrBold) }
func faint(s string) string    { return style(s, sgrFaint) }
func reverse(s string) string  { return style(s, sgrReverse) }
func warnText(s string) string { return style(s, sgrYellow) }
func errText(s string) string  { return style(s, sgrRed+sgrBold) }
func accent(s string) string   { return style(s, sgrCyan) }

// clamp limits v to [lo, hi]. An empty range returns lo.
func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return min(max(v, lo), hi)
}
