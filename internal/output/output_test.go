package output

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// All repositories, SKUs and amounts below are fictional.

var (
	june      = usage.Period{Year: 2026, Month: time.June}
	midJune   = time.Date(2026, time.June, 4, 9, 30, 0, 0, time.UTC)
	afterJune = time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	generated = time.Date(2026, time.June, 4, 18, 30, 0, 0, time.FixedZone("JST", 9*3600))
)

func dec(t *testing.T, s string) usage.NullDecimal {
	t.Helper()
	d, err := usage.ParseDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return usage.NullDecimal{Decimal: d, Valid: true}
}

func item(t *testing.T, date, repo, sku, unit, qty, gross, discount, net string) usage.Item {
	t.Helper()
	return usage.Item{
		Date: date, Product: "actions", SKU: sku, UnitType: unit, RepositoryName: repo,
		Quantity: dec(t, qty), GrossAmount: dec(t, gross), DiscountAmount: dec(t, discount), NetAmount: dec(t, net),
	}
}

func source(t *testing.T) *usage.Source {
	return &usage.Source{Items: []usage.Item{
		item(t, "2026-06-01T00:00:00Z", "demo-app", "actions_linux", "Minutes", "12", "0.072", "0.072", "0"),
		item(t, "2026-06-01T00:00:00Z", "demo-app", "actions_storage", "GigabyteHours", "0.0335", "0.000083", "0", "0.000083"),
		item(t, "2026-06-03T00:00:00Z", "", "actions_linux", "Minutes", "5", "0.03", "0", "0.03"),
		item(t, "2026-06-04T00:00:00Z", "sample-lib", "actions_macos", "Minutes", "3", "0.186", "0", "0.186"),
	}}
}

