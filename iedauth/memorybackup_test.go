// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("memory backup store", func() {

	const key = "https://ied.example:443"

	It("keeps secrets in memory when the store has none", func(ctx SpecContext) {
		m := MemoryBackup(NopStore{})
		Expect(m.Get(ctx, key)).Error().To(MatchError(ErrNotFound))
		Expect(m.Set(ctx, key, []byte("secret"))).To(Succeed())
		Expect(m.Get(ctx, key)).To(Equal([]byte("secret")))
		Expect(m.Delete(ctx, key)).To(Succeed())
		Expect(m.Get(ctx, key)).Error().To(MatchError(ErrNotFound))
	})

	It("keeps secrets in memory when the store fails", func(ctx SpecContext) {
		store := newFakeStore()
		m := MemoryBackup(store)
		store.failWith(errors.New("keychain locked"), errors.New("blob too large"))
		Expect(m.Set(ctx, key, []byte("secret"))).To(MatchError("blob too large"))
		Expect(m.Get(ctx, key)).To(Equal([]byte("secret")))
		Expect(m.Get(ctx, "https://other.example:443")).Error().To(MatchError("keychain locked"))
	})

	It("prefers the store's secrets", func(ctx SpecContext) {
		store := newFakeStore()
		m := MemoryBackup(store)
		Expect(m.Set(ctx, key, []byte("old"))).To(Succeed())
		Expect(store.Set(ctx, key, []byte("new from another process"))).To(Succeed())
		Expect(m.Get(ctx, key)).To(Equal([]byte("new from another process")))
		Expect(m.Delete(ctx, key)).To(Succeed())
		Expect(store.Get(ctx, key)).Error().To(MatchError(ErrNotFound))
	})

	It("passes contexts on to the store", func(ctx SpecContext) {
		store := newFakeStore()
		m := MemoryBackup(store)
		ctx2 := context.WithValue(ctx, markerKey{}, "backup")
		Expect(m.Set(ctx2, key, []byte("secret"))).To(Succeed())
		Expect(m.Get(ctx2, key)).Error().NotTo(HaveOccurred())
		Expect(m.Delete(ctx2, key)).To(Succeed())
		Expect(store.seenMarkers()).To(Equal([]any{"backup", "backup", "backup"}))
	})

})
