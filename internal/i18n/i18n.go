// Package i18n holds the English and Japanese interface text shared by the
// terminal UI and the web dashboard, and formats numbers for display.
//
// Catalogs are JSON files embedded in the binary. A message may contain named
// placeholders such as {month}, which T replaces. Keys and placeholders are
// identical across languages, so the web dashboard can read the same files.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Supported languages. They match the values accepted by --lang.
const (
	English  = "en"
	Japanese = "ja"
)

//go:embed catalogs/*.json
var files embed.FS

// Catalog is the interface text of one language. It is immutable and safe
// for concurrent use.
type Catalog struct {
	lang string
	msgs map[string]string
}

// Langs returns the supported language codes in a stable order.
func Langs() []string {
	return []string{English, Japanese}
}

// Files returns the embedded catalog files, keyed by language, as raw JSON.
// The web dashboard serves them unchanged.
func Files() (map[string][]byte, error) {
	out := make(map[string][]byte, 2)
	for _, l := range Langs() {
		b, err := files.ReadFile("catalogs/" + l + ".json")
		if err != nil {
			return nil, err
		}
		out[l] = b
	}
	return out, nil
}

// Load returns the catalog for lang ("en" or "ja").
func Load(lang string) (*Catalog, error) {
	switch lang {
	case English, Japanese:
	default:
		return nil, fmt.Errorf("i18n: unsupported language %q", lang)
	}
	b, err := files.ReadFile("catalogs/" + lang + ".json")
	if err != nil {
		return nil, fmt.Errorf("i18n: %w", err)
	}
	var msgs map[string]string
	if err := json.Unmarshal(b, &msgs); err != nil {
		return nil, fmt.Errorf("i18n: catalog %s: %w", lang, err)
	}
	return &Catalog{lang: lang, msgs: msgs}, nil
}

// Lang returns the catalog's language code.
func (c *Catalog) Lang() string {
	return c.lang
}

// Keys returns the catalog's message keys in sorted order.
func (c *Catalog) Keys() []string {
	keys := make([]string, 0, len(c.msgs))
	for k := range c.msgs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// T returns the message for key with each {name} placeholder replaced.
// args are name, value pairs. A missing key returns the key itself, so a
// gap is visible rather than blank. Values are inserted as given; callers
// sanitize external text before display.
func (c *Catalog) T(key string, args ...string) string {
	msg, ok := c.msgs[key]
	if !ok {
		return key
	}
	if len(args) == 0 {
		return msg
	}
	pairs := make([]string, 0, len(args))
	for i := 0; i+1 < len(args); i += 2 {
		pairs = append(pairs, "{"+args[i]+"}", args[i+1])
	}
	return strings.NewReplacer(pairs...).Replace(msg)
}

// Placeholders returns the {name} placeholders used in msg, sorted and
// without duplicates.
func Placeholders(msg string) []string {
	var names []string
	seen := map[string]bool{}
	for {
		i := strings.IndexByte(msg, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(msg[i:], '}')
		if j < 0 {
			break
		}
		name := msg[i+1 : i+j]
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
		msg = msg[i+j+1:]
	}
	sort.Strings(names)
	return names
}
