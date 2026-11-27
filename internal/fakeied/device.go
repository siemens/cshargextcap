// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package fakeied

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/thediveo/nonstd/xslog"
)

const (
	// DefaultRoute is the app route of Edgeshark on Industrial Edge devices.
	DefaultRoute = "/edgeshark"
	// DefaultTokenLifetime is the lifetime of access tokens announced by
	// Industrial Edge devices.
	DefaultTokenLifetime = 12 * time.Hour

	loginPath         = "/device/edge/api/v2/login/direct"
	oidcProvidersPath = "/device/edge/auth/api/v1/oidc-providers"
	authCookie        = "authToken"
)

// Device is a fake Industrial Edge device in front of a capture service; see
// the package documentation for its behavior. Device is safe for concurrent
// use.
type Device struct {
	proxy          *httputil.ReverseProxy
	user, password string
	route          string
	code           string
	lifetime       time.Duration
	sessionTimeout time.Duration
	log            *slog.Logger

	mu sync.Mutex
	// sessions maps the access tokens issued to the end of their login
	// sessions; the device answers requests with tokens of ended sessions with
	// 500.
	sessions map[string]time.Time
	logins   int
}

// Option configures a [Device].
type Option func(*Device)

// WithRoute sets the app route of the capture service, such as “/edgeshark”;
// it defaults to [DefaultRoute].
func WithRoute(route string) Option {
	return func(d *Device) { d.route = "/" + strings.Trim(route, "/") }
}

// WithVerificationCode makes logins require the specified verification code,
// as with two-factor authentication.
func WithVerificationCode(code string) Option {
	return func(d *Device) { d.code = code }
}

// WithTokenLifetime sets the lifetime of the access tokens that the device
// announces when logging in; it defaults to [DefaultTokenLifetime]. Unless
// set by [WithSessionTimeout], login sessions end after this lifetime.
func WithTokenLifetime(lifetime time.Duration) Option {
	return func(d *Device) { d.lifetime = lifetime }
}

// WithSessionTimeout makes the device end login sessions after the specified
// time since logging in, regardless of the token lifetime announced, as real
// devices do after some time of inactivity.
func WithSessionTimeout(timeout time.Duration) Option {
	return func(d *Device) { d.sessionTimeout = timeout }
}

// WithLogger logs logins and rejected requests to the specified logger;
// otherwise, the device doesn't log.
func WithLogger(log *slog.Logger) Option {
	return func(d *Device) { d.log = log }
}

// New returns a new fake Industrial Edge device in front of the capture
// service at upstream, accepting logins of the specified user with password.
func New(upstream *url.URL, user, password string, opts ...Option) *Device {
	d := &Device{
		user:     user,
		password: password,
		route:    DefaultRoute,
		lifetime: DefaultTokenLifetime,
		log:      slog.New(slog.DiscardHandler),
		sessions: map[string]time.Time{},
	}
	for _, opt := range opts {
		opt(d)
	}
	d.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) { pr.SetURL(upstream) },
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			d.log.Error("cannot reach capture service", xslog.Error(err))
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	return d
}

// Logins returns the number of successful logins so far.
func (d *Device) Logins() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.logins
}

// EndSessions ends all login sessions, so that the device answers requests
// with their access tokens with 500, as it does for expired tokens.
func (d *Device) EndSessions() {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	for token := range d.sessions {
		d.sessions[token] = now
	}
	d.log.Info("ended all login sessions")
}

// ServeHTTP serves the device API for logging in and the app route.
func (d *Device) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch path := r.URL.Path; {
	case path == loginPath:
		d.serveLogin(w, r)
	case path == oidcProvidersPath:
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[]}`)
	case path == d.route || strings.HasPrefix(path, d.route+"/"):
		d.serveApp(w, r)
	default:
		http.NotFound(w, r)
	}
}

// serveLogin logs in, issuing a new access token.
func (d *Device) serveLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var creds struct {
		Username         string `json:"username"`
		Password         string `json:"password"`
		VerificationCode string `json:"verificationCode"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&creds); err != nil {
		loginFailed(w, "edge.login.invalidRequest", "Invalid login request.")
		return
	}
	// Check the credentials first, and only then the verification code.
	switch {
	case !strings.EqualFold(creds.Username, d.user) || creds.Password != d.password:
		d.log.Info("rejected login", slog.String("user", creds.Username))
		loginFailed(w, "edge.login.invalidLoginCredentials", "Invalid credentials. Try again.")
		return
	case d.code != "" && creds.VerificationCode == "":
		d.log.Info("asking for verification code", slog.String("user", creds.Username))
		loginFailed(w, "edge.login.missingVerificationCode", "Enter the verification code.")
		return
	case d.code != "" && creds.VerificationCode != d.code:
		d.log.Info("rejected verification code", slog.String("user", creds.Username))
		loginFailed(w, "edge.login.invalidVerificationCode", "Invalid verification code. Try again.")
		return
	}
	now := time.Now()
	token := rand.Text()
	sessionEnd := now.Add(d.lifetime)
	if d.sessionTimeout > 0 {
		sessionEnd = now.Add(d.sessionTimeout)
	}
	d.mu.Lock()
	d.sessions[token] = sessionEnd
	d.logins++
	d.mu.Unlock()
	d.log.Info("logged in", slog.String("user", creds.Username), slog.Time("session-end", sessionEnd))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		AccessToken  string `json:"accessToken"`
		ExpiresAt    int64  `json:"expiresAt"`
		RefreshToken string `json:"refreshToken"`
	}{AccessToken: token, ExpiresAt: now.Add(d.lifetime).Unix(), RefreshToken: rand.Text()})
}

// loginFailed answers a failed login, like devices do, with 400 and the
// device's error code and message as JSON, albeit as “text/plain”.
func loginFailed(w http.ResponseWriter, code, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"errors": []map[string]string{{"code": code, "message": message}},
	})
}

// serveApp forwards requests with the access token of a current login
// session to the capture service, without the app route prefix.
func (d *Device) serveApp(w http.ResponseWriter, r *http.Request) {
	var sessionEnd time.Time
	var known bool
	if cookie, err := r.Cookie(authCookie); err == nil {
		d.mu.Lock()
		sessionEnd, known = d.sessions[cookie.Value]
		d.mu.Unlock()
	}
	switch {
	case !known:
		d.log.Info("login required", slog.String("path", r.URL.Path))
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "<html><body><h1>401 Unauthorized</h1></body></html>\n")
		return
	case !time.Now().Before(sessionEnd):
		d.log.Info("login session ended", slog.String("path", r.URL.Path))
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "<html><body><h1>500 Internal Server Error</h1></body></html>\n")
		return
	}
	r = r.Clone(r.Context())
	r.URL.Path = "/" + strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, d.route), "/")
	r.URL.RawPath = ""
	d.proxy.ServeHTTP(w, r)
}
