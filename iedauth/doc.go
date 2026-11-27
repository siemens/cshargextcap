/*
Package iedauth logs in to Industrial Edge Devices (IEDs) when their reverse proxy
asks for it, so that the extcap can reach capture services behind an IED's
secured app routes.

[Authenticator.Do] is the single entry point: it runs a request to the capture
service, passing it the stored “authToken” cookie, if any. When the device
rejects the request, Do logs in using “POST /device/edge/api/v2/login/direct”
and runs the request exactly once more with the new cookie. Do logs in
silently with a stored password first, if there is one, and otherwise asks the
user through a [Prompter].

Do recognises a device's rejection as follows:
  - a 401 without a “WWW-Authenticate” header from a device that either has a
    stored login or answers the public OIDC providers API; other 401s fail
    without asking the user.
  - a 500 for a request that carried a stored token, if the same request
    without the cookie then gets the device's 401, as IEDs answer expired
    tokens with 500.

Stored logins are kept per device origin in a [Store], such as the OS
keychain. Their expiry time is converted to the PC's clock using the login
response's “Date” header, and Do logs in again shortly before a stored token
expires.

Parallel extcap processes coordinate logins to the same device using a lock
file in the user's cache directory: only one process at a time logs in, and
the others then use its token.
*/
package iedauth
