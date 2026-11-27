// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"context"
	"path/filepath"
	"time"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
)

var _ = Describe("kdialog dialogs", func() {

	var (
		kdialog *fakeProgram
		k       kdialogAsker
	)

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
		kdialog = newFakePrograms("kdialog")
		k = kdialogAsker{path: filepath.Join(kdialog.dir, "kdialog")}
	})

	It("asks using an input box, prefilled with the initial answer", func(ctx SpecContext) {
		kdialog.answer("0 alice")
		Expect(k.ask(ctx, question{Text: "Username:", Initial: "bob"})).To(Equal("alice"))
		Expect(kdialog.calls()).To(Equal([][]string{
			{"kdialog", "--title", title, "--inputbox", "Username:", "bob"},
		}))
	})

	It("hides answers in a password box", func(ctx SpecContext) {
		kdialog.answer("0  pass word ")
		Expect(k.ask(ctx, question{Text: "Password:", Initial: "ignored", Hidden: true})).To(Equal(" pass word "))
		Expect(kdialog.calls()).To(Equal([][]string{
			{"kdialog", "--title", title, "--password", "Password:"},
		}))
	})

	It("reports cancelling", func(ctx SpecContext) {
		kdialog.answer("1 ")
		Expect(k.ask(ctx, question{Text: "Username:"})).Error().To(MatchError(iedauth.ErrCancelled))
	})

	It("reports failing", func(ctx SpecContext) {
		kdialog.answer("2 ")
		Expect(k.ask(ctx, question{Text: "Username:"})).Error().To(MatchError(ContainSubstring("kdialog failed")))
	})

	It("closes the dialog when the context gets done", func(ctx SpecContext) {
		kdialog.answer("hang")
		askctx, cancel := context.WithCancel(ctx)
		defer time.AfterFunc(300*time.Millisecond, cancel).Stop()
		Expect(k.ask(askctx, question{Text: "Username:"})).Error().To(MatchError(context.Canceled))
	}, SpecTimeout(10*time.Second))

})
