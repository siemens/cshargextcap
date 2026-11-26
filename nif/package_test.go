// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package nif

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/thediveo/clippy"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

func TestNif(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "cshargextcap/nif package")
}

// newTestCmd returns a command with all registered CLI flags parsed from the
// specified args.
func newTestCmd(args ...string) *cobra.Command {
	GinkgoHelper()
	cmd := &cobra.Command{}
	clippy.AddFlags(cmd)
	Expect(cmd.ParseFlags(args)).To(Succeed())
	return cmd
}

// newFifoFile returns the path of a new empty file standing in for Wireshark's
// fifo, removing it after the current spec.
func newFifoFile() string {
	GinkgoHelper()
	tmpdir := Successful(os.MkdirTemp("", "cshargextcap-test-"))
	DeferCleanup(os.RemoveAll, tmpdir)
	fifo := filepath.Join(tmpdir, "fifo")
	Expect(os.WriteFile(fifo, nil, 0o600)).To(Succeed())
	return fifo
}

// packetflixURL returns a packetflix: URL for capturing from the eth0 network
// interface of the docker container "foo", using the capture service at the
// specified http: URL.
func packetflixURL(serviceURL string) string {
	return "packetflix:ws://" + strings.TrimPrefix(serviceURL, "http://") + "/edgeshark/capture?container=" +
		url.QueryEscape(`{"name":"foo","type":"docker","network-interfaces":["eth0"]}`) + "&nif=eth0"
}
