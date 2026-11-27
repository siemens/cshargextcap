// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"context"
	"errors"
)

// Prompter asks the user for login information, such as in a dialog.
// Prompter implementations must return when ctx gets cancelled, closing any
// dialog still shown.
type Prompter interface {
	// Credentials asks for a username and password, returning ErrCancelled if
	// the user cancels.
	Credentials(ctx context.Context, req CredentialRequest) (user, password string, err error)
	// VerificationCode asks for the verification code the device sent to the
	// user, returning ErrCancelled if the user cancels.
	VerificationCode(ctx context.Context, req CodeRequest) (string, error)
}

// CredentialRequest describes the username and password to ask for.
type CredentialRequest struct {
	// Origin of the device, such as “https://ied.example:443”.
	Origin string
	// User is the username last used for this device, to prefill the dialog;
	// empty if unknown.
	User string
	// Message is the device's message about the previous failed attempt, such
	// as the number of login retries left; empty for a first attempt.
	Message string
}

// CodeRequest describes the verification code to ask for.
type CodeRequest struct {
	// Origin of the device, such as “https://ied.example:443”.
	Origin string
	// User is the username logging in.
	User string
	// Message is the device's message about a previous invalid code; empty for
	// a first attempt.
	Message string
}

// ErrCancelled is returned by a [Prompter] when the user cancels the login.
var ErrCancelled = errors.New("login cancelled")
