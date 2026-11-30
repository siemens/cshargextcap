// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package cshargextcap

import "context"

// Await calls fn and returns its results, unless ctx gets done first. In this
// case, Await returns ctx's error immediately, while fn continues in the
// background; should fn then still succeed, Await passes fn's no longer wanted
// result to discard, unless discard is nil.
//
// Await thus allows abandoning csharg's context-unaware requests, such as when
// Wireshark stops a capture that is still waiting for the capture service.
func Await[T any](ctx context.Context, fn func() (T, error), discard func(T)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	type result struct {
		val T
		err error
	}
	done := make(chan result, 1)
	go func() {
		val, err := fn()
		done <- result{val: val, err: err}
	}()
	select {
	case res := <-done:
		return res.val, res.err
	case <-ctx.Done():
		if discard != nil {
			go func() {
				if res := <-done; res.err == nil {
					discard(res.val)
				}
			}()
		}
		return zero, ctx.Err()
	}
}
