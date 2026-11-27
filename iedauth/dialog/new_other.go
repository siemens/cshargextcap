// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

//go:build !linux && !windows && !darwin

package dialog

import (
	"runtime"

	"github.com/siemens/cshargextcap/iedauth"
)

// New returns a prompter failing all requests with ErrNoDialog, as there are
// no login dialogs on this OS.
func New() iedauth.Prompter {
	return unavailable{reason: "not supported on " + runtime.GOOS}
}
