// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

var _ = Describe("device lock", func() {

	const origin = "https://ied.example:443"

	It("lets only one process at a time log in to the same device", func(ctx SpecContext) {
		dir := newTempDir()
		release := Successful(lockDevice(ctx, dir, origin, time.Second))
		Expect(lockDevice(ctx, dir, origin, 300*time.Millisecond)).Error().To(MatchError(ErrLoginInProgress))

		releaseOther := Successful(lockDevice(ctx, dir, "https://other.example:443", time.Second))
		releaseOther()

		release()
		release = Successful(lockDevice(ctx, dir, origin, time.Second))
		release()
	})

	It("stops waiting when cancelled", func(ctx SpecContext) {
		dir := newTempDir()
		release := Successful(lockDevice(ctx, dir, origin, time.Second))
		defer release()
		waitctx, cancel := context.WithCancel(ctx)
		defer time.AfterFunc(300*time.Millisecond, cancel).Stop()
		Expect(lockDevice(waitctx, dir, origin, time.Minute)).Error().To(MatchError(context.Canceled))
	})

	It("continues without lock when it can't lock", func(ctx SpecContext) {
		notadir := filepath.Join(newTempDir(), "file")
		Expect(os.WriteFile(notadir, nil, 0o600)).To(Succeed())
		dir := filepath.Join(notadir, "locks")
		release := Successful(lockDevice(ctx, dir, origin, time.Second))
		defer release()
		Successful(lockDevice(ctx, dir, origin, 300*time.Millisecond))()
	})

	It("continues without lock when the lock file can't be used", func(ctx SpecContext) {
		dir := newTempDir()
		Expect(os.Mkdir(lockPath(dir, origin), 0o700)).To(Succeed())
		release := Successful(lockDevice(ctx, dir, origin, time.Second))
		defer release()
		Successful(lockDevice(ctx, dir, origin, 300*time.Millisecond))()
	})

	It("continues without lock when there's no lock directory", func(ctx SpecContext) {
		release := Successful(lockDevice(ctx, "", origin, time.Second))
		defer release()
		Successful(lockDevice(ctx, "", origin, 300*time.Millisecond))()
	})

})
