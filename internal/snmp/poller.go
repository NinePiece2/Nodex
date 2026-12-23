package snmp

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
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

	lldpLocPortIDType    = "1.0.8802.1.1.2.1.3.7.1.2"
	lldpLocPortIDOID     = "1.0.8802.1.1.2.1.3.7.1.3"
	lldpRemChassisIDType = "1.0.8802.1.1.2.1.4.1.1.4"
	lldpRemChassisIDOID  = "1.0.8802.1.1.2.1.4.1.1.5"
	lldpRemPortIDType    = "1.0.8802.1.1.2.1.4.1.1.6"
	lldpRemPortIDOID     = "1.0.8802.1.1.2.1.4.1.1.7"
	lldpRemPortDescOID   = "1.0.8802.1.1.2.1.4.1.1.8"
	lldpRemSysNameOID    = "1.0.8802.1.1.2.1.4.1.1.9"
	lldpRemSysDescOID    = "1.0.8802.1.1.2.1.4.1.1.10"

	dot1dBasePortIfIndexOID = "1.3.6.1.2.1.17.1.4.1.2"
	dot1qTpFdbPortOID       = "1.3.6.1.2.1.17.7.1.2.2.1.2"
	dot1qTpFdbStatusOID     = "1.3.6.1.2.1.17.7.1.2.2.1.3"

	opticTableOID     = "1.3.6.1.4.1.6027.3.11.1.3.1.1."
	lagIfIndexOID     = "1.3.6.1.4.1.6027.3.2.1.1.1.1.3"
	lacpActorStateOID = "1.3.6.1.4.1.6027.3.2.1.1.7.1.5"
)

var physicalPortName = regexp.MustCompile(`(?i)^(?:te|tengige|tengigabitethernet|twentyfivegige|twentyfivegigabitethernet|fo|fortygige|fortygigabitethernet|hundredgige|hundredgigabitethernet|eth|ethernet)\s*(\d+(?:/\d+){1,2})$`)

type Poller struct {
	host      string
	port      uint16
	community string
	timeout   time.Duration
}

type PollResult struct {
	Device   model.Device
	Warnings []error
}

func NewPoller(target, community string, timeout time.Duration) (*Poller, error) {
	host, portText, err := net.SplitHostPort(target)
	if err != nil || host == "" {
		return nil, errors.New("SNMP target must be a host and UDP port")
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return nil, errors.New("SNMP target port must be between 1 and 65535")
	}
	if strings.TrimSpace(community) == "" || len(community) > 20 {
		return nil, errors.New("SNMP community must contain 1 to 20 characters")
	}
	if timeout <= 0 {
		return nil, errors.New("SNMP timeout must be positive")
	}
	return &Poller{host: host, port: uint16(port), community: community, timeout: timeout}, nil
}

