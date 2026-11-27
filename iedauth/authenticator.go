// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/siemens/csharg/v2"
	"github.com/thediveo/nonstd/xslog"
)

// ErrCannotLogIn wraps the reason why [Authenticator.Do] couldn't log in, such
// as [ErrCancelled], [ErrLockedOut], or [ErrLoginInProgress]. Errors of the
// request to the capture service itself, such as a target discovery failing
// with 404, aren't wrapped.
var ErrCannotLogIn = errors.New("cannot log in")

// Authenticator logs in to Industrial Edge devices on demand, see
// [Authenticator.Do]. All fields except RememberPassword must be set; the zero
// value is invalid. Authenticator is safe for concurrent use as long as its
// Store and Prompter are.
type Authenticator struct {
	// Store keeps the logins per device origin; use [NopStore] on systems
	// without a keychain.
	Store Store
	// Prompter asks the user for credentials and verification codes.
	Prompter Prompter
	// Client is used for logging in and probing devices, see
	// [NewHTTPClient].
	Client *http.Client
	// RememberPassword stores the password of a successful login, for
	// logging in again silently once the access token has expired.
	RememberPassword bool
	// LockDir is the directory for device lock files, see [DefaultLockDir];
	// empty means logging in without locking.
	LockDir string
	// LockWait limits how long to wait for another process logging in to the
	// same device, see [DefaultLockWait].
	LockWait time.Duration
}

// Do runs op, passing it the additional request headers to send to the
// capture service at serviceURL, and returns op's result. op must send its
// request to the capture service anew each time it's called, using a new
// csharg client with the passed header as CommonClientOptions.Header, and
// must keep any *csharg.StatusError from csharg retrievable using [errors.As].
//
// Do passes the stored access token for serviceURL's origin to op, if there
// is one. If the device rejects op's request, or the stored token is about to
// expire, Do logs in as described in the package documentation, and then runs
// op exactly once more with the new access token. If Do can't log in, it
// returns the reason wrapped in [ErrCannotLogIn], such as [ErrCancelled] or
// [ErrLockedOut], without running op once more. For a 401 from a host that
// isn't an Industrial Edge device, Do returns op's error together with
// [ErrNotIED] or an [UnsupportedAuthError]. Otherwise, Do returns op's error.
//
// Do calls the Prompter on the calling goroutine. As some dialogs must run on
// the main thread, such as on macOS, call Do on the main goroutine.
func (a *Authenticator) Do(ctx context.Context, serviceURL string, op func(header http.Header) error) error {
	origin, err := Origin(serviceURL)
	if err != nil {
		return err
	}
	// Phase 1: run op with what we have stored for this device, and find out
	// whether we need to log in at all. failedToken remembers the token we
	// gave up on, so that phase 2 can tell a concurrent login's new token
	// from it.
	storedrec, known := a.load(ctx, origin)
	var failedToken string
	switch {
	case storedrec.usable(time.Now()):
		// We have a token that isn't due for renewal: use it, and log in only
		// if the device rejects it, either with its 401 or with a 500 for an
		// expired token (rule B).
		rejected, err := a.tokenRejected(ctx, origin, op(cookieHeader(storedrec.AccessToken)), op)
		if !rejected {
			return err
		}
		failedToken = storedrec.AccessToken
	case !known:
		// We never logged in to this host: send the request without cookie,
		// and log in only if a 401 comes from an Industrial Edge device. Plain
		// Docker hosts and other reverse proxies end here without a dialog.
		opErr := op(nil)
		staterr := statusError(opErr)
		if staterr == nil || staterr.StatusCode != http.StatusUnauthorized {
			return opErr
		}
		if err := verifyIED401(ctx, a.Client, origin, staterr, false); err != nil {
			return fmt.Errorf("%w: %w", opErr, err)
		}
		slog.Debug("device requires login", slog.String("origin", origin))
	default:
		// We logged in to this device before, but have no token anymore or
		// it's about to expire, so log in straight away instead of sending a
		// request just to get a 401.
		failedToken = storedrec.AccessToken
		slog.Debug("no stored token or due for renewal", slog.String("origin", origin))
	}
	// Phase 2: log in under the device lock, unless another process has
	// logged in meanwhile, and run op exactly once more with the new token.
	return a.loginAndRetry(ctx, origin, failedToken, op)
}

