// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package keychain

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/siemens/cshargextcap/iedauth"

	"github.com/onsi/gomega/gbytes"
	"github.com/onsi/gomega/gexec"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gleak"
	. "github.com/thediveo/success"
)

var _ = Describe("Secret Service", func() {

	BeforeEach(func() {
		goodgos := Goroutines()
		DeferCleanup(func() {
			Eventually(Goroutines).ShouldNot(HaveLeaked(goodgos))
		})
	})

	It("stores secrets as labelled items in the default keyring", func(ctx SpecContext) {
		bus := startBus()
		bus.startKeyring()
		store := &secretService{address: bus.address}
		key := testKey(store)
		Expect(store.Set(ctx, key, []byte("secret"))).To(Succeed())

		var unlocked, locked []dbus.ObjectPath
		Expect(bus.service().Call(serviceIface+".SearchItems", 0,
			map[string]string{"service": "github.com/siemens/cshargextcap", "account": key}).
			Store(&unlocked, &locked)).To(Succeed())
		Expect(unlocked).To(HaveLen(1))
		Expect(string(unlocked[0])).To(HavePrefix(string(loginKeyring) + "/"))
		Expect(bus.conn.Object(secretsName, unlocked[0]).GetProperty(itemIface + ".Label")).
			To(HaveField("Value()", "Industrial Edge device login for "+key+" (github.com/siemens/cshargextcap)"))
	})

	It("uses the user's session bus", func(ctx SpecContext) {
		bus := startBus()
		bus.startKeyring()
		GinkgoT().Setenv("DBUS_SESSION_BUS_ADDRESS", bus.address)
		store := New()
		key := testKey(store)
		Expect(store.Set(ctx, key, []byte("secret"))).To(Succeed())
		Expect(store.Get(ctx, key)).To(Equal([]byte("secret")))
	})

	It("fails without session bus", func(ctx SpecContext) {
		store := &secretService{address: "unix:path=" + filepath.Join(tempDir(), "nobus")}
		Expect(store.Get(ctx, "https://ied.example:443")).Error().To(
			MatchError(ContainSubstring("cannot connect to D-Bus session bus")))
		Expect(store.Set(ctx, "https://ied.example:443", []byte("secret"))).To(
			MatchError(ContainSubstring("cannot connect to D-Bus session bus")))
	})

	It("fails without Secret Service", func(ctx SpecContext) {
		store := &secretService{address: startBus().address}
		Expect(store.Get(ctx, "https://ied.example:443")).Error().To(
			MatchError(ContainSubstring("cannot open Secret Service session")))
		Expect(store.Set(ctx, "https://ied.example:443", []byte("secret"))).To(
			MatchError(ContainSubstring("cannot open Secret Service session")))
	})

	When("the keyring is locked", func() {

		var (
			bus   *testBus
			store *secretService
			key   string
		)

		BeforeEach(func(ctx SpecContext) {
			bus = startBus()
			bus.startKeyring()
			store = &secretService{address: bus.address}
			// Not using testKey, as deleting the secret at the end of the spec
			// would wait for the user to unlock the keyring, and the bus with
			// the keyring gets discarded anyway.
			key = "https://ied.example:443"
			Expect(store.Set(ctx, key, []byte("secret"))).To(Succeed())
			bus.lock()
		})

		It("fails when the user doesn't unlock it", func(ctx SpecContext) {
			// Without a system prompter on the bus, GNOME Keyring dismisses
			// its prompts right away.
			Expect(store.Get(ctx, key)).Error().To(MatchError(errDismissed))
			Expect(store.Set(ctx, key, []byte("new"))).To(MatchError(errDismissed))
		})

		It("gives up waiting for the user to unlock it when cancelled", func(ctx SpecContext) {
			bus.stallPrompts()
			getctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
			defer cancel()
			Expect(store.Get(getctx, key)).Error().To(MatchError(context.DeadlineExceeded))
			// GNOME Keyring survives the prompt ending with the closed
			// connection, and still answers. In contrast, dismissing the
			// pending unlock prompt instead would abort GNOME Keyring 48 and
			// later (reproduced with 50.0), see
			// https://bugs.launchpad.net/bugs/2106191.
			Consistently(bus.keyring.ExitCode).Within(time.Second).Should(Equal(-1))
			Expect(bus.service().Call(serviceIface+".ReadAlias", 0, "default").Err).To(Succeed())
		})

	})

})

// loginKeyring is the object path of GNOME Keyring's login keyring.
const loginKeyring = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")

// busConfig configures a private session bus listening in the directory %s,
// without any activatable services, so that specs control which services the
// bus has. In particular, the system's GNOME Keyring daemon doesn't get
// activated.
const busConfig = `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:dir=%s</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
`

