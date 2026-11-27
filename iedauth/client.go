// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"crypto/tls"
	"net/http"
	"time"
)

// NewHTTPClient returns an HTTP client for logging in to devices, using the
// same transport settings as csharg's discovery: proxies from the environment,
// and optionally skipping server certificate verification. timeout limits
// each request; zero means no limit.
func NewHTTPClient(skipVerify bool, timeout time.Duration) *http.Client {
	// Clone so as to never weaken TLS for other users of the default transport.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if skipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &http.Client{Transport: transport, Timeout: timeout}
}
