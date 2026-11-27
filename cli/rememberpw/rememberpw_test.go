// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package rememberpw

import (
	"github.com/spf13/cobra"
	"github.com/thediveo/clippy"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("--remember-ied-password CLI flag", func() {

	DescribeTable("remembers passwords only when told so",
		func(args []string, expected bool) {
			cmd := &cobra.Command{}
			clippy.AddFlags(cmd)
			Expect(cmd.ParseFlags(args)).To(Succeed())
			Expect(Enabled(cmd)).To(Equal(expected))
		},
		Entry("default", []string{}, false),
		Entry("--remember-ied-password", []string{"--remember-ied-password"}, true),
	)

	It("doesn't remember passwords when the flag isn't registered", func() {
		Expect(Enabled(&cobra.Command{})).To(BeFalse())
	})

})
