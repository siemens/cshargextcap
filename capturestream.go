// (c) Siemens AG 2023
//
// SPDX-License-Identifier: MIT

// Starts a live capture session by opening a websocket stream to the capture
// service, and then piping the packet capture stream into the pipe (fifo) made
// available by Wireshark. This module has basically outsourced most of its
// functionality to the csharg standalone package for better re-use.
//
// Additionally, also edits the beginning of the packet capture stream in order
// to insert meta data about the container capture origin, such as cluster
// identity, container identity, et cetera.

package cshargextcap

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/siemens/csharg/v2"
	"github.com/spf13/cobra"
	"github.com/thediveo/nonstd/xslog"

	"github.com/siemens/cshargextcap/cli/target"
	"github.com/siemens/cshargextcap/cli/wireshark"
)

// Capture is the workhorse: it opens the named pipe (fifo) offered by
// Wireshark, then starts a new capture stream from the capture service svc,
// logging in as necessary, and for the container target described by the CLI
// flags. Then it lets csharg pump all packet capture data arriving from the
// underlying websocket connected to the capture service into the Wireshark
// pipe.
func Capture(cmd *cobra.Command, svc *CaptureService) int {
	return WithFifo(cmd, func(ctx context.Context, fifo io.Writer) int {
		return CaptureTo(ctx, cmd, fifo, svc)
	})
}

// WithFifo opens the named pipe (fifo) offered by Wireshark, calls fn with it,
// and finally closes the fifo, returning fn's exit code. The context passed to
// fn gets cancelled upon the first SIGINT or SIGTERM.
//
// fn must make all requests to the capture service, as Wireshark on Windows
// waits only a hard-coded 30s for the fifo to get opened, regardless of the
// service timeout. Once the fifo is open, Wireshark waits without a time limit.
func WithFifo(cmd *cobra.Command, fn func(ctx context.Context, fifo io.Writer) int) int {
	fifoPath := wireshark.FifoPath(cmd)
	slog.Debug("opening fifo to Wireshark", slog.String("path", fifoPath))
	fifo, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
	if err != nil {
		slog.Error("cannot open fifo", xslog.Error(err))
		return 1
	}
	defer func() { _ = fifo.Close() }()
	// Only now take over signal handling: until here, a signal terminates us
	// even while being blocked in opening the fifo.
	ctx, stop := SignalContext(context.Background())
	defer stop()
	return fn(ctx, fifo)
}

// CaptureTo starts a new capture stream from the capture target specified by
// the CLI flags, using the capture service svc and logging in as necessary,
// and pumps the packet capture data into w until the stream ends or ctx gets
// cancelled. When ctx gets cancelled before the capture stream has started,
// CaptureTo returns immediately without an error.
func CaptureTo(ctx context.Context, cmd *cobra.Command, w io.Writer, svc *CaptureService) int {
	targt := target.Unpack(cmd)
	if targt == nil {
		slog.Error("--container information missing or invalid")
		return 1
	}
	nifs := strings.Split(target.Nifs(cmd), "/")
	if len(nifs) == 0 || nifs[0] == "" {
		// When no network interfaces were explicitly specified, then take the
		// list from the target (container) description in the hope that
		// it will be of more use.
		nifs = targt.NetworkInterfaces
	}
	slog.Debug("capturing",
		slog.Group("target",
			slog.String("type", targt.Type),
			slog.String("name", targt.Name)),
		slog.String("interfaces", strings.Join(nifs, ", ")))
	// A failed capture handshake hasn't written anything to w yet, so starting
	// the capture once more after logging in is safe.
	var cs csharg.CaptureStreamer
	err := svc.Do(ctx, func(st csharg.SharkTank) (err error) {
		cs, err = Await(ctx,
			func() (csharg.CaptureStreamer, error) {
				return st.Capture(w, targt, &csharg.CaptureOptions{
					Nifs:                 nifs,
					Filter:               target.CaptureFilter(cmd),
					AvoidPromiscuousMode: target.NoPromiscuous(cmd),
				})
			},
			func(cs csharg.CaptureStreamer) { _ = cs.Stop() })
		return err
	})
	if err != nil {
		if ctx.Err() != nil {
			slog.Debug("capture stopped before it started")
			return 0
		}
		slog.Error("cannot start capture", xslog.Error(err))
		return 1
	}
	defer func() { _ = cs.Stop() }() // be overly careful

	// Shut down the capture stream when Wireshark wants us to stop.
	waited := make(chan struct{})
	defer close(waited)
	go func() {
		select {
		case <-ctx.Done():
			slog.Debug("shutting down capture stream")
			_ = cs.Stop() // blocks, and is also idempotent.
		case <-waited:
		}
	}()
	// ...and finally wait for the packet capture to terminate (or getting
	// ex-term-inated).
	if err := cs.Wait(); err != nil {
		slog.Error("packet capture failed", xslog.Error(err))
		return 1
	}

	slog.Debug("packet capture stopped")
	// Deferred teardown will now take place in any case ... and it
	// will tear down both the fifo and the websocket ... just to be
	// safe... :)
	return 0
}
