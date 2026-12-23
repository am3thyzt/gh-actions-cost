// Package config reads and writes optional local settings for
// gh-actions-cost.
//
// Settings live in gh-actions-cost/config.json under os.UserConfigDir(),
// separate from GitHub CLI settings and from GitHub budgets. The language and
// the dashboard port and browser choice are global. A budget belongs to one
// host and numeric GitHub user ID, so switching accounts never reuses another
// account's target. Only explicit configuration changes write the file.
// Credentials and usage reports are never stored.
package config
