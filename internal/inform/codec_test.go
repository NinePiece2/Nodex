package inform

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"testing"

	"unifi-dell-emc-adapter/internal/config"
	"unifi-dell-emc-adapter/internal/model"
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
	}
	if got := report.PortTable[48]["is_uplink"]; got != true {
		t.Errorf("port 49 is_uplink = %v, want true", got)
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
