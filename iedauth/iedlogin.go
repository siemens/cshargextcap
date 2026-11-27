// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// loginPath is the device's login API for clients without a browser, see
// “POST /login/direct” in the IE Device API (v2.4.2).
const loginPath = "/device/edge/api/v2/login/direct"

// maxLoginResponseSize limits the size of login responses read.
const maxLoginResponseSize = 64 << 10

// Errors to check a [LoginError] for using [errors.Is].
var (
	// ErrVerificationCodeRequired reports that the device asks for a
	// verification code in addition to username and password.
	ErrVerificationCodeRequired = errors.New("verification code required")
	// ErrInvalidVerificationCode reports a wrong verification code.
	ErrInvalidVerificationCode = errors.New("invalid verification code")
	// ErrInvalidCredentials reports a wrong username or password.
	ErrInvalidCredentials = errors.New("invalid login credentials")
	// ErrLockedOut reports that the device blocks further logins for some
	// time after too many failed attempts.
	ErrLockedOut = errors.New("too many failed login attempts")
)

// DeviceError is an error reported by a device in a failed login response.
type DeviceError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// LoginError reports a failed login. Use [errors.Is] with
// [ErrVerificationCodeRequired], [ErrInvalidVerificationCode],
// [ErrInvalidCredentials], or [ErrLockedOut] to tell apart the reasons the
// device reported.
type LoginError struct {
	StatusCode int
	Status     string
	// Errors reported by the device, if any.
	Errors []DeviceError
}

// Error returns the device's messages and error codes.
func (e *LoginError) Error() string {
	if len(e.Errors) == 0 {
		return "login failed: " + e.Status
	}
	details := make([]string, 0, len(e.Errors))
	for _, derr := range e.Errors {
		details = append(details, derr.Message+" ("+derr.Code+")")
	}
	return "login failed: " + strings.Join(details, "; ")
}

// Message returns the device's messages for showing to the user, such as the
// number of login retries left.
func (e *LoginError) Message() string {
	if len(e.Errors) == 0 {
		return e.Status
	}
	msgs := make([]string, 0, len(e.Errors))
	for _, derr := range e.Errors {
		msgs = append(msgs, derr.Message)
	}
	return strings.Join(msgs, " ")
}

// Is returns true if the device reported an error with a code corresponding
// to target.
func (e *LoginError) Is(target error) bool {
	return slices.ContainsFunc(e.Errors, func(derr DeviceError) bool {
		return codeError(derr.Code) == target
	})
}

// codeError maps device error codes to the corresponding package error, or nil
// if there is none.
func codeError(code string) error {
	switch {
	case code == "edge.login.missingVerificationCode":
		return ErrVerificationCodeRequired
	case code == "edge.login.invalidVerificationCode":
		return ErrInvalidVerificationCode
	case strings.HasPrefix(code, "edge.login.invalidLoginCredential"):
		// ...covers “invalidLoginCredentials” and
		// “invalidLoginCredentialWithRetries”.
		return ErrInvalidCredentials
	case code == "edge.login.maxAttemptExceeded":
		return ErrLockedOut
	}
	return nil
}

// loginMessage returns the device's message in err for showing to the user,
// or an empty string.
func loginMessage(err error) string {
	if lerr, ok := errors.AsType[*LoginError](err); ok {
		return lerr.Message()
	}
	return ""
}

// session is a successful login.
type session struct {
	accessToken string
	// expiresAt in the PC's clock.
	expiresAt time.Time
}

// login logs in to the device at origin, passing code if not empty. Failed
// logins return a *LoginError when the device answered.
func login(ctx context.Context, client *http.Client, origin, user, password, code string) (session, error) {
	// Phase 1: build the login request as documented for the IE Device API
	// (v2.4.2), leaving out the optional verificationCode unless we have one.
	body, err := json.Marshal(struct {
		Username         string `json:"username"`
		Password         string `json:"password"`
		VerificationCode string `json:"verificationCode,omitempty"`
	}{Username: user, Password: password, VerificationCode: code})
	if err != nil {
		return session{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+loginPath, bytes.NewReader(body))
	if err != nil {
		return session{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// Phase 2: send the request and read the (size-limited) response. Take
	// the PC's time as soon as the response headers have arrived, to pair it
	// with the device's “Date” header for converting the expiry (rule A).
	resp, err := client.Do(req)
	if err != nil {
		return session{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	receivedAt := time.Now()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxLoginResponseSize))
	if err != nil {
		return session{}, err
	}
	// Phase 3: a failed login, such as wrong credentials (401), a missing or
	// wrong verification code (400), or a lockout (401), becomes a LoginError
	// carrying the device's error codes and messages, if any.
	if resp.StatusCode != http.StatusOK {
		lerr := &LoginError{StatusCode: resp.StatusCode, Status: resp.Status}
		// Devices send their error details as “text/plain”, so don't check the
		// content type.
		var details struct {
			Errors []DeviceError `json:"errors"`
		}
		if json.Unmarshal(data, &details) == nil {
			lerr.Errors = details.Errors
		}
		return session{}, lerr
	}
	// Phase 4: a successful login returns the access token and its expiry in
	// the device's clock, which we convert into the PC's clock. We ignore the
	// refresh token, as there's no documented API for using it.
	var resplogin struct {
		AccessToken string `json:"accessToken"`
		ExpiresAt   int64  `json:"expiresAt"`
	}
	if err := json.Unmarshal(data, &resplogin); err != nil ||
		resplogin.AccessToken == "" || resplogin.ExpiresAt <= 0 {
		return session{}, errors.New("invalid login response")
	}
	return session{
		accessToken: resplogin.AccessToken,
		expiresAt: localExpiry(
			time.Unix(resplogin.ExpiresAt, 0), resp.Header.Get("Date"), receivedAt),
	}, nil
}

// localExpiry converts the device's expiresAt into the PC's clock, using the
// device's time from the date header of a response received at receivedAt.
// Without a valid date, localExpiry returns expiresAt unchanged.
func localExpiry(expiresAt time.Time, date string, receivedAt time.Time) time.Time {
	deviceNow, err := http.ParseTime(date)
	if err != nil {
		return expiresAt.UTC()
	}
	return receivedAt.Add(expiresAt.Sub(deviceNow)).UTC()
}
