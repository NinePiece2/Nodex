package snmp

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"unifi-dell-emc-adapter/internal/model"
)

const (
	ifDescrOID       = "1.3.6.1.2.1.2.2.1.2"
	ifTypeOID        = "1.3.6.1.2.1.2.2.1.3"
	ifAdminStatusOID = "1.3.6.1.2.1.2.2.1.7"
	ifOperStatusOID  = "1.3.6.1.2.1.2.2.1.8"
	ifSpeedOID       = "1.3.6.1.2.1.2.2.1.5"
	ifNameOID        = "1.3.6.1.2.1.31.1.1.1.1"
	ifHighSpeedOID   = "1.3.6.1.2.1.31.1.1.1.15"
	ifHCInOctetsOID  = "1.3.6.1.2.1.31.1.1.1.6"
	ifHCOutOctetsOID = "1.3.6.1.2.1.31.1.1.1.10"
	ifInOctetsOID    = "1.3.6.1.2.1.2.2.1.10"
	ifOutOctetsOID   = "1.3.6.1.2.1.2.2.1.16"
	duplexStatusOID  = "1.3.6.1.2.1.10.7.2.1.19"
	ifStackStatusOID = "1.3.6.1.2.1.31.1.2.1.3"
)

var physicalPortName = regexp.MustCompile(`(?i)^(?:te|tengige|tengigabitethernet|twentyfivegige|twentyfivegigabitethernet|fo|fortygige|fortygigabitethernet|hundredgige|hundredgigabitethernet|eth|ethernet)\s*(\d+(?:/\d+){1,2})$`)

func applyInterfaces(
	device *model.Device,
	names, operStatus, adminStatus, highSpeed, speed,
	hcIn, hcOut, inOctets, outOctets, duplex map[int]any,
) (map[int]int, error) {
	for i := range device.Ports {
		device.Ports[i].Up = false
		device.Ports[i].Enabled = false
		device.Ports[i].Speed = 0
		device.Ports[i].RXBytes = 0
		device.Ports[i].TXBytes = 0
		device.Ports[i].FullDuplex = false
		device.Ports[i].IsUplink = false
		device.Ports[i].LACPActive = nil
		device.Ports[i].MACs = nil
	}

	ifIndexToPort := make(map[int]int, len(device.Ports))
	seenPorts := make(map[int]bool, len(device.Ports))
	for ifIndex, value := range names {
		name := stringValue(value)
		portNumber, ok := parsePhysicalPort(name)
		if !ok || portNumber < 1 || portNumber > len(device.Ports) {
			continue
		}
		if seenPorts[portNumber] {
			return nil, fmt.Errorf("SNMP interface names map multiple interfaces to physical port %d", portNumber)
		}
		oper, ok := uintValue(operStatus[ifIndex])
		if !ok {
			return nil, fmt.Errorf("SNMP interface %q has no valid operational state", name)
		}
		admin, ok := uintValue(adminStatus[ifIndex])
		if !ok {
			return nil, fmt.Errorf("SNMP interface %q has no valid administrative state", name)
		}
		port := &device.Ports[portNumber-1]
		port.Up = oper == 1
		port.Enabled = admin == 1
		if high, ok := uintValue(highSpeed[ifIndex]); ok && high > 0 {
			port.Speed = int(high)
		} else if bitsPerSecond, ok := uintValue(speed[ifIndex]); ok && bitsPerSecond < uint64(^uint32(0)) {
			port.Speed = int(bitsPerSecond / 1_000_000)
		}
		if value, ok := uintValue(hcIn[ifIndex]); ok {
			port.RXBytes = value
		} else if value, ok := uintValue(inOctets[ifIndex]); ok {
			port.RXBytes = value
		}
		if value, ok := uintValue(hcOut[ifIndex]); ok {
			port.TXBytes = value
		} else if value, ok := uintValue(outOctets[ifIndex]); ok {
			port.TXBytes = value
		}
		port.FullDuplex = uintValueEquals(duplex[ifIndex], 3)
		seenPorts[portNumber] = true
		ifIndexToPort[ifIndex] = portNumber
	}

	for portNumber := range device.Ports {
		if !seenPorts[portNumber+1] {
			return nil, fmt.Errorf("SNMP agent did not expose physical port %d with a recognized interface name", portNumber+1)
		}
	}
	return ifIndexToPort, nil
}

func parsePhysicalPort(name string) (int, bool) {
	matches := physicalPortName.FindStringSubmatch(strings.TrimSpace(name))
	if len(matches) != 2 {
		return 0, false
	}
	components := strings.Split(matches[1], "/")
	portComponent := len(components) - 1
	if len(components) == 3 {
		portComponent = 1
	}
	port, err := strconv.Atoi(components[portComponent])
	return port, err == nil
}

func isPhysicalPortName(name string) bool {
	_, ok := parsePhysicalPort(name)
	return ok
}

func mapsPhysicalPorts(names map[int]any, portCount int) bool {
	return countPhysicalPorts(names, portCount) == portCount
}

func countPhysicalPorts(names map[int]any, portCount int) int {
	seen := make(map[int]bool, portCount)
	for _, value := range names {
		if portNumber, ok := parsePhysicalPort(stringValue(value)); ok && portNumber >= 1 && portNumber <= portCount {
			seen[portNumber] = true
		}
	}
	return len(seen)
}

func missingPhysicalPorts(names map[int]any, portCount int) string {
	seen := make(map[int]bool, portCount)
	for _, value := range names {
		if portNumber, ok := parsePhysicalPort(stringValue(value)); ok && portNumber >= 1 && portNumber <= portCount {
			seen[portNumber] = true
		}
	}
	missing := make([]string, 0)
	for portNumber := 1; portNumber <= portCount; portNumber++ {
		if !seen[portNumber] {
			missing = append(missing, strconv.Itoa(portNumber))
		}
	}
	return strings.Join(missing, ",")
}

func interfaceNameSample(names map[int]any, portCount int) string {
	indices := make([]int, 0, len(names))
	for index := range names {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	seen := make(map[int]bool, portCount)
	samples := make([]string, 0, len(indices))
	for _, index := range indices {
		name := stringValue(names[index])
		portNumber, ok := parsePhysicalPort(name)
		if ok && portNumber >= 1 && portNumber <= portCount && !seen[portNumber] {
			seen[portNumber] = true
			continue
		}
		samples = append(samples, fmt.Sprintf("%d:%q", index, name))
		if len(samples) == 12 {
			break
		}
	}
	if len(samples) == 0 {
		return "(none)"
	}
	return strings.Join(samples, ", ")
}
