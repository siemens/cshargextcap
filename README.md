<img align="right" width="100" height="100" src="_media/csharg-icon-100x100-ltr.png" style="padding: 0 0 1ex 0.8em">

[![Siemens](https://img.shields.io/badge/github-siemens-009999?logo=github)](https://github.com/siemens)
[![Industrial Edge](https://img.shields.io/badge/github-industrial%20edge-e39537?logo=github)](https://github.com/industrial-edge)
[![Edgeshark](https://img.shields.io/badge/github-Edgeshark-003751?logo=github)](https://github.com/siemens/edgeshark)

# Containershark Extcap Plugin for Wireshark

[![PkgGoDev](https://pkg.go.dev/badge/github.com/siemens/cshargextcap)](https://pkg.go.dev/github.com/siemens/cshargextcap)
[![GitHub](https://img.shields.io/github/license/siemens/cshargextcap)](https://img.shields.io/github/license/siemens/cshargextcap)
[![build and test](https://github.com/siemens/cshargextcap/actions/workflows/buildandtest.yaml/badge.svg?branch=main)](https://github.com/siemens/cshargextcap/actions/workflows/buildandtest.yaml)
![Coverage](https://img.shields.io/badge/Coverage-94.1%25-brightgreen)

Containershark ("cshargextcap") is a [Wireshark](https://www.wireshark.org)
external capture plugin for live capturing the network traffic of containers,
pods, and other virtual IP stacks on container hosts, including Siemens
Industrial Edge devices. Together with
[Edgeshark](https://github.com/siemens/edgeshark), you capture from any
container without preparing or modifying it, straight into your desktop
Wireshark on Linux, macOS, and Windows.

```mermaid
flowchart LR
    subgraph desktop["Desktop"]
        wireshark["Wireshark"] --> cshargextcap["cshargextcap"]
    end
    cshargextcap ----> edgeshark["Edgeshark"]
```

📖 Please see the **[cshargextcap documentation](https://siemens.github.io/cshargextcap)**
for installation, capturing, and the technical details.

## Installation

- [Windows](https://siemens.github.io/cshargextcap/#/install-windows) – amd64 and arm64 installers
- [Linux](https://siemens.github.io/cshargextcap/#/install-linux) – amd64 and arm64 distro packages
- [macOS](https://siemens.github.io/cshargextcap/#/install-macos) – arm64 and amd64 installer/updater script

## Edgeshark Project

The Containershark extcap plugin is part of the "Edgeshark" project that
consists of several repositories:

- [Edgeshark Hub repository](https://github.com/siemens/edgeshark) with the
  Edgeshark Industrial Edge App.
- [Ghostwire discovery service](https://github.com/siemens/ghostwire)
- [Packetflix packet streaming service](https://github.com/siemens/packetflix)
- **Containershark Extcap plugin for Wireshark**
- [csharg (CLI)](https://github.com/siemens/csharg)
- [mobydig](https://github.com/siemens/mobydig)
- [ieddata](https://github.com/siemens/ieddata)

## Contributing

Please see [CONTRIBUTING.md](CONTRIBUTING.md).

## License and Copyright

(c) Siemens AG 2023-2026

[SPDX-License-Identifier: MIT](LICENSE)
