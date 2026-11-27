// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

//go:build linux || darwin || windows

package keychain

import (
	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
)

var _ = Describe("keychain", func() {

	var store iedauth.Store

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
		store = newTestStore()
	})

	It("doesn't find missing secrets", func(ctx SpecContext) {
		Expect(store.Get(ctx, testKey(store))).Error().To(MatchError(iedauth.ErrNotFound))
	})

	It("stores, replaces, and deletes secrets", func(ctx SpecContext) {
		key := testKey(store)
		Expect(store.Set(ctx, key, []byte("old"))).To(Succeed())
		Expect(store.Get(ctx, key)).To(Equal([]byte("old")))
		Expect(store.Set(ctx, key, []byte(`{"user":"alice","accessToken":"new"}`))).To(Succeed())
		Expect(store.Get(ctx, key)).To(Equal([]byte(`{"user":"alice","accessToken":"new"}`)))
		Expect(store.Delete(ctx, key)).To(Succeed())
		Expect(store.Get(ctx, key)).Error().To(MatchError(iedauth.ErrNotFound))
		Expect(store.Delete(ctx, key)).To(Succeed(), "deleting a missing secret")
	})

	It("keeps secrets per key", func(ctx SpecContext) {
		key1, key2 := testKey(store), testKey(store)
		Expect(store.Set(ctx, key1, []byte("one"))).To(Succeed())
		Expect(store.Set(ctx, key2, []byte("two"))).To(Succeed())
		Expect(store.Delete(ctx, key1)).To(Succeed())
		Expect(store.Get(ctx, key1)).Error().To(MatchError(iedauth.ErrNotFound))
		Expect(store.Get(ctx, key2)).To(Equal([]byte("two")))
	})

})
