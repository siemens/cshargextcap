// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package cshargextcap

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// SignalContext returns a copy of a parent context that gets cancelled upon the
// first SIGINT or SIGTERM, as Wireshark on unix systems sends SIGINT upon
// stopping a capture and SIGTERM upon wanting to quit. A second signal
// immediately aborts this process. Calling stop deregisters from the signals
// and cancels the returned context.
//
// SignalContext is needed as the plugin has to react to Wireshark stopping a
// capture not only while streaming packets, but also before, while still
// waiting for the capture service or for the user logging in, such as when
// discovering the capture targets or starting the capture stream. Go's
// default signal handling would abruptly terminate the plugin instead. The
// returned context tells all waiting code to give up, so that the plugin can
// cleanly exit with exit code 0. Reloading the container list uses
// SignalContext too, as it may show login dialogs as well.
//
// [signal.NotifyContext] can't be used as is: after cancelling its context
// upon the first signal, it keeps catching the signals until its stop function
// gets called, silently discarding them. A second signal thus would no longer
// abort a plugin hanging in its shutdown. Additionally, NotifyContext always
// registers using [signal.Notify], so tests couldn't inject signals; see
// [notifyContext] instead.
//
// The signals are logged only at Debug level, as otherwise Wireshark reports
// the logging as errors to the user. We only accept that in case of a fatal
// abort.
func SignalContext(parent context.Context) (ctx context.Context, stop func()) {
	return notifyContext(parent, signal.Notify, signal.Stop, os.Exit)
}

// notifyContext implements [SignalContext], registering for SIGINT and SIGTERM
// using notify, deregistering using stopNotify, and aborting this process
// using exit. Tests thus can inject signals without hitting Ginkgo's own
// SIGINT/SIGTERM handling, and check for aborts without exiting.
func notifyContext(
	parent context.Context,
	notify func(c chan<- os.Signal, sig ...os.Signal),
	stopNotify func(c chan<- os.Signal),
	exit func(code int),
) (ctx context.Context, stop func()) {
	ctx, cancel := context.WithCancel(parent)
	sigs := make(chan os.Signal, 1)
	done := make(chan struct{})
	go func() {
		for first := true; ; first = false {
			select {
			case sig := <-sigs:
				slog.Debug("received signal", slog.String("signal", sig.String()))
				if !first {
					slog.Error("aborting")
					exit(1)
					return
				}
				cancel()
			case <-done:
				return
			}
		}
	}()
	// We unconditionally handle SIGINT and SIGTERM on all platforms. While
	// this is currently not needed on Windows, some day it might become alive.
	notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			stopNotify(sigs)
			close(done)
			cancel()
		})
	}
}
