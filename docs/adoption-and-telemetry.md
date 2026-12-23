# Adoption and telemetry

## Networking and identity

UniFi Protect discovers AI Key devices using UDP broadcast on port `10001`. That is a different product and protocol from this **UniFi Network** switch adapter. This adapter does not implement Protect discovery or UDP `10001` broadcast, so Protect-specific discovery firewall rules should not be copied here.

For this adapter:

- Keep `DEVICE_MAC` set to the Dell's real, stable management-interface MAC, and `DEVICE_IP` set to its real management IP. Do not generate a different MAC on restart or reuse an identity/state volume for another switch. UniFi Protect's device MAC restrictions are Protect-specific and do not establish that a Dell MAC should be changed for UniFi Network.
- The adapter initiates HTTP inform POSTs to `UNIFI_CONTROLLER_URL` (normally TCP `8080`). For routed VLANs, the adapter host/container must have a route to the controller and the firewall must permit this outbound connection and its return traffic. The controller must also be able to route to the Dell management IP reported in the payload.
- Docker bridge networking is sufficient for the outbound HTTP request in this prototype; host networking, `macvlan`, and UDP broadcast relays are not required just to send the inform. Do not use a container-only IP as `DEVICE_IP`.
- The report currently includes `connect_request_ip=DEVICE_IP` and `connect_request_port=36800`, but this prototype does not listen on port `36800`. Whether the UniFi Network version/model being tested requires a callback or discovery flow on that port is unverified. If adoption stalls despite successful HTTP informs, confirm the required callback behavior and port for that controller version before opening additional firewall access or implementing a listener.

Verify basic routed reachability from the Docker host with `nc -vz <controller-ip> 8080` (or the platform equivalent). A successful TCP check proves only network reachability; the adapter's `pending adoption` HTTP 404 is stronger evidence that an inform reached the controller, but still does not prove that the reported identity is reachable for any callback or that adoption will succeed.

The adapter checks in every 3 seconds and polls SNMP at the full-report interval (one minute by default). After the first successful SNMP poll, each inform includes the most recent port and LLDP telemetry; a new snapshot replaces it after the next successful poll. An HTTP 404 is logged as a pending-adoption response. State, including the AES key, is written to a Docker volume with restrictive permissions. Keep that volume private and do not share it between devices.

Testing locally sends real inform packets to the configured UniFi controller. A `pending adoption` 404 confirms the controller endpoint is reachable and has seen the device; it does **not** prove adoption or model compatibility. Use a disposable test identity/controller first, and stop with Ctrl+C.

Only authenticated reply fields `authkey`, `state` (0 or 2), and `cfgversion` are applied; `authkey` and `cfgversion` may be top-level or in UniFi's newline-delimited `mgmt_cfg`. Receiving a valid new auth key marks the adapter adopted. Other reply fields are ignored; no UniFi setting is translated into a Dell command.

## SNMP and port telemetry

SNMP polling is read-only and uses SNMPv2c over UDP port 161. Interface state, administrative enablement, negotiated speed, byte counters, LLDP neighbors on operationally-up ports, and dynamically learned Q-BRIDGE MAC entries are refreshed with each poll and included in every inform after the first successful poll. LLDP entries identify directly connected neighbors; the MAC table can also contain devices reachable through them. On LLDP ports, a matching chassis MAC is ordered first in the port MAC table; other learned entries are retained and sorted by VLAN/MAC. FDB status uses GETNEXT because the Dell can time out on bulk walks of that table. If the switch does not return FDB status, the adapter logs a warning and includes resolvable nonzero-port FDB entries, which may include static entries. If a poll fails, the adapter logs the error and retains the last successful snapshot until a new poll succeeds. SNMP credentials are never logged. Community strings are sent unencrypted by SNMPv2c; restrict the switch's read-only community to the adapter's source IP and keep it on a trusted management network.

## Link aggregation

LAG membership is read from aggregate interfaces and the SNMP interface stack. Members and their speeds are reported to UniFi alongside their individual LLDP neighbors. MACs learned on the logical LAG or its members are combined in the primary member's MAC table; duplicate MAC/VLAN pairs are reported once, and individual members retain their own learned entries. When available, Dell's port-channel ID and explicit member relationships are also reported. When Dell's LACP actor state is available, a member is reported active only when it is synchronized, collecting, and distributing; otherwise its active status is omitted. If LAG polling fails, the adapter logs a warning and retains the last successful membership. For all models, the adapter reports the ECS profile's capacity of 54 aggregation sessions; this is not a verified Dell or other UniFi model limit. UniFi may derive its Aggregate Ports display from controller configuration rather than device reports, so these read-only fields may not populate it. UniFi configuration changes do not configure the Dell.

## Transceivers and uplink

When available, Dell's SNMP transceiver table supplies presence, media compliance, vendor, part number, serial, temperature, voltage, bias current, and TX/RX optical power. Sensor values are omitted when unavailable; passive DACs reporting zero for all electrical sensors without optical power are treated as having no diagnostics. UniFi's scalar power and current fields use lane 1 for multi-lane modules. UniFi's display of these fields depends on the controller and model.

Set `UPLINK_PORT` to the Dell's physical port connected to the upstream UniFi device, for example `UPLINK_PORT=51` for `1/51/1`. Only that port is marked as an uplink, and only while its operational state is up. With SNMP enabled and `UPLINK_PORT` unset, no port is marked as an uplink; LLDP neighbors alone do not establish which direction is upstream.

Without usable SNMP transceiver data, the legacy `sfp_found` value follows link state and is not reliable evidence of a module.
