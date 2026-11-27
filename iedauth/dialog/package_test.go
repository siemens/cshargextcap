// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestDialog(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "cshargextcap/iedauth/dialog package")
}

// answer is a scripted answer of a fakeAsker.
type answer struct {
	text string
	err  error
}

// fakeAsker answers questions in order, cancelling when out of answers, and
// records all questions.
type fakeAsker struct {
	mu        sync.Mutex
	answers   []answer
	questions []question
}

var _ asker = (*fakeAsker)(nil)

func (a *fakeAsker) ask(_ context.Context, q question) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.questions = append(a.questions, q)
	if len(a.answers) == 0 {
		return "", iedauth.ErrCancelled
	}
	ans := a.answers[0]
	a.answers = a.answers[1:]
	return ans.text, ans.err
}

func (a *fakeAsker) asked() []question {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.questions)
}
