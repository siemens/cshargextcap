// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

var _ = Describe("logging in to a device", func() {

	var (
		ied    *fakeIED
		client *http.Client
	)

	BeforeEach(func() {
		ied = newFakeIED()
		client = newClient()
	})

	DescribeTable("returns a valid access token, expiring in the PC's clock",
		func(ctx SpecContext, clockOffset time.Duration, noDate bool, lifetime time.Duration) {
			ied.set(func(ied *fakeIED) {
				ied.clockOffset = clockOffset
				ied.noDate = noDate
			})
			sess := Successful(login(ctx, client, ied.URL, testUser, testPassword, ""))
			Expect(ied.valid(sess.accessToken)).To(BeTrue())
			Expect(sess.expiresAt).To(BeTemporally("~", time.Now().Add(lifetime), 5*time.Second))
		},
		Entry("device clock ahead", 10*time.Minute, false, tokenLifetime),
		Entry("device clock behind", -10*time.Minute, false, tokenLifetime),
		Entry("without Date header, takes the device's expiry as is",
			10*time.Minute, true, tokenLifetime+10*time.Minute),
	)

	DescribeTable("reports the device's reasons for failed logins",
		func(ctx SpecContext, setup func(ied *fakeIED), password, code string, expected error, message string) {
			ied.set(setup)
			_, err := login(ctx, client, ied.URL, testUser, password, code)
			Expect(err).To(MatchError(expected))
			Expect(loginMessage(err)).To(Equal(message))
		},
		Entry("wrong password", func(*fakeIED) {}, "wrong", "",
			ErrInvalidCredentials, "Invalid credentials. Try again. Login retries left: 4"),
		Entry("locked out", func(ied *fakeIED) { ied.lockedOut = true }, testPassword, "",
			ErrLockedOut, "You have exceeded the maximum number of login attempts. Please try again in 15 minutes."),
		Entry("missing verification code", func(ied *fakeIED) { ied.code = "123456" }, testPassword, "",
			ErrVerificationCodeRequired, "Verification code is required."),
		Entry("wrong verification code", func(ied *fakeIED) { ied.code = "123456" }, testPassword, "000000",
			ErrInvalidVerificationCode, "Invalid verification code."),
	)

	It("reports other device errors, without a special meaning for logging in", func(ctx SpecContext) {
		ied.set(func(ied *fakeIED) { ied.unapproved = true })
		_, err := login(ctx, client, ied.URL, testUser, testPassword, "")
		Expect(Allright(errors.AsType[*LoginError](err)).Message()).To(
			Equal("User status is pending, contact admin for approval."))
		Expect(err).NotTo(SatisfyAny(
			MatchError(ErrVerificationCodeRequired), MatchError(ErrInvalidVerificationCode),
			MatchError(ErrInvalidCredentials), MatchError(ErrLockedOut)))
	})

	DescribeTable("rejects invalid login responses",
		func(ctx SpecContext, body string) {
			ied.set(func(ied *fakeIED) { ied.loginBody = body })
			Expect(login(ctx, client, ied.URL, testUser, testPassword, "")).Error().To(
				MatchError("invalid login response"))
		},
		Entry("not JSON", "<html>OK</html>"),
		Entry("without access token", `{"expiresAt":1795763136}`),
		Entry("without expiry", `{"accessToken":"58fc256a-5599-42e0-bbee-9d63030bf1ce"}`),
	)

	It("fails without any response from the device", func(ctx SpecContext) {
		_, err := login(ctx, client, unreachableURL(), testUser, testPassword, "")
		Expect(Allright(errors.AsType[*url.Error](err)).Op).To(Equal("Post"))
	})

	It("fails when the response breaks off", func(ctx SpecContext) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, `{"accessToken":`)
		}))
		DeferCleanup(srv.Close)
		Expect(login(ctx, client, srv.URL, testUser, testPassword, "")).Error().To(
			MatchError(io.ErrUnexpectedEOF))
	})

})
