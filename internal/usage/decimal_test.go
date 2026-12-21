package usage

import (
	"encoding/json"
	"strings"
	"testing"
)

// dec parses s and fails the test on error.
func dec(t *testing.T, s string) Decimal {
	t.Helper()
	d, err := ParseDecimal(s)
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", s, err)
	}
	return d
}

func TestParseDecimal(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"0", "0"},
		{"12", "12"},
		{"-3", "-3"},
		{"0.008", "0.008"},
		{"12.50", "12.5"},
		{"0.1234567890123456789", "0.1234567890123456789"},
		{"1.5e-3", "0.0015"},
		{"2E2", "200"},
		{"1e100", "1" + strings.Repeat("0", 100)},
	}
	for _, tt := range tests {
		if got := dec(t, tt.in).String(); got != tt.want {
			t.Errorf("ParseDecimal(%q).String() = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestParseDecimalRejects(t *testing.T) {
	for _, in := range []string{
		"", " ", "+1", "$1", "1,000", "1_000", ".5", "5.", "01", "1/3", "0x10",
		"NaN", "Inf", "1e", "1e101", "1e-101", "1e999999999", "--1", "1 ",
	} {
		if _, err := ParseDecimal(in); err == nil {
			t.Errorf("ParseDecimal(%q) succeeded, want error", in)
		}
	}
}

func TestDecimalArithmeticIsExact(t *testing.T) {
	// 0.1 + 0.2 is not 0.3 in float64, but is exact here.
	sum := dec(t, "0.1").Add(dec(t, "0.2"))
	if sum.Cmp(dec(t, "0.3")) != 0 || sum.String() != "0.3" {
		t.Fatalf("0.1 + 0.2 = %s, want 0.3", sum)
	}
	if got := dec(t, "1").Sub(dec(t, "0.008")).String(); got != "0.992" {
		t.Errorf("1 - 0.008 = %s", got)
	}
	if got := dec(t, "0.008").Mul(NewDecimal(1000)).String(); got != "8" {
		t.Errorf("0.008 × 1000 = %s", got)
	}
	var zero Decimal
	if !zero.IsZero() || zero.String() != "0" || zero.Sign() != 0 {
		t.Errorf("zero value = %s", zero)
	}
	if got := NewDecimal(5).Neg().String(); got != "-5" {
		t.Errorf("Neg = %s", got)
	}
}

func TestDecimalQuo(t *testing.T) {
	if _, ok := NewDecimal(1).Quo(Decimal{}); ok {
		t.Error("Quo by zero reported ok")
	}
	q, ok := NewDecimal(1).Quo(NewDecimal(3))
	if !ok {
		t.Fatal("Quo(1, 3) not ok")
	}
	if got := q.String(); got != "0.333333333333333333" {
		t.Errorf("1/3 = %s", got)
	}
	if got := q.Mul(NewDecimal(3)).String(); got != "1" {
		t.Errorf("1/3 × 3 = %s, want exact 1", got)
	}
	q, _ = NewDecimal(2).Quo(NewDecimal(3))
	if got := q.String(); got != "0.666666666666666667" {
		t.Errorf("2/3 = %s", got)
	}
	q, _ = NewDecimal(1).Quo(NewDecimal(8))
	if got := q.String(); got != "0.125" {
		t.Errorf("1/8 = %s", got)
	}
}

func TestDecimalRoundHalfUp(t *testing.T) {
	tests := []struct {
		in     string
		places int
		want   string
	}{
		{"0.125", 2, "0.13"},
		{"0.124999", 2, "0.12"},
		{"-0.125", 2, "-0.13"},
		{"-0.001", 2, "0.00"},
		{"0.005", 2, "0.01"},
		{"0.0049", 2, "0.00"},
		{"2.5", 0, "3"},
		{"-2.5", 0, "-3"},
		{"12.3", 2, "12.30"},
		{"7", 2, "7.00"},
		{"19.995", 2, "20.00"},
		{"1.5", -1, "2"},
	}
	for _, tt := range tests {
		if got := dec(t, tt.in).StringFixed(tt.places); got != tt.want {
			t.Errorf("%s.StringFixed(%d) = %q, want %q", tt.in, tt.places, got, tt.want)
		}
	}
	// Rounding does not change the original value.
	d := dec(t, "1.005")
	_ = d.RoundHalfUp(2)
	if d.String() != "1.005" {
		t.Errorf("RoundHalfUp mutated the receiver: %s", d)
	}
}

func TestDecimalFloat64(t *testing.T) {
	if got := dec(t, "0.25").Float64(); got != 0.25 {
		t.Errorf("Float64 = %v", got)
	}
}

func TestDecimalJSON(t *testing.T) {
	var v struct {
		A Decimal     `json:"a"`
		B NullDecimal `json:"b"`
		C NullDecimal `json:"c"`
		D NullDecimal `json:"d"`
	}
	if err := json.Unmarshal([]byte(`{"a": 0.0335, "b": null, "c": 1.25}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A.String() != "0.0335" {
		t.Errorf("A = %s", v.A)
	}
	if v.B.Valid {
		t.Error("null decoded as known")
	}
	if !v.C.Valid || v.C.Decimal.String() != "1.25" {
		t.Errorf("C = %+v", v.C)
	}
	if v.D.Valid {
		t.Error("missing field decoded as known")
	}

	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":0.0335,"b":null,"c":1.25,"d":null}`; string(out) != want {
		t.Errorf("Marshal = %s, want %s", out, want)
	}

	for _, in := range []string{`{"a": "1"}`, `{"a": null}`, `{"b": "1"}`, `{"b": true}`} {
		if err := json.Unmarshal([]byte(in), &v); err == nil {
			t.Errorf("Unmarshal(%s) succeeded, want error", in)
		}
	}
}
