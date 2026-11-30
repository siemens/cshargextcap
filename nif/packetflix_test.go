// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package nif

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"

	"github.com/siemens/cshargextcap/cli/target"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
)

var _ = Describe("packetflix extcap nif", func() {

	var pf *PacketflixNif

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
		DeferCleanup(slog.SetDefault, slog.Default())
		slog.SetDefault(slog.New(slog.DiscardHandler))
		pf = &PacketflixNif{}
	})

	DescribeTable("converts packetflix: URLs into host URLs",
		func(pfurl, expected string, expectedOpts url.Values) {
			u, opts, err := hostURL(pfurl)
			Expect(err).NotTo(HaveOccurred())
			Expect(u.String()).To(Equal(expected))
			Expect(opts).To(Equal(expectedOpts))
		},
		Entry("ws", "packetflix:ws://host:5001/capture?container=foo&nif=eth0",
			"http://host:5001/", url.Values{"container": {"foo"}, "nif": {"eth0"}}),
		Entry("wss with service path", "packetflix:wss://host/svc/capture#frag",
			"https://host/svc", url.Values{}),
		Entry("schemeless", "packetflix://host:5001/capture?chaste",
			"https://host:5001/", url.Values{"chaste": {""}}),
	)

	It("rejects an invalid packetflix: URL", func() {
		_, _, err := hostURL("packetflix:ws://[::1")
		Expect(err).To(HaveOccurred())
	})

	It("dumps its configuration", func() {
		var buff bytes.Buffer
		Expect(pf.Configure(newTestCmd(), &buff)).To(BeZero())
		Expect(buff.String()).To(And(
			ContainSubstring("{call=--url}"),
			ContainSubstring("{call=--insecure}"),
			ContainSubstring("{call=--proxyoff}"),
			MatchRegexp(`\{call=--timeout\}.*\{default=30\}`),
			ContainSubstring("{group=Advanced}"),
			Not(ContainSubstring("{call=--container}"))))
	})

	It("doesn't reload any options", func() {
		var buff bytes.Buffer
		pf.ReloadOption(newTestCmd("--extcap-reload-option=container"), &buff)
		Expect(buff.Len()).To(BeZero())
	})

	It("fails capturing from an invalid URL", func() {
		Expect(pf.Capture(newTestCmd("--url=packetflix:ws://[::1"))).NotTo(BeZero())
	})

	It("fails capturing without container information, but picks up capture parameters", func() {
		cmd := newTestCmd("--url=packetflix:ws://127.0.0.1:1/capture?nif=eth0&filter=tcp&chaste")
		Expect(pf.Capture(cmd)).NotTo(BeZero())
		Expect(target.Nifs(cmd)).To(Equal("eth0"))
		Expect(target.CaptureFilter(cmd)).To(Equal("tcp"))
		Expect(target.NoPromiscuous(cmd)).To(BeTrue())
	})

	It("stops at a login-protected reverse proxy that isn't an Industrial Edge device", func() {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("<html>please log in</html>"))
		}))
		DeferCleanup(srv.Close)

		var logs bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		Expect(pf.Capture(newTestCmd("--url="+packetflixURL(srv.URL), "--fifo="+newFifoFile()))).NotTo(BeZero())
		Expect(logs.String()).To(And(
			MatchRegexp(`level=ERROR msg="cannot discover targets" err=".*401 Unauthorized: `+
				`host requires authentication \(not an Industrial Edge device\)`),
			Not(ContainSubstring("cannot start capture"))))
	})

	It("logs in once for discovering targets and capturing", func() {
		ied := newFakeIED()
		p := &fakePrompter{}
		Expect(capturePacketflix(newTestCmd("--url="+packetflixURL(ied.URL), "--fifo="+newFifoFile()),
			authenticatorWith(p))).NotTo(BeZero(), "as the fake device never accepts capture connections")
		Expect(p.requests.Load()).To(Equal(int32(1)))
		Expect(ied.loginCount()).To(Equal(1))
		token := ied.issuedToken()
		Expect(ied.edgesharkRequests()).To(Equal([]edgesharkRequest{
			{Path: "/edgeshark/discover/mobyshark"},
			{Path: "/edgeshark/discover/mobyshark", Token: token},
			{Path: "/edgeshark/capture", Token: token},
		}))
	})

	It("doesn't capture when logging in fails", func() {
		ied := newFakeIED()
		var logs bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		Expect(capturePacketflix(newTestCmd("--url="+packetflixURL(ied.URL), "--fifo="+newFifoFile()),
			authenticatorWith(&fakePrompter{cancel: true}))).NotTo(BeZero())
		Expect(logs.String()).To(MatchRegexp(`level=ERROR msg="cannot discover targets" err="cannot log in to .*: login cancelled"`))
		Expect(ied.edgesharkRequests()).To(Equal([]edgesharkRequest{{Path: "/edgeshark/discover/mobyshark"}}))
	})

	It("opens Wireshark's fifo before contacting the capture service", func() {
		var requests atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			w.WriteHeader(http.StatusNotFound)
		}))
		DeferCleanup(srv.Close)

		Expect(pf.Capture(newTestCmd(
			"--url="+packetflixURL(srv.URL), "--fifo=/nowhere/to/be/found"))).NotTo(BeZero())
		Expect(requests.Load()).To(BeZero())
	})

	DescribeTable("doesn't try to capture without any response from the capture service",
		func(serviceURL func() string) {
			var logs bytes.Buffer
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			Expect(pf.Capture(newTestCmd(
				"--url="+packetflixURL(serviceURL()), "--fifo="+newFifoFile(), "--timeout=1"))).NotTo(BeZero())
			Expect(logs.String()).To(And(
				MatchRegexp(`level=ERROR msg="no response from capture service"`),
				Not(ContainSubstring("cannot start capture"))))
		},
		Entry("when refusing connections", func() string {
			srv := httptest.NewServer(http.NotFoundHandler())
			srv.Close()
			return srv.URL
		}),
		Entry("when not answering in time", func() string {
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				<-release
			}))
			DeferCleanup(srv.Close)
			DeferCleanup(func() { close(release) })
			return srv.URL
		}),
	)

})