// testBus is a private D-Bus session bus of the current spec.
type testBus struct {
	dir     string
	address string
	// conn is the spec's own connection to the bus.
	conn *dbus.Conn
	// keyring is the GNOME Keyring daemon providing the Secret Service, if
	// started.
	keyring *gexec.Session
}

// newTestStore returns a store using a new GNOME Keyring daemon on a private
// session bus.
func newTestStore() iedauth.Store {
	GinkgoHelper()
	bus := startBus()
	bus.startKeyring()
	return &secretService{address: bus.address}
}

// startBus starts a private session bus for the current spec, stopping it at
// the end of the spec.
func startBus() *testBus {
	GinkgoHelper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		Skip("needs dbus-daemon")
	}
	b := &testBus{dir: tempDir()}
	config := filepath.Join(b.dir, "bus.conf")
	Expect(os.WriteFile(config, fmt.Appendf(nil, busConfig, b.dir), 0o600)).To(Succeed())
	daemon := Successful(gexec.Start(
		exec.Command("dbus-daemon", "--config-file="+config, "--nofork", "--print-address"),
		GinkgoWriter, GinkgoWriter))
	DeferCleanup(func() { daemon.Terminate().Wait(5 * time.Second) })
	Eventually(daemon.Out).Within(10 * time.Second).Should(gbytes.Say(`\n`))
	b.address = strings.TrimSpace(string(daemon.Out.Contents()))
	b.conn = Successful(dbus.Connect(b.address))
	DeferCleanup(b.conn.Close)
	return b
}

// startKeyring starts a GNOME Keyring daemon on the bus, with a new login
// keyring that is the default keyring and unlocked.
func (b *testBus) startKeyring() {
	GinkgoHelper()
	if _, err := exec.LookPath("gnome-keyring-daemon"); err != nil {
		Skip("needs gnome-keyring-daemon from the gnome-keyring package")
	}
	home := filepath.Join(b.dir, "home")
	runtimeDir := filepath.Join(b.dir, "run")
	Expect(os.Mkdir(home, 0o700)).To(Succeed())
	Expect(os.Mkdir(runtimeDir, 0o700)).To(Succeed())
	// “--unlock” creates the login keyring with the password read from stdin.
	cmd := exec.Command("gnome-keyring-daemon", "--foreground", "--components=secrets", "--unlock")
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_RUNTIME_DIR=" + runtimeDir,
		"DBUS_SESSION_BUS_ADDRESS=" + b.address,
	}
	cmd.Stdin = strings.NewReader("keyring-password")
	b.keyring = Successful(gexec.Start(cmd, GinkgoWriter, GinkgoWriter))
	DeferCleanup(func() { b.keyring.Terminate().Wait(5 * time.Second) })
	Eventually(func() (dbus.ObjectPath, error) {
		var collection dbus.ObjectPath
		err := b.service().Call(serviceIface+".ReadAlias", 0, "default").Store(&collection)
		return collection, err
	}).Within(10 * time.Second).ProbeEvery(100 * time.Millisecond).Should(Equal(loginKeyring))
}

// service returns the Secret Service object.
func (b *testBus) service() dbus.BusObject {
	return b.conn.Object(secretsName, secretsPath)
}

// lock locks the login keyring.
func (b *testBus) lock() {
	GinkgoHelper()
	var locked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	Expect(b.service().Call(serviceIface+".Lock", 0, []dbus.ObjectPath{loginKeyring}).
		Store(&locked, &prompt)).To(Succeed())
	Expect(locked).To(ConsistOf(loginKeyring))
}

// stallPrompts registers a system prompter on the bus that accepts the
// keyring's prompts, but never shows them, as if the user didn't answer.
func (b *testBus) stallPrompts() {
	GinkgoHelper()
	Expect(b.conn.Export(stalledPrompter{}, "/org/gnome/keyring/Prompter",
		"org.gnome.keyring.internal.Prompter")).To(Succeed())
	Expect(b.conn.RequestName("org.gnome.keyring.SystemPrompter", dbus.NameFlagDoNotQueue)).
		To(Equal(dbus.RequestNameReplyPrimaryOwner))
}

// stalledPrompter is a GNOME Keyring system prompter that never shows prompts.
type stalledPrompter struct{}

func (stalledPrompter) BeginPrompting(dbus.ObjectPath) *dbus.Error { return nil }

func (stalledPrompter) StopPrompting(dbus.ObjectPath) *dbus.Error { return nil }

// tempDir returns a new temporary directory, removing it at the end of the
// current spec. It keeps the directory's path short, as unix socket paths are
// limited to 108 bytes.
func tempDir() string {
	GinkgoHelper()
	dir := Successful(os.MkdirTemp("", "keychain-test-"))
	DeferCleanup(os.RemoveAll, dir)
	return dir
}
