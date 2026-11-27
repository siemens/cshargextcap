// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/siemens/csharg/v2"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

func TestIEDAuth(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "cshargextcap/iedauth package")
}

const (
	testUser      = "alice"
	testPassword  = "secret"
	tokenLifetime = 12 * time.Hour
	// securedPath is the fake device's route requiring a login.
	securedPath = "/edgeshark/discover/targets"
)

// newTempDir returns a new temporary directory, removing it after the current
// spec.
func newTempDir() string {
	GinkgoHelper()
	tmpdir := Successful(os.MkdirTemp("", "cshargextcap-test-"))
	DeferCleanup(os.RemoveAll, tmpdir)
	return tmpdir
}

// newClient returns a client for the fake device's self-signed certificate,
// closing its idle connections after the current spec.
func newClient() *http.Client {
	client := NewHTTPClient(true, 5*time.Second)
	DeferCleanup(client.CloseIdleConnections)
	return client
}

// unreachableURL returns the URL of a server that has already shut down, so
// that requests to it fail without any response.
func unreachableURL() string {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	return srv.URL
}

// newAuthenticator returns an Authenticator with its own lock directory.
func newAuthenticator(store Store, prompter Prompter) *Authenticator {
	GinkgoHelper()
	return &Authenticator{
		Store:    store,
		Prompter: prompter,
		Client:   newClient(),
		LockDir:  newTempDir(),
		LockWait: DefaultLockWait,
	}
}

// fakeIED answers like the reverse proxy of an Industrial Edge device: the
// login API, the public OIDC providers API, and a secured route requiring a
// valid “authToken” cookie, answering expired tokens with 500.
type fakeIED struct {
	*httptest.Server

	mu sync.Mutex
	// code is the verification code required in addition, if not empty.
	code string
	// lockedOut answers all logins with edge.login.maxAttemptExceeded.
	lockedOut bool
	// unapproved answers all logins with edge.login.contactToAdminForApproval,
	// an error code without a special meaning for logging in.
	unapproved bool
	// loginBody replaces the body of successful login responses, if set.
	loginBody string
	// clockOffset is how far the device's clock is ahead of the PC's clock.
	clockOffset time.Duration
	// noDate omits the Date header from login responses.
	noDate bool
	// notIED answers the OIDC providers API with 404.
	notIED bool
	// oidcBody replaces the body of OIDC providers responses, if set.
	oidcBody string
	// challenge is sent as the WWW-Authenticate header with 401s, if set.
	challenge string
	// open serves the secured route also without a cookie.
	open bool
	// status answers all requests to the secured route with this status, if
	// not zero.
	status int
	// tokens maps issued access tokens to whether they're still valid.
	tokens map[string]bool
	logins int
	probes int
}

// newFakeIED returns a new fake device, shutting it down after the current
// spec.
func newFakeIED() *fakeIED {
	ied := &fakeIED{tokens: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+loginPath, ied.login)
	mux.HandleFunc("GET "+oidcProvidersPath, ied.oidcProviders)
	mux.HandleFunc("GET "+securedPath, ied.secured)
	ied.Server = httptest.NewTLSServer(mux)
	DeferCleanup(ied.Close)
	return ied
}

// set changes the fake device's behavior.
func (ied *fakeIED) set(fn func(ied *fakeIED)) {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	fn(ied)
}

// issueToken returns a new access token that is valid until expired.
func (ied *fakeIED) issueToken() string {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	token := rand.Text()
	ied.tokens[token] = true
	return token
}

// expire makes the device answer token with 500 from now on.
func (ied *fakeIED) expire(token string) {
	ied.set(func(ied *fakeIED) { ied.tokens[token] = false })
}

func (ied *fakeIED) valid(token string) bool {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	return ied.tokens[token]
}

func (ied *fakeIED) loginCount() int {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	return ied.logins
}

func (ied *fakeIED) probeCount() int {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	return ied.probes
}

