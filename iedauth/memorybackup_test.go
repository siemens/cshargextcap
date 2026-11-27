// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("memory backup store", func() {

	const key = "https://ied.example:443"

	It("keeps secrets in memory when the store has none", func() {
		m := MemoryBackup(NopStore{})
		Expect(m.Get(key)).Error().To(MatchError(ErrNotFound))
		Expect(m.Set(key, []byte("secret"))).To(Succeed())
		Expect(m.Get(key)).To(Equal([]byte("secret")))
		Expect(m.Delete(key)).To(Succeed())
		Expect(m.Get(key)).Error().To(MatchError(ErrNotFound))
	})

	It("keeps secrets in memory when the store fails", func() {
		store := newFakeStore()
		m := MemoryBackup(store)
		store.failWith(errors.New("keychain locked"), errors.New("blob too large"))
		Expect(m.Set(key, []byte("secret"))).To(MatchError("blob too large"))
		Expect(m.Get(key)).To(Equal([]byte("secret")))
		Expect(m.Get("https://other.example:443")).Error().To(MatchError("keychain locked"))
	})

	It("prefers the store's secrets", func() {
		store := newFakeStore()
		m := MemoryBackup(store)
		Expect(m.Set(key, []byte("old"))).To(Succeed())
		Expect(store.Set(key, []byte("new from another process"))).To(Succeed())
		Expect(m.Get(key)).To(Equal([]byte("new from another process")))
		Expect(m.Delete(key)).To(Succeed())
		Expect(store.Get(key)).Error().To(MatchError(ErrNotFound))
	})

})
