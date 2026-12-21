package web

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/github"
	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/output"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// reportResponse is one month prepared for display. It holds aggregated
// totals only: no credentials, raw API rows or request details.
type reportResponse struct {
	APIVersion int    `json:"apiVersion"`
	Month      string `json:"month"`
	// FetchedAt is when GitHub was last read, in RFC 3339 UTC, or null.
	FetchedAt *string `json:"fetchedAt"`
	// Stale is true when the latest read failed and this is an earlier read
	// of the same account and month. StaleError says why.
	Stale      bool      `json:"stale"`
	StaleError *apiError `json:"staleError"`
	// Report uses the JSON export schema.
	Report output.Document `json:"report"`
	// DayRepositories lists each started day's totals per repository,
	// aligned with report.result.daily. Future days have none.
	DayRepositories []dayRepositories `json:"dayRepositories"`
	Budget          budgetResponse    `json:"budget"`
	// Display holds monthly totals formatted in Go, the same way as in the
	// terminal UI, so the page never rounds amounts with floating point.
	Display summaryDisplay `json:"display"`
}

// summaryDisplay holds formatted monthly totals. Unknown values are null.
// The formats are the same in both languages.
type summaryDisplay struct {
	RunnerMinutes *string `json:"runnerMinutes"`
	GrossCost     *string `json:"grossCost"`
	Discounts     *string `json:"discounts"`
	NetCost       *string `json:"netCost"`
}

type dayRepositories struct {
	Date         string               `json:"date"`
	Repositories []repositoryResponse `json:"repositories"`
}

type repositoryResponse struct {
	// Name is null for unattributed usage.
	Name *string `json:"name"`
	output.Totals
}

// budgetResponse is the local budget comparison computed in Go, so the page
// and the terminal UI agree. Amounts are unrounded; the page rounds them
// for display. Absent values are null.
type budgetResponse struct {
	// State is "none", "unknown", "under", "at" or "over".
	State       string         `json:"state"`
	Target      *usage.Decimal `json:"target"`
	Net         *usage.Decimal `json:"net"`
	Percent     *usage.Decimal `json:"percent"`
	Remaining   *usage.Decimal `json:"remaining"`
	Excess      *usage.Decimal `json:"excess"`
	Understated bool           `json:"understated"`
}

func (h *handler) report(w http.ResponseWriter, r *http.Request) {
	h.serveReport(w, r, false)
}

// refresh reads the month from GitHub again. It is a POST so that only the
// page itself can start a read.
func (h *handler) refresh(w http.ResponseWriter, r *http.Request) {
	h.serveReport(w, r, true)
}

var monthPattern = regexp.MustCompile(`^([0-9]{4})-(0[1-9]|1[0-2])$`)

// parseMonth reads the month query parameter, defaulting to the startup
// month. Months after the current UTC month are rejected.
func (h *handler) parseMonth(r *http.Request) (usage.Period, *apiError) {
	q := r.URL.Query()
	if !q.Has("month") {
		return h.cfg.Period, nil
	}
	m := monthPattern.FindStringSubmatch(q.Get("month"))
	if m == nil || len(q["month"]) != 1 {
		return usage.Period{}, &apiError{Code: "invalid_month", Message: "use month=YYYY-MM"}
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	p := usage.Period{Year: year, Month: time.Month(month)}
	if year < 1 || usage.PeriodOf(h.cfg.Now()).Before(p) {
		return usage.Period{}, &apiError{Code: "future_month", Message: "the month has not started (UTC)"}
	}
	return p, nil
}

func (h *handler) serveReport(w http.ResponseWriter, r *http.Request, refresh bool) {
	p, perr := h.parseMonth(r)
	if perr != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: *perr})
		return
	}
	data, err := h.cfg.Load(r.Context(), p, refresh)
	if err != nil {
		if r.Context().Err() != nil {
			// The page went away or the server is shutting down.
			writeError(w, http.StatusServiceUnavailable, "canceled", "the read was canceled")
			return
		}
		e := classify(err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: e})
		return
	}
	if data.Report == nil {
		writeError(w, http.StatusBadGateway, "read_failed", "the report could not be read")
		return
	}
	resp, err := newReportResponse(data)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "the report could not be prepared")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func newReportResponse(d Data) (reportResponse, error) {
	r := d.Report
	generatedAt := d.FetchedAt
	if generatedAt.IsZero() {
		generatedAt = r.AsOf
	}
	resp := reportResponse{
		APIVersion:      APIVersion,
		Month:           r.Period.String(),
		Stale:           d.Stale,
		Report:          output.New(r, generatedAt),
		DayRepositories: make([]dayRepositories, 0, len(r.Days)),
	}
	if !d.FetchedAt.IsZero() {
		s := d.FetchedAt.UTC().Format(time.RFC3339)
		resp.FetchedAt = &s
	}
	if d.Stale && d.StaleErr != nil {
		e := classify(d.StaleErr)
		resp.StaleError = &e
	}
	for i := range r.Days {
		day := &r.Days[i]
		out := dayRepositories{Date: day.Date.Format(time.DateOnly), Repositories: []repositoryResponse{}}
		if day.Known() {
			for _, repo := range day.Repositories {
				rr := repositoryResponse{Totals: output.NewTotals(repo.Totals)}
				if !repo.Unattributed() {
					name := repo.Name
					rr.Name = &name
				}
				out.Repositories = append(out.Repositories, rr)
			}
		}
		resp.DayRepositories = append(resp.DayRepositories, out)
	}
	b, err := r.Budget(d.Target)
	if err != nil {
		return reportResponse{}, err
	}
	resp.Budget = newBudgetResponse(b)
	t := r.Summary.Totals
	resp.Display = summaryDisplay{
		RunnerMinutes: format(t.Minutes, i18n.Number),
		GrossCost:     format(t.Gross, i18n.USD),
		Discounts:     format(t.Discount, i18n.USD),
		NetCost:       format(t.Net, i18n.USD),
	}
	return resp, nil
}

func newBudgetResponse(b usage.Budget) budgetResponse {
	out := budgetResponse{State: string(b.State), Understated: b.Understated}
	if b.State == usage.BudgetNone {
		return out
	}
	out.Target = ptr(b.Target)
	if b.State == usage.BudgetUnknown {
		return out
	}
	out.Net = ptr(b.Net)
	if b.HasPercent {
		out.Percent = ptr(b.Percent)
	}
	switch b.State {
	case usage.BudgetUnder, usage.BudgetAt:
		out.Remaining = ptr(b.Remaining)
	case usage.BudgetOver:
		out.Excess = ptr(b.Excess)
	}
	return out
}

func ptr(d usage.Decimal) *usage.Decimal { return &d }

func format(m usage.Measure, f func(usage.Decimal) string) *string {
	if m.Unknown {
		return nil
	}
	s := f(m.Value)
	return &s
}

// classify turns a read failure into a stable code and the first line of its
// message. GitHub client errors never contain credentials or response
// bodies.
func classify(err error) apiError {
	code := "read_failed"
	var auth *github.AuthError
	var access *github.AccessError
	switch {
	case errors.As(err, &auth):
		code = "auth"
	case errors.As(err, &access):
		switch {
		case access.RateLimited:
			code = "rate_limited"
		case access.MissingScope != "":
			code = "missing_scope"
		default:
			code = "access"
		}
	case errors.Is(err, context.DeadlineExceeded):
		code = "timeout"
	}
	msg, _, _ := strings.Cut(err.Error(), "\n")
	return apiError{Code: code, Message: strings.TrimSpace(msg)}
}