func (ied *fakeIED) login(w http.ResponseWriter, r *http.Request) {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	ied.logins++
	var req struct {
		Username         string `json:"username"`
		Password         string `json:"password"`
		VerificationCode string `json:"verificationCode"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	switch {
	case ied.lockedOut:
		deviceError(w, http.StatusUnauthorized, "edge.login.maxAttemptExceeded",
			"You have exceeded the maximum number of login attempts. Please try again in 15 minutes.")
	case ied.unapproved:
		deviceError(w, http.StatusInternalServerError, "edge.login.contactToAdminForApproval",
			"User status is pending, contact admin for approval.")
	case req.Username != testUser || req.Password != testPassword:
		deviceError(w, http.StatusUnauthorized, "edge.login.invalidLoginCredentialWithRetries",
			"Invalid credentials. Try again. Login retries left: 4")
	case ied.code != "" && req.VerificationCode == "":
		deviceError(w, http.StatusBadRequest, "edge.login.missingVerificationCode",
			"Verification code is required.")
	case ied.code != "" && req.VerificationCode != ied.code:
		deviceError(w, http.StatusBadRequest, "edge.login.invalidVerificationCode",
			"Invalid verification code.")
	default:
		token := rand.Text()
		ied.tokens[token] = true
		deviceNow := time.Now().Add(ied.clockOffset)
		if ied.noDate {
			w.Header()["Date"] = nil
		} else {
			w.Header().Set("Date", deviceNow.UTC().Format(http.TimeFormat))
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if ied.loginBody != "" {
			_, _ = io.WriteString(w, ied.loginBody)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"accessToken":  token,
			"refreshToken": rand.Text(),
			"expiresAt":    deviceNow.Add(tokenLifetime).Unix(),
		})
	}
}

// deviceError answers like the device's login API does, with JSON error
// details, but as text/plain.
func deviceError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"errors":[{"code":%q,"logref":"c105072b","message":%q}]}`, code, message)
}

func (ied *fakeIED) oidcProviders(w http.ResponseWriter, _ *http.Request) {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	ied.probes++
	if ied.notIED {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if ied.oidcBody != "" {
		_, _ = io.WriteString(w, ied.oidcBody)
		return
	}
	_, _ = io.WriteString(w, `{"data":[]}`)
}

func (ied *fakeIED) secured(w http.ResponseWriter, r *http.Request) {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	w.Header().Set("Content-Type", "text/html")
	if ied.status != 0 {
		w.WriteHeader(ied.status)
		return
	}
	if cookie, err := r.Cookie("authToken"); err == nil {
		if valid, ok := ied.tokens[cookie.Value]; ok {
			if !valid {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
	} else if ied.open {
		w.WriteHeader(http.StatusOK)
		return
	}
	if ied.challenge != "" {
		w.Header().Set("WWW-Authenticate", ied.challenge)
	}
	w.WriteHeader(http.StatusUnauthorized)
}

// opRecorder sends requests to the fake device's secured route like csharg
// does: it returns non-2xx answers as wrapped *csharg.StatusError, and records
// the “authToken” cookie of each request, with an empty string for none.
type opRecorder struct {
	url    string
	client *http.Client

	mu     sync.Mutex
	tokens []string
}

func newOpRecorder(ied *fakeIED) *opRecorder {
	return &opRecorder{url: ied.URL + securedPath, client: newClient()}
}

func (o *opRecorder) op(header http.Header) error {
	req, err := http.NewRequest(http.MethodGet, o.url, nil)
	if err != nil {
		return err
	}
	maps.Copy(req.Header, header)
	token := ""
	if cookie, err := req.Cookie("authToken"); err == nil {
		token = cookie.Value
	}
	o.mu.Lock()
	o.tokens = append(o.tokens, token)
	o.mu.Unlock()
	resp, err := o.client.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("cannot discover targets: %w", &csharg.StatusError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Header:     resp.Header,
		})
	}
	return nil
}

// calls returns the “authToken” cookies of the requests so far.
func (o *opRecorder) calls() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.tokens)
}

