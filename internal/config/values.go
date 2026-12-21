package config

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// Supported interface languages.
const (
	LangEnglish  = "en"
	LangJapanese = "ja"
)

// DefaultLang is used when no language is saved or given.
const DefaultLang = LangEnglish

// maxBudgetDigits bounds the integer part of a budget so that a typo cannot
// produce an absurd target.
const maxBudgetDigits = 12

// budgetPattern accepts a nonnegative USD amount with up to two decimal
// places, without signs, currency symbols, grouping separators, exponents or
// leading zeros.
var budgetPattern = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,` + fmt.Sprint(maxBudgetDigits-1) + `})(?:\.[0-9]{1,2})?$`)

// ParseLang validates a language code. It accepts "en" and "ja".
func ParseLang(s string) (string, error) {
	switch s {
	case LangEnglish, LangJapanese:
		return s, nil
	}
	return "", fmt.Errorf("invalid language %q: use en or ja", s)
}

// ParseBudget parses a local monthly budget in USD, for example "25" or
// "25.50". Zero is a valid target.
func ParseBudget(s string) (usage.Decimal, error) {
	if !budgetPattern.MatchString(s) {
		return usage.Decimal{}, fmt.Errorf("invalid budget %q: use a nonnegative USD amount with up to two decimal places, such as 25 or 25.50", s)
	}
	d, err := usage.ParseDecimal(s)
	if err != nil {
		return usage.Decimal{}, fmt.Errorf("invalid budget %q", s)
	}
	return d, nil
}

// MaxPort is the highest TCP port.
const MaxPort = 65535

// portPattern accepts a decimal port without signs, spaces or leading zeros.
var portPattern = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,4})$`)

// ParsePort parses a dashboard port. Zero lets the OS choose a free port.
func ParsePort(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if !portPattern.MatchString(s) || err != nil || checkPort(n) != nil {
		return 0, fmt.Errorf("invalid port %q: use 0-%d, where 0 lets the OS choose", s, MaxPort)
	}
	return n, nil
}

func checkPort(n int) error {
	if n < 0 || n > MaxPort {
		return fmt.Errorf("invalid port %d: use 0-%d, where 0 lets the OS choose", n, MaxPort)
	}
	return nil
}

// ParseBool parses an on/off setting. It accepts only "true" and "false".
func ParseBool(s string) (bool, error) {
	switch s {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("invalid value %q: use true or false", s)
}
