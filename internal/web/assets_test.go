package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
)

// readAssets returns the embedded files with the given extension.
func readAssets(t *testing.T, ext string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(assets, "assets", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ext) {
			return err
		}
		b, err := fs.ReadFile(assets, path)
		out[path] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatalf("no %s assets", ext)
	}
	return out
}

// The page inserts API values only as text, so a repository name or an
// error message can never become markup or code.
func TestScriptsRenderTextOnly(t *testing.T) {
	unsafe := regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|new Function|setAttribute\("style"|\.cssText|javascript:`)
	for path, src := range readAssets(t, ".js") {
		if m := unsafe.FindString(src); m != "" {
			t.Errorf("%s uses %s", path, m)
		}
	}
	for path, src := range readAssets(t, ".html") {
		// The CSP allows no inline scripts or styles.
		if regexp.MustCompile(`(?i)<style|\sstyle=|<script(?:\s[^>]*)?>[^<]`).MatchString(src) {
			t.Errorf("%s has inline code or styles", path)
		}
	}
}

// Every message key the page uses exists in both catalogs, so no screen
// shows a raw key.
func TestScriptsUseCatalogKeys(t *testing.T) {
	en, err := i18n.Load(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, k := range en.Keys() {
		known[k] = true
	}
	literal := regexp.MustCompile(`\bt\("([a-z_.]*[a-z_])"\s*[,)]`)
	quoted := regexp.MustCompile(`"((?:budget|category|chart|column|costs|daily|day|detail|forecast|header|metric|overview|repo|repos|sort|state|status|summary|tab|unit|value|warn|web)\.[a-z_.]*[a-z_])"`)
	used := map[string]bool{}
	for path, src := range readAssets(t, ".js") {
		for _, re := range []*regexp.Regexp{literal, quoted} {
			for _, m := range re.FindAllStringSubmatch(src, -1) {
				used[m[1]] = true
				if !known[m[1]] {
					t.Errorf("%s uses unknown key %q", path, m[1])
				}
			}
		}
	}
	// Keys built at run time from API codes.
	for _, k := range []string{
		"web.status.info", "web.status.warn", "web.status.error",
		"web.error.auth", "web.error.missing_scope", "web.error.access", "web.error.rate_limited",
		"web.error.timeout", "web.error.network", "web.error.canceled", "web.error.read_failed",
	} {
		if !known[k] {
			t.Errorf("missing key %q", k)
		}
	}
	if len(used) < 20 {
		t.Errorf("found only %d keys; the pattern may be broken", len(used))
	}
}
