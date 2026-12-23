// Package github reads the personal monthly billing usage report through the
// GitHub CLI's authentication with go-gh.
//
// The regular path makes two cold requests for a single-page month (identity
// and report) and one per uncached month. Summary, repository metadata, Runs
// and Jobs are never requested. Snapshots stay in memory, keyed by host,
// numeric account ID and UTC month. Tokens, Authorization headers and
// response bodies are never logged or returned in errors.
package github
