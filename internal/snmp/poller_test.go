package snmp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
	"nodex/internal/inform"
	"nodex/internal/model"
)

func TestParsePhysicalPort(t *testing.T) {
	tests := []struct {
		name string
		want int
		ok   bool
	}{
		{name: "Te 1/1", want: 1, ok: true},
		{name: "TenGigE1/1/1", want: 1, ok: true},
		{name: "TenGigabitEthernet 1/48", want: 48, ok: true},
		{name: "Fo 1/49", want: 49, ok: true},
		{name: "fortyGigE 1/51/1", want: 51, ok: true},
		{name: "fortyGigE 1/53/1", want: 53, ok: true},
		{name: "HundredGigE 1/54", want: 54, ok: true},
		{name: "GigabitEthernet 1/64", want: 64, ok: true},
		{name: "Vlan 1"},
		{name: "Management 1/1"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parsePhysicalPort(test.name)
			if got != test.want || ok != test.ok {
				t.Fatalf("parsePhysicalPort(%q) = (%d, %t), want (%d, %t)", test.name, got, ok, test.want, test.ok)
			}
		})
	}
}

func TestDiscoverPorts(t *testing.T) {
	for _, count := range []int{24, 54, 64} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			names := make(map[int]any, count)
			for i := 1; i <= count; i++ {
				names[1000+i] = fmt.Sprintf("Te 1/%d", i)
			}
			previous := []model.Port{{SNMPOptic: &model.OpticIdentity{Vendor: "retained"}}}
			ports, err := discoverPorts(names, previous)
			if err != nil {
				t.Fatal(err)
			}
			if len(ports) != count || ports[count-1].Index != count || ports[count-1].Name != fmt.Sprintf("Port %d", count) {
				t.Fatalf("discovered ports: %+v", ports)
			}
			if ports[0].SNMPOptic == nil || ports[0].SNMPOptic.Vendor != "retained" {
				t.Fatal("previous optic identity not retained")
			}
			oper, admin := make(map[int]any), make(map[int]any)
			for i := 1; i <= count; i++ {
				oper[1000+i], admin[1000+i] = 1, 1
			}
			device := model.Device{Ports: ports}
			mapping, err := applyInterfaces(&device, names, oper, admin, nil, nil, nil, nil, nil, nil, nil)
			if err != nil || len(mapping) != count || !device.Ports[count-1].Up {
				t.Fatalf("applying interfaces: mapping=%v, error=%v", mapping, err)
			}
		})
	}
}

