// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package rememberpw

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestRememberPW(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "cshargextcap/cli/rememberpw package")
}
