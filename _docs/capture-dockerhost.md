# Capturing in Wireshark

Pick the container to capture from right in Wireshark, using the "Docker host
capture" interface:

1. Click on the **⚙/"gear" icon** next to **"Docker host capture"** in the list
   of available network interfaces. This brings up the configuration dialog for
   capturing a standalone container host.

   > [!WARNING] **Do not double-click on the network interface text.** This will
   > _restart_ instead the previous capture, and since there wasn't one yet, it
   > will fail.

   ![Container Host Dialog](_images/cs-docker-defaulttab.png ':class=scrshot')

2. **enter the URL** of your container host into the "Docker host URL" field:
   its IP address or DNS name, and port `:5001` for a default Edgeshark
   deployment, such as `http://192.168.1.2:5001` (note HTTP, not HTTPS). For
   Edgeshark on an Industrial Edge device, enter `https://<device>/edgeshark`
   instead; the plugin then may ask you to [log in to the device](iedlogin).

3. **click the _refresh_ button** in order to fetch or update the list of the
   available containers on this host. This will list _all_ containers, even
   those from Docker-in-Docker and Docker-side-by-side-Docker setups.

   > [!NOTE] Due to the UI restrictions for Wireshark extcap plugins we cannot
   > automatically update the list of containers.

4. **choose your container** from the _Containers_ drop-down list.

5. **click the _Start_ button** to start the remote packet capture from your
   pod.

Wireshark will now switch into its main view and connect to your container host
in the background. You should then see live packets flowing in as soon as they
are captured from your container.

## More Capture Configuration

The capture configuration dialog has some more things on offer: filtering the
list of "containers" to show only containers, processes with virtual IP stacks,
et cetera. Or avoiding promiscuous mode when capturing.

### Filter Pod/Container List

You can filter the list of "containers" for different types of _things_ having
their own virtual IP stacks. The "pod" filter option works great when working
with [KinD](https://github.com/kubernetes-sigs/kind) test deployments.

![Container Filters](_images/cs-docker-defaulttab-filters.png ':class=scrshot')

1. **pods:** show pods by namespace/name, as opposed to individual containers.
   When capturing from a standalone container host, this defaults to "off".
   However, there are special use cases where switching showing pods on actually
   makes sense, such as when working locally on an headless Kubernetes node, et
   cetera.
2. **standalone containers:** shows containers **which are not part of a pod**
   (Docker, containerd, ...). This defaults to "on" when capturing from
   standalone container hosts.
3. **processes:** shows processes with their own virtual IP stacks (Linux
   network namespaces), which are neither inside pods nor containers. Defaults
   to "off".
4. **process-less IP stacks:** a fancy name for Linux network namespaces without
   any process attached to them. Defaults to "off".

### Promi(scuous) Mode

By default, when capturing the network interfaces included in a capture will be
placed into promiscuous mode for the time of the capture.

![Promi Mode](_images/cs-docker-defaulttab-noprom.png ':class=scrshot')

1. **no promiscuous mode:** check when you don't _need_ promiscuous mode when
   capturing.

> [!WARNING] Disabling promiscuous mode cannot be _enforced_, but only _requested_.
> If for some reason (such as another parallel capture or system configuration)
> a network interface is already in promiscuous mode, then it will stay in this
> mode, even with the option checked in the configuration dialog.

For the "Proxy" and "Advanced" tabs, see [Capture Settings](capture-settings).

## UI Limitations

Due to the design of Wireshark's API with external capture plugins it is not
possible to list all available containers or pods in Wireshark's interface list
right on start. Also, this would slow down startup massively. Finally, the
Wireshark user interface lacks any dynamic filtering or search means, so we
unfortunately cannot offer such UX features.

> [!NOTE] Wireshark creates the UI for our capture plugin and unfortunately
> we're therefore (quite) limited to what Wireshark has on offer. Please don't
> create UI/UX feature requests as we don't have any control over Wireshark's
> UI – with the exception of our _own_ bugs: please create issues for them in
> this project's [issue tracker](https://github.com/siemens/cshargextcap/issues).
