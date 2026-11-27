// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package main

import (
	"flag"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/thediveo/nonstd/xslog"

	"github.com/siemens/cshargextcap/internal/fakeied"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "address to listen on")
	upstream := flag.String("upstream", "http://127.0.0.1:5001", "URL of the capture service behind the device")
	user := flag.String("user", "edge", "username accepted for logging in")
	password := flag.String("password", "edge", "password accepted for logging in")
	code := flag.String("code", "", "verification code required for logging in, if any")
	route := flag.String("route", fakeied.DefaultRoute, "app route of the capture service")
	lifetime := flag.Duration("lifetime", fakeied.DefaultTokenLifetime, "lifetime of access tokens announced")
	timeout := flag.Duration("session-timeout", 0,
		"end login sessions after this time, regardless of the lifetime announced; 0 means the lifetime")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	upstreamURL, err := url.Parse(*upstream)
	if err != nil {
		log.Error("invalid upstream URL", slog.String("upstream", *upstream), xslog.Error(err))
		os.Exit(1)
	}
	dev := fakeied.New(upstreamURL, *user, *password,
		fakeied.WithRoute(*route),
		fakeied.WithVerificationCode(*code),
		fakeied.WithTokenLifetime(*lifetime),
		fakeied.WithSessionTimeout(*timeout),
		fakeied.WithLogger(log))

	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	go func() {
		for range hup {
			dev.EndSessions()
		}
	}()

	log.Info("fake Industrial Edge device",
		slog.String("listen", *listen),
		slog.String("route", *route),
		slog.String("upstream", upstreamURL.String()),
		slog.String("user", *user))
	if err := http.ListenAndServe(*listen, dev); err != nil {
		log.Error("cannot serve", xslog.Error(err))
		os.Exit(1)
	}
}
