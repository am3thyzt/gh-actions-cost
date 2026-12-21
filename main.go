// Gh-actions-cost is a GitHub CLI extension that shows GitHub Actions usage
// and cost for a personal account.
//
// Usage:
//
//	gh actions-cost --format json
//
// Run gh actions-cost --help for all commands and flags.
package main

import "github.com/am3thyzt/gh-actions-cost/cmd"

func main() {
	cmd.Execute()
}
