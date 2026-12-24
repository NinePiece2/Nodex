package inform

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"testing"

	"nodex/internal/config"
	"nodex/internal/model"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	mac, _ := hex.DecodeString("02005e202240")
	key, _ := hex.DecodeString("ba86f2bbe107c7c57eb5f2690775c712")
	want := []byte(`{"type":"device","ports":[1,49]}`)

	packet, err := Encode(want, mac, key)
	if err != nil {
		t.Fatal(err)
	}
	info, got, err := Decode(packet, key)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("decoded payload = %s, want %s", got, want)
	}
	if !bytes.Equal(info.MAC[:], mac) {
		t.Fatalf("decoded MAC = %x, want %x", info.MAC, mac)
	}
}

func TestDecodeRejectsTamperedPacket(t *testing.T) {
	mac, _ := hex.DecodeString("02005e202240")
	key, _ := hex.DecodeString("ba86f2bbe107c7c57eb5f2690775c712")
	packet, err := Encode([]byte(`{}`), mac, key)
	if err != nil {
		t.Fatal(err)
	}
	packet[len(packet)-1] ^= 0x01
	if _, _, err := Decode(packet, key); err == nil {
		t.Fatal("Decode accepted a packet with an invalid GCM tag")
	}
}

func TestBuildReportUsesFakeSwitchPorts(t *testing.T) {
	cfg := config.Config{
		DeviceMAC: "02:00:5e:20:22:40", DeviceIP: "192.0.2.1",
		Netmask: "255.255.255.0", Hostname: "test-switch",
		ControllerURL: "http://192.0.2.10:8080/inform",
		Model:         "US48PRO", ModelDisplay: "USW-Pro-48-PoE", Version: "7.6.11.17272",
	}
	device := model.FakeSwitch(cfg)
	state := &State{Key: make([]byte, 16), ConfigVer: "1"}
	payload, err := BuildReport(device, state, true)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		MAC       string           `json:"mac"`
		InformIP  string           `json:"inform_ip"`
		PortTable []map[string]any `json:"port_table"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatal(err)
	}
	if report.MAC != cfg.DeviceMAC || report.InformIP != "192.0.2.10" {
		t.Fatalf("identity fields = (%q, %q)", report.MAC, report.InformIP)
	}
	if len(report.PortTable) != 54 {
		t.Fatalf("port count = %d, want 54", len(report.PortTable))
	}
	for _, index := range []int{1, 49} {
		if got := report.PortTable[index-1]["up"]; got != true {
			t.Errorf("port %d up = %v, want true", index, got)
		}
		if got := report.PortTable[index-1]["sfp_found"]; got != true {
			t.Errorf("port %d sfp_found = %v, want true", index, got)
		}
	}
	if got := report.PortTable[48]["is_uplink"]; got != true {
		t.Errorf("port 49 is_uplink = %v, want true", got)
	}
}

func TestBuildReportManagementPortFollowsPhysicalLayout(t *testing.T) {
	device := model.FakeSwitch(config.Config{DeviceMAC: "02:00:5e:20:22:40"})
	device.Ports = device.Ports[:24]
	payload, err := BuildReport(device, &State{Key: make([]byte, 16)}, true)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Interfaces []struct {
			NumPort int `json:"num_port"`
		} `json:"if_table"`
		Ethernet []struct {
			NumPort int `json:"num_port"`
		} `json:"ethernet_table"`
		Ports []json.RawMessage `json:"port_table"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Ports) != 24 || len(report.Interfaces) != 1 || report.Interfaces[0].NumPort != 25 || len(report.Ethernet) != 1 || report.Ethernet[0].NumPort != 25 {
		t.Fatalf("unexpected report layout: %+v", report)
	}
}

