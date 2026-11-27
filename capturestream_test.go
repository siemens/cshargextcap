// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package cshargextcap

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	"github.com/siemens/csharg/v2"
	"github.com/siemens/csharg/v2/api"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
)

// fakeSharkTank is a fake [csharg.SharkTank] capture service client that only
// implements [fakeSharkTank.Capture]. It has no constructor function; specs
// instead create it as a composite literal, setting either err to fail
// starting a capture, or stream to a capture stream created by
// [newFakeStream], and optionally release to delay starting the capture, for
// instance:
//
//	st := &fakeSharkTank{stream: newFakeStream(nil)}
//
// Capture records its parameters in w, target, and opts for later inspection.
// The code under test must not call any other SharkTank method, such as
// Targets, as these panic: fakeSharkTank embeds a nil SharkTank.
type fakeSharkTank struct {
	csharg.SharkTank
	stream  *fakeStream
	err     error
	release chan struct{}
	w       io.Writer
	target  *api.Target
	opts    *csharg.CaptureOptions
}

// Capture implements [csharg.SharkTank.Capture], simulating a capture service
// as configured by the spec:
//
//   - if release isn't nil, Capture first blocks until the spec closes release,
//     simulating a capture service that is slow to respond. This allows specs
//     to stop the code under test while it is still waiting for the capture to
//     start.
//   - Capture then records w, t, and opts, so that specs can check what the
//     code under test passed in.
//   - finally, Capture returns err if set, simulating a capture that cannot be
//     started; otherwise, it returns stream. Specs thus must set either err or
//     stream.
//
// As Capture records its parameters without synchronization, specs must read
// them only after the code under test has returned, and not at all when the
// code under test has abandoned a blocked Capture.
func (st *fakeSharkTank) Capture(w io.Writer, t *api.Target, opts *csharg.CaptureOptions) (csharg.CaptureStreamer, error) {
	if st.release != nil {
		<-st.release
	}
	st.w, st.target, st.opts = w, t, opts
	if st.err != nil {
		return nil, st.err
	}
	return st.stream, nil
}

// fakeStream is a fake capture stream that a [fakeSharkTank] returns from its
// Capture method. Its [fakeStream.Wait] blocks until the stream ends, and then
// returns the error passed to [newFakeStream]. The stream ends when the code
// under test calls [fakeStream.Stop], such as upon a signal, or when a spec
// calls [fakeStream.finish] to simulate a stream ending by itself; both can
// be called multiple times.
//
// To simulate a capture that has already ended, call finish before the code
// under test calls Wait; to simulate a running capture, don't. Specs check
// whether the stream has ended using its done channel, for instance:
//
//	Eventually(stream.done).Should(BeClosed())
//
// The code under test must not call [csharg.CaptureStreamer.StopAfter], as it
// panics: fakeStream embeds a nil CaptureStreamer and doesn't implement it.
type fakeStream struct {
	csharg.CaptureStreamer
	done chan struct{}
	once sync.Once
	err  error
}

// newFakeStream returns a new, still running fake capture stream whose Wait
// returns err after the stream has ended.
func newFakeStream(err error) *fakeStream {
	return &fakeStream{done: make(chan struct{}), err: err}
}

// finish ends the stream, simulating a capture stream that ends by itself,
// such as when the capture target terminates. Calling finish on an already
// ended stream does nothing.
func (s *fakeStream) finish() { s.once.Do(func() { close(s.done) }) }

// Stop implements [csharg.CaptureStreamer.Stop]: it ends the stream, the same
// as finish does, and always succeeds, even when the stream already ended.
func (s *fakeStream) Stop() error { s.finish(); return nil }

// Wait implements [csharg.CaptureStreamer.Wait]: it blocks until the stream
// has ended, without ending the stream itself, and then returns the error
// passed to [newFakeStream].
func (s *fakeStream) Wait() error { <-s.done; return s.err }