func (p *Poller) Poll(ctx context.Context, base model.Device) (PollResult, error) {
	if err := ctx.Err(); err != nil {
		return PollResult{}, err
	}
	client := &gosnmp.GoSNMP{
		Target:         p.host,
		Port:           p.port,
		Transport:      "udp",
		Community:      p.community,
		Version:        gosnmp.Version2c,
		Timeout:        p.timeout,
		Retries:        0,
		MaxRepetitions: 25,
		Context:        ctx,
	}
	if err := client.Connect(); err != nil {
		return PollResult{}, fmt.Errorf("connect to SNMP agent %s:%d: %w", p.host, p.port, err)
	}
	defer client.Close()

	names, nameErr := walkTable(client, ifNameOID)
	var descriptions map[int]any
	var descrErr error
	if nameErr != nil || !mapsPhysicalPorts(names, len(base.Ports)) {
		nameRows := len(names)
		nameRecognized := countPhysicalPorts(names, len(base.Ports))
		nameSample := interfaceNameSample(names, len(base.Ports))
		descriptions, descrErr = walkTable(client, ifDescrOID)
		if descrErr == nil {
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
		}
		if !mapsPhysicalPorts(names, len(base.Ports)) {
			return PollResult{}, fmt.Errorf(
				"SNMP agent did not expose all physical ports through ifName or ifDescr (ifName rows=%d, recognized=%d; ifDescr rows=%d, recognized=%d; missing ports=%s; unmatched ifName=%s; unmatched ifDescr=%s; errors: ifName=%v, ifDescr=%v)",
				nameRows, nameRecognized,
				len(descriptions), countPhysicalPorts(descriptions, len(base.Ports)),
				missingPhysicalPorts(names, len(base.Ports)),
				nameSample, interfaceNameSample(descriptions, len(base.Ports)), nameErr, descrErr,
			)
		}
	}

	operStatus, err := walkTable(client, ifOperStatusOID)
	if err != nil {
		return PollResult{}, fmt.Errorf("read SNMP interface operational states: %w", err)
	}
	adminStatus, err := walkTable(client, ifAdminStatusOID)
	if err != nil {
		return PollResult{}, fmt.Errorf("read SNMP interface administrative states: %w", err)
	}

	highSpeed, highSpeedErr := walkTable(client, ifHighSpeedOID)
	speed, speedErr := walkTable(client, ifSpeedOID)
	if highSpeedErr != nil && speedErr != nil {
		return PollResult{}, fmt.Errorf("read SNMP interface speeds: ifHighSpeed: %v; ifSpeed: %w", highSpeedErr, speedErr)
	}

	hcIn, hcInErr := walkTable(client, ifHCInOctetsOID)
	hcOut, hcOutErr := walkTable(client, ifHCOutOctetsOID)
	inOctets, inErr := walkTable(client, ifInOctetsOID)
	outOctets, outErr := walkTable(client, ifOutOctetsOID)
	duplex, duplexErr := walkTable(client, duplexStatusOID)

	device := base
	device.Ports = append([]model.Port(nil), base.Ports...)
	device.LLDPNeighbors = nil
	ifIndexToPort, err := applyInterfaces(
		&device, names, operStatus, adminStatus, highSpeed, speed,
		hcIn, hcOut, inOctets, outOctets, duplex,
	)
	if err != nil {
		return PollResult{}, err
	}

	result := PollResult{Device: device}
	if highSpeedErr != nil || speedErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("some interface speed values may be unavailable: ifHighSpeed: %v; ifSpeed: %v", highSpeedErr, speedErr))
	}
	if hcInErr != nil && inErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("interface receive-byte counters unavailable: ifHCInOctets: %v; ifInOctets: %v", hcInErr, inErr))
	}
	if hcOutErr != nil && outErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("interface transmit-byte counters unavailable: ifHCOutOctets: %v; ifOutOctets: %v", hcOutErr, outErr))
	}
	if duplexErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("interface duplex values unavailable: %w", duplexErr))
	}

	pollOpticIdentity(client, &result, ifIndexToPort)
	if err := pollLAGs(client, &result.Device, ifIndexToPort); err != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("read LAG membership; retaining previous membership: %w", err))
	}
	if len(result.Device.LAGs) > 0 {
		if err := pollLAGIDs(client, &result.Device); err != nil {
			result.Warnings = append(result.Warnings, fmt.Errorf("read LAG identifiers: %w", err))
		}
		if err := pollLACPState(client, &result.Device, ifIndexToPort); err != nil {
			result.Warnings = append(result.Warnings, fmt.Errorf("read LACP member state: %w", err))
		}
	}
	if err := pollLLDP(client, &result, names, ifIndexToPort); err != nil {
		result.Warnings = append(result.Warnings, err)
	}
	if err := pollMACs(client, &result, ifIndexToPort); err != nil {
		result.Warnings = append(result.Warnings, err)
	}
	return result, nil
}

func pollLACPState(client *gosnmp.GoSNMP, device *model.Device, ifIndexToPort map[int]int) error {
	states, err := walkTable(client, lacpActorStateOID)
	if err != nil {
		return err
	}
	return applyLACPState(device, ifIndexToPort, states)
}

