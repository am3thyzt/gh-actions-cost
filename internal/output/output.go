// Package output writes a monthly usage report as JSON or CSV for scripts.
//
// Both formats come from the same Document, so they always agree. Numbers
// keep their full precision and carry no display symbols. Unknown values,
// such as a total with a missing source amount or a day that has not
// started, are null in JSON and empty in CSV, even though the report totals
// count missing contributions as zero. Keys are language-independent. Local
// budget targets are never exported.
package output

import (
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// SchemaVersion is the JSON export schema version. It changes independently
// of the CLI version, only for incompatible changes.
const SchemaVersion = 1

// Document is the export of one monthly report.
type Document struct {
	Meta   Meta   `json:"meta"`
	Result Result `json:"result"`
}

// Meta describes the report.
type Meta struct {
	SchemaVersion int    `json:"schemaVersion"`
	GeneratedAt   string `json:"generatedAt"`
	Timezone      string `json:"timezone"`
	Currency      string `json:"currency"`
	// Period is the UTC calendar month as YYYY-MM.
	Period string `json:"period"`
	// Status is "complete" or "partial".
	Status   string    `json:"status"`
	Warnings []Warning `json:"warnings"`
}

// Warning is a stable, language-independent warning.
type Warning struct {
	Code string `json:"code"`
	// Rows counts affected source rows. It is zero for gaps.
	Rows int `json:"rows"`
	// Gaps lists the failure codes behind a partial report.
	Gaps []string `json:"gaps"`
}

// Result holds the aggregated values.
type Result struct {
	Summary      Summary      `json:"summary"`
	Daily        []Day        `json:"daily"`
	Repositories []Repository `json:"repositories"`
	SKUs         []SKU        `json:"skus"`
}

// Totals are sums for one scope. A nil value is unknown.
type Totals struct {
	RunnerMinutes  *usage.Decimal `json:"runnerMinutes"`
	GrossAmount    *usage.Decimal `json:"grossAmount"`
	DiscountAmount *usage.Decimal `json:"discountAmount"`
	NetAmount      *usage.Decimal `json:"netAmount"`
	// Rows counts source rows. Zero rows on a started day means no usage
	// was reported, not a measured zero.
	Rows int `json:"rows"`
	// Incomplete reports that a known failure may have understated the
	// values.
	Incomplete bool `json:"incomplete"`
}

// Summary holds monthly totals, a split by billing category and the
// month-end forecast.
type Summary struct {
	Totals
	Categories Categories `json:"categories"`
	Forecast   Forecast   `json:"forecast"`
}

// Categories splits monthly totals into runner, storage and other usage.
type Categories struct {
	Runner  Totals `json:"runner"`
	Storage Totals `json:"storage"`
	Other   Totals `json:"other"`
}

// Forecast estimates month-end runner minutes for the current month.
type Forecast struct {
	Available            bool           `json:"available"`
	RunnerMinutes        *usage.Decimal `json:"runnerMinutes"`
	AverageMinutesPerDay *usage.Decimal `json:"averageMinutesPerDay"`
	CompletedDays        int            `json:"completedDays"`
	RemainingDays        int            `json:"remainingDays"`
	Incomplete           bool           `json:"incomplete"`
}

// Day holds one UTC day.
type Day struct {
	Date string `json:"date"`
	// Status is "closed", "provisional" or "future".
	Status string `json:"status"`
	Totals
}

// Repository holds monthly totals for one repository.
type Repository struct {
	// Name is the repository name as returned. It is null for unattributed
	// usage.
	Name *string `json:"name"`
	Totals
}

// SKU holds monthly totals for one billing SKU and unit.
type SKU struct {
	SKU      string `json:"sku"`
	Unit     string `json:"unit"`
	Category string `json:"category"`
	// Quantity is in Unit. It is never summed across units.
	Quantity *usage.Decimal `json:"quantity"`
	Totals
}

// New builds the export of r. generatedAt is recorded in UTC.
func New(r *usage.Report, generatedAt time.Time) Document {
	d := Document{
		Meta: Meta{
			SchemaVersion: SchemaVersion,
			GeneratedAt:   generatedAt.UTC().Format(time.RFC3339),
			Timezone:      "UTC",
			Currency:      "USD",
			Period:        r.Period.String(),
			Status:        string(r.Status),
			Warnings:      []Warning{},
		},
		Result: Result{
			Daily:        make([]Day, 0, len(r.Days)),
			Repositories: make([]Repository, 0, len(r.Repositories)),
			SKUs:         make([]SKU, 0, len(r.SKUs)),
		},
	}
	for _, w := range r.Warnings {
		gaps := w.Gaps
		if gaps == nil {
			gaps = []string{}
		}
		d.Meta.Warnings = append(d.Meta.Warnings, Warning{Code: string(w.Code), Rows: w.Rows, Gaps: gaps})
	}

	d.Result.Summary = Summary{
		Totals: totals(r.Summary.Totals),
		Categories: Categories{
			Runner:  totals(r.Summary.Runner),
			Storage: totals(r.Summary.Storage),
			Other:   totals(r.Summary.Other),
		},
	}
	if f := r.Forecast(); f.Available {
		d.Result.Summary.Forecast = Forecast{
			Available:            true,
			RunnerMinutes:        measure(f.Minutes),
			AverageMinutesPerDay: ptr(f.Average),
			CompletedDays:        f.CompletedDays,
			RemainingDays:        f.RemainingDays,
			Incomplete:           f.Incomplete,
		}
		if f.Minutes.Unknown {
			d.Result.Summary.Forecast.AverageMinutesPerDay = nil
		}
	}

	for i := range r.Days {
		day := &r.Days[i]
		out := Day{Date: day.Date.Format(time.DateOnly), Status: string(day.Status)}
		if day.Known() {
			out.Totals = totals(day.Totals)
		}
		d.Result.Daily = append(d.Result.Daily, out)
	}
	for i := range r.Repositories {
		repo := &r.Repositories[i]
		out := Repository{Totals: totals(repo.Totals)}
		if !repo.Unattributed() {
			name := repo.Name
			out.Name = &name
		}
		d.Result.Repositories = append(d.Result.Repositories, out)
	}
	for i := range r.SKUs {
		s := &r.SKUs[i]
		d.Result.SKUs = append(d.Result.SKUs, SKU{
			SKU:      s.SKU,
			Unit:     s.Unit,
			Category: string(s.Category),
			Quantity: measure(s.Quantity),
			Totals:   totals(s.Totals),
		})
	}
	return d
}

// NewTotals converts report totals to the export form. Unknown values
// become nil.
func NewTotals(t usage.Totals) Totals {
	return totals(t)
}

func totals(t usage.Totals) Totals {
	return Totals{
		RunnerMinutes:  measure(t.Minutes),
		GrossAmount:    measure(t.Gross),
		DiscountAmount: measure(t.Discount),
		NetAmount:      measure(t.Net),
		Rows:           t.Rows,
		Incomplete:     t.Incomplete,
	}
}

func measure(m usage.Measure) *usage.Decimal {
	if m.Unknown {
		return nil
	}
	return ptr(m.Value)
}

func ptr(d usage.Decimal) *usage.Decimal {
	return &d
}
