// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

/*
Package keychain keeps the logins to Industrial Edge devices in the OS keychain
of the user, implementing [iedauth.Store]. [New] returns the keychain of the
OS:

  - Linux: the Secret Service of the desktop, such as GNOME Keyring or KDE
    Wallet, on the D-Bus session bus. New logins go into the default keyring,
    usually the “login” keyring that the desktop unlocks when the user logs
    in.
  - macOS: generic passwords in the user's login keychain, using the
    Security framework.
  - Windows: generic credentials in the Credential Manager.
  - other OSes: nothing gets stored, see [iedauth.NopStore].

The keychain entries use the store key, that is, the device origin, such as
“https://ied.example:443”, and the service “github.com/siemens/cshargextcap”.
Users find and delete them as follows:

  - Linux: label “Industrial Edge device login for https://ied.example:443
    (github.com/siemens/cshargextcap)”, with the attributes “service” set to
    the service and “account” to the device origin, such as in GNOME's
    “Passwords and Keys” app, or using “secret-tool search service
    github.com/siemens/cshargextcap”.
  - macOS: the same label, with the service and the device origin as the
    account, such as in the “Keychain Access” app.
  - Windows: generic credential
    “github.com/siemens/cshargextcap:https://ied.example:443” in the Control
    Panel's Credential Manager.

Without a usable keychain, the store methods fail, such as on Linux without
a session bus or Secret Service, or when the user doesn't unlock the keychain.
The [iedauth.Authenticator] then behaves as without stored logins, and an
[iedauth.MemoryBackup] keeps the logins for the rest of the process.

# Waiting for the User

The keychain may need the user before it can answer, such as for unlocking a
locked keyring on Linux, or for allowing the access after an update of the
extcap plugin on macOS. When their context gets done, the store methods give
up waiting and return the context's error:

  - Linux: closing the D-Bus connection makes the Secret Service close its
    prompt.
  - macOS: the keychain's dialog stays open until the user answers it or the
    extcap plugin exits, which it soon does.
  - Windows: the Credential Manager never asks the user, so there is nothing
    to wait for.
*/
package keychain
