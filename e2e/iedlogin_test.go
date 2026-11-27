// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package e2e

import (
	"context"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/siemens/cshargextcap/internal/fakeied"

	"github.com/onsi/gomega/gexec"
	"github.com/onsi/gomega/types"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/thediveo/success"
)

const (
	iedUser     = "alice"
	iedPassword = "secret"

	// loginDialogTitle is the title of the plugin's login dialogs.
	loginDialogTitle = "Edgeshark Industrial Edge Device Login"
	// loginRequired is the only container listed when the user doesn't log
	// in.
	loginRequired = "⚠ login required – click Reload data"
)

// newFakeIED starts a fake Industrial Edge device in front of the Packetflix
// service for the current spec, returning the device and the URL of
// Edgeshark on it.
func newFakeIED() (*fakeied.Device, string) {
	GinkgoHelper()
	dev := fakeied.New(Successful(url.Parse(serviceURL())), iedUser, iedPassword,
		fakeied.WithLogger(slog.New(slog.NewTextHandler(GinkgoWriter, nil))))
	srv := httptest.NewServer(dev)
	DeferCleanup(srv.Close)
	return dev, srv.URL + fakeied.DefaultRoute
}

// startKeyring starts GNOME Keyring on the desktop's session bus, with an
// unlocked login keyring in the desktop's home, so that the plugin keeps
// logins across its processes, as on real desktops.
func (d *desktop) startKeyring() {
	GinkgoHelper()
	// “--unlock” creates the login keyring with the password read from stdin.
	cmd := exec.Command("gnome-keyring-daemon", "--foreground", "--components=secrets", "--unlock")
	cmd.Env = append(os.Environ(), d.env()...)
	cmd.Stdin = strings.NewReader("keyring-password")
	keyring := Successful(gexec.Start(cmd, GinkgoWriter, GinkgoWriter))
	DeferCleanup(func() { keyring.Terminate().Wait(5 * time.Second) })
	// Wait for our daemon to own the Secret Service name before calling it, as
	// calling it any earlier would make the bus activate another daemon.
	Eventually(func() (owned bool, err error) {
		err = d.session.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0,
			"org.freedesktop.secrets").Store(&owned)
		return owned, err
	}).Within(10 * time.Second).ProbeEvery(100 * time.Millisecond).Should(BeTrue())
	Eventually(func() (collection dbus.ObjectPath, err error) {
		err = d.session.Object("org.freedesktop.secrets", "/org/freedesktop/secrets").
			Call("org.freedesktop.Secret.Service.ReadAlias", 0, "default").Store(&collection)
		return collection, err
	}).Within(10 * time.Second).ProbeEvery(100 * time.Millisecond).
		Should(Equal(dbus.ObjectPath("/org/freedesktop/secrets/collection/login")))
}

// runExtcap starts the plugin on the desktop with the specified args, so that
// it shows its login dialogs there and keeps logins in the desktop's keyring.
func (d *desktop) runExtcap(args ...string) *gexec.Session {
	GinkgoHelper()
	cmd := exec.Command(extcapBin, args...)
	cmd.Env = append(os.Environ(), d.env()...)
	cli := Successful(gexec.Start(cmd, GinkgoWriter, GinkgoWriter))
	DeferCleanup(func() { cli.Kill().Wait() })
	return cli
}

// loginDialog waits for the plugin's login dialog with a text box whose name
// matches field, returning the dialog and the PID of the zenity process
// showing it.
//
// loginDialog tells zenity apart from other applications using their PIDs on
// the accessibility bus instead of their names: while Wireshark waits for the
// plugin to reload the container list, it doesn't answer AT-SPI requests.
func (d *desktop) loginDialog(field types.GomegaMatcher) (accessible, int) {
	GinkgoHelper()
	var dialog accessible
	var pid int
	Eventually(func() bool {
		for _, app := range d.root().children() {
			var apppid uint32
			if d.a11y.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0,
				app.Bus).Store(&apppid) != nil {
				continue
			}
			comm, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", apppid))
			if strings.TrimSpace(string(comm)) != "zenity" {
				continue
			}
			if dlg, ok := app.find("dialog", Equal(loginDialogTitle)); ok {
				if _, ok := dlg.find("text box", field); ok {
					dialog, pid = dlg, int(apppid)
					return true
				}
			}
		}
		return false
	}).Within(30*time.Second).ProbeEvery(250*time.Millisecond).
		Should(BeTrue(), "no login dialog asking for %v", field)
	return dialog, pid
}

// answerLogin enters answer into the login dialog asking for field, and
// confirms the dialog.
func (d *desktop) answerLogin(field types.GomegaMatcher, answer string) {
	GinkgoHelper()
	dialog, pid := d.loginDialog(field)
	Expect(dialog.mustFind("text box", field).setText(answer)).To(Succeed())
	closeLogin(dialog, pid, "OK")
}

// cancelLogin cancels the login dialog asking for field.
func (d *desktop) cancelLogin(field types.GomegaMatcher) {
	GinkgoHelper()
	dialog, pid := d.loginDialog(field)
	closeLogin(dialog, pid, "Cancel")
}

// logIn answers the plugin's login dialogs with the fake device's user and
// password.
func (d *desktop) logIn() {
	GinkgoHelper()
	d.answerLogin(askingUsername, iedUser)
	d.answerLogin(HavePrefix("Password of "+iedUser+" on "), iedPassword)
}

// askingUsername matches the field of the login dialog asking for the
// username.
var askingUsername = ContainSubstring("Username:")