func applyLACPState(device *model.Device, ifIndexToPort map[int]int, states map[int]any) error {
	for i := range device.Ports {
		device.Ports[i].LACPActive = nil
	}
	memberPorts := make(map[int]bool)
	for _, lag := range device.LAGs {
		for _, port := range lag.Members {
			memberPorts[port] = true
		}
	}
	for ifIndex, value := range states {
		port, ok := ifIndexToPort[ifIndex]
		if !ok || !memberPorts[port] || port < 1 || port > len(device.Ports) {
			continue
		}
		bits, ok := value.([]byte)
		if !ok || len(bits) == 0 {
			continue
		}
		// Dell returns extra octets; the MIB defines eight state bits in the first.
		active := bits[0]&0x3c == 0x3c && bits[0]&0x03 == 0
		device.Ports[port-1].LACPActive = &active
	}
	missing := 0
	for port := range memberPorts {
		if port < 1 || port > len(device.Ports) || device.Ports[port-1].LACPActive == nil {
			missing++
		}
	}
	if missing > 0 {
		return fmt.Errorf("state unavailable for %d LAG member(s); active status omitted", missing)
	}
	return nil
}

func pollLAGIDs(client *gosnmp.GoSNMP, device *model.Device) error {
	for i := range device.LAGs {
		device.LAGs[i].ID = 0
	}
	ids, err := walkTable(client, lagIfIndexOID)
	if err != nil {
		return err
	}
	return applyLAGIDs(device, ids)
}

func applyLAGIDs(device *model.Device, ids map[int]any) error {
	idsByIfIndex := make(map[int]int, len(ids))
	for id, value := range ids {
		ifIndex, ok := uintValue(value)
		if !ok || ifIndex == 0 || id <= 0 {
			continue
		}
		index := int(ifIndex)
		if _, exists := idsByIfIndex[index]; exists {
			idsByIfIndex[index] = 0
		} else {
			idsByIfIndex[index] = id
		}
	}
	missing := 0
	for i := range device.LAGs {
		lag := &device.LAGs[i]
		lag.ID = idsByIfIndex[lag.IfIndex]
		if lag.ID == 0 {
			missing++
		}
	}
	if missing > 0 {
		return fmt.Errorf("identifiers unavailable or ambiguous for %d LAG(s)", missing)
	}
	return nil
}

func pollLAGs(client *gosnmp.GoSNMP, device *model.Device, ifIndexToPort map[int]int) error {
	types, err := walkTable(client, ifTypeOID)
	if err != nil {
		return fmt.Errorf("interface types: %w", err)
	}
	if len(types) == 0 {
		return errors.New("interface type table is empty")
	}
	stack, err := client.BulkWalkAll(ifStackStatusOID)
	if err != nil {
		return fmt.Errorf("interface stack: %w", err)
	}
	if len(stack) == 0 {
		return errors.New("interface stack table is empty")
	}
	return applyLAGs(device, ifIndexToPort, types, stack)
}

func applyLAGs(device *model.Device, ifIndexToPort map[int]int, types map[int]any, stack []gosnmp.SnmpPDU) error {
	groups := make(map[int][]int)
	portGroup := make(map[int]int)
	for _, row := range stack {
		indices, err := suffixIndices(row.Name, ifStackStatusOID)
		if err != nil {
			return err
		}
		if len(indices) != 2 {
			return fmt.Errorf("unexpected interface stack index in OID %q", row.Name)
		}
		higher, lower := int(indices[0]), int(indices[1])
		if !uintValueEquals(row.Value, 1) || !uintValueEquals(types[higher], 161) {
			continue
		}
		port, ok := ifIndexToPort[lower]
		if !ok {
			continue
		}
		if previous, ok := portGroup[port]; ok {
			if previous != higher {
				return fmt.Errorf("physical port %d appears in multiple LAGs", port)
			}
			continue
		}
		portGroup[port] = higher
		groups[higher] = append(groups[higher], port)
	}
	lags := make([]model.LAG, 0, len(groups))
	for ifIndex, members := range groups {
		sort.Ints(members)
		lags = append(lags, model.LAG{IfIndex: ifIndex, Members: members})
	}
	sort.Slice(lags, func(i, j int) bool { return lags[i].Members[0] < lags[j].Members[0] })
	device.LAGs = lags
	return nil
}

