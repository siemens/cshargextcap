# Installing on Windows

Download the installer of the latest release for your Windows and run it:

- **x64 (amd64):** <a data-latest-asset="_windows_amd64_setup.exe" href="https://github.com/siemens/cshargextcap/releases/latest">latest release</a>
- **Arm (arm64):** <a data-latest-asset="_windows_arm64_setup.exe" href="https://github.com/siemens/cshargextcap/releases/latest">latest release</a>

The installer needs administrator rights and asks you to accept the license
before installing. Older releases are on our
[releases](https://github.com/siemens/cshargextcap/releases) page.

The installer automatically locates your Wireshark installation and also
registers the `packetflix:` URL handler for [capture links](capture-url). For
unattended installation, run it with `/S`, optionally with `/D=<Wireshark
extcap folder>`.

Uninstall via Windows' "Apps & features".

## Check Your Installation

[Check Your Installation](_partials/check-installation.md ':include')
