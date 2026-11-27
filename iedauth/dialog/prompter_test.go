// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("login prompts", func() {

	const origin = "https://ied.example:443"

	var (
		asker *fakeAsker
		p     prompter
	)

	BeforeEach(func() {
		asker = &fakeAsker{}
		p = prompter{asker: asker}
	})

	When("asking for credentials", func() {

		It("asks for the prefilled username, then for the hidden password", func(ctx SpecContext) {
			asker.answers = []answer{{text: " alice "}, {text: " pass word "}}
			user, password, err := p.Credentials(ctx, iedauth.CredentialRequest{Origin: origin, User: "bob"})
			Expect(err).NotTo(HaveOccurred())
			Expect(user).To(Equal("alice"))
			Expect(password).To(Equal(" pass word "))
			Expect(asker.asked()).To(Equal([]question{
				{
					Text:    "The Industrial Edge device ied.example requires a login for capturing.\n\nUsername:",
					Initial: "bob",
				},
				{Text: "Password of alice on ied.example:", Hidden: true},
			}))
		})

		It("tells the device's message", func(ctx SpecContext) {
			asker.answers = []answer{{text: "alice"}, {text: "secret"}}
			Expect(p.Credentials(ctx, iedauth.CredentialRequest{
				Origin:  origin,
				Message: "Invalid credentials. Try again. Login retries left: 4",
			})).Error().NotTo(HaveOccurred())
			Expect(asker.asked()[0].Text).To(Equal(
				"The Industrial Edge device ied.example requires a login for capturing.\n\n" +
					"Invalid credentials. Try again. Login retries left: 4\n\nUsername:"))
		})

		It("asks again for blank answers", func(ctx SpecContext) {
			asker.answers = []answer{{text: " "}, {text: "alice"}, {text: ""}, {text: "secret"}}
			Expect(p.Credentials(ctx, iedauth.CredentialRequest{Origin: origin})).Error().NotTo(HaveOccurred())
			questions := asker.asked()
			Expect(questions).To(HaveLen(4))
			Expect(questions[1].Text).To(HavePrefix("Please enter a username.\n\nThe Industrial Edge device"))
			Expect(questions[3].Text).To(Equal("Please enter the password.\n\nPassword of alice on ied.example:"))
		})

		It("stops when the user cancels the username", func(ctx SpecContext) {
			Expect(p.Credentials(ctx, iedauth.CredentialRequest{Origin: origin})).Error().To(
				MatchError(iedauth.ErrCancelled))
			Expect(asker.asked()).To(HaveLen(1))
		})

		It("stops when the user cancels the password", func(ctx SpecContext) {
			asker.answers = []answer{{text: "alice"}}
			Expect(p.Credentials(ctx, iedauth.CredentialRequest{Origin: origin})).Error().To(
				MatchError(iedauth.ErrCancelled))
			Expect(asker.asked()).To(HaveLen(2))
		})

	})

	When("asking for a verification code", func() {

		It("asks for the hidden code, telling the device's message", func(ctx SpecContext) {
			asker.answers = []answer{{text: " 123456 "}}
			Expect(p.VerificationCode(ctx, iedauth.CodeRequest{
				Origin:  "https://ied.example:8443",
				User:    "alice",
				Message: "Invalid verification code.",
			})).To(Equal("123456"))
			Expect(asker.asked()).To(Equal([]question{{
				Text:   "Invalid verification code.\n\nVerification code of alice for ied.example:8443:",
				Hidden: true,
			}}))
		})

		It("stops when the user cancels", func(ctx SpecContext) {
			Expect(p.VerificationCode(ctx, iedauth.CodeRequest{Origin: origin})).Error().To(
				MatchError(iedauth.ErrCancelled))
		})

	})

	DescribeTable("shows device hosts without default ports",
		func(origin, expected string) {
			Expect(displayHost(origin)).To(Equal(expected))
		},
		Entry("https", "https://ied.example:443", "ied.example"),
		Entry("http", "http://ied.example:80", "ied.example"),
		Entry("other port", "https://ied.example:8443", "ied.example:8443"),
		Entry("IPv6", "https://[fe80::1]:443", "fe80::1"),
		Entry("no URL", "ied.example", "ied.example"),
	)

	It("fails without login dialogs, telling why", func(ctx SpecContext) {
		u := unavailable{reason: "install zenity"}
		Expect(u.Credentials(ctx, iedauth.CredentialRequest{Origin: origin})).Error().To(
			And(MatchError(ErrNoDialog), MatchError(ContainSubstring("install zenity"))))
		Expect(u.VerificationCode(ctx, iedauth.CodeRequest{Origin: origin})).Error().To(
			MatchError(ErrNoDialog))
	})

})