func build(t *testing.T, now time.Time, src *usage.Source) *usage.Report {
	t.Helper()
	r, err := usage.Build(june, now, src)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func jsonMap(t *testing.T, d Document) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteJSON(&buf, d); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(buf.String(), "}\n") {
		t.Error("JSON does not end with a newline")
	}
	dec := json.NewDecoder(&buf)
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func keys(v any) []string {
	m := v.(map[string]any)
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestJSONShape(t *testing.T) {
	m := jsonMap(t, New(build(t, midJune, source(t)), generated))

	checkKeys := func(name string, v any, want ...string) {
		t.Helper()
		slices.Sort(want)
		if got := keys(v); !slices.Equal(got, want) {
			t.Errorf("%s keys = %v, want %v", name, got, want)
		}
	}
	totalKeys := []string{"runnerMinutes", "grossAmount", "discountAmount", "netAmount", "rows", "incomplete"}
	checkKeys("top", m, "meta", "result")
	meta := m["meta"].(map[string]any)
	checkKeys("meta", meta, "schemaVersion", "generatedAt", "timezone", "currency", "period", "status", "warnings")
	result := m["result"].(map[string]any)
	checkKeys("result", result, "summary", "daily", "repositories", "skus")
	summary := result["summary"].(map[string]any)
	checkKeys("summary", summary, append(slices.Clone(totalKeys), "categories", "forecast")...)
	checkKeys("categories", summary["categories"], "runner", "storage", "other")
	checkKeys("forecast", summary["forecast"], "available", "runnerMinutes", "averageMinutesPerDay", "completedDays", "remainingDays", "incomplete")
	daily := result["daily"].([]any)
	checkKeys("day", daily[0], append(slices.Clone(totalKeys), "date", "status")...)
	checkKeys("repository", result["repositories"].([]any)[0], append(slices.Clone(totalKeys), "name")...)
	checkKeys("sku", result["skus"].([]any)[0], append(slices.Clone(totalKeys), "sku", "unit", "category", "quantity")...)

	if meta["schemaVersion"] != json.Number("1") || meta["timezone"] != "UTC" || meta["currency"] != "USD" ||
		meta["period"] != "2026-06" || meta["status"] != "complete" || meta["generatedAt"] != "2026-06-04T09:30:00Z" {
		t.Errorf("meta = %v", meta)
	}
	if w, ok := meta["warnings"].([]any); !ok || len(w) != 0 {
		t.Errorf("warnings = %#v, want []", meta["warnings"])
	}

	// Unrounded values without symbols.
	if summary["grossAmount"] != json.Number("0.288083") || summary["runnerMinutes"] != json.Number("20") {
		t.Errorf("summary = %v", summary)
	}
	storage := summary["categories"].(map[string]any)["storage"].(map[string]any)
	if storage["netAmount"] != json.Number("0.000083") || storage["runnerMinutes"] != json.Number("0") {
		t.Errorf("storage = %v", storage)
	}

	if len(daily) != 30 {
		t.Fatalf("daily has %d entries", len(daily))
	}
	day2 := daily[1].(map[string]any)
	if day2["status"] != "closed" || day2["rows"] != json.Number("0") || day2["runnerMinutes"] != json.Number("0") {
		t.Errorf("empty closed day = %v", day2)
	}
	day4 := daily[3].(map[string]any)
	if day4["status"] != "provisional" || day4["netAmount"] != json.Number("0.186") {
		t.Errorf("today = %v", day4)
	}
	day5 := daily[4].(map[string]any)
	if day5["status"] != "future" || day5["runnerMinutes"] != nil || day5["netAmount"] != nil {
		t.Errorf("future day = %v", day5)
	}

	repos := result["repositories"].([]any)
	last := repos[len(repos)-1].(map[string]any)
	if last["name"] != nil || last["runnerMinutes"] != json.Number("5") {
		t.Errorf("unattributed repository = %v", last)
	}

	f := summary["forecast"].(map[string]any)
	// 17 minutes on the three completed days, so 20 + 17/3 × 26.
	if f["available"] != true || f["completedDays"] != json.Number("3") || f["remainingDays"] != json.Number("26") {
		t.Errorf("forecast = %v", f)
	}
	if !strings.HasPrefix(string(f["runnerMinutes"].(json.Number)), "167.33333") {
		t.Errorf("forecast minutes = %v", f["runnerMinutes"])
	}
}

func TestJSONUnknownAndPartial(t *testing.T) {
	src := source(t)
	src.Items[2].NetAmount = usage.NullDecimal{}
	src.Gaps = []usage.Gap{{Code: "page_failed"}}
	m := jsonMap(t, New(build(t, afterJune, src), generated))
	meta := m["meta"].(map[string]any)
	if meta["status"] != "partial" {
		t.Errorf("status = %v", meta["status"])
	}
	var codes []string
	for _, w := range meta["warnings"].([]any) {
		codes = append(codes, w.(map[string]any)["code"].(string))
	}
	if !slices.Contains(codes, "partial_report") || !slices.Contains(codes, "unknown_value") {
		t.Errorf("warning codes = %v", codes)
	}
	summary := m["result"].(map[string]any)["summary"].(map[string]any)
	if summary["netAmount"] != nil || summary["grossAmount"] == nil || summary["incomplete"] != true {
		t.Errorf("summary = %v", summary)
	}
	if f := summary["forecast"].(map[string]any); f["available"] != false || f["runnerMinutes"] != nil {
		t.Errorf("closed-month forecast = %v", f)
	}
}

func TestNoBudgetInExports(t *testing.T) {
	d := New(build(t, midJune, source(t)), generated)
	var j, c bytes.Buffer
	if err := WriteJSON(&j, d); err != nil {
		t.Fatal(err)
	}
	if err := WriteCSV(&c, d); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{j.String(), c.String()} {
		if strings.Contains(strings.ToLower(s), "budget") {
			t.Error("export mentions a budget")
		}
	}
}

func readCSV(t *testing.T, d Document) []map[string]string {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteCSV(&buf, d); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recs[0], CSVHeader) {
		t.Fatalf("header = %v", recs[0])
	}
	var out []map[string]string
	for _, r := range recs[1:] {
		m := map[string]string{}
		for i, h := range CSVHeader {
			m[h] = r[i]
		}
		out = append(out, m)
	}
	return out
}

func numStr(d *usage.Decimal) string {
	if d == nil {
		return ""
	}
	return d.String()
}

func checkTotals(t *testing.T, name string, row map[string]string, tot Totals) {
	t.Helper()
	for col, want := range map[string]string{
		"runner_minutes":  numStr(tot.RunnerMinutes),
		"gross_amount":    numStr(tot.GrossAmount),
		"discount_amount": numStr(tot.DiscountAmount),
		"net_amount":      numStr(tot.NetAmount),
	} {
		if row[col] != want {
			t.Errorf("%s %s = %q, JSON has %q", name, col, row[col], want)
		}
	}
	if row["incomplete"] != map[bool]string{true: "true", false: "false"}[tot.Incomplete] {
		t.Errorf("%s incomplete = %q", name, row["incomplete"])
	}
}

func TestCSVMatchesJSON(t *testing.T) {
	src := source(t)
	src.Items[1].NetAmount = usage.NullDecimal{}
	d := New(build(t, midJune, src), generated)

	// Compare against the JSON round trip, not just the Document.
	var buf bytes.Buffer
	if err := WriteJSON(&buf, d); err != nil {
		t.Fatal(err)
	}
	var j Document
	if err := json.Unmarshal(buf.Bytes(), &j); err != nil {
		t.Fatal(err)
	}

	rows := readCSV(t, d)
	byRecord := map[string][]map[string]string{}
	for _, r := range rows {
		if r["period"] != "2026-06" {
			t.Errorf("period = %q", r["period"])
		}
		byRecord[r["record"]] = append(byRecord[r["record"]], r)
	}
	if n := len(byRecord[RecordSummary]); n != 1 {
		t.Fatalf("summary rows = %d", n)
	}
	checkTotals(t, "summary", byRecord[RecordSummary][0], j.Result.Summary.Totals)

	cats := byRecord[RecordCategory]
	if len(cats) != 3 || cats[0]["category"] != "runner" || cats[1]["category"] != "storage" || cats[2]["category"] != "other" {
		t.Fatalf("category rows = %v", cats)
	}
	checkTotals(t, "runner", cats[0], j.Result.Summary.Categories.Runner)
	checkTotals(t, "storage", cats[1], j.Result.Summary.Categories.Storage)
	checkTotals(t, "other", cats[2], j.Result.Summary.Categories.Other)

	fc := byRecord[RecordForecast]
	if len(fc) != 1 || fc[0]["runner_minutes"] != numStr(j.Result.Summary.Forecast.RunnerMinutes) {
		t.Errorf("forecast row = %v", fc)
	}

	days := byRecord[RecordDay]
	if len(days) != len(j.Result.Daily) {
		t.Fatalf("day rows = %d, JSON has %d", len(days), len(j.Result.Daily))
	}
	for i, day := range j.Result.Daily {
		if days[i]["date"] != day.Date || days[i]["day_status"] != day.Status || days[i]["rows"] != itoa(day.Rows) {
			t.Errorf("day %d = %v", i, days[i])
		}
		checkTotals(t, day.Date, days[i], day.Totals)
	}

	repos := byRecord[RecordRepository]
	if len(repos) != len(j.Result.Repositories) {
		t.Fatalf("repository rows = %d", len(repos))
	}
	for i, r := range j.Result.Repositories {
		name := ""
		if r.Name != nil {
			name = *r.Name
		}
		if repos[i]["repository"] != name {
			t.Errorf("repository %d = %q, want %q", i, repos[i]["repository"], name)
		}
		checkTotals(t, "repository "+name, repos[i], r.Totals)
	}

	skus := byRecord[RecordSKU]
	if len(skus) != len(j.Result.SKUs) {
		t.Fatalf("sku rows = %d", len(skus))
	}
	for i, k := range j.Result.SKUs {
		if skus[i]["sku"] != k.SKU || skus[i]["unit"] != k.Unit || skus[i]["category"] != k.Category || skus[i]["quantity"] != numStr(k.Quantity) {
			t.Errorf("sku %d = %v", i, skus[i])
		}
		checkTotals(t, "sku "+k.SKU, skus[i], k.Totals)
	}

	// The unknown storage amount stays empty, and fractional values are exact.
	if cats[1]["net_amount"] != "" || cats[1]["gross_amount"] != "0.000083" {
		t.Errorf("storage row = %v", cats[1])
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestCSVNeutralizesLabels(t *testing.T) {
	src := &usage.Source{Items: []usage.Item{
		item(t, "2026-06-01", "=HYPERLINK(\"https://example.invalid\")", "+cmd", "@Minutes", "1", "0", "0", "0"),
		item(t, "2026-06-01", "evil\x1b[31mrepo", "-sku\r", "Minutes", "1", "0", "0", "0"),
		item(t, "2026-06-01", "\tTabbed", "actions_linux", "Minutes", "1", "0", "0", "0"),
	}}
	d := New(build(t, afterJune, src), generated)
	var buf bytes.Buffer
	if err := WriteCSV(&buf, d); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.ContainsAny(out, "\x1b\t") {
		t.Errorf("CSV contains control characters: %q", out)
	}
	rows := readCSV(t, d)
	for _, r := range rows {
		for _, col := range []string{"repository", "sku", "unit"} {
			if v := r[col]; v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
				t.Errorf("%s cell %q starts with a formula character", col, v)
			}
		}
	}
	var sawHyperlink bool
	for _, r := range rows {
		if r["repository"] == "'=HYPERLINK(\"https://example.invalid\")" {
			sawHyperlink = true
		}
	}
	if !sawHyperlink {
		t.Error("formula repository was not prefixed")
	}

	// JSON keeps labels as data but escapes control characters.
	var j bytes.Buffer
	if err := WriteJSON(&j, d); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(j.String(), "\x1b") || !strings.Contains(j.String(), `\u001b`) {
		t.Errorf("JSON escape handling: %q", j.String())
	}
}

func TestSafeText(t *testing.T) {
	cases := map[string]string{
		"":         "",
		"demo-app": "demo-app",
		"=1+1":     "'=1+1",
		"+1":       "'+1",
		"-1":       "'-1",
		"@SUM(A1)": "'@SUM(A1)",
		"a\x00b":   "a\uFFFDb",
		"\tx":      "\uFFFDx",
		"日本語リポジトリ": "日本語リポジトリ",
	}
	for in, want := range cases {
		if got := safeText(in); got != want {
			t.Errorf("safeText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewTotalsKeepsUnknownValuesNil(t *testing.T) {
	got := NewTotals(usage.Totals{
		Minutes:    usage.Measure{Value: usage.NewDecimal(12)},
		Net:        usage.Measure{Unknown: true},
		Rows:       3,
		Incomplete: true,
	})
	if got.RunnerMinutes == nil || got.RunnerMinutes.String() != "12" || got.NetAmount != nil || got.Rows != 3 || !got.Incomplete {
		t.Errorf("NewTotals = %+v", got)
	}
	if got.GrossAmount == nil || !got.GrossAmount.IsZero() {
		t.Errorf("a known zero became %v", got.GrossAmount)
	}
}
