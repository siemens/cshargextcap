// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("device origins", func() {

	DescribeTable("normalizes capture service URLs",
		func(serviceURL, expected string) {
			Expect(Origin(serviceURL)).To(Equal(expected))
		},
		Entry("default https port", "https://IED.Example/edgeshark", "https://ied.example:443"),
		Entry("default http port", "http://host/", "http://host:80"),
		Entry("explicit port, path, query, fragment", "https://host:8443/x?y#z", "https://host:8443"),
		Entry("no scheme, like csharg", "host:5001", "http://host:5001"),
		Entry("IPv6", "https://[FE80::1]/edgeshark", "https://[fe80::1]:443"),
	)

	It("rejects URLs without host", func() {
		Expect(Origin("https:///edgeshark")).Error().To(HaveOccurred())
	})

})
