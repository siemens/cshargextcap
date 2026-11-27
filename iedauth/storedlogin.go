// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"net/http"
	"time"
)

// renewMargin is how long before its expiry a stored token is no longer used,
// covering the 1s resolution of the “Date” header and network delays.
const renewMargin = 5 * time.Minute

// storedLogin is the login information stored per device origin.
type storedLogin struct {
	User        string `json:"user,omitempty"`
	AccessToken string `json:"accessToken,omitempty"`
	// ExpiresAt is the access token's expiry in the PC's clock.
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	// Password is only stored when remembering passwords.
	Password string `json:"password,omitempty"`
}

// usable returns true if the stored login has an access token that isn't due
// for renewal at the specified time.
func (s storedLogin) usable(now time.Time) bool {
	return s.AccessToken != "" && now.Before(s.ExpiresAt.Add(-renewMargin))
}

// cookieHeader returns the request header passing the specified access token
// to the device.
func cookieHeader(accessToken string) http.Header {
	return http.Header{"Cookie": {"authToken=" + accessToken}}
}