func TestBuildReportIncludesPolledNeighborsAndLearnedMACs(t *testing.T) {
	cfg := config.Config{
		DeviceMAC: "02:00:5e:20:22:40", DeviceIP: "192.0.2.1",
		Netmask: "255.255.255.0", Hostname: "test-switch",
		ControllerURL: "http://192.0.2.10:8080/inform",
		Model:         "US48PRO", ModelDisplay: "USW-Pro-48-PoE", Version: "7.6.11.17272",
	}

	device := model.FakeSwitch(cfg)
	device.Ports[0].MACs = []model.LearnedMAC{{MAC: "00:11:22:33:44:55", VLAN: 120}}
	device.Ports[0].IsUplink = true
	device.Ports[0].OpticsPolled = true
	device.Ports[0].SNMPOptic = &model.OpticIdentity{Compliance: "10GBASE-T", Vendor: "Vendor", Part: "PART-1", Serial: "SERIAL"}
	device.LLDPNeighbors = []model.LLDPNeighbor{{
		PortIndex: 1, ChassisID: "00:aa:bb:cc:dd:ee", PortID: "Ethernet1",
		PortDescription: "Switch port 1", SystemName: "neighbor",
		SystemDescription: "Dell switch",
	}}
	state := &State{Key: make([]byte, 16), ConfigVer: "1"}
	payload, err := BuildReport(device, state, true)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Uplink    string `json:"uplink"`
		PortTable []struct {
			MACs       []map[string]any `json:"mac_table"`
			IfName     string           `json:"ifname"`
			IsUplink   bool             `json:"is_uplink"`
			SFPFound   bool             `json:"sfp_found"`
			Compliance string           `json:"sfp_compliance"`
			Serial     string           `json:"sfp_serial"`
			Vendor     string           `json:"sfp_vendor"`
			Part       string           `json:"sfp_part"`
		} `json:"port_table"`
		LLDP []map[string]any `json:"lldp_table"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.PortTable) == 0 {
		t.Fatal("port table is empty")
	}
	if report.Uplink != "eth0" || report.PortTable[0].IfName != "Ethernet0" {
		t.Fatalf("uplink=%q port ifname=%q", report.Uplink, report.PortTable[0].IfName)
	}
	if port := report.PortTable[0]; !port.IsUplink || !port.SFPFound || port.Compliance != "10GBASE-T" || port.Serial != "SERIAL" || port.Vendor != "Vendor" || port.Part != "PART-1" {
		t.Fatalf("uplink/optic fields = %+v", port)
	}
	if len(report.PortTable[0].MACs) != 1 ||
		report.PortTable[0].MACs[0]["mac"] != "00:11:22:33:44:55" ||
		report.PortTable[0].MACs[0]["vlan"] != float64(120) {
		t.Fatalf("port 1 MAC table = %#v", report.PortTable[0].MACs)
	}
	if len(report.LLDP) != 1 ||
		report.LLDP[0]["local_port_idx"] != float64(1) ||
		report.LLDP[0]["local_port_name"] != report.PortTable[0].IfName ||
		report.LLDP[0]["is_wired"] != true ||
		report.LLDP[0]["system_name"] != "neighbor" {
		t.Fatalf("LLDP table = %#v", report.LLDP)
	}
}

func TestBuildReportAggregateCapacityForAllModels(t *testing.T) {
	for _, test := range []struct {
		name  string
		model string
		full  bool
		lags  []model.LAG
		want  float64
	}{
		{name: "ECS without snapshot", model: "USWF066", want: 54},
		{name: "ECS with three groups", model: "USWF066", full: true, want: 54, lags: []model.LAG{
			{ID: 1, Members: []int{1, 2}},
			{ID: 2, Members: []int{3, 4}},
			{ID: 3, Members: []int{5, 6}},
		}},
		{name: "other model without snapshot", model: "US48PRO", want: 54},
		{name: "other model with snapshot", model: "USWF066", full: true, want: 54},
	} {
		t.Run(test.name, func(t *testing.T) {
			device := model.FakeSwitch(config.Config{DeviceMAC: "02:00:5e:20:22:40", Model: test.model})
			device.LAGs = test.lags
			payload, err := BuildReport(device, &State{Key: make([]byte, 16)}, test.full)
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				Caps map[string]any `json:"switch_caps"`
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatal(err)
			}
			if got := report.Caps["max_aggregate_sessions"]; got != test.want {
				t.Fatalf("aggregate capacity = %v, want %v", got, test.want)
			}
		})
	}
}

func TestBuildReportIncludesLAGMembersAndIndividualNeighbors(t *testing.T) {
	device := model.FakeSwitch(config.Config{DeviceMAC: "02:00:5e:20:22:40"})
	device.LAGs = []model.LAG{{ID: 3, Members: []int{1, 2}}}
	active := true
	device.Ports[0].LACPActive = &active
	device.Ports[0].Speed = 10000
	device.Ports[1].Speed = 25000
	device.LLDPNeighbors = []model.LLDPNeighbor{
		{PortIndex: 1, ChassisID: "00:11:22:33:44:55", PortID: "Port 1"},
		{PortIndex: 2, ChassisID: "00:11:22:33:44:55", PortID: "Port 2"},
	}
	payload, err := BuildReport(device, &State{Key: make([]byte, 16)}, true)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Ports  []map[string]any `json:"port_table"`
		LLDP   []map[string]any `json:"lldp_table"`
		Groups []map[string]any `json:"link_aggregation_groups"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatal(err)
	}
	for _, port := range report.Ports[:2] {
		if port["lag_member"] != true || port["lag_idx"] != float64(3) || port["op_mode"] != "aggregate" {
			t.Fatalf("LAG port fields = %v", port)
		}
	}
	if report.Ports[0]["aggregated_by"] != false || report.Ports[1]["aggregated_by"] != float64(1) {
		t.Fatalf("LAG port relationships = %v, %v", report.Ports[0]["aggregated_by"], report.Ports[1]["aggregated_by"])
	}
	if len(report.Groups) != 1 || report.Groups[0]["lag_idx"] != float64(3) || report.Groups[0]["type"] != "lag" ||
		!reflect.DeepEqual(report.Groups[0]["aggregate_members"], []any{float64(1), float64(2)}) ||
		!reflect.DeepEqual(report.Ports[0]["aggregate_members"], []any{float64(1), float64(2)}) {
		t.Fatalf("LAG groups = %v; primary members = %v", report.Groups, report.Ports[0]["aggregate_members"])
	}
	if report.Ports[0]["aggregate_num_ports"] != float64(2) || report.Ports[0]["service_mac_table"] == nil {
		t.Fatalf("LAG primary port fields = %v", report.Ports[0])
	}
	if _, ok := report.Ports[1]["aggregate_num_ports"]; ok {
		t.Fatalf("LAG count sent on secondary port: %v", report.Ports[1])
	}
	states, ok := report.Ports[0]["lacp_state"].([]any)
	if !ok || len(states) != 2 {
		t.Fatalf("LACP member states = %v", report.Ports[0]["lacp_state"])
	}
	first, firstOK := states[0].(map[string]any)
	second, secondOK := states[1].(map[string]any)
	if !firstOK || !secondOK || first["member_port"] != float64(1) || first["speed"] != float64(10000) || first["active"] != true ||
		second["member_port"] != float64(2) || second["speed"] != float64(25000) {
		t.Fatalf("LACP member rows = %v", states)
	}
	if _, ok := second["active"]; ok {
		t.Fatalf("unknown LACP state should be omitted: %v", second)
	}
	if _, ok := report.Ports[1]["lacp_state"]; ok {
		t.Fatalf("LACP member list sent on secondary port: %v", report.Ports[1])
	}
	if _, ok := report.Ports[2]["lag_member"]; ok {
		t.Fatalf("non-member marked as a LAG port: %v", report.Ports[2])
	}
	if len(report.LLDP) != 2 || report.LLDP[0]["local_port_idx"] != float64(1) ||
		report.LLDP[1]["local_port_idx"] != float64(2) || report.LLDP[0]["chassis_id"] != report.LLDP[1]["chassis_id"] {
		t.Fatalf("LAG LLDP neighbors = %v", report.LLDP)
	}
}

