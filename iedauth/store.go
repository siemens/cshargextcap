// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"errors"
)

// Store keeps secrets, such as in the OS keychain. Store implementations must
// be safe for concurrent use.
//
// Accessing the OS keychain may need the user, such as for unlocking the
// keychain, which may take arbitrarily long. Store methods thus give up
// waiting when ctx gets done, returning ctx's error, such as when Wireshark
// stops the capture.
type Store interface {
	// Get returns the secret stored under key, or ErrNotFound.
	Get(ctx context.Context, key string) ([]byte, error)
	// Set stores secret under key, replacing any secret stored before.
	Set(ctx context.Context, key string, secret []byte) error
	// Delete removes the secret stored under key; removing a secret that
	// doesn't exist isn't an error.
	Delete(ctx context.Context, key string) error
}

// ErrNotFound is returned by [Store.Get] when there is no secret stored under
// the requested key.
var ErrNotFound = errors.New("no stored secret")

// NopStore is a [Store] that never stores anything, for systems without a
// keychain.
type NopStore struct{}

var _ Store = NopStore{}

// Get always returns ErrNotFound.
func (NopStore) Get(context.Context, string) ([]byte, error) { return nil, ErrNotFound }

// Set does nothing.
func (NopStore) Set(context.Context, string, []byte) error { return nil }

// Delete does nothing.
func (NopStore) Delete(context.Context, string) error { return nil }
