Start Wireshark. You should now see _two_ new network interfaces in the list of
available network interfaces ➊. These "pseudo" interfaces act as _portals_ to a
potentially large number of containers even on stand-alone hosts.

![Wireshark Network Interfaces List](_images/cs-ws-interfaces.png ':class=scrshot')

> [!TIP] In case you don't see these interfaces:
> 1. make sure that in the drop-down selector "x interfaces shown, x hidden" ➋
>    you've enabled "External Capture" network interfaces.
> 2. check that you've successfully installed the plugin in Wireshark's extcap
>    folder; on macOS, that's your personal extcap folder
>    `~/.local/lib/wireshark/extcap`. On Linux, ensure that the plugin binary is
>    marked as "executable".

These two interfaces are your two ways to capture:

- **packetflix** captures from the container whose capture button you click in
  Edgeshark's web UI, see [Capturing from Edgeshark's Web UI](capture-url).
- **Docker host capture** captures from a container that you pick from a list
  in Wireshark, see [Capturing in Wireshark](capture-dockerhost).