// fakeStore keeps secrets in memory, optionally failing to read or write them.
type fakeStore struct {
	mu      sync.Mutex
	secrets map[string][]byte
	// getErr is returned by Get, if set.
	getErr error
	// setErr is returned by Set, if set.
	setErr error
	// markers are the values of the marker context key that Get, Set, and
	// Delete got passed in their contexts, in order of calls.
	markers []any
}

// markerKey is the context key of a marker value telling the contexts of
// different callers apart.
type markerKey struct{}

var _ Store = (*fakeStore)(nil)

func newFakeStore() *fakeStore { return &fakeStore{secrets: map[string][]byte{}} }

// failWith makes Get and Set fail with the specified errors, if not nil.
func (s *fakeStore) failWith(getErr, setErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getErr, s.setErr = getErr, setErr
}

// seenMarkers returns the marker values in the contexts passed so far.
func (s *fakeStore) seenMarkers() []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.markers)
}

func (s *fakeStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.markers = append(s.markers, ctx.Value(markerKey{}))
	if s.getErr != nil {
		return nil, s.getErr
	}
	secret, ok := s.secrets[key]
	if !ok {
		return nil, ErrNotFound
	}
	return slices.Clone(secret), nil
}

func (s *fakeStore) Set(ctx context.Context, key string, secret []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.markers = append(s.markers, ctx.Value(markerKey{}))
	if s.setErr != nil {
		return s.setErr
	}
	s.secrets[key] = slices.Clone(secret)
	return nil
}

func (s *fakeStore) Delete(ctx context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.markers = append(s.markers, ctx.Value(markerKey{}))
	delete(s.secrets, key)
	return nil
}

// put stores storedrec for origin.
func (s *fakeStore) put(origin string, storedrec storedLogin) {
	GinkgoHelper()
	Expect(s.Set(context.Background(), origin, Successful(json.Marshal(storedrec)))).To(Succeed())
}

// login returns the login stored for origin, failing the current spec if
// there is none.
func (s *fakeStore) login(origin string) storedLogin {
	GinkgoHelper()
	var storedrec storedLogin
	Expect(json.Unmarshal(Successful(s.Get(context.Background(), origin)), &storedrec)).To(Succeed())
	return storedrec
}

// credentials is a user's answer to a credentials dialog.
type credentials struct{ user, password string }

// fakePrompter answers credentials and verification code requests in order,
// and then cancels. It records all requests.
type fakePrompter struct {
	mu        sync.Mutex
	answers   []credentials
	codes     []string
	credReqs  []CredentialRequest
	codeReqs  []CodeRequest
	holdUntil chan struct{}
}

var _ Prompter = (*fakePrompter)(nil)

// hold lets credentials requests wait until the returned function is called.
func (p *fakePrompter) hold() func() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.holdUntil = make(chan struct{})
	return sync.OnceFunc(func() { close(p.holdUntil) })
}

func (p *fakePrompter) Credentials(ctx context.Context, req CredentialRequest) (string, string, error) {
	p.mu.Lock()
	p.credReqs = append(p.credReqs, req)
	holdUntil := p.holdUntil
	p.mu.Unlock()
	if holdUntil != nil {
		select {
		case <-holdUntil:
		case <-ctx.Done():
			return "", "", ctx.Err()
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.answers) == 0 {
		return "", "", ErrCancelled
	}
	answer := p.answers[0]
	p.answers = p.answers[1:]
	return answer.user, answer.password, nil
}

func (p *fakePrompter) VerificationCode(_ context.Context, req CodeRequest) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.codeReqs = append(p.codeReqs, req)
	if len(p.codes) == 0 {
		return "", ErrCancelled
	}
	code := p.codes[0]
	p.codes = p.codes[1:]
	return code, nil
}

func (p *fakePrompter) credentialRequests() []CredentialRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.credReqs)
}

func (p *fakePrompter) codeRequests() []CodeRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.codeReqs)
}
