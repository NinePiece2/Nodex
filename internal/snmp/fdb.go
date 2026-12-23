package snmp

import (
	"errors"
	"fmt"
	"net"
	"sort"

	"github.com/gosnmp/gosnmp"
	"unifi-dell-emc-adapter/internal/model"
)

const (
	dot1dBasePortIfIndexOID = "1.3.6.1.2.1.17.1.4.1.2"
	dot1qTpFdbPortOID       = "1.3.6.1.2.1.17.7.1.2.2.1.2"
	dot1qTpFdbStatusOID     = "1.3.6.1.2.1.17.7.1.2.2.1.3"
)

func pollMACs(client *gosnmp.GoSNMP, result *PollResult, ifIndexToPort map[int]int) error {
	fdbPorts, portErr := walkFdbTable(client, dot1qTpFdbPortOID)
	fdbStatuses, statusErr := walkFdbTable(client, dot1qTpFdbStatusOID)
	bridgeIfIndices, bridgeErr := walkTable(client, dot1dBasePortIfIndexOID)
	if portErr != nil || bridgeErr != nil {
		return fmt.Errorf("read bridge forwarding database: port: %v; bridge mapping: %v", portErr, bridgeErr)
	}
	statusAvailable := statusErr == nil && (len(fdbStatuses) > 0 || len(fdbPorts) == 0)
	if !statusAvailable {
		statusWarning := statusErr
		if statusWarning == nil {
			statusWarning = errors.New("SNMP agent returned no FDB status rows")
		}
		result.Warnings = append(result.Warnings, fmt.Errorf(
			"read Q-BRIDGE FDB status: %w; including nonzero-port entries whose learned/static status is unavailable",
			statusWarning,
		))
	}

	bridgeToIfIndex := make(map[uint64]int, len(bridgeIfIndices))
	for bridgePort, value := range bridgeIfIndices {
		if ifIndex, ok := uintValue(value); ok {
			bridgeToIfIndex[uint64(bridgePort)] = int(ifIndex)
		}
	}
	applyMACs(&result.Device, ifIndexToPort, bridgeToIfIndex, fdbPorts, fdbStatuses, statusAvailable)
	sortMACsWithLLDPPriority(&result.Device)
	return nil
}

func applyMACs(device *model.Device, ifIndexToPort map[int]int, bridgeToIfIndex map[uint64]int, fdbPorts, fdbStatuses map[fdbKey]any, statusAvailable bool) {
	lagsByIfIndex := make(map[int]int, len(device.LAGs))
	for i := range device.LAGs {
		if device.LAGs[i].IfIndex > 0 {
			lagsByIfIndex[device.LAGs[i].IfIndex] = i
		}
	}
	for key, value := range fdbPorts {
		if !includeFDBEntry(fdbStatuses[key], statusAvailable) {
			continue
		}
		bridgePort, ok := uintValue(value)
		if !ok || bridgePort == 0 {
			continue
		}
		ifIndex, ok := bridgeToIfIndex[bridgePort]
		if !ok {
			continue
		}
		mac := model.LearnedMAC{MAC: net.HardwareAddr(key.mac[:]).String(), VLAN: int(key.vlan)}
		if portNumber, ok := ifIndexToPort[ifIndex]; ok {
			device.Ports[portNumber-1].MACs = append(device.Ports[portNumber-1].MACs, mac)
		} else if lagIndex, ok := lagsByIfIndex[ifIndex]; ok {
			device.LAGs[lagIndex].MACs = append(device.LAGs[lagIndex].MACs, mac)
		}
	}
}

func sortMACsWithLLDPPriority(device *model.Device) {
	chassisMACs := make(map[int]map[string]struct{})
	for _, neighbor := range device.LLDPNeighbors {
		if neighbor.ChassisIDSubtype != 4 {
			continue
		}
		mac, err := net.ParseMAC(neighbor.ChassisID)
		if err != nil || len(mac) != 6 {
			continue
		}
		if chassisMACs[neighbor.PortIndex] == nil {
			chassisMACs[neighbor.PortIndex] = make(map[string]struct{})
		}
		chassisMACs[neighbor.PortIndex][mac.String()] = struct{}{}
	}
	for i := range device.Ports {
		port := &device.Ports[i]
		sort.Slice(port.MACs, func(a, b int) bool {
			_, aIsNeighbor := chassisMACs[port.Index][port.MACs[a].MAC]
			_, bIsNeighbor := chassisMACs[port.Index][port.MACs[b].MAC]
			if aIsNeighbor != bIsNeighbor {
				return aIsNeighbor
			}
			if port.MACs[a].VLAN != port.MACs[b].VLAN {
				return port.MACs[a].VLAN < port.MACs[b].VLAN
			}
			return port.MACs[a].MAC < port.MACs[b].MAC
		})
	}
}

func includeFDBEntry(status any, statusAvailable bool) bool {
	if !statusAvailable {
		return true
	}
	value, ok := uintValue(status)
	return ok && value == 3
}

type fdbKey struct {
	vlan uint64
	mac  [6]byte
}

type fdbWalker interface {
	BulkWalkAll(string) ([]gosnmp.SnmpPDU, error)
	WalkAll(string) ([]gosnmp.SnmpPDU, error)
}

func walkFdbTable(client fdbWalker, oid string) (map[fdbKey]any, error) {
	var pdus []gosnmp.SnmpPDU
	var err error
	if oid == dot1qTpFdbStatusOID {
		// Dell OS9 can time out when bulk-walking this column.
		pdus, err = client.WalkAll(oid)
	} else {
		pdus, err = client.BulkWalkAll(oid)
	}
	if err != nil {
		return nil, err
	}
	values := make(map[fdbKey]any, len(pdus))
	for _, pdu := range pdus {
		indices, err := suffixIndices(pdu.Name, oid)
		if err != nil {
			return nil, err
		}
		key, ok := decodeFdbIndex(indices)
		if !ok {
			return nil, fmt.Errorf("unexpected forwarding database index in OID %q", pdu.Name)
		}
		values[key] = pdu.Value
	}
	return values, nil
}

func decodeFdbIndex(indices []uint64) (fdbKey, bool) {
	if len(indices) != 7 || indices[0] > 4094 {
		return fdbKey{}, false
	}
	var address [6]byte
	for i, octet := range indices[1:] {
		if octet > 255 {
			return fdbKey{}, false
		}
		address[i] = byte(octet)
	}
	return fdbKey{vlan: indices[0], mac: address}, true
}
