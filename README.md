# Dell EMC S5048F-ON UniFi adapter

A read-only Go prototype that presents a Dell EMC S5048F-ON to UniFi Network. It reports SNMP port state, LLDP neighbors, MAC addresses, LAGs, and transceiver details.

The UniFi inform protocol is unofficial and model compatibility is unconfirmed. UniFi configuration changes do **not** configure the Dell switch.

## Quick start

The image build targets Linux `amd64` and `arm64`.

1. Run the setup wizard and follow its prompts:

   ```sh
   sh ./scripts/setup.sh
   ```

   It guides you through switch SNMP, device identity, UniFi model and version, and uplink settings. It can generate a private SNMP community but does not configure the switch.
2. Start the adapter:

   ```sh
   docker compose up -d
   docker compose logs -f
   ```

Alternatively, copy `.env.example` to `.env` and edit it manually.

Without `SNMP_COMMUNITY`, the adapter reports synthetic port data. SNMPv2c communities are unencrypted; restrict access to the adapter's source IP on a trusted network. See [switch SNMP setup](docs/configuration.md#on-the-switch).

Use the [UniFi device catalogue](https://tnware.github.io/unifi-controller-api/reference/devices) to look up model and display names. For ECS-Aggregation, use `UNIFI_MODEL=USWF066` and `UNIFI_MODEL_DISPLAY=ECS-Aggregation`.

## Run locally

With Go 1.25 or newer and `.env` configured:

```bash
./scripts/run-local.sh
```

The script sends real informs to the controller and stores private state in `.local/state.json`. Protect the state and do not share it between devices.

## Documentation

- [Configuration](docs/configuration.md): all variables, model and version selection, debug logs, and switch SNMP setup.
- [Adoption and telemetry](docs/adoption-and-telemetry.md): networking, SNMP, LAGs, optics, and limitations.

## Development

```sh
sh ./scripts/check.sh
docker build -t dell-unifi-adapter .
```
