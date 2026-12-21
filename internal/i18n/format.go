package i18n

import (
	"strings"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// USD formats an amount in US dollars with two decimal places, rounding half
// up, and grouping thousands, for example "$1,234.50" or "-$0.13". The same
// format is used in both languages. It is meant for display only.
func USD(d usage.Decimal) string {
	s := d.StringFixed(2)
	sign := ""
	if strings.HasPrefix(s, "-") {
		s = s[1:]
		if strings.Trim(s, "0.") != "" {
			sign = "-"
		}
	}
	return sign + "$" + group(s)
}

// Number formats d exactly, grouping thousands, for example "1,234.5".
func Number(d usage.Decimal) string {
	s := d.String()
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	return sign + group(s)
}

// Rounded formats d rounded half up to a whole number, grouping thousands.
// It is meant for derived values such as forecasts.
func Rounded(d usage.Decimal) string {
	return Number(d.RoundHalfUp(0))
}

// Percent formats a percentage rounded half up to one decimal place, without
// a trailing ".0", for example "80%" or "112.5%".
func Percent(d usage.Decimal) string {
	s := d.StringFixed(1)
	s = strings.TrimSuffix(s, ".0")
	if s == "-0" {
		s = "0"
	}
	return group(s) + "%"
}

// group inserts thousands separators into an unsigned decimal string.
func group(s string) string {
	intPart, frac, hasFrac := strings.Cut(s, ".")
	if len(intPart) > 3 {
		var b strings.Builder
		head := len(intPart) % 3
		if head > 0 {
			b.WriteString(intPart[:head])
		}
		for i := head; i < len(intPart); i += 3 {
			if b.Len() > 0 {
				b.WriteByte(',')
			}
			b.WriteString(intPart[i : i+3])
		}
		intPart = b.String()
	}
	if hasFrac {
		return intPart + "." + frac
	}
	return intPart
}

// Date formats a UTC day as a short label, for example "Jun 7" in English
// and "6月7日" in Japanese.
func (c *Catalog) Date(t time.Time) string {
	t = t.UTC()
	if c.lang == Japanese {
		return t.Format("1月2日")
	}
	return t.Format("Jan 2")
}

// Clock formats a time of day in UTC, for example "09:05 UTC".
func (c *Catalog) Clock(t time.Time) string {
	return t.UTC().Format("15:04") + " UTC"
}

// Month formats a UTC month, for example "2026-06".
func (c *Catalog) Month(p usage.Period) string {
	return p.String()
}