func pollOpticIdentity(client *gosnmp.GoSNMP, result *PollResult, ifIndexToPort map[int]int) {
	tables := opticTables{}
	for _, column := range []struct {
		name, oid string
		dest      *map[int]any
	}{
		{"presence", "3", &tables.presence},
		{"media", "4", &tables.media},
		{"vendor", "5", &tables.vendors},
		{"part", "6", &tables.parts},
		{"serial", "7", &tables.serials},
	} {
		values, err := walkTable(client, opticTableOID+column.oid)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Errorf("read Dell optic %s: %w", column.name, err))
			return
		}
		if len(values) == 0 {
			result.Warnings = append(result.Warnings, fmt.Errorf("Dell optic %s table is empty; retaining previous identity", column.name))
			return
		}
		*column.dest = values
	}
	for _, column := range []struct {
		name, oid string
		dest      *map[int]any
	}{
		{"transmit power", "8", &tables.txPower},
		{"receive power", "12", &tables.rxPower},
		{"temperature", "16", &tables.temperature},
		{"voltage", "17", &tables.voltage},
		{"bias current", "18", &tables.current},
	} {
		values, err := walkTable(client, opticTableOID+column.oid)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Errorf("read Dell optic %s: %w", column.name, err))
			break
		}
		*column.dest = values
	}
	incomplete, invalidReadings := applyOpticIdentity(&result.Device, ifIndexToPort, tables)
	if incomplete > 0 {
		result.Warnings = append(result.Warnings, fmt.Errorf("Dell optic identity has incomplete rows for %d ports; retaining previous identity", incomplete))
	}
	if invalidReadings > 0 {
		result.Warnings = append(result.Warnings, fmt.Errorf("ignored %d invalid Dell optic sensor readings", invalidReadings))
	}
}

type opticTables struct {
	presence, media, vendors, parts, serials map[int]any
	temperature, voltage, current            map[int]any
	txPower, rxPower                         map[int]any
}

func applyOpticIdentity(device *model.Device, ifIndexToPort map[int]int, tables opticTables) (int, int) {
	incomplete := 0
	invalidReadings := 0
	for ifIndex, portNumber := range ifIndexToPort {
		if portNumber < 1 || portNumber > len(device.Ports) {
			continue
		}
		port := &device.Ports[portNumber-1]
		presence, hasPresence := uintValue(tables.presence[ifIndex])
		media, hasMedia := opticText(tables.media[ifIndex])
		vendor, hasVendor := opticText(tables.vendors[ifIndex])
		part, hasPart := opticText(tables.parts[ifIndex])
		serial, hasSerial := opticText(tables.serials[ifIndex])
		if !hasPresence || (presence != 1 && presence != 2) || !hasMedia || !hasVendor || !hasPart || !hasSerial {
			if hasPresence || hasMedia || hasVendor || hasPart || hasSerial {
				incomplete++
			}
			continue
		}
		port.OpticsPolled = true
		if presence == 2 {
			port.SNMPOptic = nil
			continue
		}
		identity := model.OpticIdentity{Compliance: media, Vendor: vendor, Part: part, Serial: serial}
		for _, reading := range []struct {
			value any
			dest  **float64
		}{
			{tables.temperature[ifIndex], &identity.Temperature},
			{tables.voltage[ifIndex], &identity.Voltage},
			{tables.current[ifIndex], &identity.Current},
			{tables.txPower[ifIndex], &identity.TXPower},
			{tables.rxPower[ifIndex], &identity.RXPower},
		} {
			value, err := opticReading(reading.value)
			if err != nil {
				invalidReadings++
			}
			*reading.dest = value
		}
		// Some passive DACs report zero for all electrical sensors without DOM.
		if identity.Temperature != nil && *identity.Temperature == 0 &&
			identity.Voltage != nil && *identity.Voltage == 0 &&
			identity.Current != nil && *identity.Current == 0 &&
			identity.TXPower == nil && identity.RXPower == nil {
			identity.Temperature, identity.Voltage, identity.Current = nil, nil, nil
		}
		port.SNMPOptic = &identity
	}
	return incomplete, invalidReadings
}

