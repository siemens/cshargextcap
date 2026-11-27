<img align="right" width="100" height="100" src="../images/csharg-icon-100x100-ltr.png" style="padding: 0 0 1ex 0.8em">

[![Siemens](https://img.shields.io/badge/github-siemens-009999?logo=github)](https://github.com/siemens)
[![Industrial Edge](https://img.shields.io/badge/github-industrial%20edge-e39537?logo=github)](https://github.com/industrial-edge)
[![Edgeshark](https://img.shields.io/badge/github-Edgeshark-003751?logo=github)](https://github.com/siemens/edgeshark)

# Capturing via `packetflix:` URLs

The primary use for this external capture network interface is to click on a
capture link in your web browser ... which then hands over to Wireshark. Thus,
users typically won't interact directly with this specific network interface.

![Web-based Capture Start](../images/cs-packetflix-defaulttab.png)

The only interesting parameter here is a `packetflix:` URL. It's a new URL
scheme registered to start Wireshark and then trigger this external capture
plugin. When installing the ClusterShark extcap plugin via its Windows
installer, then the necessary system registration will be done automatically.

> **🛈** A `packetflix:` URL addresses a capture service and specifies the
> information necessary to capture from a (set of) network interface(s) inside a
> pod, container, et cetera.

When the capture service is Edgeshark on an Industrial Edge device, the plugin
may ask you to [log in to the device](manual-iedlogin.md) when the capture
starts.

## Proxy Setup

Unless you really need to traverse a (company) proxy in order to connect to your
container host, stay with the default settings out of the box: "Disable proxies"
is ticked.

![Proxy Tab](../images/cs-packetflix-proxytab.png)

1. **Disable proxies** simply means: ignore any system settings and directly
   connect to the container host services. In particular, don't let system-wide
   proxy configuration interfere with your proper local setup.

   Untick _Disable proxies_ only when you need to access remote container hosts
   via (company) proxies. Make sure that your (company) proxies correctly support Websocket operations.

2. If you don't fill in any information here, then the system/user settings will
   be taken.
   
   You can selectively override the system/user proxy settings by filling in the
   empty input fields with the required information.

   Besides HTTP(S) proxies, SOCKS5 proxies are supported too: simply enter a
   `socks5://host:port` URL (optionally with `user:password@`) into the "HTTP
   proxy" field for `packetflix:ws:` URLs, or the "HTTPS proxy" field for
   `packetflix:wss:` URLs.

   > **⚠** The Golang HTTP/Websocket libraries we must rely on currently on
   > Windows only take notice the proxy environment variables on Windows, but
   > not of any registry settings.

## Advanced Setup

The "Advanced" tab sets the **Service timeout** in seconds (default: 30). It
limits the time for establishing a capture connection. Increase it when reaching
the capture service is slow, such as via slow or congested links; a timeout of 0
means the default.

**Remember Industrial Edge device passwords** keeps your device password in
the OS keychain, so that the plugin logs in again without asking once the
device has ended your login session; see [Remembering
Passwords](manual-iedlogin.md#remembering-passwords). Off by default.
