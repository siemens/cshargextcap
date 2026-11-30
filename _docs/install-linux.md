# Installing on Linux

## Alpine, Debian, Ubuntu, Fedora, AlmaLinux

For Alpine, Debian/Ubuntu, and Fedora/AlmaLinux (and other RHEL-compatible
distros), head over to our
[releases](https://github.com/siemens/cshargextcap/releases/latest) page and
download the package matching your CPU architecture (amd64 or arm64) and
distro package format (apk, deb, or rpm). Install the downloaded package as
usual, for instance:

```bash
sudo apt install ./cshargextcap_*_linux_amd64.deb
```

The packages also register the `packetflix:` URL handler for [capture
links](capture-url).

> [!NOTE] For [logging in to Industrial Edge devices](iedlogin), the plugin
> needs `zenity` or `kdialog` for its login dialogs, see [Linux: Dialog
> Programs](iedlogin?id=linux-dialog-programs).

## Arch

1. download `PKGBUILD` into a preferably clean directory:
   ```bash
   wget https://raw.githubusercontent.com/siemens/cshargextcap/main/packaging/aur/PKGBUILD
   ```
2. `makepkg -s -r -c` in the directory you've downloaded `PKGBUILD` into.
3. either install only the extcap plugin, or additionally the Wireshark QT
   desktop integration:
   ```bash
   # plugin only for tshark usage, without desktop Wireshark dependency
   pacman -U cshargextcap-git-cli*.zst
   # with desktop integration
   pacman -U cshargextcap-git-*.zst
   ```
4. You can later update to new releases without the need to download the
   `PKGBUILD` file again, as it will automatically build and install from the
   latest release.

## Check Your Installation

[Check Your Installation](_partials/check-installation.md ':include')
