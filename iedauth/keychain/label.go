// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

//go:build linux || darwin

package keychain

// label returns the name of the keychain entry for key as shown to users,
// such as in GNOME's “Passwords and Keys” app or macOS' “Keychain Access”.
func label(key string) string {
	return "Industrial Edge device login for " + key + " (" + service + ")"
}
