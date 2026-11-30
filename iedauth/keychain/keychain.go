// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

//go:build linux || darwin || windows

package keychain

// service names the keychain entries of this extcap plugin, telling them apart
// from those of other applications. Using the module path avoids clashes with
// other applications named “cshargextcap”; all keychains accept arbitrary
// strings here.
const service = "github.com/siemens/cshargextcap"