func TestBuildReportLAGWithoutDellIdentifier(t *testing.T) {
	device := model.FakeSwitch(config.Config{DeviceMAC: "02:00:5e:20:22:40"})
	device.LAGs = []model.LAG{{Members: []int{1, 2}}}
	payload, err := BuildReport(device, &State{Key: make([]byte, 16)}, true)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Ports  []map[string]any `json:"port_table"`
		Groups []map[string]any `json:"link_aggregation_groups"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Groups) != 0 || report.Ports[0]["lag_idx"] != nil || report.Ports[1]["lag_idx"] != nil ||
		!reflect.DeepEqual(report.Ports[0]["aggregate_members"], []any{float64(1), float64(2)}) {
		t.Fatalf("report with unavailable ID: groups=%v ports=%v", report.Groups, report.Ports[:2])
	}
}

func TestBuildReportAggregatesLAGMACs(t *testing.T) {
	device := model.FakeSwitch(config.Config{DeviceMAC: "02:00:5e:20:22:40"})
	device.LAGs = []model.LAG{{IfIndex: 200, Members: []int{1, 2}, MACs: []model.LearnedMAC{
		{MAC: "00:00:00:00:00:01", VLAN: 10},
		{MAC: "00:00:00:00:00:01", VLAN: 20},
	}}}
	device.Ports[0].MACs = []model.LearnedMAC{{MAC: "00:00:00:00:00:01", VLAN: 10}}
	device.Ports[1].MACs = []model.LearnedMAC{{MAC: "00:00:00:00:00:02", VLAN: 30}}
	device.Ports[2].MACs = []model.LearnedMAC{{MAC: "00:00:00:00:00:03", VLAN: 40}}
	device.LLDPNeighbors = []model.LLDPNeighbor{{
		PortIndex: 2, ChassisID: "00:00:00:00:00:02", ChassisIDSubtype: 4,
	}}
	payload, err := BuildReport(device, &State{Key: make([]byte, 16)}, true)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Ports []struct {
			MACs []model.LearnedMAC `json:"mac_table"`
		} `json:"port_table"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatal(err)
	}
	want := []model.LearnedMAC{
		{MAC: "00:00:00:00:00:02", VLAN: 30},
		{MAC: "00:00:00:00:00:01", VLAN: 10},
		{MAC: "00:00:00:00:00:01", VLAN: 20},
	}
	if !reflect.DeepEqual(report.Ports[0].MACs, want) {
		t.Fatalf("primary port MACs = %v, want %v", report.Ports[0].MACs, want)
	}
	if !reflect.DeepEqual(report.Ports[1].MACs, device.Ports[1].MACs) || !reflect.DeepEqual(report.Ports[2].MACs, device.Ports[2].MACs) {
		t.Fatalf("individual port MACs changed: %v, %v", report.Ports[1].MACs, report.Ports[2].MACs)
	}
}

