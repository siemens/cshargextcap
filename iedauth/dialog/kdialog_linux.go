// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/siemens/cshargextcap/iedauth"
)

// kdialogAsker asks using KDE's kdialog program, as installed by default on
// KDE Plasma desktops.
type kdialogAsker struct {
	// path of the kdialog program.
	path string
}

func (k kdialogAsker) ask(ctx context.Context, q question) (string, error) {
	args := []string{"--title", title}
	if q.Hidden {
		args = append(args, "--password", q.Text)
	} else {
		args = append(args, "--inputbox", q.Text, q.Initial)
	}
	out, err := exec.CommandContext(ctx, k.path, args...).Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if eerr, ok := errors.AsType[*exec.ExitError](err); ok && eerr.ExitCode() == 1 {
		return "", iedauth.ErrCancelled
	}
	if err != nil {
		return "", fmt.Errorf("kdialog failed: %w", err)
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}
