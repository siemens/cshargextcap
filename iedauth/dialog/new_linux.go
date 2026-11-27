// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"os/exec"

	"github.com/siemens/cshargextcap/iedauth"
)

// New returns a prompter using zenity or one of its look-alikes qarma or
// matedialog, and otherwise kdialog. Without any of them, the prompter fails
// all requests with ErrNoDialog, telling what to install.
func New() iedauth.Prompter {
	// ...the same programs, in the same order, as ncruces/zenity looks for.
	for _, tool := range []string{"qarma", "zenity", "matedialog"} {
		if _, err := exec.LookPath(tool); err == nil {
			return prompter{asker: zenityAsker{}}
		}
	}
	if path, err := exec.LookPath("kdialog"); err == nil {
		return prompter{asker: kdialogAsker{path: path}}
	}
	return unavailable{reason: "install zenity, or kdialog on KDE Plasma desktops"}
}
