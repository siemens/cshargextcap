// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package cshargextcap

import (
	"context"
	"log/slog"
	"os"
	"syscall"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
)

var _ = Describe("signal context", func() {

	var (
		sigs     chan<- os.Signal
		notified []os.Signal
		stopped  chan<- os.Signal
		exits    chan int
		ctx      context.Context
		stop     func()
	)

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
		DeferCleanup(slog.SetDefault, slog.Default())
		slog.SetDefault(slog.New(slog.DiscardHandler))

		sigs, notified, stopped = nil, nil, nil
		exits = make(chan int, 1)
		ctx, stop = notifyContext(context.Background(),
			func(c chan<- os.Signal, sig ...os.Signal) { sigs, notified = c, sig },
			func(c chan<- os.Signal) { stopped = c },
			func(code int) { exits <- code })
		DeferCleanup(func() { stop() })
	})

	It("registers for SIGINT and SIGTERM", func() {
		Expect(sigs).NotTo(BeNil())
		Expect(notified).To(ConsistOf(syscall.SIGINT, syscall.SIGTERM))
		Expect(ctx.Err()).NotTo(HaveOccurred())
	})

	It("cancels its context upon the first signal, without aborting", func() {
		sigs <- syscall.SIGINT
		Eventually(ctx.Done()).Should(BeClosed())
		Consistently(exits, "100ms").ShouldNot(Receive())
	})

	It("aborts upon a second signal", func() {
		sigs <- syscall.SIGINT
		sigs <- syscall.SIGTERM
		Eventually(exits).Should(Receive(Equal(1)))
	})

	It("deregisters from the signals and cancels its context when stopped", func() {
		stop()
		Expect(stopped).To(Equal(sigs))
		Expect(ctx.Done()).To(BeClosed())
		stopped = nil
		stop()
		Expect(stopped).To(BeNil())
	})

})
