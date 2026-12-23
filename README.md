# Dell EMC S5048F-ON UniFi adapter

This is a read-only Go prototype for presenting a Dell EMC S5048F-ON to UniFi Network. When `SNMP_COMMUNITY` is configured, it polls the switch over SNMPv2c for interface state/counters, LLDP neighbors, learned MAC addresses, and transceiver details. Without that setting it retains the synthetic 54-port data for compatibility.

UniFi's inform protocol and model requirements are unofficial and can change. Adoption has not been verified against a controller or this Dell switch. The default model values are a compatibility starting point, not a confirmed match for the S5048F-ON.

## Run with Docker Compose

1. Copy `.env.example` to `.env` and set `DEVICE_MAC` to the switch's management-interface MAC, `DEVICE_IP` to its management IP, `UNIFI_CONTROLLER_URL` to the controller's HTTP inform endpoint (normally `http://<controller>:8080`), and `SNMP_COMMUNITY` to the same read-only community configured on the switch.
2. Review `UNIFI_MODEL` and `UNIFI_MODEL_DISPLAY` for the UniFi model you are testing. The defaults use the known `US48PRO` catalog code from the protocol reference, but the report includes the Dell's 54-port layout; controller compatibility is unconfirmed.
3. Start the adapter:

   ```powershell
   docker compose up --build -d
   docker compose logs -f
   ```

The adapter checks in every 3 seconds and polls SNMP at the full-report interval (one minute by default). After the first successful SNMP poll, each inform includes the most recent port and LLDP telemetry; a new snapshot replaces it after the next successful poll. An HTTP 404 is logged as a pending-adoption response. State, including the AES key, is written to a Docker volume with restrictive permissions. Keep that volume private and do not share it between devices.

## Adoption, MAC addresses, and VLANs

UniFi Protect discovers AI Key devices using UDP broadcast on port `10001`. That is a different product and protocol from this **UniFi Network** switch adapter. This adapter does not implement Protect discovery or UDP `10001` broadcast, so Protect-specific discovery firewall rules should not be copied here.

For this adapter:

- Keep `DEVICE_MAC` set to the Dell's real, stable management-interface MAC, and `DEVICE_IP` set to its real management IP. Do not generate a different MAC on restart or reuse an identity/state volume for another switch. UniFi Protect's device MAC restrictions are Protect-specific and do not establish that a Dell MAC should be changed for UniFi Network.
- The adapter initiates HTTP inform POSTs to `UNIFI_CONTROLLER_URL` (normally TCP `8080`). For routed VLANs, the adapter host/container must have a route to the controller and the firewall must permit this outbound connection and its return traffic. The controller must also be able to route to the Dell management IP reported in the payload.
- Docker bridge networking is sufficient for the outbound HTTP request in this prototype; host networking, `macvlan`, and UDP broadcast relays are not required just to send the inform. Do not use a container-only IP as `DEVICE_IP`.
- The report currently includes `connect_request_ip=DEVICE_IP` and `connect_request_port=36800`, but this prototype does not listen on port `36800`. Whether the UniFi Network version/model being tested requires a callback or discovery flow on that port is unverified. If adoption stalls despite successful HTTP informs, confirm the required callback behavior and port for that controller version before opening additional firewall access or implementing a listener.

Verify basic routed reachability from the Docker host with `nc -vz <controller-ip> 8080` (or the platform equivalent). A successful TCP check proves only network reachability; the adapter's `pending adoption` HTTP 404 is stronger evidence that an inform reached the controller, but still does not prove that the reported identity is reachable for any callback or that adoption will succeed.

## Run locally for testing

Install Go 1.25 or newer, copy `.env.example` to `.env`, then set the real `DEVICE_MAC`, `DEVICE_IP`, and `UNIFI_CONTROLLER_URL`. Start it from the project directory:

```sh
cp .env.example .env
# Edit .env with your switch management identity and controller URL.
sh ./scripts/run-local.sh
```

The script loads only recognized adapter variables from `.env` (it does not execute the file as shell code). It stores its private state at `.local/state.json` by default; `.local/` and `.env` are git-ignored. Set `SNMP_COMMUNITY` to the switch's read-only SNMPv2c community so the adapter polls live data. Pass a different environment file as the first argument if desired: `sh ./scripts/run-local.sh ./path/to/test.env`.

