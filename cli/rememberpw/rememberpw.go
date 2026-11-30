// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package rememberpw

import (
	"github.com/spf13/cobra"
	"github.com/thediveo/clippy/cliplugin"
	"github.com/thediveo/go-plugger/v3"
)

// FlagName is the name of the CLI flag defined in this package.
const FlagName = "remember-ied-password"

func init() {
	plugger.Group[cliplugin.SetupCLI]().Register(
		SetupCLI, plugger.WithPlugin("rememberpw"))
}

// SetupCLI registers the “--remember-ied-password” CLI flag.
func SetupCLI(rootCmd *cobra.Command) {
	rootCmd.PersistentFlags().Bool(FlagName, false,
		"remember Industrial Edge device passwords for logging in again without asking")
}

// Enabled returns true if passwords of successful logins should be
// remembered.
func Enabled(cmd *cobra.Command) bool {
	enabled, _ := cmd.Flags().GetBool(FlagName)
	return enabled
}
