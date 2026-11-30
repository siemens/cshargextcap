// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

// Origin returns the normalized origin “scheme://host:port” of the specified
// capture service URL, with lowercase scheme and host, and an explicit port.
// Like csharg, Origin defaults to “http://” if serviceURL has no http: or
// https: scheme.
//
// Stored logins and device locks are keyed by origin, as IEDs serve their
// login and other core routes at the root of the origin, whatever the path of
// the capture service.
func Origin(serviceURL string) (string, error) {
	if !strings.HasPrefix(serviceURL, "http://") && !strings.HasPrefix(serviceURL, "https://") {
		serviceURL = "http://" + serviceURL
	}
	u, err := url.Parse(serviceURL)
	if err != nil {
		return "", err
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", errors.New("missing host in capture service URL")
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return u.Scheme + "://" + net.JoinHostPort(host, port), nil
}
