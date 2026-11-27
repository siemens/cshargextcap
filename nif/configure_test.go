// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package nif

import (
	"bytes"
	"regexp"

	"github.com/thediveo/nonstd/xslices"

	"github.com/siemens/cshargextcap"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("extcap configuration args", func() {

	callRe := regexp.MustCompile(`\{call=--([^}]+)\}`)

	DescribeTable("are passed as registered CLI flags",
		func(nif cshargextcap.ExtcapNifActions) {
			var buff bytes.Buffer
			Expect(nif.Configure(newTestCmd(), &buff)).To(BeZero())
			names := xslices.Map(callRe.FindAllStringSubmatch(buff.String(), -1),
				func(match []string) string { return match[1] })
			Expect(names).NotTo(BeEmpty())
			cmd := newTestCmd()
			Expect(xslices.Filter(names, func(name string) bool {
				return cmd.Flags().Lookup(name) == nil
			})).To(BeEmpty(), "unregistered CLI flags")
		},
		Entry("mobyshark", &MobyNif{}),
		Entry("packetflix", &PacketflixNif{}),
	)

})
