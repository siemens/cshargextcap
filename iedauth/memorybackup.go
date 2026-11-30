// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"slices"
	"sync"
)

// MemoryBackup returns a [Store] that additionally keeps a backup copy of all
// secrets set in memory, for the rest of this process. It returns a backup
// copy only when store has none or fails, such as a [NopStore], or a keychain
// that is unavailable or failed to store the secret. Logins thus get used
// again within the same process even without a keychain.
//
// MemoryBackup isn't a cache: secrets in store always take precedence over
// the backup copies, as other processes might have stored newer logins there
// in the meantime.
func MemoryBackup(store Store) Store {
	return &memoryBackup{store: store, secrets: map[string][]byte{}}
}

// memoryBackup wraps a persistent store, such as the OS keychain, keeping an
// in-memory backup copy of every secret set through it.
//
// A single extcap process may need the same login several times: a packetflix
// capture first discovers the capture targets and then starts the capture,
// each as a separate [Authenticator.Do]. Without a persistent store, or when
// it fails, the second Do would find no login and ask the user once more. The
// backup copies avoid this for the lifetime of the process.
//
// The persistent store nevertheless remains the authority, as it is shared
// with other extcap processes, while the backup copies are private to this
// process.
type memoryBackup struct {
	// store is the persistent store, shared with other extcap processes.
	store Store
	// mu protects secrets, as authenticators may be used concurrently.
	mu sync.Mutex
	// secrets are the backup copies of the secrets set, by key.
	secrets map[string][]byte
}

var _ Store = (*memoryBackup)(nil)

// Get returns the secret stored under key in the persistent store and only
// falls back to the backup copy if the persistent store has no secret or
// fails. The persistent store goes first, as another extcap process might have
// stored a newer login there in the meantime, such as a parallel capture that
// just logged in again. Returning our own older copy instead would make the
// authenticator log in once more, showing another login dialog.
//
// Without a backup copy, Get passes on the persistent store's error, such as
// ErrNotFound. Get returns copies of the backup, so that callers can't change
// the backup by changing the returned secret.
func (m *memoryBackup) Get(ctx context.Context, key string) ([]byte, error) {
	secret, err := m.store.Get(ctx, key)
	if err == nil {
		return secret, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if secret, ok := m.secrets[key]; ok {
		return slices.Clone(secret), nil
	}
	return nil, err
}

// Set first keeps a backup copy of secret, so that it is available for the
// rest of this process even if the persistent store fails to store it, such
// as without a keychain, or for a secret exceeding the keychain's size limit.
// Set then stores secret in the persistent store, returning its error, so that
// callers still learn about failing to store secrets persistently.
func (m *memoryBackup) Set(ctx context.Context, key string, secret []byte) error {
	m.mu.Lock()
	m.secrets[key] = slices.Clone(secret)
	m.mu.Unlock()
	return m.store.Set(ctx, key, secret)
}

// Delete removes both the backup copy and the secret in the persistent store.
// Otherwise, Get would return the deleted secret from the backup copy as soon
// as the persistent store had no secret under key anymore.
func (m *memoryBackup) Delete(ctx context.Context, key string) error {
	m.mu.Lock()
	delete(m.secrets, key)
	m.mu.Unlock()
	return m.store.Delete(ctx, key)
}