This sends real inform packets to the configured UniFi controller. A `pending adoption` 404 confirms the controller endpoint is reachable and has seen the device; it does **not** prove adoption or model compatibility. Use a disposable test identity/controller first, and stop with Ctrl+C. To check code without contacting a controller, run:

```sh
sh ./scripts/check.sh
```

## Configuration

| Variable | Required | Default | Description |
|---|---:|---|---|
| `DEVICE_MAC` | Yes | — | Six-byte MAC of the management interface |
| `DEVICE_IP` | Yes | — | Management IPv4 address |
| `DEVICE_NETMASK` | No | `255.255.255.0` | Management IPv4 netmask |
| `DEVICE_HOSTNAME` | No | `S5048F-ON` | Reported device hostname |
| `UNIFI_CONTROLLER_URL` | Yes | — | HTTP controller URL; `/inform` is appended if no path is specified |
| `UNIFI_MODEL` | No | `US48PRO` | UniFi internal model code (unconfirmed) |
| `UNIFI_MODEL_DISPLAY` | No | `USW-Pro-48-PoE` | Display name reported to UniFi (unconfirmed) |
| `UNIFI_VERSION` | No | `7.6.11.17272` | Reported firmware version (unconfirmed) |
| `UNIFI_KEY` | No | Protocol pre-adoption key | Initial AES-128 key; persisted state takes precedence after first start |
| `STATE_PATH` | No | `/data/state.json` | Private persistent state file |
| `SNMP_COMMUNITY` | No | — | Read-only SNMPv2c community; when set, enables live switch polling |
| `SNMP_TIMEOUT` | No | `5s` | Timeout for each SNMP request |
| `UPLINK_PORT` | No | — | Physical port number (1–54) connected to the upstream device |
| `CHECKIN_INTERVAL` | No | `3s` | Check-in interval |
| `FULL_REPORT_INTERVAL` | No | `1m` | Full port report interval |
| `HTTP_TIMEOUT` | No | `10s` | Inform request timeout |

