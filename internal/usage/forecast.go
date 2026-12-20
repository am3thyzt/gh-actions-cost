package usage

// Forecast estimates month-end runner minutes for the current month.
type Forecast struct {
	// Available is false for closed months and on the first UTC day.
	Available bool
	// Minutes is usage so far, including provisional today, plus Average
	// times RemainingDays.
	Minutes Measure
	// Average is runner minutes per completed UTC day, counting empty days
	// as zero.
	Average       Decimal
	CompletedDays int
	// RemainingDays counts days strictly after today.
	RemainingDays int
	// Incomplete reports that the inputs may be understated.
	Incomplete bool
}

// Forecast estimates month-end runner minutes as usage so far, including
// provisional today, plus the average per completed UTC day times the days
// strictly after today. Empty completed days count as zero. The forecast is
// unavailable for closed months and on the first UTC day of the month.
func (r *Report) Forecast() Forecast {
	asOf := r.AsOf.UTC()
	if PeriodOf(asOf) != r.Period {
		return Forecast{}
	}
	today := asOf.Day()
	completed := today - 1
	if completed < 1 {
		return Forecast{}
	}
	var past Measure
	incomplete := r.Summary.Incomplete
	for i := range completed {
		past.merge(r.Days[i].Minutes)
		incomplete = incomplete || r.Days[i].Incomplete
	}
	avg, _ := past.Value.Quo(NewDecimal(int64(completed)))
	remaining := len(r.Days) - today
	minutes := r.Summary.Minutes
	minutes.Value = minutes.Value.Add(avg.Mul(NewDecimal(int64(remaining))))
	return Forecast{
		Available:     true,
		Minutes:       minutes,
		Average:       avg,
		CompletedDays: completed,
		RemainingDays: remaining,
		Incomplete:    incomplete,
	}
}
