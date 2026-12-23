package main

import (
	"testing"

	"unifi-dell-emc-adapter/internal/model"
)

func TestShouldIncludeFullTelemetry(t *testing.T) {
	tests := []struct {
		name            string
		snmpEnabled     bool
		hasSNMPSnapshot bool
		fullDue         bool
		want            bool
	}{
		{name: "SNMP has no snapshot yet"},
		{name: "SNMP snapshot is sent between polls", snmpEnabled: true, hasSNMPSnapshot: true, want: true},
		{name: "synthetic report is due", fullDue: true, want: true},
		{name: "synthetic check-in omits full tables"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := shouldIncludeFullTelemetry(test.snmpEnabled, test.hasSNMPSnapshot, test.fullDue)
			if got != test.want {
				t.Fatalf("shouldIncludeFullTelemetry(%t, %t, %t) = %t, want %t",
					test.snmpEnabled, test.hasSNMPSnapshot, test.fullDue, got, test.want)
			}
		})
	}
}

func TestSetUplinkOnlyMarksConfiguredActivePort(t *testing.T) {
	device := model.Device{Ports: []model.Port{
		{Index: 1, Up: true, IsUplink: true},
		{Index: 2, Up: true},
		{Index: 3, Up: false},
	}}
	setUplink(&device, 2)
	if device.Ports[0].IsUplink || !device.Ports[1].IsUplink || device.Ports[2].IsUplink {
		t.Fatalf("incorrect uplink selection: %+v", device.Ports)
	}
	setUplink(&device, 3)
	if device.Ports[1].IsUplink || device.Ports[2].IsUplink {
		t.Fatal("down port was marked as uplink")
	}
}