// tokenRejected checks the result opErr of running op with a stored access
// token. It returns true if the device rejected the token, and otherwise the
// error for Do to return.
//
// As devices answer expired tokens with 500 instead of 401, tokenRejected
// then runs op once more without the token: if this gets the device's 401,
// the token was rejected; if op now succeeds, so does Do; otherwise Do returns
// the original 500.
func (a *Authenticator) tokenRejected(ctx context.Context, origin string, opErr error, op func(http.Header) error) (bool, error) {
	staterr := statusError(opErr)
	switch {
	case staterr == nil:
		return false, opErr
	case staterr.StatusCode == http.StatusUnauthorized:
		if err := verifyIED401(ctx, a.Client, origin, staterr, true); err != nil {
			return false, fmt.Errorf("%w: %w", opErr, err)
		}
		slog.Debug("device rejected stored token", slog.String("origin", origin))
		return true, nil
	case staterr.StatusCode != http.StatusInternalServerError:
		return false, opErr
	}
	retryErr := op(nil)
	if retryErr == nil {
		return false, nil
	}
	retrystaterr := statusError(retryErr)
	if retrystaterr == nil || retrystaterr.StatusCode != http.StatusUnauthorized ||
		verifyIED401(ctx, a.Client, origin, retrystaterr, true) != nil {
		return false, opErr
	}
	slog.Debug("device answered stored token with 500 and no token with 401, treating token as expired",
		slog.String("origin", origin))
	return true, nil
}

// loginAndRetry logs in to the device at origin under the device lock, unless
// another process has logged in meanwhile, and then runs op once more with
// the new access token. failedToken is the token that the device rejected or
// that expired, if any.
func (a *Authenticator) loginAndRetry(ctx context.Context, origin, failedToken string, op func(http.Header) error) error {
	release, err := lockDevice(ctx, a.LockDir, origin, a.LockWait)
	if err != nil {
		return fmt.Errorf("%w to %s: %w", ErrCannotLogIn, origin, err)
	}
	// The deferred release covers failed logins; successful paths release the
	// lock before running op, as op may take long, such as a whole capture.
	defer release()
	storedrec, _ := a.load(ctx, origin)
	if storedrec.AccessToken != failedToken && storedrec.usable(time.Now()) {
		slog.Debug("using token from concurrent login", slog.String("origin", origin))
		release()
		return op(cookieHeader(storedrec.AccessToken))
	}
	if storedrec.AccessToken != "" {
		storedrec.AccessToken, storedrec.ExpiresAt = "", time.Time{}
		a.save(ctx, origin, storedrec)
	}
	sess, err := a.login(ctx, origin, &storedrec)
	if err != nil {
		return fmt.Errorf("%w to %s: %w", ErrCannotLogIn, origin, err)
	}
	a.save(ctx, origin, storedrec)
	release()
	return op(cookieHeader(sess.accessToken))
}