var _ = Describe("capture stream", func() {

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
		DeferCleanup(slog.SetDefault, slog.Default())
		slog.SetDefault(slog.New(slog.DiscardHandler))
	})

	It("fails without Wireshark fifo", func() {
		Expect(Capture(newTestCmd("--fifo=/nowhere/to/be/found"), nil)).NotTo(BeZero())
	})

	It("fails without container information", func() {
		fifo := filepath.Join(GinkgoT().TempDir(), "fifo")
		Expect(os.WriteFile(fifo, nil, 0o600)).To(Succeed())
		Expect(Capture(newTestCmd("--fifo="+fifo), nil)).NotTo(BeZero())
	})

	Context("with a capture service", func() {

		container := "--container=" + url.QueryEscape(
			`{"name":"foo","type":"docker","network-interfaces":["eth0","lo"]}`)

		var fifo string

		BeforeEach(func() {
			fifo = filepath.Join(GinkgoT().TempDir(), "fifo")
			Expect(os.WriteFile(fifo, nil, 0o600)).To(Succeed())
		})

		It("fails when the capture cannot be started", func() {
			st := &fakeSharkTank{err: errors.New("no capture for you")}
			Expect(Capture(newTestCmd("--fifo="+fifo, container), newTestCaptureService(st))).NotTo(BeZero())
		})

		It("passes the fifo, target, and capture options", func() {
			stream := newFakeStream(nil)
			stream.finish()
			st := &fakeSharkTank{stream: stream}
			Expect(Capture(newTestCmd("--fifo="+fifo, container,
				"--nif=eth1/eth2", "--extcap-capture-filter=tcp", "--noprom"), newTestCaptureService(st))).To(BeZero())

			Expect(st.w).To(BeAssignableToTypeOf(&os.File{}))
			Expect(st.w.(*os.File).Name()).To(Equal(fifo))
			Expect(st.target).To(HaveField("Name", "foo"))
			Expect(st.opts.Nifs).To(ConsistOf("eth1", "eth2"))
			Expect(st.opts.Filter).To(Equal("tcp"))
			Expect(st.opts.AvoidPromiscuousMode).To(BeTrue())
		})

		It("falls back to the target's network interfaces", func() {
			stream := newFakeStream(nil)
			stream.finish()
			st := &fakeSharkTank{stream: stream}
			Expect(Capture(newTestCmd("--fifo="+fifo, container), newTestCaptureService(st))).To(BeZero())
			Expect(st.opts.Nifs).To(ConsistOf("eth0", "lo"))
		})

		It("fails when the capture fails", func() {
			stream := newFakeStream(errors.New("broken stream"))
			stream.finish()
			st := &fakeSharkTank{stream: stream}
			Expect(Capture(newTestCmd("--fifo="+fifo, container), newTestCaptureService(st))).NotTo(BeZero())
		})

		It("stops capturing when cancelled", func() {
			stream := newFakeStream(nil)
			st := &fakeSharkTank{stream: stream}
			cmd := newTestCmd(container)
			ctx, cancel := context.WithCancel(context.Background())
			DeferCleanup(cancel)
			result := make(chan int)
			go func() {
				defer GinkgoRecover()
				result <- CaptureTo(ctx, cmd, io.Discard, newTestCaptureService(st))
			}()

			Consistently(result, "100ms").ShouldNot(Receive())
			cancel()
			Eventually(result).Should(Receive(BeZero()))
			Expect(stream.done).To(BeClosed())
		})

		It("abandons starting a capture when cancelled", func() {
			stream := newFakeStream(nil)
			st := &fakeSharkTank{stream: stream, release: make(chan struct{})}
			cmd := newTestCmd(container)
			ctx, cancel := context.WithCancel(context.Background())
			DeferCleanup(cancel)
			result := make(chan int)
			go func() {
				defer GinkgoRecover()
				result <- CaptureTo(ctx, cmd, io.Discard, newTestCaptureService(st))
			}()

			Consistently(result, "100ms").ShouldNot(Receive())
			cancel()
			Eventually(result).Should(Receive(BeZero()))

			close(st.release)
			Eventually(stream.done).Should(BeClosed())
		})

	})

})
