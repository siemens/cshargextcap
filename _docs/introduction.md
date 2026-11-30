# Introduction

![cshargextcap logo](_images/csharg-icon-100x100-ltr.png ':no-zoom :size=100 :class=mascot')

> Quick, just get me 🚀&nbsp;**[started](installation)!**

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

## What You See Is What You Get

- Start capturing with a single click [in Edgeshark's web UI](capture-url), or
  pick the container [right in Wireshark](capture-dockerhost).

- Capture not only from containers and pods, but also from the container host
  itself, process-less network namespaces, et cetera.

- Supports stand-alone container hosts, including Siemens Industrial Edge
  devices, [logging in to them](iedlogin) when they require it.

- Available for Windows 64bit (x86, ARM), macOS (Intel, Apple Silicon), and
  Linux 64bit (x86, ARM), with .apk, .deb, and .rpm packages, as well as an
  Arch `PKGBUILD`. See [Installation](installation).

## Edgeshark Project

The Containershark extcap plugin is part of the "Edgeshark" project that
consists of several repositories:

- [Edgeshark Hub repository](https://github.com/siemens/edgeshark) with the
  Edgeshark Industrial Edge App, and the [Edgeshark
  manual](https://edgeshark.siemens.io).
- [Ghostwire discovery service](https://github.com/siemens/ghostwire)
- [Packetflix packet streaming service](https://github.com/siemens/packetflix)
- **Containershark Extcap plugin for Wireshark**
- [csharg (CLI)](https://github.com/siemens/csharg)
- [mobydig](https://github.com/siemens/mobydig)
- [ieddata](https://github.com/siemens/ieddata)
