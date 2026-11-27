// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package fakeied

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

var _ = Describe("fake Industrial Edge device", func() {

	When("logging in", func() {

		It("issues access tokens", func() {
			dev, deviceURL := newTestDevice(WithTokenLifetime(time.Hour))
			resp := postLogin(deviceURL, `{"username":"Alice","password":"secret"}`)
			Expect(resp.StatusCode).To(Equal(http.StatusOK))
			Expect(resp.Header.Get("Date")).NotTo(BeEmpty())
			var answer loginResponse
			Expect(json.NewDecoder(resp.Body).Decode(&answer)).To(Succeed())
			Expect(answer.AccessToken).NotTo(BeEmpty())
			Expect(answer.RefreshToken).NotTo(BeEmpty())
			Expect(time.Unix(answer.ExpiresAt, 0)).To(BeTemporally("~", time.Now().Add(time.Hour), 5*time.Second))
			Expect(dev.Logins()).To(Equal(1))
		})

		DescribeTable("rejects failed logins with the device's error codes",
			func(body string, code string, opts ...Option) {
				dev, deviceURL := newTestDevice(opts...)
				resp := postLogin(deviceURL, body)
				Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
				Expect(resp.Header.Get("Content-Type")).To(HavePrefix("text/plain"))
				var answer loginErrors
				Expect(json.NewDecoder(resp.Body).Decode(&answer)).To(Succeed())
				Expect(answer.Errors).To(ConsistOf(And(
					HaveField("Code", code), HaveField("Message", Not(BeEmpty())))))
				Expect(dev.Logins()).To(BeZero())
			},
			Entry("wrong password", `{"username":"alice","password":"wrong"}`,
				"edge.login.invalidLoginCredentials"),
			Entry("wrong user", `{"username":"bob","password":"secret"}`,
				"edge.login.invalidLoginCredentials"),
			Entry("invalid request", `{`, "edge.login.invalidRequest"),
			Entry("missing verification code", `{"username":"alice","password":"secret"}`,
				"edge.login.missingVerificationCode", WithVerificationCode("123456")),
			Entry("wrong verification code", `{"username":"alice","password":"secret","verificationCode":"654321"}`,
				"edge.login.invalidVerificationCode", WithVerificationCode("123456")),
		)

		It("accepts the right verification code", func() {
			dev, deviceURL := newTestDevice(WithVerificationCode("123456"))
			resp := postLogin(deviceURL, `{"username":"alice","password":"secret","verificationCode":"123456"}`)
			Expect(resp.StatusCode).To(Equal(http.StatusOK))
			Expect(dev.Logins()).To(Equal(1))
		})

		It("only accepts POST requests", func() {
			_, deviceURL := newTestDevice()
			Expect(get(deviceURL+loginPath, "").StatusCode).To(Equal(http.StatusMethodNotAllowed))
		})

	})

	It("answers the OIDC providers API without login", func() {
		_, deviceURL := newTestDevice()
		resp := get(deviceURL+oidcProvidersPath, "")
		Expect(resp.StatusCode).To(Equal(http.StatusOK))
		Expect(string(Successful(io.ReadAll(resp.Body)))).To(Equal(`{"data":[]}`))
	})

	It("doesn't know other paths", func() {
		_, deviceURL := newTestDevice()
		Expect(get(deviceURL+"/foobar", "").StatusCode).To(Equal(http.StatusNotFound))
	})

	When("serving the app route", func() {

		It("requires a login", func() {
			_, deviceURL := newTestDevice()
			for _, token := range []string{"", "unknown"} {
				resp := get(deviceURL+"/edgeshark/discover/mobyshark", token)
				Expect(resp.StatusCode).To(Equal(http.StatusUnauthorized), "token %q", token)
				Expect(resp.Header.Get("Content-Type")).To(Equal("text/html"))
				Expect(resp.Header.Values("WWW-Authenticate")).To(BeEmpty())
			}
		})

		It("forwards requests without the app route to the capture service", func() {
			_, deviceURL := newTestDevice(WithRoute("/shark/"))
			resp := get(deviceURL+"/shark/discover/mobyshark?foo=bar", login(deviceURL))
			Expect(resp.StatusCode).To(Equal(http.StatusOK))
			Expect(string(Successful(io.ReadAll(resp.Body)))).To(Equal("upstream /discover/mobyshark?foo=bar"))
			Expect(string(Successful(io.ReadAll(get(deviceURL+"/shark", login(deviceURL)).Body)))).
				To(Equal("upstream /"))
		})

		It("answers tokens of ended login sessions with 500", func() {
			dev, deviceURL := newTestDevice()
			token := login(deviceURL)
			dev.EndSessions()
			Expect(get(deviceURL+"/edgeshark/discover/mobyshark", token).StatusCode).
				To(Equal(http.StatusInternalServerError))
		})

		It("ends login sessions after the session timeout", func() {
			_, deviceURL := newTestDevice(WithSessionTimeout(200 * time.Millisecond))
			token := login(deviceURL)
			Expect(get(deviceURL+"/edgeshark/", token).StatusCode).To(Equal(http.StatusOK))
			Eventually(func() int { return get(deviceURL+"/edgeshark/", token).StatusCode }).
				Within(2 * time.Second).ProbeEvery(50 * time.Millisecond).
				Should(Equal(http.StatusInternalServerError))
		})

		It("reports an unreachable capture service", func() {
			dev := New(Successful(url.Parse("http://127.0.0.1:1")), testUser, testPassword)
			srv := httptest.NewServer(dev)
			DeferCleanup(srv.Close)
			Expect(get(srv.URL+"/edgeshark/", login(srv.URL)).StatusCode).
				To(Equal(http.StatusBadGateway))
		})

	})

})
