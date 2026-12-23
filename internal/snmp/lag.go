package snmp

import (
	"errors"
	"fmt"
	"sort"

	"github.com/gosnmp/gosnmp"
	"unifi-dell-emc-adapter/internal/model"
)

const (
	lagIfIndexOID     = "1.3.6.1.4.1.6027.3.2.1.1.1.1.3"
	lacpActorStateOID = "1.3.6.1.4.1.6027.3.2.1.1.7.1.5"
)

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
