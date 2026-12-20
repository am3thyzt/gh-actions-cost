package usage

import (
	"testing"
	"time"
)

var june = Period{Year: 2026, Month: time.June}

func TestParseDate(t *testing.T) {
	want := time.Date(2026, time.June, 3, 0, 0, 0, 0, time.UTC)
	for _, in := range []string{
		"2026-06-03", "2026-06-03T00:00:00Z", "2026-06-03T23:59:59.999Z",
		"2026-06-04T08:00:00+09:00", " 2026-06-03 ",
	} {
		got, err := ParseDate(in)
		if err != nil || !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("ParseDate(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "2026-6-3", "2026-06-31", "06/03/2026", "2026-06-03T00:00:00"} {
		if _, err := ParseDate(in); err == nil {
			t.Errorf("ParseDate(%q) succeeded", in)
		}
	}
}

func TestPeriod(t *testing.T) {
	if got := june.String(); got != "2026-06" {
		t.Errorf("String = %s", got)
	}
	if !(Period{2025, time.December}).Before(Period{2026, time.January}) || june.Before(june) {
		t.Error("Before")
	}
	if got := PeriodOf(time.Date(2026, time.July, 1, 3, 0, 0, 0, time.FixedZone("UTC+9", 9*60*60))); got != june {
		t.Errorf("PeriodOf = %v", got)
	}
}

func TestPeriodDays(t *testing.T) {
	for p, want := range map[Period]int{
		{2026, time.June}:     30,
		{2026, time.December}: 31,
		{2027, time.February}: 28,
		{2028, time.February}: 29,
		{2100, time.February}: 28,
		{2000, time.February}: 29,
	} {
		if got := p.Days(); got != want {
			t.Errorf("%s.Days() = %d, want %d", p, got, want)
		}
	}
}
