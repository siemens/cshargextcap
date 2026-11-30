# Development

## Building

- `make cshargextcap` builds the plugin binary for your local system.
- `make dist-build` builds snapshot packages and archives into the `dist/`
  directory: the Windows installers, the Linux apk, deb, and rpm packages, and
  the macOS archives. Building the Windows installer needs `makensis`, which the
  dev container provides; without it, Docker is used instead.
- `make dist-test` installs the Linux packages in distro containers to check
  them, and `make dist` does both.
- `make macos-packetflix-handler` builds the macOS `packetflix:` URL handler
  app into `dist/packetflix-handler.zip`.

## Testing

Run the unit tests sequentially, with the race detector, both as non-root and
as root, as some tests only run as root:

```bash
go test -race -p 1 ./...
go test -race -p 1 -exec 'sudo' ./...
```

The end-to-end tests in [e2e](https://github.com/siemens/cshargextcap/tree/main/e2e)
are opt-in: they deploy Ghostwire and Packetflix, run the plugin the way
Wireshark does, and drive Wireshark's and Firefox's GUI on a headless desktop.
They need the tools that the dev container's "sharking" feature installs.

```bash
make e2e
# only the Industrial Edge login tests
go test -v -race -p 1 ./e2e/... -ginkgo.label-filter='e2e && ied'
```

## Testing Logins Without a Secured Device

The [fakeied](https://github.com/siemens/cshargextcap/tree/main/cmd/fakeied)
command runs a fake Industrial Edge device in front of a Packetflix service,
requiring logins like a device's secured app route, for manually testing
logins on Windows, macOS, and Linux:

```bash
go run ./cmd/fakeied --upstream http://127.0.0.1:5001 --listen :8080
```

Then enter `http://<host>:8080/edgeshark` as the Docker host URL in Wireshark,
and log in as user `edge` with password `edge` (see `--help` for changing
them, and for requiring a verification code). Sending `SIGHUP` to `fakeied`
ends all login sessions, so that the plugin's stored token gets answered with
500, as when a device ends login sessions early. The end-to-end tests labelled
`ied` use the same fake device.

## Documentation

This documentation lives in the
[_docs](https://github.com/siemens/cshargextcap/tree/main/_docs) directory
as a [docsify](https://docsify.js.org) site. The dev container serves it on
port 3300, reloading the browser on changes.

The [docs](https://github.com/siemens/cshargextcap/blob/main/.github/workflows/docs.yaml)
workflow publishes the documentation on GitHub Pages whenever changes to it
reach the `main` branch; the repository's Pages source needs to be set to
"GitHub Actions" for this.