// closeLogin presses the specified button of the login dialog shown by the
// zenity process with the specified PID, and waits for zenity to end, so that
// later lookups can't find this dialog anymore.
func closeLogin(dialog accessible, pid int, button string) {
	GinkgoHelper()
	Expect(dialog.mustFind("button", Equal(button)).press()).To(Succeed())
	Eventually(func() error {
		_, err := os.Stat(fmt.Sprintf("/proc/%d", pid))
		return err
	}).Within(10 * time.Second).ProbeEvery(100 * time.Millisecond).
		Should(MatchError(os.ErrNotExist))
}

// captureAndStop waits for cli to capture packets into out, and then stops it.
func captureAndStop(ctx context.Context, cli *gexec.Session, out string) {
	GinkgoHelper()
	awaitPackets(ctx, out)
	cli.Interrupt()
	Eventually(cli).WithTimeout(10 * time.Second).Should(gexec.Exit(0))
}

var _ = Describe("Industrial Edge device login", Label("ied"), func() {

	var (
		d         *desktop
		dev       *fakeied.Device
		edgeshark string // URL of Edgeshark on the fake device
	)

	BeforeEach(func() {
		d = newDesktop()
		d.startKeyring()
		dev, edgeshark = newFakeIED()
	})

	// loginByReloading logs in when reloading the container list, returning
	// the --container value of the named target.
	loginByReloading := func(name string, args ...string) string {
		GinkgoHelper()
		reload := d.runExtcap(reloadArgs(edgeshark, append([]string{"--showcontainers"}, args...)...)...)
		d.logIn()
		Eventually(reload).WithTimeout(30 * time.Second).Should(gexec.Exit(0))
		return containerValue(reload.Out.Contents(), name)
	}

	It("logs in when reloading the containers, and keeps the login for capturing", func(ctx context.Context) {
		const name = "cshargextcap-e2e-ied-login"
		newTarget(ctx, name, pingScript)
		container := loginByReloading(name)

		By("capturing in a new plugin process without logging in again")
		out := newCaptureFile()
		// A login dialog would block the capture, so that no packets arrive.
		captureAndStop(ctx, d.runExtcap(captureArgs(edgeshark, container, out)...), out)
		Expect(fields(out, "icmp", "frame.number")).NotTo(BeEmpty())
		Expect(dev.Logins()).To(Equal(1))
	})

	It("lists only the login placeholder when the user cancels logging in", func() {
		reload := d.runExtcap(reloadArgs(edgeshark, "--showcontainers")...)
		d.cancelLogin(askingUsername)
		Eventually(reload).WithTimeout(30 * time.Second).Should(gexec.Exit(0))
		values := regexp.MustCompile(`(?m)^value .*$`).FindAllString(string(reload.Out.Contents()), -1)
		Expect(values).To(ConsistOf(ContainSubstring("{display=" + loginRequired + "}")))
		Expect(dev.Logins()).To(BeZero())
	})

	It("logs in again instead of failing when the device ends the login session early", func(ctx context.Context) {
		const name = "cshargextcap-e2e-ied-ended"
		newTarget(ctx, name, pingScript)
		container := loginByReloading(name)
		dev.EndSessions()

		By("capturing with the stored token that the device now answers with 500")
		out := newCaptureFile()
		capture := d.runExtcap(captureArgs(edgeshark, container, out)...)
		d.logIn()
		captureAndStop(ctx, capture, out)
		Expect(dev.Logins()).To(Equal(2))
	})

	It("logs in again silently with a remembered password", func(ctx context.Context) {
		const name = "cshargextcap-e2e-ied-remember"
		newTarget(ctx, name, pingScript)
		container := loginByReloading(name, "--remember-ied-password")
		dev.EndSessions()

		By("capturing without asking")
		out := newCaptureFile()
		captureAndStop(ctx, d.runExtcap(captureArgs(edgeshark, container, out, "--remember-ied-password")...), out)
		Expect(dev.Logins()).To(Equal(2))
	})

	It("captures via a packetflix: URL, logging in once", func(ctx context.Context) {
		const name = "cshargextcap-e2e-ied-pfurl"
		newTarget(ctx, name, pingScript)
		u := Successful(url.Parse(edgeshark))
		out := newCaptureFile()
		capture := d.runExtcap("--capture", "--extcap-interface=packetflix", "--fifo="+out,
			"--url=packetflix:ws://"+u.Host+u.Path+"/capture?nif=lo&container="+
				url.QueryEscape(`{"name":"`+name+`","type":"docker"}`))
		d.logIn()
		captureAndStop(ctx, capture, out)
		Expect(capinfos(out)).To(ContainSubstring("container-name: " + name))
		Expect(dev.Logins()).To(Equal(1))
	})

	It("lists the login placeholder in Wireshark until the user logs in", func(ctx context.Context) {
		const name = "cshargextcap-e2e-ied-gui"
		newTarget(ctx, name, pingScript)
		d.startWireshark()
		dialog := d.openExtcapOptions("mobyshark")
		Expect(dialog.mustFind("label", Equal("Docker host URL")).next().setText(edgeshark)).To(Succeed())
		containers := dialog.mustFind("label", Equal("Containers")).next()
		refresh := containers.mustFind("push button", Equal("refresh"))

		By("cancelling the login")
		Expect(refresh.press()).To(Succeed())
		d.cancelLogin(askingUsername)
		Eventually(func() []string { return names(containers.findAll("list item")) }).
			Within(30 * time.Second).ProbeEvery(500 * time.Millisecond).
			Should(Equal([]string{loginRequired}))

		By("reloading and logging in")
		Expect(refresh.press()).To(Succeed())
		d.logIn()
		Eventually(func() []string { return names(containers.findAll("list item")) }).
			Within(30 * time.Second).ProbeEvery(500 * time.Millisecond).
			Should(ContainElement(name))
		Expect(dev.Logins()).To(Equal(1))
	}, SpecTimeout(3*time.Minute))

})
