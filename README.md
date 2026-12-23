# Dell EMC S5048F-ON UniFi adapter

This is a read-only Go prototype for presenting a Dell EMC S5048F-ON to UniFi Network. The current implementation is **milestone 1 only**: it reports a synthetic 54-port switch (ports 1 and 49 shown up), sends TNBU inform packets, and handles only adoption metadata. It does not yet collect switch data over SNMP or SSH.

UniFi's inform protocol and model requirements are unofficial and can change. Adoption has not been verified against a controller or this Dell switch. The default model values are a compatibility starting point, not a confirmed match for the S5048F-ON.

## Run with Docker Compose

1. Copy `.env.example` to `.env` and set `DEVICE_MAC` to the switch's management-interface MAC, `DEVICE_IP` to its management IP, and `UNIFI_CONTROLLER_URL` to the controller's HTTP inform endpoint (normally `http://<controller>:8080`).
2. Review `UNIFI_MODEL` and `UNIFI_MODEL_DISPLAY` for the UniFi model you are testing. The defaults use the known `US48PRO` catalog code from the protocol reference, but the report includes the Dell's 54-port layout; controller compatibility is unconfirmed.
3. Start the adapter:

   ```powershell
   docker compose up --build -d
   docker compose logs -f
   ```

The adapter sends an initial full report, check-ins every 3 seconds, and a full report about once a minute. An HTTP 404 is logged as a pending-adoption response. State, including the AES key, is written to a Docker volume with restrictive permissions. Keep that volume private and do not share it between devices.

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

The script loads only recognized adapter variables from `.env` (it does not execute the file as shell code). It stores its private state at `.local/state.json` by default; `.local/` and `.env` are git-ignored. Pass a different environment file as the first argument if desired: `sh ./scripts/run-local.sh ./path/to/test.env`.

This sends real inform packets to the configured UniFi controller using the synthetic milestone-1 port data. A `pending adoption` 404 confirms the controller endpoint is reachable and has seen the device; it does **not** prove adoption or model compatibility. Use a disposable test identity/controller first, and stop with Ctrl+C. To check code without contacting a controller, run:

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
| `CHECKIN_INTERVAL` | No | `3s` | Check-in interval |
| `FULL_REPORT_INTERVAL` | No | `1m` | Full port report interval |
| `HTTP_TIMEOUT` | No | `10s` | Inform request timeout |

Only authenticated reply fields `authkey`, `state` (0 or 2), and `cfgversion` are applied. Other reply fields are ignored; no UniFi setting is translated into a Dell command. The first milestone uses fake port data, so it requires no switch credentials and cannot make changes to the switch.

## Development

```sh
sh ./scripts/check.sh
docker build -t dell-unifi-adapter .
```

d