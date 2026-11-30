// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

//go:build linux || windows

package dialog

import (
	"context"
	"errors"

	"github.com/ncruces/zenity"

	"github.com/siemens/cshargextcap/iedauth"
)

// zenityAsker asks using ncruces/zenity: on Linux using the zenity program or
// one of its look-alikes, on Windows using native Win32 dialogs.
type zenityAsker struct{}

func (zenityAsker) ask(ctx context.Context, q question) (string, error) {
	opts := []zenity.Option{zenity.Title(title), zenity.Context(ctx)}
	if q.Initial != "" {
		opts = append(opts, zenity.EntryText(q.Initial))
	}
	if q.Hidden {
		opts = append(opts, zenity.HideText())
	}
	answer, err := zenity.Entry(q.Text, opts...)
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.Is(err, zenity.ErrCanceled):
		return "", iedauth.ErrCancelled
	case err != nil:
		return "", err
	}
	return answer, nil
}
