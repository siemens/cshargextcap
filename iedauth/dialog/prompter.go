// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/siemens/cshargextcap/iedauth"
)

// title of all login dialogs.
const title = "Edgeshark Industrial Edge Device Login"

// ErrNoDialog reports that there's no way to show login dialogs.
var ErrNoDialog = errors.New("no login dialog available")

// question describes a single-line text entry dialog.
type question struct {
	// Text explains what to enter; it may span several lines.
	Text string
	// Initial answer, prefilled in the entry field.
	Initial string
	// Hidden hides the answer while it's entered.
	Hidden bool
}

// asker shows text entry dialogs, returning iedauth.ErrCancelled when the user
// cancels, and ctx's error when ctx gets done while the dialog is shown, then
// closing the dialog.
type asker interface {
	ask(ctx context.Context, q question) (string, error)
}

// prompter implements iedauth.Prompter by asking for each item in a separate
// dialog.
type prompter struct {
	asker asker
}

var _ iedauth.Prompter = prompter{}

// Credentials asks for the username, prefilled with req.User, and then for the
// password, asking again for empty answers.
func (p prompter) Credentials(ctx context.Context, req iedauth.CredentialRequest) (string, string, error) {
	host := displayHost(req.Origin)
	text := fmt.Sprintf("The Industrial Edge device %s requires a login for capturing.", host)
	if req.Message != "" {
		text += "\n\n" + req.Message
	}
	user, err := p.askNonEmpty(ctx, question{
		Text:    text + "\n\nUsername:",
		Initial: req.User,
	}, "Please enter a username.")
	if err != nil {
		return "", "", err
	}
	user = strings.TrimSpace(user)
	password, err := p.askNonEmpty(ctx, question{
		Text:   fmt.Sprintf("Password of %s on %s:", user, host),
		Hidden: true,
	}, "Please enter the password.")
	if err != nil {
		return "", "", err
	}
	return user, password, nil
}

// VerificationCode asks for the verification code, asking again for empty
// answers.
func (p prompter) VerificationCode(ctx context.Context, req iedauth.CodeRequest) (string, error) {
	text := fmt.Sprintf("Verification code of %s for %s:", req.User, displayHost(req.Origin))
	if req.Message != "" {
		text = req.Message + "\n\n" + text
	}
	code, err := p.askNonEmpty(ctx, question{Text: text, Hidden: true}, "Please enter the verification code.")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(code), nil
}

// askNonEmpty asks q until the answer isn't blank, adding the reminder to the
// text of the questions after the first one.
func (p prompter) askNonEmpty(ctx context.Context, q question, reminder string) (string, error) {
	text := q.Text
	for {
		answer, err := p.asker.ask(ctx, q)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(answer) != "" {
			return answer, nil
		}
		q.Text = reminder + "\n\n" + text
	}
}

// displayHost returns the host of origin to show to users, leaving out
// default ports.
func displayHost(origin string) string {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return origin
	}
	if port := u.Port(); (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		return u.Hostname()
	}
	return u.Host
}

// unavailable is an iedauth.Prompter for systems without login dialogs, failing
// all requests with ErrNoDialog.
type unavailable struct {
	// reason why there are no login dialogs, such as what to install.
	reason string
}

var _ iedauth.Prompter = unavailable{}

// Credentials fails with ErrNoDialog.
func (u unavailable) Credentials(context.Context, iedauth.CredentialRequest) (string, string, error) {
	return "", "", fmt.Errorf("%w: %s", ErrNoDialog, u.reason)
}

// VerificationCode fails with ErrNoDialog.
func (u unavailable) VerificationCode(context.Context, iedauth.CodeRequest) (string, error) {
	return "", fmt.Errorf("%w: %s", ErrNoDialog, u.reason)
}
