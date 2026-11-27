// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gofrs/flock"
	"github.com/thediveo/nonstd/xslog"
)

// DefaultLockWait is how long to wait for another process logging in to the
// same device, such as while it shows its login dialog, see
// [Authenticator.LockWait].
const DefaultLockWait = 2 * time.Minute

// lockRetryDelay is the polling interval while waiting for a device lock.
const lockRetryDelay = 200 * time.Millisecond

// ErrLoginInProgress reports that another process is still logging in to the
// same device after waiting for it.
var ErrLoginInProgress = errors.New("login in progress in another window")

// DefaultLockDir returns the directory for device lock files in the user's
// cache directory, or an empty string if the user has none, see
// [Authenticator.LockDir].
func DefaultLockDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "cshargextcap", "locks")
}

// lockPath returns the path of the lock file for origin in dir.
func lockPath(dir, origin string) string {
	sum := sha256.Sum256([]byte(origin))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".lock")
}

// lockDevice takes the lock for logging in to the device at origin, using a
// lock file in dir, and returns the function to release it again, which may
// be called more than once. lockDevice waits for the lock until ctx is done or
// maxWait has passed, returning ErrLoginInProgress in the latter case.
//
// The lock is an OS file lock, which the OS drops when the holding process
// ends in whatever way, so there are never stale locks. Lock files are never
// removed, as removing them would race with other processes locking them.
//
// If no lock can be used at all, such as without a usable dir, lockDevice
// continues without a lock, returning a release function doing nothing.
func lockDevice(ctx context.Context, dir, origin string, maxWait time.Duration) (func(), error) {
	nolock := func() {}
	if dir == "" {
		slog.Debug("no directory for device locks, continuing without lock",
			slog.String("origin", origin))
		return nolock, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		slog.Debug("cannot create device lock directory, continuing without lock",
			slog.String("origin", origin), slog.String("dir", dir), xslog.Error(err))
		return nolock, nil
	}
	lock := flock.New(lockPath(dir, origin))
	locked, err := lock.TryLock()
	if err == nil && !locked {
		// Another process is logging in to the same device right now.
		slog.Debug("waiting for another process logging in",
			slog.String("origin", origin), slog.String("path", lock.Path()))
		waitctx, cancel := context.WithTimeout(ctx, maxWait)
		defer cancel()
		locked, err = lock.TryLockContext(waitctx, lockRetryDelay)
	}
	switch {
	case locked:
		return sync.OnceFunc(func() { _ = lock.Unlock() }), nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return nil, fmt.Errorf("%s: %w", origin, ErrLoginInProgress)
	}
	slog.Debug("cannot lock device, continuing without lock",
		slog.String("origin", origin), slog.String("path", lock.Path()), xslog.Error(err))
	return nolock, nil
}
