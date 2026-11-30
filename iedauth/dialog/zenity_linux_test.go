// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"context"
	"time"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
)

var _ = Describe("zenity dialogs", func() {

	var zenity *fakeProgram

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
		zenity = newFakePrograms("zenity")
	})

	It("asks using an entry dialog, prefilled with the initial answer", func(ctx SpecContext) {
		zenity.answer("0 alice")
		Expect(zenityAsker{}.ask(ctx, question{Text: "Username:", Initial: "bob"})).To(Equal("alice"))
		calls := zenity.calls()
		Expect(calls).To(HaveLen(1))
		Expect(calls[0][0]).To(Equal("zenity"))
		Expect(flagValue(calls[0], "--entry")).To(Equal("--text"))
		Expect(flagValue(calls[0], "--text")).To(Equal("Username:"))
		Expect(flagValue(calls[0], "--title")).To(Equal(title))
		Expect(flagValue(calls[0], "--entry-text")).To(Equal("bob"))
		Expect(calls[0]).NotTo(ContainElement("--hide-text"))
	})

	It("hides answers", func(ctx SpecContext) {
		zenity.answer("0 pass word ")
		Expect(zenityAsker{}.ask(ctx, question{Text: "Password:", Hidden: true})).To(Equal("pass word "))
		Expect(zenity.calls()[0]).To(ContainElement("--hide-text"))
		Expect(zenity.calls()[0]).NotTo(ContainElement("--entry-text"))
	})

	It("reports cancelling", func(ctx SpecContext) {
		zenity.answer("1 ")
		Expect(zenityAsker{}.ask(ctx, question{Text: "Username:"})).Error().To(MatchError(iedauth.ErrCancelled))
	})

	It("reports failing", func(ctx SpecContext) {
		zenity.answer("5 ")
		Expect(zenityAsker{}.ask(ctx, question{Text: "Username:"})).Error().To(And(
			HaveOccurred(), Not(MatchError(iedauth.ErrCancelled))))
	})

	It("closes the dialog when the context gets done", func(ctx SpecContext) {
		zenity.answer("hang")
		askctx, cancel := context.WithCancel(ctx)
		defer time.AfterFunc(300*time.Millisecond, cancel).Stop()
		Expect(zenityAsker{}.ask(askctx, question{Text: "Username:"})).Error().To(MatchError(context.Canceled))
	}, SpecTimeout(10*time.Second))

})
