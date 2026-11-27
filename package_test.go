// (c) Siemens AG 2023
//
// SPDX-License-Identifier: MIT

package cshargextcap

import (
	"context"
	"log/slog"
	"net/http"
	"testing"

	"github.com/siemens/csharg/v2"
	"github.com/spf13/cobra"

	"github.com/siemens/cshargextcap/cli/target"
	"github.com/siemens/cshargextcap/cli/wireshark"
	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestContainerSharkExtCap(t *testing.T) {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	RegisterFailHandler(Fail)
	RunSpecs(t, "cshargextcap package")
}

// newTestCmd returns a command with the target and Wireshark CLI flags parsed
// from the specified args.
func newTestCmd(args ...string) *cobra.Command {
	GinkgoHelper()
	cmd := &cobra.Command{}
	target.TargetSetupCLI(cmd)
	wireshark.SetupCLI(cmd)
	Expect(cmd.ParseFlags(args)).To(Succeed())
	return cmd
}

// newTestCaptureService returns a [CaptureService] handing out the specified
// [csharg.SharkTank] as its client for each request. The service never logs
// in, as it has no stored logins and its prompter always cancels.
func newTestCaptureService(st csharg.SharkTank) *CaptureService {
	return &CaptureService{
		url: "http://capture.example",
		auth: &iedauth.Authenticator{
			Store:    iedauth.NopStore{},
			Prompter: cancellingPrompter{},
			Client:   http.DefaultClient,
			LockWait: iedauth.DefaultLockWait,
		},
		newSharkTank: func(http.Header) (csharg.SharkTank, error) { return st, nil },
	}
}

// cancellingPrompter is an [iedauth.Prompter] that always cancels.
type cancellingPrompter struct{}

func (cancellingPrompter) Credentials(context.Context, iedauth.CredentialRequest) (string, string, error) {
	return "", "", iedauth.ErrCancelled
}

func (cancellingPrompter) VerificationCode(context.Context, iedauth.CodeRequest) (string, error) {
	return "", iedauth.ErrCancelled
}