func TestPortReportUsesOpticInventoryRatherThanLinkState(t *testing.T) {
	temp, voltage, current, tx, rx := 23.621094, 3.3064, 5.904, -3.297542, -1.681302
	entry := makePortReport(model.Port{
		Media: "SFP28", Up: false, OpticsPolled: true,
		SNMPOptic: &model.OpticIdentity{
			Compliance: "10GBASE-SR", Serial: "SERIAL",
			Temperature: &temp, Voltage: &voltage, Current: &current, TXPower: &tx, RXPower: &rx,
		},
		IsUplink: true,
	})
	if entry["sfp_found"] != true || entry["sfp_compliance"] != "10GBASE-SR" || entry["sfp_serial"] != "SERIAL" || entry["is_uplink"] != true {
		t.Fatalf("port report = %#v", entry)
	}
	for key, want := range map[string]string{
		"sfp_temperature": "23.621", "sfp_voltage": "3.306", "sfp_current": "5.904",
		"sfp_txpower": "-3.30", "sfp_rxpower": "-1.68",
	} {
		if got := entry[key]; got != want {
			t.Errorf("%s = %v, want %q", key, got, want)
		}
	}
	absent := makePortReport(model.Port{Media: "QSFP28", Up: true, OpticsPolled: true})
	if absent["sfp_found"] != false {
		t.Fatalf("absent optic reported as found: %#v", absent)
	}
	for _, field := range []string{"sfp_temperature", "sfp_voltage", "sfp_current", "sfp_txpower", "sfp_rxpower"} {
		if _, ok := absent[field]; ok {
			t.Errorf("absent optic has %s", field)
		}
	}
}

