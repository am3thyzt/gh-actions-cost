package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// All repositories, SKUs and amounts below are fictional.

var (
	june    = usage.Period{Year: 2026, Month: time.June}
	may     = usage.Period{Year: 2026, Month: time.May}
	juneNow = time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC)
)

func decimal(t *testing.T, s string) *usage.Decimal {
	t.Helper()
	d := dec(t, s).Decimal
	return &d
}

// item returns a runner row with minutes billed at $0.006 per minute.
func item(t *testing.T, day int, repo string, minutes int, discounted bool) usage.Item {
	t.Helper()
	gross := fmt.Sprintf("%.3f", float64(minutes)*0.006)
	disc, net := "0", gross
	if discounted {
		disc, net = gross, "0"
	}
	return usage.Item{
		Date: fmt.Sprintf("2026-06-%02dT00:00:00Z", day), Product: "actions", SKU: "actions_linux", UnitType: "Minutes",
		RepositoryName: repo, Quantity: dec(t, fmt.Sprint(minutes)), PricePerUnit: dec(t, "0.006"),
		GrossAmount: dec(t, gross), DiscountAmount: dec(t, disc), NetAmount: dec(t, net),
	}
}

// sampleSource is a fictional June with runners, storage, an unattributed
// row and days without usage.
func sampleSource(t *testing.T) *usage.Source {
	t.Helper()
	items := []usage.Item{
		item(t, 1, "octo-test/demo-app", 120, true),
		item(t, 2, "octo-test/demo-app", 300, false),
		item(t, 2, "octo-test/sample-lib", 45, false),
		item(t, 3, "octo-test/sample-lib", 60, false),
		item(t, 5, "octo-test/a-very-long-repository-name-for-trimming-tests", 30, false),
		item(t, 7, "octo-test/demo-app", 0, false),
		item(t, 9, "octo-test/demo-app", 200, false),
		item(t, 10, "octo-test/demo-app", 80, false),
		item(t, 10, "", 10, false),
		{Date: "2026-06-04T00:00:00Z", Product: "actions", SKU: "actions_storage", UnitType: "GigabyteHours",
			RepositoryName: "octo-test/sample-lib", Quantity: dec(t, "12.5"), PricePerUnit: dec(t, "0.0003"),
			GrossAmount: dec(t, "0.00375"), DiscountAmount: dec(t, "0"), NetAmount: dec(t, "0.00375")},
		{Date: "2026-06-06T00:00:00Z", Product: "actions", SKU: "actions_macos", UnitType: "Minutes",
			RepositoryName: "octo-test/demo-app", Quantity: dec(t, "15"), PricePerUnit: dec(t, "0.062"),
			GrossAmount: dec(t, "0.93"), DiscountAmount: dec(t, "0"), NetAmount: dec(t, "0.93")},
	}
	return &usage.Source{Items: items}
}

// fakeLoader serves reports built from sources by month and records reads.
type fakeLoader struct {
	t       *testing.T
	now     time.Time
	sources map[usage.Period]*usage.Source
	target  *usage.Decimal
	err     error
	reads   []string
}

func (f *fakeLoader) load(_ context.Context, p usage.Period, refresh bool) (Data, error) {
	f.reads = append(f.reads, fmt.Sprintf("%s refresh=%t", p, refresh))
	if f.err != nil {
		return Data{}, f.err
	}
	src, ok := f.sources[p]
	if !ok {
		return Data{}, errors.New("no fixture")
	}
	r, err := usage.Build(p, f.now, src)
	if err != nil {
		return Data{}, err
	}
	return Data{Report: r, Target: f.target, FetchedAt: f.now.Add(-5 * time.Minute)}, nil
}

// newTestModel returns a model with the fictional June loaded.
func newTestModel(t *testing.T, lang string, w, h int) (*Model, *fakeLoader) {
	t.Helper()
	f := &fakeLoader{t: t, now: juneNow, sources: map[usage.Period]*usage.Source{
		june: sampleSource(t),
		may:  {Items: []usage.Item{}},
	}}
	m, err := New(context.Background(), Config{
		Lang: lang, Period: june, Now: func() time.Time { return juneNow }, Load: f.load,
		OpenBilling: func(io.Writer, io.Writer) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	run(m, m.Init())
	return m, f
}

// run executes cmd and feeds its message back, as Bubble Tea would. Batches
// are not used by the model.
func run(m *Model, cmd tea.Cmd) {
	for cmd != nil {
		msg := cmd()
		if msg == nil {
			return
		}
		if _, ok := msg.(tea.QuitMsg); ok {
			return
		}
		_, cmd = m.Update(msg)
	}
}

// press sends keys to m and runs the resulting commands.
func press(m *Model, keys ...string) {
	for _, k := range keys {
		_, cmd := m.Update(keyMsg(k))
		run(m, cmd)
	}
}

func keyMsg(k string) tea.KeyPressMsg {
	switch k {
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+d":
		return tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}

// screen returns the rendered screen without styles.
func screen(m *Model) string {
	return stripStyles(m.render())
}
