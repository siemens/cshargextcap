// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/siemens/csharg/v2"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
	. "github.com/thediveo/success"
)

var _ = Describe("authenticator", func() {

	var (
		ied        *fakeIED
		store      *fakeStore
		prompter   *fakePrompter
		a          *Authenticator
		ops        *opRecorder
		serviceURL string
		origin     string
	)

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
		ied = newFakeIED()
		store = newFakeStore()
		prompter = &fakePrompter{}
		a = newAuthenticator(store, prompter)
		ops = newOpRecorder(ied)
		serviceURL = ied.URL + "/edgeshark"
		origin = Successful(Origin(serviceURL))
	})

	// storeToken stores a login for the fake device with a new access token,
	// expiring in the PC's clock after lifetime.
	storeToken := func(lifetime time.Duration) string {
		token := ied.issueToken()
		store.put(origin, storedLogin{User: testUser, AccessToken: token, ExpiresAt: time.Now().Add(lifetime)})
		return token
	}

	When("the host doesn't require a login", func() {

		It("runs the request without cookie and stores nothing", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.open = true })
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(ops.calls()).To(Equal([]string{""}))
			Expect(store.Get(ctx, origin)).Error().To(MatchError(ErrNotFound))
			Expect(ied.probeCount()).To(BeZero())
		})

		It("fails other hosts' 401s without asking", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.notIED = true })
			err := a.Do(ctx, serviceURL, ops.op)
			Expect(err).To(MatchError(ErrNotIED))
			Expect(Allright(errors.AsType[*csharg.StatusError](err)).StatusCode).To(Equal(http.StatusUnauthorized))
			Expect(prompter.credentialRequests()).To(BeEmpty())
		})

		It("fails 401s asking for other authentication schemes", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.challenge = `Basic realm="docker host"` })
			err := a.Do(ctx, serviceURL, ops.op)
			Expect(Allright(errors.AsType[*UnsupportedAuthError](err)).Scheme).To(Equal("Basic"))
			Expect(prompter.credentialRequests()).To(BeEmpty())
		})

	})

	When("the device requires a login", func() {

		It("asks for credentials, logs in, and runs the request once more", func(ctx SpecContext) {
			prompter.answers = []credentials{{testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			storedrec := store.login(origin)
			Expect(ops.calls()).To(Equal([]string{"", storedrec.AccessToken}))
			Expect(prompter.credentialRequests()).To(Equal([]CredentialRequest{{Origin: origin}}))
			Expect(storedrec.User).To(Equal(testUser))
			Expect(storedrec.Password).To(BeEmpty())
			Expect(storedrec.ExpiresAt).To(BeTemporally("~", time.Now().Add(tokenLifetime), 5*time.Second))
		})

		It("remembers the password only when told so", func(ctx SpecContext) {
			a.RememberPassword = true
			prompter.answers = []credentials{{testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(store.login(origin).Password).To(Equal(testPassword))
		})

		It("passes its context on to the store", func(ctx SpecContext) {
			prompter.answers = []credentials{{testUser, testPassword}}
			Expect(a.Do(context.WithValue(ctx, markerKey{}, "do"), serviceURL, ops.op)).To(Succeed())
			Expect(store.seenMarkers()).To(And(Not(BeEmpty()), HaveEach("do")))
		})

		It("asks again with the device's message after wrong credentials", func(ctx SpecContext) {
			prompter.answers = []credentials{{testUser, "wrong"}, {testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(prompter.credentialRequests()).To(Equal([]CredentialRequest{
				{Origin: origin},
				{Origin: origin, User: testUser, Message: "Invalid credentials. Try again. Login retries left: 4"},
			}))
		})

		It("asks for the verification code until it's right", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.code = "123456" })
			prompter.answers = []credentials{{testUser, testPassword}}
			prompter.codes = []string{"000000", "123456"}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(prompter.codeRequests()).To(Equal([]CodeRequest{
				{Origin: origin, User: testUser},
				{Origin: origin, User: testUser, Message: "Invalid verification code."},
			}))
		})

		It("stops when the device blocks logins", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.lockedOut = true })
			prompter.answers = []credentials{{testUser, testPassword}, {testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(MatchError(ErrLockedOut))
			Expect(prompter.credentialRequests()).To(HaveLen(1))
			Expect(ops.calls()).To(Equal([]string{""}))
		})

		It("stops when the user cancels", func(ctx SpecContext) {
			Expect(a.Do(ctx, serviceURL, ops.op)).To(And(MatchError(ErrCannotLogIn), MatchError(ErrCancelled)))
			Expect(ops.calls()).To(Equal([]string{""}))
		})

		It("stops when the user cancels the verification code", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.code = "123456" })
			prompter.answers = []credentials{{testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(MatchError(ErrCancelled))
			Expect(prompter.codeRequests()).To(HaveLen(1))
			Expect(ops.calls()).To(Equal([]string{""}))
		})

	})

	When("there is a stored login", func() {

		It("uses the stored token without asking or probing", func(ctx SpecContext) {
			token := storeToken(renewMargin + time.Minute)
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(ops.calls()).To(Equal([]string{token}))
			Expect(prompter.credentialRequests()).To(BeEmpty())
			Expect(ied.probeCount()).To(BeZero())
		})

		It("logs in again shortly before the stored token expires", func(ctx SpecContext) {
			token := storeToken(renewMargin - time.Minute)
			prompter.answers = []credentials{{testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			newToken := store.login(origin).AccessToken
			Expect(newToken).NotTo(Equal(token))
			Expect(ops.calls()).To(Equal([]string{newToken}))
			Expect(prompter.credentialRequests()).To(Equal([]CredentialRequest{{Origin: origin, User: testUser}}))
		})

		It("logs in again when the device rejects the stored token", func(ctx SpecContext) {
			store.put(origin, storedLogin{User: testUser, AccessToken: "unknown", ExpiresAt: time.Now().Add(time.Hour)})
			prompter.answers = []credentials{{testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(ops.calls()).To(Equal([]string{"unknown", store.login(origin).AccessToken}))
			Expect(ied.probeCount()).To(BeZero())
		})

		It("logs in silently with a stored password", func(ctx SpecContext) {
			a.RememberPassword = true
			store.put(origin, storedLogin{User: testUser, Password: testPassword})
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(ops.calls()).To(Equal([]string{store.login(origin).AccessToken}))
			Expect(prompter.credentialRequests()).To(BeEmpty())
		})

		It("deletes a rejected stored password and asks with the device's message", func(ctx SpecContext) {
			store.put(origin, storedLogin{User: testUser, Password: "outdated"})
			prompter.answers = []credentials{{testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(prompter.credentialRequests()).To(Equal([]CredentialRequest{
				{Origin: origin, User: testUser, Message: "Invalid credentials. Try again. Login retries left: 4"},
			}))
			Expect(store.login(origin).Password).To(BeEmpty())
			Expect(ied.loginCount()).To(Equal(2))
		})

		It("asks only for the verification code when the stored password is right", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.code = "123456" })
			store.put(origin, storedLogin{User: testUser, Password: testPassword})
			prompter.codes = []string{"123456"}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(prompter.credentialRequests()).To(BeEmpty())
			Expect(prompter.codeRequests()).To(HaveLen(1))
		})

		It("doesn't ask when the device blocks logins", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.lockedOut = true })
			store.put(origin, storedLogin{User: testUser, Password: testPassword})
			Expect(a.Do(ctx, serviceURL, ops.op)).To(MatchError(ErrLockedOut))
			Expect(prompter.credentialRequests()).To(BeEmpty())
			Expect(ied.loginCount()).To(Equal(1))
		})

		It("fails without asking when the stored token gets another scheme's 401", func(ctx SpecContext) {
			store.put(origin, storedLogin{User: testUser, AccessToken: "unknown", ExpiresAt: time.Now().Add(time.Hour)})
			ied.set(func(ied *fakeIED) { ied.challenge = `Basic realm="docker host"` })
			err := a.Do(ctx, serviceURL, ops.op)
			Expect(Allright(errors.AsType[*UnsupportedAuthError](err)).Scheme).To(Equal("Basic"))
			Expect(ops.calls()).To(Equal([]string{"unknown"}))
			Expect(prompter.credentialRequests()).To(BeEmpty())
		})

		It("reports other errors for the stored token as is and keeps the token", func(ctx SpecContext) {
			token := storeToken(time.Hour)
			ied.set(func(ied *fakeIED) { ied.status = http.StatusNotFound })
			err := a.Do(ctx, serviceURL, ops.op)
			Expect(Allright(errors.AsType[*csharg.StatusError](err)).StatusCode).To(Equal(http.StatusNotFound))
			Expect(err).NotTo(MatchError(ErrCannotLogIn))
			Expect(ops.calls()).To(Equal([]string{token}))
			Expect(prompter.credentialRequests()).To(BeEmpty())
			Expect(store.login(origin).AccessToken).To(Equal(token))
		})

	})

	When("the store fails", func() {

		BeforeEach(func() {
			prompter.answers = []credentials{{testUser, testPassword}}
		})

		It("treats an unreadable stored login like none", func(ctx SpecContext) {
			storeToken(time.Hour)
			store.failWith(errors.New("keychain locked"), nil)
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			calls := ops.calls()
			Expect(calls).To(HaveLen(2))
			Expect(calls[0]).To(BeEmpty())
			Expect(ied.valid(calls[1])).To(BeTrue())
			Expect(ied.probeCount()).To(Equal(1))
		})

		It("ignores an invalid stored login", func(ctx SpecContext) {
			Expect(store.Set(ctx, origin, []byte("{"))).To(Succeed())
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(ops.calls()).To(Equal([]string{"", store.login(origin).AccessToken}))
			Expect(ied.probeCount()).To(Equal(1))
		})

		It("still logs in when it can't store the login", func(ctx SpecContext) {
			store.failWith(nil, errors.New("blob too large"))
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			calls := ops.calls()
			Expect(calls).To(HaveLen(2))
			Expect(ied.valid(calls[1])).To(BeTrue())
			Expect(store.Get(ctx, origin)).Error().To(MatchError(ErrNotFound))
		})

	})

	When("the device answers the stored token with 500", func() {

		It("logs in again if the device then answers without cookie with its 401", func(ctx SpecContext) {
			token := storeToken(time.Hour)
			ied.expire(token)
			prompter.answers = []credentials{{testUser, testPassword}}
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(ops.calls()).To(Equal([]string{token, "", store.login(origin).AccessToken}))
			Expect(prompter.credentialRequests()).To(HaveLen(1))
		})

		It("reports genuine server errors without asking and keeps the token", func(ctx SpecContext) {
			token := storeToken(time.Hour)
			ied.set(func(ied *fakeIED) { ied.status = http.StatusInternalServerError })
			err := a.Do(ctx, serviceURL, ops.op)
			Expect(Allright(errors.AsType[*csharg.StatusError](err)).StatusCode).To(
				Equal(http.StatusInternalServerError))
			Expect(ops.calls()).To(Equal([]string{token, ""}))
			Expect(prompter.credentialRequests()).To(BeEmpty())
			Expect(store.login(origin).AccessToken).To(Equal(token))
		})

		It("succeeds if the request without cookie succeeds", func(ctx SpecContext) {
			token := storeToken(time.Hour)
			ied.expire(token)
			ied.set(func(ied *fakeIED) { ied.open = true })
			Expect(a.Do(ctx, serviceURL, ops.op)).To(Succeed())
			Expect(ops.calls()).To(Equal([]string{token, ""}))
			Expect(store.login(origin).AccessToken).To(Equal(token))
		})

		It("reports a 500 without stored token as is", func(ctx SpecContext) {
			ied.set(func(ied *fakeIED) { ied.status = http.StatusInternalServerError })
			Expect(a.Do(ctx, serviceURL, ops.op)).To(MatchError(ContainSubstring("500")))
			Expect(ops.calls()).To(Equal([]string{""}))
		})

	})

	When("several processes log in to the same device", func() {

		It("logs in only once", func(ctx SpecContext) {
			other := &Authenticator{
				Store: store, Prompter: prompter, Client: a.Client, LockDir: a.LockDir, LockWait: a.LockWait,
			}
			otherOps := newOpRecorder(ied)
			prompter.answers = []credentials{{testUser, testPassword}}
			release := prompter.hold()
			DeferCleanup(release)

			errs := make(chan error, 2)
			go func() { errs <- a.Do(ctx, serviceURL, ops.op) }()
			go func() { errs <- other.Do(ctx, serviceURL, otherOps.op) }()
			Eventually(prompter.credentialRequests).Should(HaveLen(1))
			Eventually(ied.probeCount).Should(Equal(2))
			release()

			Eventually(errs).Should(Receive(BeNil()))
			Eventually(errs).Should(Receive(BeNil()))
			token := store.login(origin).AccessToken
			Expect(ops.calls()).To(Equal([]string{"", token}))
			Expect(otherOps.calls()).To(Equal([]string{"", token}))
			Expect(prompter.credentialRequests()).To(HaveLen(1))
			Expect(ied.loginCount()).To(Equal(1))
		})

		It("gives up waiting for another process's login", func(ctx SpecContext) {
			release := Successful(lockDevice(ctx, a.LockDir, origin, time.Second))
			defer release()
			a.LockWait = 300 * time.Millisecond
			Expect(a.Do(ctx, serviceURL, ops.op)).To(And(MatchError(ErrCannotLogIn), MatchError(ErrLoginInProgress)))
			Expect(prompter.credentialRequests()).To(BeEmpty())
		})

	})

})
