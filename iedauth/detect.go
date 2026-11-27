// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/siemens/csharg/v2"
	"github.com/thediveo/nonstd/xslog"
)

// oidcProvidersPath is the device's public OIDC providers API, which its login
// page uses without being logged in.
const oidcProvidersPath = "/device/edge/auth/api/v1/oidc-providers"

// maxProbeResponseSize limits the size of OIDC providers responses read.
const maxProbeResponseSize = 64 << 10

// ErrNotIED reports a 401 from a host that isn't an Industrial Edge device.
var ErrNotIED = errors.New("host requires authentication (not an Industrial Edge device)")

// UnsupportedAuthError reports a 401 asking for an authentication scheme
// other than an Industrial Edge device login.
type UnsupportedAuthError struct {
	// Scheme from the “WWW-Authenticate” header, such as “Basic”.
	Scheme string
}

func (e *UnsupportedAuthError) Error() string {
	return fmt.Sprintf("host requires authentication of type %q (not supported)", e.Scheme)
}

// verifyIED401 returns a nil error if staterr, the error for a capture
// service request answered with 401 Unauthorized, comes from an Industrial
// Edge device at origin, and otherwise an error telling why not. verifyIED401
// looks only at staterr's response headers; callers must make sure that
// staterr is for a 401. known reports whether there is a stored login for
// origin, which makes origin an IED.
//
// IEDs don't send “WWW-Authenticate” headers with their 401s, unlike other
// reverse proxies. Unless known, verifyIED401 asks the device's public OIDC
// providers API, which neither changes anything on the device nor counts as
// a login attempt.
func verifyIED401(ctx context.Context, client *http.Client, origin string, staterr *csharg.StatusError, known bool) error {
	if challenges := staterr.Header.Values("WWW-Authenticate"); len(challenges) > 0 {
		scheme, _, _ := strings.Cut(strings.TrimSpace(challenges[0]), " ")
		return &UnsupportedAuthError{Scheme: scheme}
	}
	if known || isIED(ctx, client, origin) {
		return nil
	}
	return ErrNotIED
}

// isIED returns true if origin is an Industrial Edge device. To find out,
// isIED sends a request without credentials to the device's public OIDC
// providers API, and checks for a JSON object containing a “data” array.
// isIED returns false for any other answer and if the request fails.
func isIED(ctx context.Context, client *http.Client, origin string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+oidcProvidersPath, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		slog.Debug("cannot probe for Industrial Edge device",
			slog.String("origin", origin), xslog.Error(err))
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var providers struct {
		Data json.RawMessage `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, maxProbeResponseSize)).Decode(&providers) != nil {
		return false
	}
	return bytes.HasPrefix(bytes.TrimSpace(providers.Data), []byte("["))
}
