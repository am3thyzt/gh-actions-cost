package output

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// WriteJSON writes d as indented JSON followed by a newline. encoding/json
// escapes control characters, so external labels cannot drive a terminal.
func WriteJSON(w io.Writer, d Document) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(d)
}

// CSVHeader lists the CSV columns in order.
var CSVHeader = []string{
	"record", "period", "date", "day_status", "repository", "sku", "unit", "category",
	"quantity", "runner_minutes", "gross_amount", "discount_amount", "net_amount",
	"rows", "incomplete",
}

// CSV record types, in the order they are written.
const (
	RecordSummary    = "summary"
	RecordCategory   = "category"
	RecordForecast   = "forecast"
	RecordDay        = "day"
	RecordRepository = "repository"
	RecordSKU        = "sku"
)

// WriteCSV writes d as one CSV table with a header row. Each row starts with
// its record type: one summary row, one row per category, one forecast row,
// then the daily, repository and SKU rows. Unknown values and columns that do
// not apply are empty. An empty repository on a repository row means
// unattributed usage. Meta values other than the period are not repeated;
// read warnings from stderr or use JSON.
//
// Repository, SKU and unit labels are neutralized for spreadsheets and
// terminals: control characters, including tab and carriage return, become
// U+FFFD, and a label starting with =, +, - or @ is prefixed with an
// apostrophe, so it cannot become a formula or an escape sequence.
func WriteCSV(w io.Writer, d Document) error {
	cw := csv.NewWriter(w)
	period := d.Meta.Period
	rows := [][]string{CSVHeader}

	s := d.Result.Summary
	rows = append(rows, totalsRow(RecordSummary, period, "", "", "", "", "", "", nil, s.Totals))
	for _, c := range []struct {
		name string
		t    Totals
	}{
		{string(usage.CategoryRunner), s.Categories.Runner},
		{string(usage.CategoryStorage), s.Categories.Storage},
		{string(usage.CategoryOther), s.Categories.Other},
	} {
		rows = append(rows, totalsRow(RecordCategory, period, "", "", "", "", "", c.name, nil, c.t))
	}
	f := s.Forecast
	rows = append(rows, []string{
		RecordForecast, period, "", "", "", "", "", "",
		"", num(f.RunnerMinutes), "", "", "",
		"", strconv.FormatBool(f.Incomplete),
	})
	for _, day := range d.Result.Daily {
		rows = append(rows, totalsRow(RecordDay, period, day.Date, day.Status, "", "", "", "", nil, day.Totals))
	}
	for _, r := range d.Result.Repositories {
		name := ""
		if r.Name != nil {
			name = *r.Name
		}
		rows = append(rows, totalsRow(RecordRepository, period, "", "", name, "", "", "", nil, r.Totals))
	}
	for _, k := range d.Result.SKUs {
		rows = append(rows, totalsRow(RecordSKU, period, "", "", "", k.SKU, k.Unit, k.Category, k.Quantity, k.Totals))
	}

	for _, r := range rows {
		if err := cw.Write(r); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func totalsRow(record, period, date, status, repo, sku, unit, category string, qty *usage.Decimal, t Totals) []string {
	return []string{
		record, period, date, status, safeText(repo), safeText(sku), safeText(unit), category,
		num(qty), num(t.RunnerMinutes), num(t.GrossAmount), num(t.DiscountAmount), num(t.NetAmount),
		strconv.Itoa(t.Rows), strconv.FormatBool(t.Incomplete),
	}
}

func num(d *usage.Decimal) string {
	if d == nil {
		return ""
	}
	return d.String()
}

// safeText neutralizes text from the report. Control characters become
// U+FFFD, and a value starting with a formula character is prefixed with an
// apostrophe.
func safeText(s string) string {
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		s = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return '\uFFFD'
			}
			return r
		}, s)
	}
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}
