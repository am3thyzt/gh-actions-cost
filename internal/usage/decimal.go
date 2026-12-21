// Package usage aggregates personal GitHub Actions billing usage into a
// monthly report.
//
// The package is pure: it performs no API calls or other I/O. Quantities and
// amounts are exact decimals. Values are rounded only when formatted for
// display.
package usage

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// maxExponent bounds the decimal exponent accepted by ParseDecimal so that a
// hostile or corrupt input such as 1e999999999 cannot allocate huge numbers.
const maxExponent = 100

// approxDigits is the number of fractional digits String uses for values
// without a finite decimal expansion, such as averages and percentages.
const approxDigits = 18

// jsonNumber matches the JSON number grammar (RFC 8259, section 6).
var jsonNumber = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE]([+-]?[0-9]+))?$`)

// Decimal is an immutable exact rational number. Values parsed from decimal
// text keep their full precision. The zero value is 0.
type Decimal struct {
	r *big.Rat // nil means zero; never mutated after construction
}

// NewDecimal returns n as a Decimal.
func NewDecimal(n int64) Decimal {
	return Decimal{r: new(big.Rat).SetInt64(n)}
}

// ParseDecimal parses s using the JSON number grammar, for example "12",
// "0.008" or "1.5e-3". Signs other than a leading minus, currency symbols,
// grouping separators and fractions are rejected.
func ParseDecimal(s string) (Decimal, error) {
	m := jsonNumber.FindStringSubmatch(s)
	if m == nil {
		return Decimal{}, fmt.Errorf("usage: invalid decimal %q", s)
	}
	if m[1] != "" {
		exp, err := strconv.Atoi(m[1])
		if err != nil || exp > maxExponent || exp < -maxExponent {
			return Decimal{}, fmt.Errorf("usage: decimal exponent out of range in %q", s)
		}
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return Decimal{}, fmt.Errorf("usage: invalid decimal %q", s)
	}
	return Decimal{r: r}, nil
}

func (d Decimal) rat() *big.Rat {
	if d.r == nil {
		return new(big.Rat)
	}
	return d.r
}

// Add returns d + e.
func (d Decimal) Add(e Decimal) Decimal {
	return Decimal{r: new(big.Rat).Add(d.rat(), e.rat())}
}

// Sub returns d - e.
func (d Decimal) Sub(e Decimal) Decimal {
	return Decimal{r: new(big.Rat).Sub(d.rat(), e.rat())}
}

// Mul returns d × e.
func (d Decimal) Mul(e Decimal) Decimal {
	return Decimal{r: new(big.Rat).Mul(d.rat(), e.rat())}
}

// Quo returns d ÷ e. It reports false, and returns zero, when e is zero.
func (d Decimal) Quo(e Decimal) (Decimal, bool) {
	if e.IsZero() {
		return Decimal{}, false
	}
	return Decimal{r: new(big.Rat).Quo(d.rat(), e.rat())}, true
}

// Neg returns -d.
func (d Decimal) Neg() Decimal {
	return Decimal{r: new(big.Rat).Neg(d.rat())}
}

// Cmp compares d and e and returns -1, 0 or +1.
func (d Decimal) Cmp(e Decimal) int {
	return d.rat().Cmp(e.rat())
}

// Sign returns -1, 0 or +1 depending on the sign of d.
func (d Decimal) Sign() int {
	return d.rat().Sign()
}

// IsZero reports whether d equals zero.
func (d Decimal) IsZero() bool {
	return d.Sign() == 0
}

// Float64 returns the nearest float64 value of d, for plotting only.
func (d Decimal) Float64() float64 {
	f, _ := d.rat().Float64()
	return f
}

// RoundHalfUp rounds d to places fractional digits. Ties round away from
// zero, so 0.125 becomes 0.13 and -0.125 becomes -0.13. Negative places are
// treated as zero.
func (d Decimal) RoundHalfUp(places int) Decimal {
	if places < 0 {
		places = 0
	}
	r := d.rat()
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	// floor((2|n|·scale + den) / (2·den)) rounds |n/den|·scale half up.
	num := new(big.Int).Abs(r.Num())
	num.Mul(num, scale)
	num.Lsh(num, 1)
	num.Add(num, r.Denom())
	den := new(big.Int).Lsh(r.Denom(), 1)
	num.Quo(num, den)
	if r.Sign() < 0 {
		num.Neg(num)
	}
	return Decimal{r: new(big.Rat).SetFrac(num, scale)}
}

// StringFixed rounds d half up and formats it with exactly places fractional
// digits, for example "12.30". It is meant for display only.
func (d Decimal) StringFixed(places int) string {
	if places < 0 {
		places = 0
	}
	return d.RoundHalfUp(places).rat().FloatString(places)
}

// String returns the exact decimal representation of d without exponent or
// trailing zeros, for example "0.008". A value without a finite decimal
// expansion, which only Quo can produce, is rounded half up to 18 fractional
// digits.
func (d Decimal) String() string {
	r := d.rat()
	if digits, ok := fractionDigits(r.Denom()); ok {
		return r.FloatString(digits)
	}
	s := d.RoundHalfUp(approxDigits).rat().FloatString(approxDigits)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

// fractionDigits returns the number of fractional digits needed to write
// 1/den exactly in base 10. It reports false if den has a prime factor other
// than 2 or 5.
func fractionDigits(den *big.Int) (int, bool) {
	d := new(big.Int).Set(den)
	twos := int(d.TrailingZeroBits())
	d.Rsh(d, uint(twos))
	five := big.NewInt(5)
	q, r := new(big.Int), new(big.Int)
	fives := 0
	for {
		q.QuoRem(d, five, r)
		if r.Sign() != 0 {
			break
		}
		d.Set(q)
		fives++
	}
	if d.Cmp(big.NewInt(1)) != 0 {
		return 0, false
	}
	return max(twos, fives), true
}

// MarshalJSON encodes d as a JSON number with full precision.
func (d Decimal) MarshalJSON() ([]byte, error) {
	return []byte(d.String()), nil
}

// UnmarshalJSON decodes a JSON number. It rejects null and strings.
func (d *Decimal) UnmarshalJSON(b []byte) error {
	v, err := ParseDecimal(string(bytes.TrimSpace(b)))
	if err != nil {
		return err
	}
	*d = v
	return nil
}

// NullDecimal is a Decimal that may be unknown, such as a missing or null
// value in a billing report. An unknown value is different from zero.
type NullDecimal struct {
	Decimal Decimal
	Valid   bool // Valid is true if Decimal is known
}

// errNotNumber reports a JSON value that is neither a number nor null.
var errNotNumber = errors.New("usage: expected a JSON number or null")

// MarshalJSON encodes an unknown value as null.
func (n NullDecimal) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}
	return n.Decimal.MarshalJSON()
}

// UnmarshalJSON decodes a JSON number or null. A missing field leaves the
// value unknown.
func (n *NullDecimal) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if string(b) == "null" {
		*n = NullDecimal{}
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		return errNotNumber
	}
	var d Decimal
	if err := d.UnmarshalJSON(b); err != nil {
		return err
	}
	*n = NullDecimal{Decimal: d, Valid: true}
	return nil
}
