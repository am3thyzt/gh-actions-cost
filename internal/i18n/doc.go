// Package i18n holds the English and Japanese interface text shared by the
// terminal UI and the web dashboard, and formats numbers for display.
//
// Catalogs are JSON files embedded in the binary. A message may contain named
// placeholders such as {month}, which T replaces. Keys and placeholders are
// identical across languages, so the web dashboard can read the same files.
package i18n