func TestApplyAdoptionReplyOnlyUpdatesAllowlistedState(t *testing.T) {
	mac, _ := hex.DecodeString("02005e202240")
	key, _ := hex.DecodeString("ba86f2bbe107c7c57eb5f2690775c712")
	nextKey := "0102030405060708090a0b0c0d0e0f10"
	reply := []byte(`{"authkey":"` + nextKey + `","state":2,"cfgversion":"2","port_overrides":[{"port_idx":1,"enable":false}]}`)
	packet, err := Encode(reply, mac, key)
	if err != nil {
		t.Fatal(err)
	}
	state := &State{Key: key, ConfigVer: "1"}
	changed, err := ApplyAdoptionReply(packet, "02:00:5e:20:22:40", state)
	if err != nil {
		t.Fatal(err)
	}
	wantKey, _ := hex.DecodeString(nextKey)
	if !changed || !state.Adopted || state.ConfigVer != "2" || !bytes.Equal(state.Key, wantKey) {
		t.Fatalf("adoption state not applied: changed=%v state=%+v", changed, state)
	}
}

func TestApplyAdoptionReplyAcceptsUncompressedGCM(t *testing.T) {
	mac, _ := hex.DecodeString("02005e202240")
	key, _ := hex.DecodeString("ba86f2bbe107c7c57eb5f2690775c712")
	nextKey := "0102030405060708090a0b0c0d0e0f10"
	reply := []byte(`{"_type":"setparam","mgmt_cfg":"authkey=` + nextKey + `\ncfgversion=2\nuse_aes_gcm=true\n"}`)
	packet := encodeUncompressedPacket(t, reply, mac, key)
	state := &State{Key: key, ConfigVer: "1"}

	changed, err := ApplyAdoptionReply(packet, "02:00:5e:20:22:40", state)
	if err != nil {
		t.Fatal(err)
	}
	wantKey, _ := hex.DecodeString(nextKey)
	if !changed || !state.Adopted || state.ConfigVer != "2" || !bytes.Equal(state.Key, wantKey) {
		t.Fatalf("adoption state not applied: changed=%v state=%+v", changed, state)
	}
}

func encodeUncompressedPacket(t *testing.T, payload, mac, key []byte) []byte {
	t.Helper()
	header := make([]byte, headerSize)
	copy(header[:4], packetMagic[:])
	binary.BigEndian.PutUint32(header[4:8], packetVersion)
	copy(header[8:14], mac)
	binary.BigEndian.PutUint16(header[14:16], flagEncrypted|flagGCM)
	nonce := []byte("0123456789abcdef")
	copy(header[16:32], nonce)
	binary.BigEndian.PutUint32(header[32:36], payloadVersion)
	binary.BigEndian.PutUint32(header[36:40], uint32(len(payload)+gcmTagSize))

	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, gcmNonceSize)
	if err != nil {
		t.Fatal(err)
	}
	return append(header, gcm.Seal(nil, nonce, payload, header)...)
}
