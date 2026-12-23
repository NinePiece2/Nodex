package snmp

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"

	"github.com/gosnmp/gosnmp"
	"unifi-dell-emc-adapter/internal/model"
)

const (
	lldpLocPortIDType    = "1.0.8802.1.1.2.1.3.7.1.2"
	lldpLocPortIDOID     = "1.0.8802.1.1.2.1.3.7.1.3"
	lldpRemChassisIDType = "1.0.8802.1.1.2.1.4.1.1.4"
	lldpRemChassisIDOID  = "1.0.8802.1.1.2.1.4.1.1.5"
	lldpRemPortIDType    = "1.0.8802.1.1.2.1.4.1.1.6"
	lldpRemPortIDOID     = "1.0.8802.1.1.2.1.4.1.1.7"
	lldpRemPortDescOID   = "1.0.8802.1.1.2.1.4.1.1.8"
	lldpRemSysNameOID    = "1.0.8802.1.1.2.1.4.1.1.9"
	lldpRemSysDescOID    = "1.0.8802.1.1.2.1.4.1.1.10"
)

func pollLLDP(client *gosnmp.GoSNMP, result *PollResult, names map[int]any, ifIndexToPort map[int]int) error {
	localIDs, err := walkTable(client, lldpLocPortIDOID)
	if err != nil {
		return fmt.Errorf("read LLDP local port mapping: %w", err)
	}
	localTypes, localTypeErr := walkTable(client, lldpLocPortIDType)
	if localTypeErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("read LLDP local port ID subtypes: %w", localTypeErr))
	}
	localToPort := mapLLDPLocalPorts(localIDs, localTypes, names, ifIndexToPort)

	chassis, chassisErr := walkIndexedTable(client, lldpRemChassisIDOID)
	chassisSubtypes, chassisSubtypeErr := walkIndexedTable(client, lldpRemChassisIDType)
	portIDs, portIDErr := walkIndexedTable(client, lldpRemPortIDOID)
	portSubtypes, portSubtypeErr := walkIndexedTable(client, lldpRemPortIDType)
	portDescriptions, portDescErr := walkIndexedTable(client, lldpRemPortDescOID)
	systemNames, systemNameErr := walkIndexedTable(client, lldpRemSysNameOID)
	systemDescriptions, systemDescErr := walkIndexedTable(client, lldpRemSysDescOID)
	if chassisErr != nil || portIDErr != nil {
		return fmt.Errorf("read LLDP neighbor identifiers: chassis ID: %v; port ID: %v", chassisErr, portIDErr)
	}
	if chassisSubtypeErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("read LLDP chassis ID subtypes: %w", chassisSubtypeErr))
	}
	if portSubtypeErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("read LLDP port ID subtypes: %w", portSubtypeErr))
	}
	if portDescErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("read LLDP neighbor port descriptions: %w", portDescErr))
	}
	if systemNameErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("read LLDP neighbor system names: %w", systemNameErr))
	}
	if systemDescErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("read LLDP neighbor system descriptions: %w", systemDescErr))
	}

	filteredDownNeighbors, mappedNeighbors := 0, 0
	for key, chassisID := range chassis {
		portNumber, ok := localToPort[key.localPort]
		if !ok {
			continue
		}
		portID, ok := portIDs[key]
		if !ok {
			continue
		}
		mappedNeighbors++
		chassisSubtype, _ := uintValue(chassisSubtypes[key])
		portSubtype, _ := uintValue(portSubtypes[key])
		neighbor := model.LLDPNeighbor{
			PortIndex: portNumber, ChassisID: displayLLDPID(chassisID, chassisSubtype, 4), ChassisIDSubtype: int(chassisSubtype),
			PortID: displayLLDPID(portID, portSubtype, 3), PortDescription: displayOctets(portDescriptions[key]),
			SystemName: displayOctets(systemNames[key]), SystemDescription: displayOctets(systemDescriptions[key]),
		}
		if len(chassis) > 0 && mappedNeighbors == 0 {
			result.Warnings = append(result.Warnings, errors.New("no LLDP neighbors could be mapped to a physical port"))
		}
		if !addLLDPNeighbor(result, neighbor) {
			filteredDownNeighbors++
		}
	}
	if filteredDownNeighbors > 0 {
		result.Warnings = append(result.Warnings, fmt.Errorf(
			"ignored %d LLDP neighbor entries on ports whose SNMP operational state is down",
			filteredDownNeighbors,
		))
	}
	sort.Slice(result.Device.LLDPNeighbors, func(i, j int) bool {
		a, b := result.Device.LLDPNeighbors[i], result.Device.LLDPNeighbors[j]
		if a.PortIndex != b.PortIndex {
			return a.PortIndex < b.PortIndex
		}
		return a.SystemName < b.SystemName
	})
	return nil
}

func mapLLDPLocalPorts(localIDs, localTypes, names map[int]any, ifIndexToPort map[int]int) map[uint64]int {
	portsByName := make(map[string]int, len(ifIndexToPort))
	for ifIndex, port := range ifIndexToPort {
		name := strings.ToLower(strings.TrimSpace(stringValue(names[ifIndex])))
		if name == "" || name == "<nil>" {
			continue
		}
		if previous, ok := portsByName[name]; ok && previous != port {
			portsByName[name] = 0
		} else if !ok {
			portsByName[name] = port
		}
	}
	localToPort := make(map[uint64]int, len(localIDs))
	for localPort, id := range localIDs {
		if ifIndex, ok := uintValue(id); ok {
			if port, ok := ifIndexToPort[int(ifIndex)]; ok {
				localToPort[uint64(localPort)] = port
			}
		} else if uintValueEquals(localTypes[localPort], 5) {
			name := strings.ToLower(strings.TrimSpace(stringValue(id)))
			if port := portsByName[name]; port != 0 {
				localToPort[uint64(localPort)] = port
			}
		}
	}
	return localToPort
}

func addLLDPNeighbor(result *PollResult, neighbor model.LLDPNeighbor) bool {
	portIndex := neighbor.PortIndex - 1
	if portIndex < 0 || portIndex >= len(result.Device.Ports) || !result.Device.Ports[portIndex].Up {
		return false
	}
	result.Device.LLDPNeighbors = append(result.Device.LLDPNeighbors, neighbor)
	return true
}

type remoteKey struct {
	timeMark  uint64
	localPort uint64
	index     uint64
}

func walkIndexedTable(client *gosnmp.GoSNMP, oid string) (map[remoteKey]any, error) {
	pdus, err := client.BulkWalkAll(oid)
	if err != nil {
		return nil, err
	}
	values := make(map[remoteKey]any, len(pdus))
	for _, pdu := range pdus {
		index, err := suffixIndices(pdu.Name, oid)
		if err != nil {
			return nil, err
		}
		if len(index) != 3 {
			return nil, fmt.Errorf("unexpected LLDP table index in OID %q", pdu.Name)
		}
		values[remoteKey{timeMark: index[0], localPort: index[1], index: index[2]}] = pdu.Value
	}
	return values, nil
}

func displayOctets(value any) string {
	switch typed := value.(type) {
	case []byte:
		for _, character := range typed {
			if character < 0x20 || character > 0x7e {
				return hex.EncodeToString(typed)
			}
		}
		return string(typed)
	case string:
		return typed
	default:
		return ""
	}
}

func displayLLDPID(value any, subtype, macSubtype uint64) string {
	if octets, ok := value.([]byte); ok && subtype == macSubtype && len(octets) == 6 {
		return net.HardwareAddr(octets).String()
	}
	return displayOctets(value)
}
