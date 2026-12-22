package cmd

import (
	_ "embed"
	"io"

	"github.com/spf13/cobra"
)

// thirdPartyLicenses holds the license texts of everything linked into the
// release binaries. Installed extensions contain only the binary, so the
// texts ship inside it. TestThirdPartyLicenses keeps the file current.
//
//go:embed third_party_licenses.txt
var thirdPartyLicenses string

func newLicensesCmd(e env) *cobra.Command {
	return &cobra.Command{
		Use:   "licenses",
		Short: "Print the licenses of the bundled third-party software",
		Args:  noArgs,
		RunE: func(*cobra.Command, []string) error {
			_, err := io.WriteString(e.stdout, thirdPartyLicenses)
			return err
		},
	}
}
