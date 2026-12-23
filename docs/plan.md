# Handoff: UniFi adapter for a Dell EMC S5048F-ON (Go)
 
## Goal
Make a Dell EMC S5048F-ON switch appear in UniFi Network as a UniFi device, **read-only**, showing:
 
- Which ports are populated (link, speed, traffic)
- Connected devices (nice to have)
- Connected optics (nice to have)
 
Inspiration: https://github.com/keganpowers34/unifi-cisco-switch (Cisco 2960-X shown as a USW Pro 48 PoE). Use it as a reference; the implementation here is new code in Go.
 
## Status
The Go milestone-1 prototype exists. It has not been tested against the switch or UniFi.
 
## Scope
 
### Should work (design intent, not yet proven)
- Adoption of the emulated device in UniFi
- Status, speed and traffic for 48x 25G SFP28 and 6x 100G QSFP28 ports
- LLDP neighbours and learned MAC addresses, for clients and topology
- Optic vendor, part number and light levels, if UniFi accepts them

The current implementation only sends synthetic port data. SNMP and SSH collection have not been implemented.
 
### Should not work (out of scope)
- Any change to the Dell from UniFi: port enable/disable, VLANs, port names
- Restart, Locate light, firmware updates
- Breakout ports and stacking (not in the first version)
- PoE (the switch's data ports are SFP28/QSFP28)
 
## Architecture
The adapter runs in a small container on a homelab host, not on the switch.
 
```
Dell S5048F-ON --SNMP + SSH (read)--> Go adapter --HTTP inform--> UniFi :8080
```
 
| Data | Source |
|---|---|
| Port status, speed, counters | SNMP IF-MIB (`ifHighSpeed`, `ifHCInOctets`, `ifHCOutOctets`) |
| Neighbours, MAC table | SNMP LLDP-MIB and bridge MIBs |
| Optics | SSH, parsing `show` output |
 
```
cmd/adapter/main.go    config and main loop
internal/dell/         SNMP and SSH collectors
internal/model/        Switch, Port, Neighbor, Optic
internal/inform/       encode/decode, HTTP, adoption state
```
 
Libraries: `gosnmp/gosnmp`, `golang.org/x/crypto/ssh`, `github.com/golang/snappy`, `crypto/aes`, `crypto/cipher`.
 
## Protocol notes (from the reference repo)
- UniFi's inform protocol is unofficial and can change with a Network update.
- Inform URL: `http://<controller>:8080/inform`
- Packet: 40-byte big-endian header, then payload.
 
| Offset | Size | Field |
|---|---|---|
| 0 | 4 | magic `TNBU` |
| 4 | 4 | packet version (1) |
| 8 | 6 | device MAC |
| 14 | 2 | flags: 0x01 encrypted, 0x02 zlib, 0x04 snappy, 0x08 GCM |
| 16 | 16 | IV |
| 32 | 4 | data version (1) |
| 36 | 4 | payload length (includes GCM tag) |
 
- GCM uses the whole header as additional data and needs `cipher.NewGCMWithNonceSize(block, 16)`.
- Default pre-adoption key: `ba86f2bbe107c7c57eb5f2690775c712`
- HTTP 404 before adoption means UniFi has seen the device and it is pending.
- The repo sends a full report every minute, a check-in every 3 s, and live stats while the device page is open.
- Useful files: `adapter/unifi_core.tcl` (report fields, reply handling), `adapter/loop.tcl` (timing), `tests/tnbu.py` (packet decoding).
 
## Rules for the implementation
- Use a read-only SNMP community (or SNMPv3 user) and a low-privilege SSH user.
- Never translate a UniFi reply into a switch command. Only handle what adoption and state need.
- Persist the adoption key and state, and keep that file private.
- Verify the GCM tag on replies (Go's `Open` does; the reference repo does not).
- Use the MAC of the switch's management IP interface as the device identity, not the chassis base MAC.
 
## Milestones
1. Hardcoded fake switch (a couple of ports) adopts in UniFi.
2. Real port status and traffic from SNMP.
3. Neighbours and MAC table.
4. Optics over SSH.

Milestone 1 is implemented as an unverified prototype. It sends a full synthetic report, periodic check-ins, persists state privately, and only accepts authenticated adoption metadata. Actual UniFi adoption and model compatibility remain untested.
 
## Unconfirmed
- **Switch OS:** assumed OS9. Dell lists this model as unsupported on OS10 10.5.0.0 and later. Check `show version`.
- **Emulated model:** Enterprise Campus Aggregation (ECS-Aggregation), same port layout, needs Network 8.5.6+. Its internal model code, firmware version string and required report fields are not yet known.
- **Optics in UniFi:** the expected SFP field names are unverified. Compare with what the controller returns for a real UniFi switch with a module installed.
- **UniFi Network version** in use.
- **SSH:** older switch software may need legacy key exchange or ciphers enabled in the Go client.
- **License:** no license file was seen in the reference repo. Ask the author before publishing anything that copies its code.
- **Network path/adoption:** The adapter initiates HTTP informs, but the prototype reports `connect_request_ip` and `connect_request_port` without implementing a listener. Confirm whether the target UniFi Network release expects callbacks/discovery on that advertised port, especially across routed VLANs. UniFi Protect discovery uses a separate UDP protocol and does not apply to this switch inform protocol.
 
## Next step
Collect these from the switch as test fixtures (redact serials and secrets). Exact syntax may differ by OS version.
 
```
show version
show interfaces status
show lldp neighbors
show mac-address-table
show inventory media
```
 