func opticReading(value any) (*float64, error) {
	if value == nil {
		return nil, nil
	}
	text, ok := opticText(value)
	if !ok {
		return nil, errors.New("invalid optic sensor type")
	}
	if text == "" {
		return nil, nil
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return nil, errors.New("invalid optic sensor value")
	}
	return &number, nil
}

func opticText(value any) (string, bool) {
	var text string
	switch value := value.(type) {
	case []byte:
		text = string(value)
	case string:
		text = value
	default:
		return "", false
	}
	return strings.Trim(strings.TrimSpace(text), "\x00 "), true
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

func walkTable(client *gosnmp.GoSNMP, oid string) (map[int]any, error) {
	pdus, err := client.BulkWalkAll(oid)
	if err != nil {
		return nil, err
	}
	values := make(map[int]any, len(pdus))
	for _, pdu := range pdus {
		index, err := singleIndex(pdu.Name, oid)
		if err != nil {
			return nil, err
		}
		values[index] = pdu.Value
	}
	return values, nil
}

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
		portNumber, ok := ifIndexToPort[ifIndex]
		if !ok {
			continue
		}
		port := &result.Device.Ports[portNumber-1]
		port.MACs = append(port.MACs, model.LearnedMAC{
			MAC: net.HardwareAddr(key.mac[:]).String(), VLAN: int(key.vlan),
		})
	}
	sortMACsWithLLDPPriority(&result.Device)
	return nil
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

type fdbKey struct {
	vlan uint64
	mac  [6]byte
}

func walkFdbTable(client *gosnmp.GoSNMP, oid string) (map[fdbKey]any, error) {
	pdus, err := client.BulkWalkAll(oid)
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

func singleIndex(name, base string) (int, error) {
	indices, err := suffixIndices(name, base)
	if err != nil {
		return 0, err
	}
	if len(indices) != 1 || indices[0] > uint64(^uint(0)>>1) {
		return 0, fmt.Errorf("unexpected SNMP table index in OID %q", name)
	}
	return int(indices[0]), nil
}

func suffixIndices(name, base string) ([]uint64, error) {
	name = strings.TrimPrefix(name, ".")
	base = strings.TrimPrefix(base, ".")
	prefix := base + "."
	if !strings.HasPrefix(name, prefix) {
		return nil, fmt.Errorf("SNMP OID %q is outside table %q", name, base)
	}
	parts := strings.Split(strings.TrimPrefix(name, prefix), ".")
	indices := make([]uint64, len(parts))
	for i, part := range parts {
		value, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid SNMP table index in OID %q: %w", name, err)
		}
		indices[i] = value
	}
	return indices, nil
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

func uintValue(value any) (uint64, bool) {
	if value == nil {
		return 0, false
	}
	switch value.(type) {
	case int, int32, int64, uint, uint32, uint64, *big.Int, big.Int:
	default:
		return 0, false
	}
	number := gosnmp.ToBigInt(value)
	if number == nil || number.Sign() < 0 || !number.IsUint64() {
		return 0, false
	}
	return number.Uint64(), true
}

func uintValueEquals(value any, expected uint64) bool {
	number, ok := uintValue(value)
	return ok && number == expected
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case []byte:
		return string(typed)
	case string:
		return typed
	default:
		return fmt.Sprint(value)
	}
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
