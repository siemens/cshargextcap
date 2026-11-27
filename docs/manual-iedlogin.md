<img align="right" width="100" height="100" src="../images/csharg-icon-100x100-ltr.png" style="padding: 0 0 1ex 0.8em">

[![Siemens](https://img.shields.io/badge/github-siemens-009999?logo=github)](https://github.com/siemens)
[![Industrial Edge](https://img.shields.io/badge/github-industrial%20edge-e39537?logo=github)](https://github.com/industrial-edge)
[![Edgeshark](https://img.shields.io/badge/github-Edgeshark-003751?logo=github)](https://github.com/siemens/edgeshark)

# Logging in to Industrial Edge Devices

Edgeshark on an Industrial Edge device is reached through the device's reverse
proxy, such as at `https://<device>/edgeshark`. When the device requires a
login for Edgeshark, the plugin asks you to log in to the device, using your
device username and password, just as the device's web UI does.

Plain container hosts and Edgeshark installations without login never ask.
The plugin asks for and sends your password only to hosts that it has
identified as Industrial Edge devices; other hosts requiring authentication
fail with an error instead.

## When the Plugin Asks

- **Docker host capture**: when you click the _refresh_ button of the
  container list, and when you start a capture.
- **`packetflix:` URLs**: when the capture starts, once for both finding the
  container and capturing from it.

Once logged in, you won't be asked again until the device ends your login
session, see [Staying Logged In](#staying-logged-in).

## Login Dialogs

The plugin shows the "Edgeshark Industrial Edge Device Login" dialogs one
after another:

1. **Username**, prefilled with the username you used last for this device.
   This dialog also shows the device's message, such as how many login
   attempts remain after a wrong password.
2. **Password**.
3. **Verification code**, only when the device asks for one (two-factor
   authentication).

Empty answers are asked for again. When you enter a wrong username or
password, the plugin asks again, showing the device's message. After too many
failed attempts, the device locks your user, and the plugin reports the
device's message instead of asking again.

When you **cancel** a dialog:

- the container list shows only "⚠ login required – click Reload data"; click
  the _refresh_ button to log in again.
- a starting capture fails, and Wireshark shows the error.

Stopping a capture in Wireshark also closes any open login dialog.

> **🛈** If you log in to your device only through single sign-on (an external
> identity provider), you need a local device user with a password for
> capturing: the plugin logs in like the device's login page does, using a
> username and password.

## Staying Logged In

After logging in, the plugin keeps the device's login in your OS keychain (see
[Where Logins Are Stored](#where-logins-are-stored)) and uses it for all
further refreshes and captures, also in other Wireshark windows. Devices end
login sessions after some time, and after some time without use. The plugin
then asks you again; to keep captures from failing, it already does so shortly
before a session expires.

When several captures from the same device need a login at the same time, only
one of them asks; the others wait up to two minutes for this login, and
otherwise fail with "login in progress in another window".

### Remembering Passwords

Tick **Remember Industrial Edge device passwords** in the "Advanced" tab of the
capture configuration to have the plugin also keep your password in the OS
keychain. It then logs in again without asking whenever the device has ended
your login session. If the device rejects the stored password, such as after
you've changed it, the plugin forgets it and asks you again. Verification
codes are never stored: if the device asks for one, you're asked only for the
code.

This option is off by default. After unticking it, the plugin forgets the
stored password with its next login.

## Where Logins Are Stored

The plugin keeps one entry per device in your OS keychain, holding your
username, the device's access token and its expiry time, and only when
remembering passwords, your password. Delete an entry to have the plugin ask
you again. The entries are named after the device, such as
`https://<device>:443`, and the service `github.com/siemens/cshargextcap`:

- **Linux**: the desktop's keyring (Secret Service), such as GNOME Keyring or
  KDE Wallet, in your default keyring. The entries are labelled "Industrial
  Edge device login for https://&lt;device>:443
  (github.com/siemens/cshargextcap)"; find them in GNOME's "Passwords and Keys"
  app, or in a terminal:
  ```bash
  secret-tool search service github.com/siemens/cshargextcap
  secret-tool clear service github.com/siemens/cshargextcap account https://<device>:443
  ```
  When your keyring is locked, the keyring asks you to unlock it, both for
  reading and for storing a login. If you don't unlock it, the plugin asks for
  the device login instead, keeping it only until the plugin ends.
- **macOS**: your login keychain, with the same labels; find them in the
  "Keychain Access" app. After updating the plugin, macOS may ask whether
  `cshargextcap` may access its keychain entry; choose "Always Allow".
- **Windows**: the Credential Manager, as the generic credentials
  `github.com/siemens/cshargextcap:https://<device>:443`, in Control Panel's
  "Credential Manager" under "Windows Credentials".

Without a usable keychain, such as on a Linux system without desktop keyring,
the plugin keeps logins only until it ends. As Wireshark starts the plugin
anew for every refresh and capture, you're then asked each time, and
remembering passwords has no effect.

### Linux Without Desktop Keyring

Some Linux systems have no desktop keyring, such as Ubuntu on Windows (WSL),
or desktops without GNOME Keyring or KDE Wallet. To have the plugin keep your
logins there, install GNOME Keyring and the "Passwords and Keys" app, for
instance on Debian and Ubuntu:

```bash
sudo apt install gnome-keyring seahorse libsecret-tools
seahorse &
```

In "Passwords and Keys", add a new "Password keyring" named `login` with a
password of your choice, and set it as default keyring by right-clicking it.
Then refresh the container list once more and log in; the capture then
doesn't ask anymore, and `secret-tool search service
github.com/siemens/cshargextcap` lists the stored login.

With [debug logging](manual.md#troubleshooting), the plugin logs why it can't
use the keyring, in lines with "cannot read stored login" or "cannot store
login":

| Logged error | Meaning |
|---|---|
| `cannot connect to D-Bus session bus` | no D-Bus session bus, such as in a plain terminal session |
| `cannot open Secret Service session` | no keyring service, such as GNOME Keyring, is installed |
| `no default keyring` | the keyring service runs, but has no default keyring yet |
| `keyring prompt dismissed` | the keyring is locked and you didn't unlock it |

## Linux: Dialog Programs

On Linux, the login dialogs need one of these programs: `zenity` (GNOME and
most other desktops), its look-alikes `qarma` or `matedialog`, or `kdialog`
(KDE Plasma). Without any of them, logging in fails with "no login dialog
available: install zenity, or kdialog on KDE Plasma desktops".

The rpm package installs `zenity` on GNOME desktops automatically; the deb
package only suggests `zenity` or `kdialog`. Otherwise, install one yourself,
for instance:

```bash
sudo apt install zenity      # Debian, Ubuntu
sudo dnf install zenity      # Fedora, AlmaLinux
sudo apk add zenity          # Alpine
sudo pacman -S zenity        # Arch
```

## Device Certificates

Industrial Edge devices often use certificates that your system doesn't
trust, so that connecting fails for both capturing and logging in. Either make
your system trust the device's certificate, or tick "⚠INSECURE⚠ Skip server
certificate validation", which then applies to logging in too.

## Troubleshooting

With [debug logging](manual.md#troubleshooting) enabled, the plugin logs its
login steps, such as when a device requires a login and until when a login is
valid. It never logs passwords, verification codes, or access tokens.
