// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package iedauth

import (
	"errors"
	"net/http"

	"github.com/siemens/csharg/v2"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

var _ = Describe("recognizing a device's 401", func() {

	var (
		ied    *fakeIED
		client *http.Client
	)

	BeforeEach(func() {
		ied = newFakeIED()
		client = newClient()
	})

	unauthorized := func(header http.Header) *csharg.StatusError {
		return &csharg.StatusError{StatusCode: http.StatusUnauthorized, Status: "401 Unauthorized", Header: header}
	}

	It("rejects other authentication schemes without probing", func(ctx SpecContext) {
		err := verifyIED401(ctx, client, ied.URL,
			unauthorized(http.Header{"Www-Authenticate": {`Basic realm="docker host"`}}), false)
		Expect(Allright(errors.AsType[*UnsupportedAuthError](err)).Scheme).To(Equal("Basic"))
		Expect(ied.probeCount()).To(BeZero())
	})

	It("trusts devices with a stored login without probing", func(ctx SpecContext) {
		Expect(verifyIED401(ctx, client, ied.URL, unauthorized(nil), true)).To(Succeed())
		Expect(ied.probeCount()).To(BeZero())
	})

	It("recognizes devices by their OIDC providers API", func(ctx SpecContext) {
		Expect(verifyIED401(ctx, client, ied.URL, unauthorized(nil), false)).To(Succeed())
		Expect(ied.probeCount()).To(Equal(1))
	})

	It("rejects hosts without the OIDC providers API", func(ctx SpecContext) {
		ied.set(func(ied *fakeIED) { ied.notIED = true })
		Expect(verifyIED401(ctx, client, ied.URL, unauthorized(nil), false)).To(MatchError(ErrNotIED))
	})

	DescribeTable("rejects hosts answering differently than devices",
		func(ctx SpecContext, body string) {
			ied.set(func(ied *fakeIED) { ied.oidcBody = body })
			Expect(verifyIED401(ctx, client, ied.URL, unauthorized(nil), false)).To(MatchError(ErrNotIED))
			Expect(ied.probeCount()).To(Equal(1))
		},
		Entry("not JSON", "<html>OK</html>"),
		Entry("without data array", `{"data":{}}`),
	)

	It("rejects hosts that don't answer the probe at all", func(ctx SpecContext) {
		Expect(verifyIED401(ctx, client, unreachableURL(), unauthorized(nil), false)).To(MatchError(ErrNotIED))
	})

})
