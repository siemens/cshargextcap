// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/siemens/cshargextcap/iedauth"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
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

// fakeProgramScript stands in for dialog programs, such as zenity and kdialog:
// it records its name and args, and then answers with the next line of the
// answers file, “<exit code> <output>”, or waits until killed for “hang”.
const fakeProgramScript = `#!/bin/sh
PATH=/usr/bin:/bin
dir="$FAKEDIALOG_DIR"
printf '%s\0' "$(basename "$0")" "$@" >> "$dir/calls"
printf '\036\0' >> "$dir/calls"
answer=$(head -n 1 "$dir/answers")
sed -i 1d "$dir/answers"
if [ "$answer" = hang ]; then exec sleep 60; fi
printf '%s\n' "${answer#* }"
exit "${answer%% *}"
`

// fakeProgram is a directory with fake dialog programs, see
// [newFakePrograms].
type fakeProgram struct {
	dir string
}

// newFakePrograms installs fakeProgramScript under the specified names into a
// new directory, and makes it the only directory in PATH for the current spec.
func newFakePrograms(names ...string) *fakeProgram {
	GinkgoHelper()
	dir := Successful(os.MkdirTemp("", "cshargextcap-test-"))
	DeferCleanup(os.RemoveAll, dir)
	for _, name := range names {
		Expect(os.WriteFile(filepath.Join(dir, name), []byte(fakeProgramScript), 0o755)).To(Succeed())
	}
	Expect(os.WriteFile(filepath.Join(dir, "answers"), nil, 0o600)).To(Succeed())
	setenv("PATH", dir)
	setenv("FAKEDIALOG_DIR", dir)
	return &fakeProgram{dir: dir}
}

// answer sets the answers of the next calls, each “<exit code> <output>”, or
// “hang”.
func (f *fakeProgram) answer(answers ...string) {
	GinkgoHelper()
	Expect(os.WriteFile(filepath.Join(f.dir, "answers"),
		[]byte(strings.Join(answers, "\n")+"\n"), 0o600)).To(Succeed())
}

// calls returns the name and args of each call so far.
func (f *fakeProgram) calls() [][]string {
	GinkgoHelper()
	data, err := os.ReadFile(filepath.Join(f.dir, "calls"))
	if os.IsNotExist(err) {
		return nil
	}
	Expect(err).NotTo(HaveOccurred())
	var calls [][]string
	for record := range bytes.SplitSeq(data, []byte("\036\x00")) {
		if len(record) == 0 {
			continue
		}
		calls = append(calls, strings.Split(strings.TrimSuffix(string(record), "\x00"), "\x00"))
	}
	return calls
}

// setenv sets the environment variable for the current spec only.
func setenv(key, value string) {
	if old, ok := os.LookupEnv(key); ok {
		DeferCleanup(os.Setenv, key, old)
	} else {
		DeferCleanup(os.Unsetenv, key)
	}
	Expect(os.Setenv(key, value)).To(Succeed())
}

// flagValue returns the arg following the specified flag in args, or an empty
// string if there is none.
func flagValue(args []string, flag string) string {
	idx := slices.Index(args, flag)
	if idx < 0 || idx+1 >= len(args) {
		return ""
	}
	return args[idx+1]
}