// login logs in to the device at origin, updating storedrec. It first logs
// in silently using a stored password, if any, and otherwise asks the user.
func (a *Authenticator) login(ctx context.Context, origin string, storedrec *storedLogin) (session, error) {
	// user prefills the dialog with the last username; message tells the user
	// why we ask (again), such as the device's “retries left”.
	user, message := storedrec.User, ""
	// Phase 1: try a silent login with the stored password, exactly once, so
	// that an outdated stored password costs at most one of the device's
	// allowed failed attempts. If the device asks for a verification code,
	// loginWith asks only for that code.
	if storedrec.User != "" && storedrec.Password != "" {
		slog.Debug("logging in with stored password", slog.String("origin", origin))
		sess, err := a.loginWith(ctx, origin, storedrec.User, storedrec.Password)
		switch {
		case err == nil:
			a.recordLogin(origin, storedrec, storedrec.User, storedrec.Password, sess)
			return sess, nil
		case !errors.Is(err, ErrInvalidCredentials):
			// Lockouts, cancelled verification codes, network errors, ...:
			// asking for the password wouldn't help.
			return session{}, err
		}
		// The stored password is outdated: forget it right away, so that no
		// other process tries it again, and fall through to asking the user,
		// passing on the device's message.
		slog.Debug("device rejected stored password, deleting it", slog.String("origin", origin))
		storedrec.Password = ""
		a.save(ctx, origin, *storedrec)
		message = loginMessage(err)
	}
	// Phase 2: ask the user until the login succeeds, the user cancels, or the
	// device answers with anything but wrong credentials, such as a lockout
	// after too many failed attempts, which ends this loop.
	for {
		slog.Debug("asking for credentials", slog.String("origin", origin))
		newUser, password, err := a.Prompter.Credentials(ctx, CredentialRequest{
			Origin:  origin,
			User:    user,
			Message: message,
		})
		if err != nil {
			return session{}, err
		}
		user = newUser
		sess, err := a.loginWith(ctx, origin, user, password)
		if err == nil {
			a.recordLogin(origin, storedrec, user, password, sess)
			return sess, nil
		}
		if !errors.Is(err, ErrInvalidCredentials) {
			return session{}, err
		}
		message = loginMessage(err)
	}
}

// loginWith logs in to the device at origin with user and password, asking
// for a verification code as long as the device requires one.
func (a *Authenticator) loginWith(ctx context.Context, origin, user, password string) (session, error) {
	sess, err := login(ctx, a.Client, origin, user, password, "")
	message := ""
	for errors.Is(err, ErrVerificationCodeRequired) || errors.Is(err, ErrInvalidVerificationCode) {
		if errors.Is(err, ErrInvalidVerificationCode) {
			message = loginMessage(err)
		}
		slog.Debug("asking for verification code", slog.String("origin", origin))
		code, perr := a.Prompter.VerificationCode(ctx, CodeRequest{
			Origin:  origin,
			User:    user,
			Message: message,
		})
		if perr != nil {
			return session{}, perr
		}
		sess, err = login(ctx, a.Client, origin, user, password, code)
	}
	return sess, err
}

// recordLogin updates storedrec in memory with a successful login, keeping
// the password only if RememberPassword is set. It doesn't persist storedrec:
// once login returns, loginAndRetry saves storedrec to the Store while still
// holding the device lock.
func (a *Authenticator) recordLogin(origin string, storedrec *storedLogin, user, password string, sess session) {
	slog.Debug("logged in", slog.String("origin", origin), slog.Time("expires", sess.expiresAt))
	storedrec.User = user
	storedrec.AccessToken = sess.accessToken
	storedrec.ExpiresAt = sess.expiresAt
	storedrec.Password = ""
	if a.RememberPassword {
		storedrec.Password = password
	}
}

// load returns the login stored for origin, and true if there is one. As
// without a stored login, load returns false if reading the store fails, such
// as when the user doesn't unlock the keychain.
func (a *Authenticator) load(ctx context.Context, origin string) (storedLogin, bool) {
	data, err := a.Store.Get(ctx, origin)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			slog.Debug("cannot read stored login",
				slog.String("origin", origin), xslog.Error(err))
		}
		return storedLogin{}, false
	}
	var storedrec storedLogin
	if err := json.Unmarshal(data, &storedrec); err != nil {
		slog.Debug("ignoring invalid stored login",
			slog.String("origin", origin), xslog.Error(err))
		return storedLogin{}, false
	}
	return storedrec, true
}

// save stores storedrec for origin. If this fails, the user simply needs to
// log in again later.
func (a *Authenticator) save(ctx context.Context, origin string, storedrec storedLogin) {
	data, err := json.Marshal(storedrec)
	if err == nil {
		err = a.Store.Set(ctx, origin, data)
	}
	if err != nil {
		slog.Debug("cannot store login",
			slog.String("origin", origin), xslog.Error(err))
	}
}

// statusError returns the *csharg.StatusError in err, or nil.
func statusError(err error) *csharg.StatusError {
	staterr, _ := errors.AsType[*csharg.StatusError](err)
	return staterr
}
