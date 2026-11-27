// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import "errors"

// Store keeps secrets, such as in the OS keychain. Store implementations must
// be safe for concurrent use.
type Store interface {
	// Get returns the secret stored under key, or ErrNotFound.
	Get(key string) ([]byte, error)
	// Set stores secret under key, replacing any secret stored before.
	Set(key string, secret []byte) error
	// Delete removes the secret stored under key; removing a secret that
	// doesn't exist isn't an error.
	Delete(key string) error
}

// ErrNotFound is returned by [Store.Get] when there is no secret stored under
// the requested key.
var ErrNotFound = errors.New("no stored secret")

// NopStore is a [Store] that never stores anything, for systems without a
// keychain.
type NopStore struct{}

var _ Store = NopStore{}

// Get always returns ErrNotFound.
func (NopStore) Get(string) ([]byte, error) { return nil, ErrNotFound }

// Set does nothing.
func (NopStore) Set(string, []byte) error { return nil }

// Delete does nothing.
func (NopStore) Delete(string) error { return nil }
