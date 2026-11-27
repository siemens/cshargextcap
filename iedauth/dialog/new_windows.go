// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import "github.com/siemens/cshargextcap/iedauth"

// New returns a prompter using native Win32 dialogs.
func New() iedauth.Prompter {
	return prompter{asker: zenityAsker{}}
}