Use the [UniFi device catalogue](https://tnware.github.io/unifi-controller-api/reference/devices/?q=ecs) to look up model and display names. Catalogue codes are not always the inform model code: for ECS-Aggregation, use `UNIFI_MODEL=ECSAGG` and `UNIFI_MODEL_DISPLAY=ECS-Aggregation`, not the catalogue code `USWF066`.

### Choosing `UNIFI_VERSION`

`UNIFI_VERSION` is the firmware version the adapter **reports for the UniFi model it impersonates**, not the Dell firmware or the UniFi Network application version. Repeat these steps for each model you want to test:

1. Identify the exact UniFi product and hardware revision corresponding to `UNIFI_MODEL` and `UNIFI_MODEL_DISPLAY`.
2. If you have a real device of that model, select it under **UniFi Devices** in UniFi Network and look for its firmware version in the device details. The displayed version may omit the build number. For more detail, the device's [Debug Console](https://help.ui.com/hc/en-us/articles/204909374-Connecting-to-UniFi-with-Debug-Tools-SSH) can be used to run the read-only `info` command on supported devices; copy the full `Version` value when available.
3. Otherwise, find a compatible release for that exact model and revision in [Ubiquiti's release notes](https://community.ui.com/releases). The firmware download link may include the full version and build number; for example, Ubiquiti's [update guide](https://help.ui.com/hc/en-us/articles/204910064-UniFi-Advanced-Updating-Techniques) shows a link containing `5.60.1.12923`. Link formats vary, and not every link exposes a build number.
4. Put the full reported version, including the build number when known, in `.env`, for example `UNIFI_VERSION=7.6.11.17272`. If only a shorter version is available, use it as a starting point rather than guessing a build; controller behavior is unverified.

The default is only a starting point for the default model. Reporting a version does not install firmware on either device and does not guarantee adoption or prevent update prompts.

For `UNIFI_MODEL=ECSAGG`, try `UNIFI_VERSION=4.0.4.1100` if UniFi offers an update from 4.0.4 to 4.0.4. The build number 1100 comes from the official 4.0.4 firmware package; the dotted format follows an ECS inform captured on 4.0.1.995. This reports a version to UniFi; it does not change the Dell firmware or verify that the controller will suppress the update.

### Setting `UNIFI_KEY`

`UNIFI_KEY` is the initial AES-128 **inform protocol** key, not a UniFi Network API key, SSH key, login password, or SNMP community. For a new adapter, leave the value from `.env.example` unchanged, or omit it to use the built-in pre-adoption key. You do not create it in the UniFi interface, and a randomly generated key will not normally match what the controller expects for initial adoption.

When an authenticated adoption reply supplies an `authkey`, the adapter automatically saves it in its private state file and uses it for subsequent informs. Existing state takes precedence over `UNIFI_KEY`, so editing `.env` does not replace a saved key. Compose stores state in its `adapter-state` volume; the local script defaults to `.local/state.json`. Protect and back up the state for the same device, and do not share it between devices or publish its contents.

Set a different `UNIFI_KEY` only when you already have the correct initial inform key for the specific state/controller setup; it must be exactly 32 hexadecimal characters (16 bytes). Adoption and key exchange are unofficial and unverified in this prototype.

### Switch telemetry and adoption

SNMP polling is read-only and uses SNMPv2c over UDP port 161. Interface state, administrative enablement, negotiated speed, byte counters, LLDP neighbors on operationally-up ports, and dynamically learned Q-BRIDGE MAC entries are refreshed with each poll and included in every inform after the first successful poll. LLDP entries identify directly connected neighbors; the MAC table can also contain devices reachable through them. On LLDP ports, a matching chassis MAC is ordered first in the port MAC table; other learned entries are retained and sorted by VLAN/MAC. If the switch does not return FDB status, the adapter logs a warning and includes resolvable nonzero-port FDB entries, which may include static entries. If a poll fails, the adapter logs the error and retains the last successful snapshot until a new poll succeeds. SNMP credentials are never logged. Community strings are sent unencrypted by SNMPv2c; restrict the switch's read-only community to the adapter's source IP and keep it on a trusted management network.

LAG membership is read from aggregate interfaces and the SNMP interface stack. Members and their speeds are reported to UniFi alongside their individual LLDP neighbors. When available, Dell's port-channel ID and explicit member relationships are also reported. When Dell's LACP actor state is available, a member is reported active only when it is synchronized, collecting, and distributing; otherwise its active status is omitted. If LAG polling fails, the adapter logs a warning and retains the last successful membership. For all models, the adapter reports the ECS profile's capacity of 54 aggregation sessions; this is not a verified Dell or other UniFi model limit. UniFi may derive its Aggregate Ports display from controller configuration rather than device reports, so these read-only fields may not populate it. UniFi configuration changes do not configure the Dell.

When available, Dell's SNMP transceiver table supplies presence, media compliance, vendor, part number, serial, temperature, voltage, bias current, and TX/RX optical power. Sensor values are omitted when unavailable; passive DACs reporting zero for all electrical sensors without optical power are treated as having no diagnostics. UniFi's scalar power and current fields use lane 1 for multi-lane modules. UniFi's display of these fields depends on the controller and model.

Set `UPLINK_PORT` to the Dell's physical port connected to the upstream UniFi device, for example `UPLINK_PORT=51` for `1/51/1`. Only that port is marked as an uplink, and only while its operational state is up. With SNMP enabled and `UPLINK_PORT` unset, no port is marked as an uplink; LLDP neighbors alone do not establish which direction is upstream.

Without usable SNMP transceiver data, the legacy `sfp_found` value follows link state and is not reliable evidence of a module.

Only authenticated reply fields `authkey`, `state` (0 or 2), and `cfgversion` are applied; `authkey` and `cfgversion` may be top-level or in UniFi's newline-delimited `mgmt_cfg`. Receiving a valid new auth key marks the adapter adopted. Other reply fields are ignored; no UniFi setting is translated into a Dell command.

## Development

```sh
sh ./scripts/check.sh
docker build -t dell-unifi-adapter .
```

## On the switch
```cli
configure
ip access-list standard UNIFI-SNMP-RO
 seq 10 permit host <ADAPTER_SOURCE_IP>
 seq 20 deny any
exit
snmp-server community <PRIVATE_COMMUNITY> ro UNIFI-SNMP-RO
end
write memory
```

Generate a community locally with `openssl rand -hex 10`, use the result in place of `<PRIVATE_COMMUNITY>`, and set the same value as `SNMP_COMMUNITY` in the adapter's private `.env`. Do not commit the value or share it in logs/issues.