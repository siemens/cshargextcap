# Installing on macOS

Run in Terminal:

```bash
/bin/bash -c "$(curl -fsSL https://github.com/siemens/cshargextcap/releases/latest/download/macos-install-handler.sh)"
```

This installs the latest release for your user, without admin rights:

- the `cshargextcap` plugin into Wireshark's personal extcap folder
  `~/.local/lib/wireshark/extcap`,
- the `packetflix:` URL handler for [capture links](capture-url) into
  `~/Applications/packetflix-handler.app`.

Run the same command again to upgrade. It also replaces older installations
that put the plugin into `Wireshark.app` and the handler into `/Applications`.
Restart Wireshark afterwards if it was running.

To uninstall, delete `~/Applications/packetflix-handler.app` and
`~/.local/lib/wireshark/extcap/cshargextcap`.

## Check Your Installation

[Check Your Installation](_partials/check-installation.md ':include')
