// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

//go:build !linux && !darwin && !windows

package keychain

import "github.com/siemens/cshargextcap/iedauth"

// New returns a store that never stores anything, as there's no keychain
// support for this OS.
func New() iedauth.Store { return iedauth.NopStore{} }
