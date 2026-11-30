// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"path/filepath"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("choosing the login dialog on Linux", func() {

	DescribeTable("prefers zenity and its look-alikes",
		func(programs ...string) {
			newFakePrograms(programs...)
			Expect(New()).To(Equal(prompter{asker: zenityAsker{}}))
		},
		Entry("zenity", "zenity"),
		Entry("qarma", "qarma"),
		Entry("matedialog", "matedialog"),
		Entry("zenity and kdialog", "zenity", "kdialog"),
	)

	It("falls back to kdialog", func() {
		kdialog := newFakePrograms("kdialog")
		Expect(New()).To(Equal(prompter{asker: kdialogAsker{path: filepath.Join(kdialog.dir, "kdialog")}}))
	})

	It("tells what to install without any dialog program", func(ctx SpecContext) {
		newFakePrograms()
		Expect(New().Credentials(ctx, iedauth.CredentialRequest{Origin: "https://ied.example:443"})).Error().To(
			And(MatchError(ErrNoDialog), MatchError(ContainSubstring("install zenity, or kdialog"))))
	})

})
