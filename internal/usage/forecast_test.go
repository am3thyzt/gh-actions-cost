package usage

import (
	"errors"
	"testing"
	"time"
)

func TestForecastCurrentMonth(t *testing.T) {
	// Days 1–9 are complete (day 3 has no rows), day 10 is provisional.
	src := dailyMinutes(t, map[int]string{1: "10", 2: "20", 4: "15", 5: "5", 6: "10", 7: "10", 8: "10", 9: "10", 10: "50"})
	now := time.Date(2026, time.June, 10, 15, 0, 0, 0, time.UTC)
	f := mustBuild(t, june, now, src).Forecast()
	if !f.Available || f.CompletedDays != 9 || f.RemainingDays != 20 || f.Incomplete || f.Minutes.Unknown {
		t.Fatalf("forecast = %+v", f)
	}
	// The empty day 3 counts as zero: 90 minutes over 9 completed days.
	checkDec(t, "average", f.Average, "10")
	// 140 so far, including provisional today, + 10 × 20 remaining days.
	checkDec(t, "forecast", f.Minutes.Value, "340")
}

func TestForecastClosedMonth(t *testing.T) {
	if f := mustBuild(t, june, afterJune, closedMonthSource(t)).Forecast(); f.Available {
		t.Errorf("forecast available for a closed month: %+v", f)
	}
}

func TestForecastPartialReport(t *testing.T) {
	src := dailyMinutes(t, map[int]string{2: "10"})
	src.Gaps = []Gap{{Code: "page_failed"}}
	now := time.Date(2026, time.June, 10, 9, 0, 0, 0, time.UTC)
	f := mustBuild(t, june, now, src).Forecast()
	if !f.Available || !f.Incomplete {
		t.Errorf("forecast = %+v", f)
	}
}

func TestForecastFractionalAverage(t *testing.T) {
	src := dailyMinutes(t, map[int]string{1: "4", 2: "6"})
	now := time.Date(2026, time.June, 4, 1, 0, 0, 0, time.UTC)
	f := mustBuild(t, june, now, src).Forecast()
	// 10 minutes over 3 completed days, 26 days after today.
	avg, _ := NewDecimal(10).Quo(NewDecimal(3))
	if f.Average.Cmp(avg) != 0 {
		t.Errorf("average = %s", f.Average)
	}
	want := NewDecimal(10).Add(avg.Mul(NewDecimal(26)))
	if f.Minutes.Value.Cmp(want) != 0 {
		t.Errorf("forecast = %s, want %s", f.Minutes.Value, want)
	}
	if got := f.Minutes.Value.StringFixed(0); got != "97" {
		t.Errorf("forecast display = %s, want 97", got)
	}
}

func TestForecastBoundaries(t *testing.T) {
	src := dailyMinutes(t, map[int]string{1: "30"})

	t.Run("first day", func(t *testing.T) {
		now := time.Date(2026, time.June, 1, 23, 59, 59, 0, time.UTC)
		r := mustBuild(t, june, now, src)
		if r.Forecast().Available {
			t.Error("forecast shown on day one")
		}
		if r.Days[0].Status != DayProvisional {
			t.Errorf("day 1 status = %s", r.Days[0].Status)
		}
		checkDec(t, "minutes", r.Summary.Minutes.Value, "30")
	})

	t.Run("last day", func(t *testing.T) {
		now := time.Date(2026, time.June, 30, 0, 0, 0, 0, time.UTC)
		f := mustBuild(t, june, now, src).Forecast()
		if !f.Available || f.RemainingDays != 0 || f.CompletedDays != 29 {
			t.Fatalf("forecast = %+v", f)
		}
		checkDec(t, "forecast", f.Minutes.Value, "30")
	})

	t.Run("UTC rollover", func(t *testing.T) {
		// 08:30 on July 1 in UTC+9 is still June 30 in UTC.
		tokyo := time.FixedZone("UTC+9", 9*60*60)
		now := time.Date(2026, time.July, 1, 8, 30, 0, 0, tokyo)
		r := mustBuild(t, june, now, src)
		if r.Days[29].Status != DayProvisional || !r.Forecast().Available || r.Forecast().RemainingDays != 0 {
			t.Errorf("day 30 = %s, forecast = %+v", r.Days[29].Status, r.Forecast())
		}
		if _, err := Build(Period{2026, time.July}, now, &Source{}); !errors.Is(err, ErrFuturePeriod) {
			t.Errorf("July before UTC rollover: err = %v", err)
		}
		// One hour later July has started in UTC and June is closed.
		r = mustBuild(t, june, now.Add(time.Hour), src)
		if r.Forecast().Available || r.Days[29].Status != DayClosed {
			t.Error("June should be closed after UTC midnight")
		}
	})

	t.Run("leap February", func(t *testing.T) {
		feb := Period{2028, time.February}
		if feb.Days() != 29 || (Period{2027, time.February}).Days() != 28 {
			t.Fatalf("February days = %d", feb.Days())
		}
		src := &Source{Items: []Item{
			row(t, "2028-02-29", "demo-app", "Actions Linux", "Minutes", "1", "0", "0", "0"),
			row(t, "2028-02-01", "demo-app", "Actions Linux", "Minutes", "28", "0", "0", "0"),
		}}
		now := time.Date(2028, time.February, 15, 0, 0, 0, 0, time.UTC)
		r := mustBuild(t, feb, now, src)
		if len(r.Days) != 29 || r.Forecast().RemainingDays != 14 || r.Forecast().CompletedDays != 14 {
			t.Fatalf("days = %d forecast = %+v", len(r.Days), r.Forecast())
		}
		// 29 minutes so far (including a row dated after today) + 2 × 14.
		checkDec(t, "forecast", r.Forecast().Minutes.Value, "57")
		if !r.Days[28].Known() {
			t.Error("a later day with rows must not be hidden")
		}
	})

	t.Run("unknown minutes", func(t *testing.T) {
		it := row(t, "2026-06-01", "demo-app", "Actions Linux", "Minutes", "0", "0", "0", "0")
		it.Quantity = NullDecimal{}
		now := time.Date(2026, time.June, 3, 0, 0, 0, 0, time.UTC)
		f := mustBuild(t, june, now, &Source{Items: []Item{it}}).Forecast()
		if !f.Available || !f.Minutes.Unknown {
			t.Errorf("forecast = %+v", f)
		}
	})
}
