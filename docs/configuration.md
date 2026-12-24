---
title: Configuration
description: Configure the adapter, UniFi identity, and switch SNMP.
---

# Configuration

Run `sh ./scripts/setup.sh` for an interactive setup before starting Docker Compose. It guides you through the switch's management MAC and IP, UniFi model and version, read-only SNMP community, and uplink port. It displays the Dell CLI steps but does not connect to or configure the switch.

The wizard writes `.env` with private permissions and hides secret input on a terminal. If `.env` already exists, it asks before replacing it and saves a private backup under `.local/`; existing values are not imported. Backups contain secrets and should be protected or removed when no longer needed. The wizard accepts printable ASCII values without apostrophes, backslashes, or surrounding spaces; edit `.env` manually if an existing community needs other characters.

When OpenSSL or base64 is available, the wizard can generate a random SNMP community. It saves the value in `.env` without displaying it; read it privately and use the same value when configuring the switch. Base64 generation requires `dd`, `tr`, and `/dev/urandom`. If neither method is available, install OpenSSL or generate a value on another trusted system with `openssl rand -hex 10`.

## Variables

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
| `UPLINK_PORT` | No | — | Positive physical port number connected to the upstream device |
| `CHECKIN_INTERVAL` | No | `3s` | Check-in interval |
| `FULL_REPORT_INTERVAL` | No | `1m` | Full port report interval |
| `HTTP_TIMEOUT` | No | `10s` | Inform request timeout |
| `DEBUG_LOGS` | No | `false` | Show repeated successful adopted inform acknowledgements |

The local script accepts these variables from its environment file. Docker Compose passes the variables listed in [docker-compose.yml](https://github.com/NinePiece2/Nodex/blob/main/docker-compose.yml); its state path is fixed to `/data/state.json`.

The local script loads only recognized adapter variables from `.env`; it does not execute the file as shell code. It stores its private state at `.local/state.json` by default; `.local/` and `.env` are git-ignored. Pass a different environment file as the first argument if desired: `sh ./scripts/run-local.sh ./path/to/test.env`.

## UniFi model

Use the [UniFi device catalogue](https://tnware.github.io/unifi-controller-api/reference/devices/) to look up model and display names. Catalogue codes are not always the inform model code: for ECS-Aggregation, use `UNIFI_MODEL=USWF066` and `UNIFI_MODEL_DISPLAY=ECS-Aggregation`.

## Choosing `UNIFI_VERSION`

`UNIFI_VERSION` is the firmware version the adapter **reports for the UniFi model it impersonates**, not the Dell firmware or the UniFi Network application version. Repeat these steps for each model you want to test:

1. Identify the exact UniFi product and hardware revision corresponding to `UNIFI_MODEL` and `UNIFI_MODEL_DISPLAY`.
2. If you have a real device of that model, select it under **UniFi Devices** in UniFi Network and look for its firmware version in the device details. The displayed version may omit the build number. For more detail, the device's [Debug Console](https://help.ui.com/hc/en-us/articles/204909374-Connecting-to-UniFi-with-Debug-Tools-SSH) can be used to run the read-only `info` command on supported devices; copy the full `Version` value when available.
3. Otherwise, find a compatible release for that exact model and revision in [Ubiquiti's release notes](https://community.ui.com/releases). The firmware download link may include the full version and build number; for example, Ubiquiti's [update guide](https://help.ui.com/hc/en-us/articles/204910064-UniFi-Advanced-Updating-Techniques) shows a link containing `5.60.1.12923`. Link formats vary, and not every link exposes a build number.
4. Put the full reported version, including the build number when known, in `.env`, for example `UNIFI_VERSION=7.6.11.17272`. If only a shorter version is available, use it as a starting point rather than guessing a build; controller behavior is unverified.

The default is only a starting point for the default model. Reporting a version does not install firmware on either device and does not guarantee adoption or prevent update prompts.

For `UNIFI_MODEL=USWF066`, try `UNIFI_VERSION=4.0.4.1100` if UniFi offers an update from 4.0.4 to 4.0.4. The build number 1100 comes from the official 4.0.4 firmware package; the dotted format follows an ECS inform captured on 4.0.1.995. This reports a version to UniFi; it does not change the Dell firmware or verify that the controller will suppress the update.

## Setting `UNIFI_KEY`

`UNIFI_KEY` is the initial AES-128 **inform protocol** key, not a UniFi Network API key, SSH key, login password, or SNMP community. For a new adapter, leave the value from `.env.example` unchanged, or omit it to use the built-in pre-adoption key. You do not create it in the UniFi interface, and a randomly generated key will not normally match what the controller expects for initial adoption.

When an authenticated adoption reply supplies an `authkey`, the adapter automatically saves it in its private state file and uses it for subsequent informs. Existing state takes precedence over `UNIFI_KEY`, so editing `.env` does not replace a saved key. Compose stores state in its `adapter-state` volume; the local script defaults to `.local/state.json`. Protect and back up the state for the same device, and do not share it between devices or publish its contents.

Set a different `UNIFI_KEY` only when you already have the correct initial inform key for the specific state/controller setup; it must be exactly 32 hexadecimal characters (16 bytes). Adoption and key exchange are unofficial and unverified in this prototype.

## Debug logs

To see every unchanged adopted inform acknowledgement, add this to `.env` and restart the adapter:

```dotenv
DEBUG_LOGS=true
```

By default, the first such acknowledgement is logged once per start; subsequent ones appear only with debug logging enabled. Adoption changes, errors, and other responses are still logged normally.

## On the switch

```text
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
