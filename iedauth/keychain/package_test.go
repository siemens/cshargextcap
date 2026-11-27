// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package keychain

import (
	"context"
	"crypto/rand"
	"strings"
	"testing"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestKeychain(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "cshargextcap/iedauth/keychain package")
}

// testKey returns a new key unique to the current spec, deleting its secret
// from store at the end of the spec. On macOS and Windows, the specs use the
// user's real keychain, so they must not touch other entries, nor leave any
// behind.
func testKey(store iedauth.Store) string {
	key := "https://keychain-test-" + strings.ToLower(rand.Text()) + ".example:443"
	DeferCleanup(func(ctx context.Context) { _ = store.Delete(ctx, key) })
	return key
}
