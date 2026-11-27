// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package cshargextcap

import (
	"context"
	"errors"
	"net/http"

	"github.com/siemens/csharg/v2"
	"github.com/siemens/csharg/v2/api"
	"github.com/spf13/cobra"

	"github.com/siemens/cshargextcap/cli/insecure"
	"github.com/siemens/cshargextcap/cli/rememberpw"
	"github.com/siemens/cshargextcap/cli/timeout"
	"github.com/siemens/cshargextcap/iedauth"
	"github.com/siemens/cshargextcap/iedauth/dialog"
	"github.com/siemens/cshargextcap/iedauth/keychain"
)

// CaptureService is a Packetflix capture service, such as Edgeshark's, reached
// either directly or through the reverse proxy of an Industrial Edge device,
// which then requires logging in.
type CaptureService struct {
	url  string
	auth *iedauth.Authenticator
	// newSharkTank returns a new client for the capture service, sending the
	// specified additional request headers, such as a login cookie.
	newSharkTank func(header http.Header) (csharg.SharkTank, error)
}

// NewCaptureService returns the capture service at serviceURL, using auth for
// logging in to Industrial Edge devices, and the “--timeout” and “--insecure”
// CLI flags for connecting. NewCaptureService fails for invalid service URLs.
func NewCaptureService(cmd *cobra.Command, serviceURL string, auth *iedauth.Authenticator) (*CaptureService, error) {
	opts := csharg.SharkTankOnHostOptions{
		CommonClientOptions: csharg.CommonClientOptions{
			Timeout: timeout.Service(cmd),
		},
		InsecureSkipVerify: insecure.SkipVerify(cmd),
	}
	newSharkTank := func(header http.Header) (csharg.SharkTank, error) {
		opts := opts
		opts.Header = header
		return csharg.NewSharkTankOnHost(serviceURL, &opts)
	}
	if _, err := newSharkTank(nil); err != nil {
		return nil, err
	}
	return &CaptureService{url: serviceURL, auth: auth, newSharkTank: newSharkTank}, nil
}

// Do runs fn with a new client for the capture service, logging in to
// Industrial Edge devices as necessary, see [iedauth.Authenticator.Do]. As
// logging in may show dialogs, call Do on the main goroutine, and use [Await]
// in fn for giving up on the capture service when ctx gets done.
func (s *CaptureService) Do(ctx context.Context, fn func(st csharg.SharkTank) error) error {
	return s.auth.Do(ctx, s.url, func(header http.Header) error {
		st, err := s.newSharkTank(header)
		if err != nil {
			return err
		}
		return fn(st)
	})
}

// Targets discovers the capture targets, logging in as necessary, and giving
// up on the capture service when ctx gets done.
func (s *CaptureService) Targets(ctx context.Context) (api.Targets, error) {
	var targets api.Targets
	err := s.Do(ctx, func(st csharg.SharkTank) (err error) {
		targets, err = Await(ctx, st.Targets, nil)
		return err
	})
	return targets, err
}

// Unauthorized returns true if err tells that the capture service can't be
// used without logging in, such as when the user cancelled logging in, or when
// a host that isn't an Industrial Edge device requires authentication.
func Unauthorized(err error) bool {
	if errors.Is(err, iedauth.ErrCannotLogIn) {
		return true
	}
	staterr, ok := errors.AsType[*csharg.StatusError](err)
	return ok && staterr.StatusCode == http.StatusUnauthorized
}

// NewAuthenticator returns an authenticator for logging in to Industrial Edge
// devices, asking users in login dialogs, and following the “--insecure”,
// “--timeout”, and “--remember-ied-password” CLI flags. Logins are stored in
// the user's OS keychain, and additionally kept in memory for the rest of this
// process, in case the keychain is unavailable.
func NewAuthenticator(cmd *cobra.Command) *iedauth.Authenticator {
	return &iedauth.Authenticator{
		Store:            iedauth.MemoryBackup(keychain.New()),
		Prompter:         dialog.New(),
		Client:           iedauth.NewHTTPClient(insecure.SkipVerify(cmd), timeout.Service(cmd)),
		RememberPassword: rememberpw.Enabled(cmd),
		LockDir:          iedauth.DefaultLockDir(),
		LockWait:         iedauth.DefaultLockWait,
	}
}
