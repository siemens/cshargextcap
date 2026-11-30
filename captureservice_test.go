// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package cshargextcap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"time"

	"github.com/siemens/csharg/v2"
	"github.com/spf13/cobra"

	"github.com/siemens/cshargextcap/cli/insecure"
	"github.com/siemens/cshargextcap/cli/rememberpw"
	"github.com/siemens/cshargextcap/cli/timeout"
	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
	. "github.com/thediveo/success"
)

var _ = Describe("capture services", func() {

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
	})

	It("rejects invalid service URLs", func() {
		Expect(NewCaptureService(newTestCmd(), "http://host/?foo=bar", newTestCaptureService(nil).auth)).Error().To(HaveOccurred())
	})

	It("uses a new client for each request", func(ctx SpecContext) {
		svc := newTestCaptureService(nil)
		var clients []csharg.SharkTank
		svc.newSharkTank = func(http.Header) (csharg.SharkTank, error) {
			st := &fakeSharkTank{}
			clients = append(clients, st)
			return st, nil
		}
		for range 2 {
			Expect(svc.Do(ctx, func(csharg.SharkTank) error { return nil })).To(Succeed())
		}
		Expect(clients).To(HaveLen(2))
		Expect(clients[0]).NotTo(BeIdenticalTo(clients[1]))
		Expect(svc.Do(ctx, func(csharg.SharkTank) error { return errors.New("D'OH!") })).To(MatchError("D'OH!"))
	})

	When("discovering targets", func() {

		It("returns the targets", func(ctx SpecContext) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, `{"containers":[{"name":"foo","type":"docker"}]}`)
			}))
			DeferCleanup(srv.Close)
			svc := Successful(NewCaptureService(newTestCmd(), srv.URL, newTestCaptureService(nil).auth))
			Expect(svc.Targets(ctx)).To(ConsistOf(HaveField("Name", "foo")))
		})

		It("gives up when cancelled", func(ctx SpecContext) {
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				<-release
			}))
			DeferCleanup(srv.Close)
			DeferCleanup(func() { close(release) })
			svc := Successful(NewCaptureService(newTestCmd(), srv.URL, newTestCaptureService(nil).auth))
			discoverctx, cancel := context.WithCancel(ctx)
			defer time.AfterFunc(300*time.Millisecond, cancel).Stop()
			Expect(svc.Targets(discoverctx)).Error().To(MatchError(context.Canceled))
		})

	})

	DescribeTable("tells when a login is missing",
		func(err error, expected bool) {
			Expect(Unauthorized(err)).To(Equal(expected))
		},
		Entry("failed login", fmt.Errorf("%w to https://ied.example:443: %w",
			iedauth.ErrCannotLogIn, iedauth.ErrCancelled), true),
		Entry("401", fmt.Errorf("discovery failed: %w",
			&csharg.StatusError{StatusCode: http.StatusUnauthorized}), true),
		Entry("other status", fmt.Errorf("discovery failed: %w",
			&csharg.StatusError{StatusCode: http.StatusNotFound}), false),
		Entry("no response", &url.Error{Op: "Get", URL: "http://host", Err: errors.New("refused")}, false),
		Entry("no error", nil, false),
	)

	It("returns an authenticator following the CLI flags", func() {
		cmd := &cobra.Command{}
		insecure.SetupCLI(cmd)
		timeout.SetupCLI(cmd)
		rememberpw.SetupCLI(cmd)
		Expect(cmd.ParseFlags([]string{"--insecure", "--timeout=7", "--remember-ied-password"})).To(Succeed())

		auth := NewAuthenticator(cmd)
		Expect(auth.RememberPassword).To(BeTrue())
		Expect(auth.Client.Timeout).To(Equal(7 * time.Second))
		Expect(auth.Client.Transport).To(HaveField("TLSClientConfig", HaveField("InsecureSkipVerify", BeTrue())))
		Expect(auth.Prompter).NotTo(BeNil())
		Expect(auth.LockDir).To(Equal(iedauth.DefaultLockDir()))
		Expect(auth.LockWait).To(Equal(iedauth.DefaultLockWait))
	})

	It("keeps logins in memory when the keychain is unavailable", func(ctx SpecContext) {
		if runtime.GOOS != "linux" {
			Skip("needs a Linux keychain to make unavailable")
		}
		// Without a session bus there's no Secret Service, and the user's real
		// keychain stays untouched.
		GinkgoT().Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/bus")
		cmd := &cobra.Command{}
		insecure.SetupCLI(cmd)
		timeout.SetupCLI(cmd)
		rememberpw.SetupCLI(cmd)
		Expect(cmd.ParseFlags(nil)).To(Succeed())
		auth := NewAuthenticator(cmd)

		const origin = "https://ied.example:443"
		Expect(auth.Store.Set(ctx, origin, []byte("login"))).To(
			MatchError(ContainSubstring("cannot connect to D-Bus session bus")))
		Expect(auth.Store.Get(ctx, origin)).To(Equal([]byte("login")))
	})

	It("verifies certificates by default", func() {
		cmd := &cobra.Command{}
		insecure.SetupCLI(cmd)
		rememberpw.SetupCLI(cmd)
		Expect(cmd.ParseFlags(nil)).To(Succeed())
		auth := NewAuthenticator(cmd)
		Expect(auth.RememberPassword).To(BeFalse())
		Expect(auth.Client.Transport).To(HaveField("TLSClientConfig", Or(
			BeNil(), HaveField("InsecureSkipVerify", BeFalse()))))
	})

})
