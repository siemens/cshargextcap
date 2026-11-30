# Capturing from Edgeshark's Web UI

The quickest way to capture: in Edgeshark's web UI, click the "fin" capture
button ➊ of a container. Your web browser then asks to open the `packetflix:`
link with Wireshark; confirm with "Open Link" ➋.

![Click the Fin!](_images/gw-fin-ui.png ':class=scrshot')

Wireshark starts and you're live capturing right away.

![Live capture in Wireshark](_images/ws-pf-capture.png ':class=scrshot')

When Edgeshark runs on an Industrial Edge device, the plugin may ask you to
[log in to the device](iedlogin) when the capture starts.

## Capture Links

The capture buttons are `packetflix:` links. It's a new URL scheme registered
to start Wireshark and then trigger the "packetflix" external capture network
interface of this plugin. The Windows installer, the Linux packages, and the
macOS install script register the necessary URL handler automatically, see
[Installation](installation).

> [!NOTE] A `packetflix:` URL addresses a capture service and specifies the
> information necessary to capture from a (set of) network interface(s) inside a
> pod, container, et cetera.

Thus, you typically won't interact directly with the "packetflix" interface in
Wireshark. The only interesting parameter in its configuration dialog is the
`packetflix:` URL.

![Web-based Capture Start](_images/cs-packetflix-defaulttab.png ':class=scrshot')

For its "Proxy" and "Advanced" tabs, see [Capture Settings](capture-settings).
