package web

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// APIVersion is the version of the dashboard's JSON API. The API serves only
// this binary's own page and is not a public interface.
const APIVersion = 1

// bootstrapResponse tells the page how to start.
type bootstrapResponse struct {
	APIVersion int      `json:"apiVersion"`
	Lang       string   `json:"lang"`
	Langs      []string `json:"langs"`
	// Month is the month to show first and CurrentMonth the current UTC
	// month, the latest one that can be selected. Both are YYYY-MM.
	Month        string `json:"month"`
	CurrentMonth string `json:"currentMonth"`
	BillingURL   string `json:"billingUrl"`
}

// apiError is a stable error code with a short English message. The page
// shows its own text for known codes.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error apiError `json:"error"`
}

func (h *handler) bootstrap(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, bootstrapResponse{
		APIVersion:   APIVersion,
		Lang:         h.cfg.Lang,
		Langs:        i18n.Langs(),
		Month:        h.cfg.Period.String(),
		CurrentMonth: usage.PeriodOf(h.cfg.Now()).String(),
		BillingURL:   h.cfg.BillingURL,
	})
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, errorResponse{Error: apiError{Code: code, Message: msg}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		status = http.StatusInternalServerError
		buf.Reset()
		buf.WriteString(`{"error":{"code":"internal","message":"encoding failed"}}` + "\n")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
