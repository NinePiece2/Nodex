package snmp

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"nodex/internal/model"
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

var physicalPortName = regexp.MustCompile(`(?i)^(?:gi|gigabitethernet|te|tengige|tengigabitethernet|twentyfivegige|twentyfivegigabitethernet|fo|fortygige|fortygigabitethernet|hundredgige|hundredgigabitethernet|eth|ethernet)\s*(\d+(?:/\d+){1,2})$`)

func mergeInterfaceNames(names, descriptions map[int]any) map[int]any {
	if names == nil {
		names = make(map[int]any, len(descriptions))
	}
	for ifIndex, value := range descriptions {
		if current, ok := names[ifIndex]; !ok || !isPhysicalPortName(stringValue(current)) {
			if isPhysicalPortName(stringValue(value)) {
				names[ifIndex] = value
			}
		}
	}
	return names
}

func discoverPorts(names map[int]any, previous []model.Port) ([]model.Port, error) {
	byNumber := make(map[int]string)
	unit := ""
	for _, value := range names {
		name := stringValue(value)
		number, ok := parsePhysicalPort(name)
		if !ok || number < 1 {
			continue
		}
		components := strings.Split(physicalPortName.FindStringSubmatch(strings.TrimSpace(name))[1], "/")
		if unit != "" && unit != components[0] {
			return nil, fmt.Errorf("SNMP interfaces span multiple units; stacked switches are not supported")
		}
		unit = components[0]
		if len(components) == 3 && components[2] != "1" {
			return nil, fmt.Errorf("SNMP interface %q uses an unsupported breakout lane", name)
		}
		if _, exists := byNumber[number]; exists {
			return nil, fmt.Errorf("SNMP interface names map multiple interfaces to physical port %d", number)
		}
		byNumber[number] = name
	}
	if len(byNumber) == 0 {
		return nil, fmt.Errorf("SNMP agent exposed no recognizable physical ports")
	}
	count := len(byNumber)
	if len(previous) > count {
		count = len(previous)
	}
	ports := make([]model.Port, count)
	for i := range ports {
		number := i + 1
		name, ok := byNumber[number]
		if !ok {
			return nil, fmt.Errorf("SNMP agent did not expose physical port %d with a recognized interface name", number)
		}
		if i < len(previous) {
			ports[i] = previous[i]
		}
		ports[i].Index = number
		ports[i].Name = "Port " + strconv.Itoa(number)
		ports[i].Media = interfaceMedia(name)
	}
	return ports, nil
}

func interfaceMedia(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasPrefix(name, "twentyfive"):
		return "SFP28"
	case strings.HasPrefix(name, "te"):
		return "SFP+"
	case strings.HasPrefix(name, "fo"), strings.HasPrefix(name, "forty"):
		return "QSFP28"
	case strings.HasPrefix(name, "hundred"):
		return "QSFP28"
	default:
		return "unknown"
	}
}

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
		if port.Media == "SFP+" && port.Speed >= 25000 {
			port.Media = "SFP28"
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
