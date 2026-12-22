package cmd

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var updateLicenses = flag.Bool("update", false, "rewrite third_party_licenses.txt")

const licensesFile = "third_party_licenses.txt"

// releaseTargets are the platforms that the release builds. Some
// dependencies are linked only on one of them.
var releaseTargets = []string{
	"darwin/amd64", "darwin/arm64",
	"freebsd/386", "freebsd/amd64", "freebsd/arm64",
	"linux/386", "linux/amd64", "linux/arm", "linux/arm64",
	"windows/386", "windows/amd64", "windows/arm64",
}

var licenseName = regexp.MustCompile(`(?i)^(licen[sc]e|copying|notice)([.-].*)?$`)

// goTool runs the go command for one platform and returns its output.
func goTool(t *testing.T, target string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if target != "" {
		goos, goarch, _ := strings.Cut(target, "/")
		cmd.Env = append(cmd.Env, "GOOS="+goos, "GOARCH="+goarch)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go %s (%s): %v\n%s", strings.Join(args, " "), target, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// licenseTexts returns the license and notice files in dir.
func licenseTexts(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, entry := range entries {
		if entry.IsDir() || !licenseName.MatchString(entry.Name()) || strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, normalizeText(string(b)))
	}
	return texts
}

func normalizeText(s string) string {
	return strings.Trim(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// buildLicenses collects the license files of the Go standard library and of
// every module linked into a release binary, including files next to a
// linked package. Modules with the same text share one entry. Versions are
// left out, so an upgrade changes the result only if a license changes.
func buildLicenses(t *testing.T) string {
	t.Helper()
	users := map[string][]string{} // license text to component names
	add := func(name, text string) {
		if !slices.Contains(users[text], name) {
			users[text] = append(users[text], name)
		}
	}

	goTexts := licenseTexts(t, goTool(t, "", "env", "GOROOT"))
	if len(goTexts) == 0 {
		t.Fatal("no license file in GOROOT")
	}
	for _, text := range goTexts {
		add("Go standard library", text)
	}

	seen := map[string]bool{}  // directories already read
	found := map[string]bool{} // modules, true once a license is found
	const format = `{{with .Module}}{{if not .Main}}{{.Path}}|{{.Dir}}|{{$.Dir}}{{end}}{{end}}`
	for _, target := range releaseTargets {
		for _, line := range strings.Split(goTool(t, target, "list", "-deps", "-f", format, ".."), "\n") {
			if line == "" {
				continue
			}
			f := strings.Split(line, "|")
			module, root, dir := f[0], f[1], f[2]
			if _, ok := found[module]; !ok {
				found[module] = false
			}
			for ; !seen[dir]; dir = filepath.Dir(dir) {
				seen[dir] = true
				for _, text := range licenseTexts(t, dir) {
					add(module, text)
					found[module] = true
				}
				if dir == root {
					break
				}
			}
		}
	}
	for module, ok := range found {
		if !ok {
			t.Errorf("%s has no license file", module)
		}
	}

	type entry struct{ names, text string }
	var entries []entry
	for text, names := range users {
		slices.Sort(names)
		entries = append(entries, entry{strings.Join(names, "\n"), text})
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if c := strings.Compare(a.names, b.names); c != 0 {
			return c
		}
		return strings.Compare(a.text, b.text)
	})

	var out strings.Builder
	out.WriteString("gh-actions-cost is available under the MIT License:\nhttps://github.com/am3thyzt/gh-actions-cost/blob/main/LICENSE\n\nIts release binaries include the following third-party software. Some\ncomponents are included only on some platforms.\n")
	for _, e := range entries {
		fmt.Fprintf(&out, "\n%s\n%s\n%s\n\n%s\n", strings.Repeat("=", 78), e.names, strings.Repeat("-", 78), e.text)
	}
	return out.String()
}

func TestThirdPartyLicenses(t *testing.T) {
	want := buildLicenses(t)
	if t.Failed() {
		return
	}
	if *updateLicenses {
		must(t, os.WriteFile(licensesFile, []byte(want), 0o644))
		return
	}
	if normalizeText(thirdPartyLicenses) != normalizeText(want) {
		t.Errorf("%s is out of date; run: go test ./cmd -run TestThirdPartyLicenses -update", licensesFile)
	}
}

func TestLicensesCommand(t *testing.T) {
	h := newHarness(t)
	h.notTTY = true
	if code := h.run("licenses"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, h.stderr.String())
	}
	if h.stdout.String() != thirdPartyLicenses {
		t.Error("licenses did not print the embedded file")
	}
	if h.clients != 0 {
		t.Error("licenses created a GitHub client")
	}
	h.noFile()
	if code := h.run("licenses", "extra"); code != exitUsage {
		t.Errorf("extra argument: exit = %d", code)
	}
}
