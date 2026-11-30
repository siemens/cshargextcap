// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package keychain

import (
	"context"
	"os/exec"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

var _ = Describe("macOS keychain", func() {

	It("stores secrets as labelled generic passwords", func(ctx SpecContext) {
		store := New()
		key := testKey(store)
		Expect(store.Set(ctx, key, []byte("secret"))).To(Succeed())
		// Without “-w” or “-g”, the security tool shows only the attributes,
		// so the keychain doesn't ask for allowing access. The security tool
		// shows the label as attribute 0x00000007 instead of “labl”.
		Expect(string(Successful(exec.CommandContext(ctx, "security", "find-generic-password",
			"-s", "github.com/siemens/cshargextcap", "-a", key).Output()))).To(
			ContainSubstring(`0x00000007 <blob>="Industrial Edge device login for ` + key + ` (github.com/siemens/cshargextcap)"`))
	})

	It("gives up when cancelled", func(ctx SpecContext) {
		cancelledctx, cancel := context.WithCancel(ctx)
		cancel()
		Expect(New().Get(cancelledctx, "https://ied.example:443")).Error().To(MatchError(context.Canceled))
	})

})

// newTestStore returns the user's login keychain; specs must use testKey for
// their keys.
func newTestStore() iedauth.Store { return New() }
