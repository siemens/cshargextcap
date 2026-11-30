// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package keychain

import (
	"context"
	"errors"

	"github.com/danieljoos/wincred"

	"github.com/siemens/cshargextcap/iedauth"
)

// credentialManager stores secrets as generic credentials of the user in the
// Windows Credential Manager, which limits secrets to 2,560 bytes.
//
// The Credential Manager never asks the user, so its methods ignore their
// contexts.
type credentialManager struct{}

var _ iedauth.Store = credentialManager{}

// New returns the Windows Credential Manager as a store.
func New() iedauth.Store { return credentialManager{} }

// Get returns the secret stored under key.
func (credentialManager) Get(_ context.Context, key string) ([]byte, error) {
	cred, err := wincred.GetGenericCredential(target(key))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil, iedauth.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return cred.CredentialBlob, nil
}

// Set stores secret under key, replacing any secret stored before. The
// credential persists on this computer only, and doesn't roam with the user's
// profile.
func (credentialManager) Set(_ context.Context, key string, secret []byte) error {
	cred := wincred.NewGenericCredential(target(key))
	cred.CredentialBlob = secret
	cred.Persist = wincred.PersistLocalMachine
	return cred.Write()
}

// Delete removes the secret stored under key.
func (credentialManager) Delete(_ context.Context, key string) error {
	cred, err := wincred.GetGenericCredential(target(key))
	if err == nil {
		err = cred.Delete()
	}
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	return err
}

// target returns the name of the generic credential storing the secret for
// key.
func target(key string) string {
	return service + ":" + key
}
