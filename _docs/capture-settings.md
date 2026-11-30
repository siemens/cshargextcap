# Capture Settings

Both capture interfaces, "Docker host capture" and "packetflix", have the same
"Proxy" and "Advanced" tabs in their configuration dialogs.

## Proxy Setup

Unless you really need to traverse a (company) proxy in order to connect to your
container host, there's a good reason to go with the default settings out of the
box to minimize proxies breaking things: "Disable proxies" is ticked.

![Proxy Tab](_images/cs-docker-proxytab.png ':class=scrshot')

1. **Disable proxies** simply means: ignore any system settings and directly
   connect to the container host services. In particular, don't let system-wide
   proxy configuration interfere with your proper local setup.

   Untick _Disable proxies_ only when you need to access remote container hosts
   via (company) proxies. Make sure that your (company) proxies correctly
   support Websocket operations.

2. If you don't fill in any information here, then the system/user settings will
   be taken.

   You can selectively override the system/user proxy settings by filling in the
   empty input fields with the required information.

   Besides HTTP(S) proxies, SOCKS5 proxies are supported too: simply enter a
   `socks5://host:port` URL (optionally with `user:password@`) into the "HTTP
   proxy" field for `http:` Docker host URLs and `packetflix:ws:` URLs, or the
   "HTTPS proxy" field for `https:` Docker host URLs and `packetflix:wss:`
   URLs.

   > [!WARNING] On Windows, the Golang HTTP/Websocket libraries we rely on only
   > take notice of the proxy environment variables, but not of any registry
   > settings.

## Advanced Setup

The "Advanced" tab sets the **Service timeout** in seconds (default: 30). It
limits the time for establishing a capture connection, and for "Docker host
capture" also for discovering the containers when refreshing the list. Increase
it when reaching your container host is slow, such as via slow or congested
links; a timeout of 0 means the default.

**Remember Industrial Edge device passwords** keeps your device password in
the OS keychain, so that the plugin logs in again without asking once the
device has ended your login session; see [Remembering
Passwords](iedlogin?id=remembering-passwords). Off by default.

## Container Details in Capture Files

An innovative new feature of Containershark is including information about the
source of the capture into your packet captures, which will be stored also in
your capture files. This is something that to our knowledge no capture tool
currently supports, except for Containershark. These details are:

- name of container and type of container,
- container host name ("node name") where the container is running.

To see this information, click on the "notebook" icon in Wireshark's status bar.

![Wireshark Status Bar](_images/cs-capture-statusbar.png ':class=scrshot')

This will open the (probably rather lesser-known) _Capture File Properties_
dialog. In the bottom part of this dialog, you'll find the new information added
to the _Capture file comments_.

![Capture File Properties](_images/cs-capture-properties.png ':class=scrshot')
