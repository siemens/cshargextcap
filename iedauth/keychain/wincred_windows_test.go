// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package keychain

import (
	"github.com/danieljoos/wincred"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

var _ = Describe("Windows Credential Manager", func() {

	It("stores secrets as generic credentials local to this computer", func(ctx SpecContext) {
		store := New()
		key := testKey(store)
		Expect(store.Set(ctx, key, []byte("secret"))).To(Succeed())
		cred := Successful(wincred.GetGenericCredential("github.com/siemens/cshargextcap:" + key))
		Expect(cred.CredentialBlob).To(Equal([]byte("secret")))
		Expect(cred.Persist).To(Equal(wincred.PersistLocalMachine))
	})

	It("fails for secrets exceeding the size limit", func(ctx SpecContext) {
		store := New()
		key := testKey(store)
		Expect(store.Set(ctx, key, make([]byte, 2560))).To(Succeed())
		Expect(store.Set(ctx, key, make([]byte, 2561))).NotTo(Succeed())
	})

})

// newTestStore returns the user's Credential Manager; specs must use testKey
// for their keys.
func newTestStore() iedauth.Store { return New() }
