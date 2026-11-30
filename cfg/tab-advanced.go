// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package cfg

// AdvancedTabName specifies the tab name for advanced configuration options.
const AdvancedTabName = "Advanced"

// Shared "Advanced" tab controls; please note that the control IDs were
// randomly chosen, see also https://xkcd.com/221/ for the algorithm used. We
// made sure they don't collide with certain private keys.
const (
	ServiceTimeout   = 700
	RememberPassword = 701
)