func TestFortyGigPortsKeepOpticalMediaInReport(t *testing.T) {
	names := map[int]any{101: "Fo 1/1", 102: "fortyGigE 1/2/1", 103: "HundredGigE 1/3"}
	ports, err := discoverPorts(names, nil)
	if err != nil {
		t.Fatal(err)
	}
	device := model.Device{MAC: "02:00:5e:20:22:40", StartedAt: time.Now(), Ports: ports}
	mapping, err := applyInterfaces(&device, names,
		map[int]any{101: 1, 102: 2, 103: 1}, map[int]any{101: 1, 102: 1, 103: 1},
		map[int]any{101: 40000, 103: 100000}, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	applyOpticIdentity(&device, mapping, opticTables{
		presence: map[int]any{101: 1, 102: 2},
		media:    map[int]any{101: "40GBASE-SR4", 102: ""},
		vendors:  map[int]any{101: "vendor", 102: ""},
		parts:    map[int]any{101: "part", 102: ""},
		serials:  map[int]any{101: "serial", 102: ""},
	})
	payload, err := inform.BuildReport(device, &inform.State{Key: make([]byte, 16)}, true)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Ports []struct {
			Media      string `json:"media"`
			Speed      int    `json:"speed"`
			SFPFound   *bool  `json:"sfp_found"`
			Compliance string `json:"sfp_compliance"`
		} `json:"port_table"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Ports) != 3 {
		t.Fatalf("port count = %d, want 3", len(report.Ports))
	}
	for i, port := range report.Ports {
		if port.Media != "QSFP28" || port.SFPFound == nil || *port.SFPFound != (i != 1) {
			t.Errorf("port %d = %+v", i+1, port)
		}
	}
	if report.Ports[0].Speed != 40000 || report.Ports[0].Compliance != "40GBASE-SR4" || report.Ports[2].Speed != 100000 {
		t.Fatalf("unexpected reported speeds or optic data: %+v", report.Ports)
	}
}

func TestMergeInterfaceNamesUsesDescriptionsAsFallback(t *testing.T) {
	names := map[int]any{10: "Te 1/1", 11: "unrecognized"}
	descriptions := map[int]any{10: "Ethernet 1/99", 11: "Te 1/2", 12: "Te 1/3", 13: "Vlan 1"}
	merged := mergeInterfaceNames(names, descriptions)
	ports, err := discoverPorts(merged, nil)
	if err != nil || len(ports) != 3 || merged[10] != "Te 1/1" || merged[11] != "Te 1/2" {
		t.Fatalf("merged names = %v, ports = %v, error = %v", merged, ports, err)
	}
}

func TestDiscoverPortsRejectsIncompleteOrAmbiguousLayouts(t *testing.T) {
	for _, test := range []struct {
		name     string
		names    map[int]any
		previous int
	}{
		{name: "empty", names: map[int]any{1: "Vlan 1"}},
		{name: "gap", names: map[int]any{1: "Te 1/1", 2: "Te 1/3"}},
		{name: "missing previous port", names: map[int]any{1: "Te 1/1"}, previous: 2},
		{name: "duplicate", names: map[int]any{1: "Te 1/1", 2: "Fo 1/1"}},
		{name: "stack", names: map[int]any{1: "Te 1/1", 2: "Te 2/2"}},
		{name: "breakout", names: map[int]any{1: "Te 1/1/2"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := discoverPorts(test.names, make([]model.Port, test.previous)); err == nil {
				t.Fatal("expected discovery to fail")
			}
		})
	}
}

func TestDecodeFdbIndex(t *testing.T) {
	key, ok := decodeFdbIndex([]uint64{120, 0, 17, 34, 51, 68, 85})
	if !ok {
		t.Fatal("decodeFdbIndex rejected a valid VLAN/MAC index")
	}
	if key.vlan != 120 || net.HardwareAddr(key.mac[:]).String() != "00:11:22:33:44:55" {
		t.Fatalf("decoded FDB index = VLAN %d, MAC %s", key.vlan, net.HardwareAddr(key.mac[:]))
	}
	if _, ok := decodeFdbIndex([]uint64{4095, 0, 17, 34, 51, 68, 85}); ok {
		t.Fatal("decodeFdbIndex accepted an out-of-range VLAN")
	}
	if _, ok := decodeFdbIndex([]uint64{1, 0, 17}); ok {
		t.Fatal("decodeFdbIndex accepted an incomplete index")
	}
}

type testFDBWalker struct {
	bulkCalls int
	nextCalls int
	err       error
}

func (w *testFDBWalker) BulkWalkAll(oid string) ([]gosnmp.SnmpPDU, error) {
	w.bulkCalls++
	return w.rows(oid)
}

func (w *testFDBWalker) WalkAll(oid string) ([]gosnmp.SnmpPDU, error) {
	w.nextCalls++
	return w.rows(oid)
}

func (w *testFDBWalker) rows(oid string) ([]gosnmp.SnmpPDU, error) {
	if w.err != nil {
		return nil, w.err
	}
	return []gosnmp.SnmpPDU{{Name: oid + ".120.0.17.34.51.68.85", Value: 3}}, nil
}

func TestWalkFdbTableUsesGetNextForStatus(t *testing.T) {
	for _, test := range []struct {
		name               string
		oid                string
		wantBulk, wantNext int
		err                error
	}{
		{name: "status", oid: dot1qTpFdbStatusOID, wantNext: 1},
		{name: "ports", oid: dot1qTpFdbPortOID, wantBulk: 1},
		{name: "status failure", oid: dot1qTpFdbStatusOID, wantNext: 1, err: errors.New("walk failed")},
	} {
		t.Run(test.name, func(t *testing.T) {
			walker := &testFDBWalker{err: test.err}
			values, err := walkFdbTable(walker, test.oid)
			if !errors.Is(err, test.err) {
				t.Fatalf("walk error = %v, want %v", err, test.err)
			}
			if walker.bulkCalls != test.wantBulk || walker.nextCalls != test.wantNext {
				t.Fatalf("bulk calls = %d, GETNEXT calls = %d", walker.bulkCalls, walker.nextCalls)
			}
			if test.err == nil && values[fdbKey{vlan: 120, mac: [6]byte{0, 17, 34, 51, 68, 85}}] != 3 {
				t.Fatalf("decoded values = %v", values)
			}
		})
	}
}

func TestApplyOpticIdentityUsesPhysicalIfIndexAndClearsRemovedModules(t *testing.T) {
	device := model.Device{Ports: []model.Port{
		{Index: 1, SNMPOptic: &model.OpticIdentity{Vendor: "old", Part: "old", Serial: "old"}},
		{Index: 2},
	}}
	mapping := map[int]int{2097164: 1, 2104325: 2}
	incomplete, invalid := applyOpticIdentity(&device, mapping, opticTables{
		presence:    map[int]any{2097164: 2, 2104325: 1},
		media:       map[int]any{2097164: []byte(""), 2104325: []byte("10GBASE-SR")},
		vendors:     map[int]any{2097164: []byte(""), 2104325: []byte(" FS \x00")},
		parts:       map[int]any{2097164: []byte(""), 2104325: []byte("SFP-10G-PC005")},
		serials:     map[int]any{2097164: []byte(""), 2104325: []byte("SERIAL")},
		temperature: map[int]any{2104325: []byte("23.621094")},
		voltage:     map[int]any{2104325: []byte("3.306400")},
		current:     map[int]any{2104325: []byte("5.904000")},
		txPower:     map[int]any{2104325: []byte("-3.297542")},
		rxPower:     map[int]any{2104325: []byte("-1.681302")},
	})
	if incomplete != 0 || invalid != 0 {
		t.Fatalf("incomplete=%d invalid=%d", incomplete, invalid)
	}
	if !device.Ports[0].OpticsPolled || device.Ports[0].SNMPOptic != nil {
		t.Fatalf("removed optic was not cleared: %+v", device.Ports[0])
	}
	if got := device.Ports[1].SNMPOptic; got == nil || got.Vendor != "FS" || got.Part != "SFP-10G-PC005" || got.Serial != "SERIAL" || got.Compliance != "10GBASE-SR" ||
		got.Temperature == nil || *got.Temperature != 23.621094 || got.Voltage == nil || *got.Voltage != 3.3064 ||
		got.Current == nil || *got.Current != 5.904 || got.TXPower == nil || *got.TXPower != -3.297542 || got.RXPower == nil || *got.RXPower != -1.681302 {
		t.Fatalf("mapped optic = %+v", got)
	}
}

func TestOpticSensorUnavailableAndInvalidValues(t *testing.T) {
	device := model.Device{Ports: []model.Port{{Index: 1}, {Index: 2}, {Index: 3}}}
	mapping := map[int]int{1: 1, 2: 2, 3: 3}
	presence := map[int]any{1: 1, 2: 1, 3: 1}
	identity := map[int]any{1: []byte("media"), 2: []byte("media"), 3: []byte("media")}
	_, invalid := applyOpticIdentity(&device, mapping, opticTables{
		presence: presence, media: identity, vendors: identity, parts: identity, serials: identity,
		temperature: map[int]any{1: []byte("0.000000"), 2: []byte("NaN"), 3: []byte("0")},
		voltage:     map[int]any{1: []byte("0.000000"), 2: []byte(""), 3: []byte("3.3")},
		current:     map[int]any{1: []byte("0.000000"), 2: []byte("Inf"), 3: []byte("0")},
		txPower:     map[int]any{2: []byte("-3.2"), 3: []byte("0")},
	})
	if invalid != 2 {
		t.Fatalf("invalid readings=%d, want 2", invalid)
	}
	if optic := device.Ports[0].SNMPOptic; optic.Temperature != nil || optic.Voltage != nil || optic.Current != nil {
		t.Fatalf("passive cable placeholders treated as readings: %+v", optic)
	}
	if optic := device.Ports[1].SNMPOptic; optic.Temperature != nil || optic.Current != nil || optic.TXPower == nil {
		t.Fatalf("invalid readings not isolated: %+v", optic)
	}
	if optic := device.Ports[2].SNMPOptic; optic.Temperature == nil || *optic.Temperature != 0 || optic.TXPower == nil || *optic.TXPower != 0 {
		t.Fatalf("valid zero values discarded: %+v", optic)
	}
}

func TestIncludeFDBEntryUsesLearnedStatusOrWarnedFallback(t *testing.T) {
	tests := []struct {
		name            string
		status          any
		statusAvailable bool
		want            bool
	}{
		{name: "learned", status: int(3), statusAvailable: true, want: true},
		{name: "static", status: int(5), statusAvailable: true},
		{name: "unknown status", statusAvailable: true},
		{name: "status walk unavailable", statusAvailable: false, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := includeFDBEntry(test.status, test.statusAvailable); got != test.want {
				t.Fatalf("includeFDBEntry(%v, %t) = %t, want %t", test.status, test.statusAvailable, got, test.want)
			}
		})
	}
}

func TestApplyMACsMapsAggregateAndPhysicalInterfaces(t *testing.T) {
	device := model.Device{
		Ports: []model.Port{{Index: 1}, {Index: 2}},
		LAGs:  []model.LAG{{IfIndex: 200, Members: []int{1, 2}}},
	}
	aggregate := fdbKey{vlan: 10, mac: [6]byte{0, 0, 0, 0, 0, 1}}
	physical := fdbKey{vlan: 20, mac: [6]byte{0, 0, 0, 0, 0, 2}}
	static := fdbKey{vlan: 10, mac: [6]byte{0, 0, 0, 0, 0, 3}}
	unmapped := fdbKey{vlan: 10, mac: [6]byte{0, 0, 0, 0, 0, 4}}
	applyMACs(&device, map[int]int{101: 1, 102: 2}, map[uint64]int{1: 200, 2: 102, 3: 999},
		map[fdbKey]any{aggregate: 1, physical: 2, static: 1, unmapped: 3},
		map[fdbKey]any{aggregate: 3, physical: 3, static: 5, unmapped: 3}, true)
	if want := []model.LearnedMAC{{MAC: "00:00:00:00:00:01", VLAN: 10}}; !reflect.DeepEqual(device.LAGs[0].MACs, want) {
		t.Fatalf("aggregate MACs = %v, want %v", device.LAGs[0].MACs, want)
	}
	if want := []model.LearnedMAC{{MAC: "00:00:00:00:00:02", VLAN: 20}}; !reflect.DeepEqual(device.Ports[1].MACs, want) {
		t.Fatalf("member MACs = %v, want %v", device.Ports[1].MACs, want)
	}
	if len(device.Ports[0].MACs) != 0 {
		t.Fatalf("aggregate MACs assigned to a physical member: %v", device.Ports[0].MACs)
	}
}

func TestAddLLDPNeighborSkipsDownPort(t *testing.T) {
	result := PollResult{
		Device: model.Device{Ports: []model.Port{{Index: 1, Up: false}, {Index: 2, Up: true}}},
	}
	if addLLDPNeighbor(&result, model.LLDPNeighbor{PortIndex: 1, SystemName: "stale"}) {
		t.Fatal("addLLDPNeighbor accepted a neighbor on a down port")
	}
	if !addLLDPNeighbor(&result, model.LLDPNeighbor{PortIndex: 2, SystemName: "active"}) {
		t.Fatal("addLLDPNeighbor rejected a neighbor on an active port")
	}
	if len(result.Device.LLDPNeighbors) != 1 || result.Device.LLDPNeighbors[0].SystemName != "active" {
		t.Fatalf("LLDP neighbors = %+v, want only active neighbor", result.Device.LLDPNeighbors)
	}
}

func TestMapLLDPLocalPorts(t *testing.T) {
	got := mapLLDPLocalPorts(
		map[int]any{10: []byte("TenGigE 1/47/1"), 11: []byte("unknown"), 12: int(1002), 13: []byte("duplicate"), 14: []byte("TenGigE 1/47/1")},
		map[int]any{10: 5, 11: 5, 13: 5, 14: 7},
		map[int]any{1001: []byte("TenGigE 1/47/1"), 1002: []byte("TenGigE 1/48/1"), 1003: []byte("duplicate"), 1004: []byte("duplicate")},
		map[int]int{1001: 47, 1002: 48, 1003: 1, 1004: 2},
	)
	want := map[uint64]int{10: 47, 12: 48}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LLDP local port mapping = %v, want %v", got, want)
	}
}

func TestDisplayLLDPIdentifiersBySubtype(t *testing.T) {
	if got := displayLLDPID([]byte("Port 1"), 5, 3); got != "Port 1" {
		t.Fatalf("text port ID = %q", got)
	}
	if got := displayLLDPID([]byte{0, 17, 34, 51, 68, 85}, 4, 4); got != "00:11:22:33:44:55" {
		t.Fatalf("MAC chassis ID = %q", got)
	}
	if got := displayOctets([]byte("Router")); got != "Router" {
		t.Fatalf("system name = %q", got)
	}
}

func TestApplyLAGsUsesActiveStackRowsForAggregateInterfaces(t *testing.T) {
	device := model.Device{LAGs: []model.LAG{{Members: []int{9, 10}}}}
	stack := []gosnmp.SnmpPDU{
		{Name: ifStackStatusOID + ".200.102", Value: 1},
		{Name: ifStackStatusOID + ".200.101", Value: 1},
		{Name: ifStackStatusOID + ".200.103", Value: 2},
		{Name: ifStackStatusOID + ".300.103", Value: 1},
		{Name: ifStackStatusOID + ".400.103", Value: 1},
		{Name: ifStackStatusOID + ".200.999", Value: 1},
	}
	if err := applyLAGs(&device, map[int]int{101: 1, 102: 2, 103: 3}, map[int]any{200: 161, 300: 135, 400: 161}, stack); err != nil {
		t.Fatal(err)
	}
	if want := []model.LAG{{IfIndex: 200, Members: []int{1, 2}}, {IfIndex: 400, Members: []int{3}}}; !reflect.DeepEqual(device.LAGs, want) {
		t.Fatalf("LAG membership = %v, want %v", device.LAGs, want)
	}
	if err := applyLAGs(&device, map[int]int{101: 1}, map[int]any{300: 135}, stack); err != nil {
		t.Fatal(err)
	}
	if len(device.LAGs) != 0 {
		t.Fatalf("stale LAG membership retained: %v", device.LAGs)
	}
}

func TestApplyLAGsRetainsPreviousMembershipOnInvalidStack(t *testing.T) {
	for _, stack := range [][]gosnmp.SnmpPDU{
		{{Name: ifStackStatusOID + ".200", Value: 1}},
		{{Name: ifStackStatusOID + ".200.101", Value: 1}, {Name: ifStackStatusOID + ".201.101", Value: 1}},
	} {
		device := model.Device{LAGs: []model.LAG{{Members: []int{2, 3}}}}
		err := applyLAGs(&device, map[int]int{101: 1}, map[int]any{200: 161, 201: 161}, stack)
		if err == nil || !reflect.DeepEqual(device.LAGs, []model.LAG{{Members: []int{2, 3}}}) {
			t.Fatalf("err=%v LAGs=%v; want error and retained membership", err, device.LAGs)
		}
	}
}

func TestApplyLAGIDsMapsDellPortChannelsAndRejectsAmbiguousIDs(t *testing.T) {
	device := model.Device{LAGs: []model.LAG{{IfIndex: 200}, {IfIndex: 400}, {IfIndex: 600, ID: 9}}}
	err := applyLAGIDs(&device, map[int]any{3: uint(200), 4: uint(400), 5: uint(400)})
	if err == nil {
		t.Fatal("expected a warning for ambiguous and missing LAG identifiers")
	}
	if device.LAGs[0].ID != 3 || device.LAGs[1].ID != 0 || device.LAGs[2].ID != 0 {
		t.Fatalf("LAG IDs = %+v", device.LAGs)
	}
}

func TestApplyLACPStateUsesDellActorOperationalBits(t *testing.T) {
	device := model.Device{
		Ports: make([]model.Port, 4),
		LAGs:  []model.LAG{{Members: []int{1, 2, 3, 4}}},
	}
	stale := true
	device.Ports[3].LACPActive = &stale
	err := applyLACPState(&device, map[int]int{101: 1, 102: 2, 103: 3, 104: 4}, map[int]any{
		101: []byte{0xfc, 0x76},
		102: []byte{0x38},
		103: []byte{0x3d},
		104: []byte{},
	})
	if err == nil {
		t.Fatal("expected a warning for the missing member state")
	}
	for index, want := range []bool{true, false, false} {
		active := device.Ports[index].LACPActive
		if active == nil || *active != want {
			t.Errorf("port %d active=%v, want %v", index+1, active, want)
		}
	}
	if device.Ports[3].LACPActive != nil {
		t.Fatal("missing LACP state should remain unknown")
	}
}

func TestSortMACsWithLLDPPriority(t *testing.T) {
	device := model.Device{
		Ports: []model.Port{{
			Index: 1,
			MACs: []model.LearnedMAC{
				{MAC: "00:00:00:00:00:01", VLAN: 1},
				{MAC: "00:00:00:00:00:aa", VLAN: 120},
				{MAC: "00:00:00:00:00:02", VLAN: 1},
			},
		}},
		LLDPNeighbors: []model.LLDPNeighbor{{
			PortIndex: 1, ChassisID: "00:00:00:00:00:aa", ChassisIDSubtype: 4,
		}},
	}
	sortMACsWithLLDPPriority(&device)
	if got := device.Ports[0].MACs[0].MAC; got != "00:00:00:00:00:aa" {
		t.Fatalf("first MAC = %s, want LLDP chassis MAC", got)
	}
	if got := device.Ports[0].MACs[1].MAC; got != "00:00:00:00:00:01" {
		t.Fatalf("second MAC = %s, want lowest VLAN/MAC among remaining entries", got)
	}
}

func TestApplyInterfacesMapsSNMPValuesToPhysicalPorts(t *testing.T) {
	device := model.Device{Ports: make([]model.Port, 54)}
	names := make(map[int]any, 54)
	operStatus := make(map[int]any, 54)
	adminStatus := make(map[int]any, 54)
	highSpeed := make(map[int]any, 54)
	hcIn := make(map[int]any, 54)
	hcOut := make(map[int]any, 54)
	duplex := make(map[int]any, 54)
	for port := 1; port <= 54; port++ {
		ifIndex := port + 1000
		prefix := "Te "
		if port > 48 {
			prefix = "Fo "
		}
		names[ifIndex] = fmt.Sprintf("%s1/%d", prefix, port)
		if port == 51 || port == 53 {
			names[ifIndex] = fmt.Sprintf("fortyGigE 1/%d/1", port)
		}
		operStatus[ifIndex] = int(2)
		adminStatus[ifIndex] = int(1)
		highSpeed[ifIndex] = uint32(25000)
		hcIn[ifIndex] = uint64(port) << 40
		hcOut[ifIndex] = uint64(port) << 41
		duplex[ifIndex] = int(3)
	}
	operStatus[1001] = int(1)
	adminStatus[1002] = int(2)
	highSpeed[1049] = uint32(100000)

	ifIndices, err := applyInterfaces(
		&device, names, operStatus, adminStatus, highSpeed, nil,
		hcIn, hcOut, nil, nil, duplex,
	)
	if err != nil {
		t.Fatal(err)
	}
	if ifIndices[1001] != 1 {
		t.Fatalf("ifIndex-to-port map = %v; ifIndex 1001 should map to port 1", ifIndices)
	}
	if port := device.Ports[0]; !port.Up || !port.Enabled || port.Speed != 25000 ||
		port.RXBytes != uint64(1)<<40 || port.TXBytes != uint64(1)<<41 || !port.FullDuplex {
		t.Fatalf("port 1 telemetry = %+v", port)
	}
	if port := device.Ports[1]; port.Up || port.Enabled {
		t.Fatalf("port 2 telemetry = %+v; expected link down and administratively disabled", port)
	}
	if port := device.Ports[48]; port.Speed != 100000 {
		t.Fatalf("port 49 speed = %d Mbps, want 100000", port.Speed)
	}
}

func TestSuffixIndices(t *testing.T) {
	got, err := suffixIndices(".1.0.8802.1.1.2.1.4.1.1.5.123.7.2", lldpRemChassisIDOID)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint64{123, 7, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("suffixIndices() = %v, want %v", got, want)
	}
}

func TestInterfaceNameDiagnosticsIdentifyUnmatchedNames(t *testing.T) {
	names := map[int]any{
		10: "Te 1/1",
		20: "Te 1/1",
		30: "Vlan 1",
	}
	sample := interfaceNameSample(names, 2)
	if !strings.Contains(sample, `20:"Te 1/1"`) || !strings.Contains(sample, `30:"Vlan 1"`) {
		t.Fatalf("interfaceNameSample() = %q, want duplicate and nonphysical names", sample)
	}
}

func TestNewPollerValidatesTargetAndCommunity(t *testing.T) {
	if _, err := NewPoller("192.0.2.1:161", "community", time.Second); err != nil {
		t.Fatalf("NewPoller rejected valid settings: %v", err)
	}
	for _, test := range []struct {
		target    string
		community string
		timeout   time.Duration
	}{
		{target: "192.0.2.1", community: "community", timeout: time.Second},
		{target: "192.0.2.1:0", community: "community", timeout: time.Second},
		{target: "192.0.2.1:161", community: "", timeout: time.Second},
		{target: "192.0.2.1:161", community: "123456789012345678901", timeout: time.Second},
		{target: "192.0.2.1:161", community: "community", timeout: 0},
	} {
		if _, err := NewPoller(test.target, test.community, test.timeout); err == nil {
			t.Errorf("NewPoller(%q, %q, %s) succeeded; want error", test.target, test.community, test.timeout)
		}
	}
}
