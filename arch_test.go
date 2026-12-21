package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/am3thyzt/gh-actions-cost"

// List direct imports explicitly. A package added to go.mod or to the
// repository still needs an architectural home.
var allowedImports = map[string][]string{
	".": {"cmd"},
	"cmd": {
		"internal/config", "internal/github", "internal/output",
		"internal/tui", "internal/usage", "internal/web",
		"github.com/cli/go-gh/v2/pkg/browser", "github.com/cli/go-gh/v2/pkg/term",
		"github.com/spf13/cobra",
	},
	"internal/config": {"internal/usage"},
	"internal/github": {
		"internal/usage", "github.com/cli/go-gh/v2/pkg/api", "github.com/cli/go-gh/v2/pkg/auth",
	},
	"internal/i18n":   {"internal/usage"},
	"internal/output": {"internal/usage"},
	"internal/tui":    {"internal/i18n", "internal/usage", "charm.land/bubbletea/v2"},
	"internal/usage":  {},
	"internal/web":    {"internal/i18n", "internal/output", "internal/usage"},
}

func TestArchitecture(t *testing.T) {
	// Ask the Go toolchain which packages belong to the standard library.
	out, err := exec.Command("go", "list", "std").CombinedOutput()
	if err != nil {
		t.Fatalf("go list std: %v\n%s", err, out)
	}
	std := make(map[string]bool)
	for _, name := range strings.Fields(string(out)) {
		std[name] = true
	}

	// Parse imports even in files excluded by the host's build tags.
	files := os.DirFS(".")
	fset := token.NewFileSet()
	err = fs.WalkDir(files, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		ignored := name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
		if file != "." && ignored {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			return nil
		}
		from := path.Dir(file)
		allowed, ok := allowedImports[from]
		if !ok {
			t.Errorf("%s: no import policy for %s (see docs/en/architecture.md)", file, from)
			return nil
		}
		src, err := fs.ReadFile(files, file)
		if err != nil {
			return err
		}
		parsed, err := parser.ParseFile(fset, file, src, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range parsed.Imports {
			target, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if std[target] {
				continue
			}
			if local, ok := strings.CutPrefix(target, modulePath+"/"); ok {
				target = local
			}
			// Only the cross-view comparison may render the TUI from web tests.
			if file == "internal/web/compare_test.go" && (target == "internal/tui" || target == "charm.land/bubbletea/v2") {
				continue
			}
			if !slices.Contains(allowed, target) {
				t.Errorf("%s: forbidden import %s -> %s (see docs/en/architecture.md)", fset.Position(spec.Pos()), from, target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
