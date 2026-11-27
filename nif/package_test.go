// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package nif

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/thediveo/clippy"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

func TestNif(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "cshargextcap/nif package")
}

// newTestCmd returns a command with all registered CLI flags parsed from the
// specified args.
func newTestCmd(args ...string) *cobra.Command {
	GinkgoHelper()
	cmd := &cobra.Command{}
	clippy.AddFlags(cmd)
	Expect(cmd.ParseFlags(args)).To(Succeed())
	return cmd
}

// newFifoFile returns the path of a new empty file standing in for Wireshark's
// fifo, removing it after the current spec.
func newFifoFile() string {
	GinkgoHelper()
	tmpdir := Successful(os.MkdirTemp("", "cshargextcap-test-"))
	DeferCleanup(os.RemoveAll, tmpdir)
	fifo := filepath.Join(tmpdir, "fifo")
	Expect(os.WriteFile(fifo, nil, 0o600)).To(Succeed())
	return fifo
}

// packetflixURL returns a packetflix: URL for capturing from the eth0 network
// interface of the docker container "foo", using the capture service at the
// specified http: URL.
func packetflixURL(serviceURL string) string {
	return "packetflix:ws://" + strings.TrimPrefix(serviceURL, "http://") + "/edgeshark/capture?container=" +
		url.QueryEscape(`{"name":"foo","type":"docker","network-interfaces":["eth0"]}`) + "&nif=eth0"
}

const (
	testUser     = "alice"
	testPassword = "secret"
)

// edgesharkRequest is a request to Edgeshark behind a fakeIED.
type edgesharkRequest struct {
	Path  string
	Token string // “authToken” cookie, empty if none
}

// fakeIED stands in for the reverse proxy of an Industrial Edge device with
// Edgeshark at “/edgeshark”: it answers the login API and the public OIDC
// providers API, and requires the “authToken” cookie of a successful login for
// Edgeshark, answering with the device's 401 otherwise. Edgeshark lists the
// docker container “foo”, but never accepts capture connections.
type fakeIED struct {
	*httptest.Server

	mu       sync.Mutex
	token    string
	logins   int
	requests []edgesharkRequest
}

// newFakeIED returns a new fake device, shutting it down after the current
// spec.
func newFakeIED() *fakeIED {
	ied := &fakeIED{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /device/edge/api/v2/login/direct", ied.login)
	mux.HandleFunc("GET /device/edge/auth/api/v1/oidc-providers", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[]}`)
	})
	mux.HandleFunc("/edgeshark/", ied.edgeshark)
	ied.Server = httptest.NewServer(mux)
	DeferCleanup(ied.Close)
	return ied
}

func (ied *fakeIED) login(w http.ResponseWriter, r *http.Request) {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	ied.logins++
	var creds struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if json.NewDecoder(r.Body).Decode(&creds) != nil || creds.Username != testUser || creds.Password != testPassword {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"errors":[{"code":"edge.login.invalidLoginCredentials","message":"Invalid credentials, retry."}]}`)
		return
	}
	ied.token = rand.Text()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"accessToken": ied.token,
		"expiresAt":   time.Now().Add(12 * time.Hour).Unix(),
	})
}

func (ied *fakeIED) edgeshark(w http.ResponseWriter, r *http.Request) {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	token := ""
	if cookie, err := r.Cookie("authToken"); err == nil {
		token = cookie.Value
	}
	ied.requests = append(ied.requests, edgesharkRequest{Path: r.URL.Path, Token: token})
	if token == "" || token != ied.token {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.URL.Path == "/edgeshark/discover/mobyshark" {
		_, _ = io.WriteString(w, `{"containers":[{"name":"foo","type":"docker","network-interfaces":["eth0"]}]}`)
		return
	}
	http.NotFound(w, r)
}

// issuedToken returns the access token of the last successful login.
func (ied *fakeIED) issuedToken() string {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	return ied.token
}

func (ied *fakeIED) loginCount() int {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	return ied.logins
}

func (ied *fakeIED) edgesharkRequests() []edgesharkRequest {
	ied.mu.Lock()
	defer ied.mu.Unlock()
	return slices.Clone(ied.requests)
}

// fakePrompter answers credential requests with the test user's credentials,
// or cancels when told so, counting the requests.
type fakePrompter struct {
	cancel   bool
	requests atomic.Int32
}

func (p *fakePrompter) Credentials(context.Context, iedauth.CredentialRequest) (string, string, error) {
	p.requests.Add(1)
	if p.cancel {
		return "", "", iedauth.ErrCancelled
	}
	return testUser, testPassword, nil
}

func (p *fakePrompter) VerificationCode(context.Context, iedauth.CodeRequest) (string, error) {
	return "", iedauth.ErrCancelled
}

// authenticatorWith returns a newAuthenticator returning authenticators that
// ask p and keep logins only in memory, like without a keychain.
func authenticatorWith(p iedauth.Prompter) newAuthenticator {
	GinkgoHelper()
	lockdir := Successful(os.MkdirTemp("", "cshargextcap-test-"))
	DeferCleanup(os.RemoveAll, lockdir)
	return func(*cobra.Command) *iedauth.Authenticator {
		client := iedauth.NewHTTPClient(false, 5*time.Second)
		DeferCleanup(client.CloseIdleConnections)
		return &iedauth.Authenticator{
			Store:    iedauth.MemoryBackup(iedauth.NopStore{}),
			Prompter: p,
			Client:   client,
			LockDir:  lockdir,
			LockWait: iedauth.DefaultLockWait,
		}
	}
}
