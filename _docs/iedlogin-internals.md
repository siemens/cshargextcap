# Industrial Edge Login

When Edgeshark runs behind the reverse proxy of an Industrial Edge device, the
device may require a login for Edgeshark's app route. The plugin then logs in
on demand, see the
[iedauth](https://pkg.go.dev/github.com/siemens/cshargextcap/iedauth)
package. Discovering and capturing
both run their requests to the capture service through
`Authenticator.Do`, which first sends the request with the device's stored
`authToken` cookie, if any. Only when the device rejects the request, it logs
in and sends the request exactly once more with the new token.

```mermaid
sequenceDiagram
    actor user
    participant cshargextcap as cshargextcap<br/>«extcap plugin»
    participant keychain as OS keychain
    participant IED as Industrial Edge device<br/>«reverse proxy»
    participant Edgeshark as Edgeshark<br/>«app»

    cshargextcap->>keychain: get login for device
    keychain-->>cshargextcap: none (or expired)
    cshargextcap->>IED: GET /edgeshark/discover/...
    IED-->>cshargextcap: 401 (without WWW-Authenticate)
    cshargextcap->>IED: GET /device/edge/auth/api/v1/oidc-providers
    IED-->>cshargextcap: 200 {"data":[...]}
    Note over cshargextcap: it's an Industrial Edge device<br/>lock the device for this user
    cshargextcap->>keychain: get login for device (again)
    keychain-->>cshargextcap: none
    cshargextcap->>user: login dialogs: username, password<br/>(verification code)
    user-->>cshargextcap: credentials
    cshargextcap->>IED: POST /device/edge/api/v2/login/direct
    IED-->>cshargextcap: 200 {accessToken, expiresAt}
    cshargextcap->>keychain: store login
    Note over cshargextcap: unlock the device
    cshargextcap->>IED: GET /edgeshark/discover/...<br/>Cookie: authToken=...
    IED->>Edgeshark: GET /discover/...
    Edgeshark-->>IED: discovery results
    IED-->>cshargextcap: discovery results
```

- **Telling devices apart:** only a 401 without a `WWW-Authenticate` header
  from a host with a stored login, or answering the device's public OIDC
  providers API, counts as an Industrial Edge device asking for its login.
  Other hosts' 401s fail without asking, so the plugin never sends passwords
  to them.
- **Expired tokens:** devices answer expired tokens with 500 instead of 401.
  After a 500 for a request with a stored token, the plugin sends the request
  once more without the cookie; only when the device then answers with its
  401, the plugin logs in. To avoid this detour, the plugin converts the
  token's expiry to the PC's clock using the login response's `Date` header,
  and logs in again 5 minutes before the token expires.
- **Parallel logins:** a per-device file lock in the user's cache directory
  keeps parallel plugin processes from asking for the same device's login at
  the same time. After getting the lock, the plugin reads the keychain once
  more, as another process might have logged in meanwhile.
- **Remembered passwords:** with "Remember Industrial Edge device passwords",
  the plugin first tries the stored password once, without asking, and only
  then shows the login dialogs.
- **Login dialogs** are native dialogs
  ([iedauth/dialog](https://pkg.go.dev/github.com/siemens/cshargextcap/iedauth/dialog)):
  zenity or kdialog on Linux, Win32 dialogs on Windows, and NSAlert on macOS.
  They show on the plugin's main goroutine, and close when Wireshark stops the
  capture. On Windows, Wireshark starts extcap plugins with startup
  information hiding their windows, which Windows also applies to the first
  login dialog; the plugin thus shows its login dialogs once more and brings
  them to the front.
- **Keychains**
  ([iedauth/keychain](https://pkg.go.dev/github.com/siemens/cshargextcap/iedauth/keychain)):
  the Secret Service on Linux, the login keychain on macOS, and the Credential
  Manager on Windows; the logins are additionally kept in memory for the rest
  of the plugin process, in case the keychain is unavailable.

For testing logins without a device requiring them, see [Testing Logins
Without a Secured Device](development?id=testing-logins-without-a-secured-device).
