// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

/*
Package fakeied provides a fake Industrial Edge device for testing logins:
a reverse proxy in front of a capture service, such as Edgeshark's Packetflix,
that requires logging in, like a device's secured app route does.

A [Device] answers the device API parts that logging in needs, following the
behavior of real devices (IEVD 1.28):

  - POST /device/edge/api/v2/login/direct logs in with username, password, and
    optionally a verification code, returning an access token and its expiry
    time; failed logins get a 400 with the device's error codes and messages.
  - GET /device/edge/auth/api/v1/oidc-providers answers publicly, telling that
    this is an Industrial Edge device.
  - requests to the app route, such as /edgeshark/..., need the access token in
    the “authToken” cookie; without a known token, the device answers 401
    without a “WWW-Authenticate” header, and for tokens of ended login
    sessions, it answers 500 instead of 401. Otherwise, it forwards the
    request to the capture service, without the app route prefix, also
    upgrading to WebSocket connections for capturing.

Tests use [Device.EndSessions] to make the device end all login sessions
before their announced expiry, and [Device.Logins] to count logins. The
fakeied command runs a Device for manual tests.
*/
package fakeied
