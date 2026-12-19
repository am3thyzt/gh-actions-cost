// Gh-actions-cost is a GitHub CLI (gh) extension.
//
// Usage:
//
//	gh actions-cost
//
// For more examples of using go-gh, see
// https://github.com/cli/go-gh/blob/trunk/example_gh_test.go
package main

import (
	"fmt"

	"github.com/cli/go-gh/v2/pkg/api"
)

// main prints a greeting and the login of the authenticated GitHub user.
func main() {
	fmt.Println("hi world, this is the gh-actions-cost extension!")
	client, err := api.DefaultRESTClient()
	if err != nil {
		fmt.Println(err)
		return
	}
	response := struct {Login string}{}
	err = client.Get("user", &response)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("running as %s\n", response.Login)
}
