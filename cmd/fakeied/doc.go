// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

/*
Command fakeied runs a fake Industrial Edge device in front of a capture
service, such as Edgeshark's Packetflix, for manually testing the logins of the
cshargextcap plugin, such as its login dialogs on Windows and macOS. See
package [github.com/siemens/cshargextcap/internal/fakeied] for its behavior.

	go run ./cmd/fakeied --upstream http://127.0.0.1:5001 --listen :8080

Then enter http://<host>:8080/edgeshark as the “Docker host URL” in Wireshark's
“Docker host capture” options, and log in with the user and password (by
default “edge” and “edge”). Sending SIGHUP to fakeied ends all login sessions,
so that the plugin finds its stored access token rejected with 500, as with
devices ending login sessions early.
*/
package main
