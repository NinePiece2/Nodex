package snmp

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"
	"unifi-dell-emc-adapter/internal/model"
)

const opticTableOID = "1.3.6.1.4.1.6027.3.11.1.3.1.1."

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
