package main

import (
	"bytes"
	"context"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"unifi-dell-emc-adapter/internal/config"
	"unifi-dell-emc-adapter/internal/inform"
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

func TestSendReportLogsFirstAdoptedAcknowledgement(t *testing.T) {
	for _, debug := range []bool{false, true} {
		name := "normal"
		if debug {
			name = "debug"
		}
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := log.Default()
			oldOutput, oldFlags := logger.Writer(), logger.Flags()
			logger.SetOutput(&logs)
			logger.SetFlags(0)
			t.Cleanup(func() {
				logger.SetOutput(oldOutput)
				logger.SetFlags(oldFlags)
			})

			mac := "02:00:5e:20:22:40"
			macBytes, err := net.ParseMAC(mac)
			if err != nil {
				t.Fatal(err)
			}
			key := make([]byte, 16)
			state, err := inform.LoadState(filepath.Join(t.TempDir(), "state.json"), key)
			if err != nil {
				t.Fatal(err)
			}
			var body []byte
			status := http.StatusOK
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write(body)
			}))
			defer server.Close()
			client, err := inform.NewClient(server.URL, mac, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			device := model.FakeSwitch(config.Config{DeviceMAC: mac})
			ackLogs := &acknowledgementLogger{debug: debug}
			send := func(reply string) {
				t.Helper()
				body, err = inform.Encode([]byte(reply), macBytes, key)
				if err != nil {
					t.Fatal(err)
				}
				if err := sendReport(context.Background(), client, device, state, false, ackLogs); err != nil {
					t.Fatal(err)
				}
			}

			send(`{"state":0}`)
			send(`{"state":2}`)
			send(`{"state":2}`)
			send(`{"state":2}`)
			send(`{"state":2,"cfgversion":"2"}`)
			send(`{"state":2,"cfgversion":"2"}`)
			body = nil
			if err := sendReport(context.Background(), client, device, state, false, ackLogs); err != nil {
				t.Fatal(err)
			}
			status = http.StatusNotFound
			if err := sendReport(context.Background(), client, device, state, false, ackLogs); err != nil {
				t.Fatal(err)
			}
			status = http.StatusInternalServerError
			if err := sendReport(context.Background(), client, device, state, false, ackLogs); err == nil {
				t.Fatal("expected an error for HTTP 500")
			}

			output := logs.String()
			if strings.Count(output, "no adoption-state changes; adopted=false") != 1 ||
				strings.Count(output, "saved adoption state") != 2 ||
				strings.Count(output, "empty reply; adoption state unchanged") != 1 ||
				strings.Count(output, "adoption is pending") != 1 {
				t.Fatalf("missing expected logs: %s", output)
			}
			if count := strings.Count(output, "no adoption-state changes; adopted=true"); count != 1 && !debug || count != 3 && debug {
				t.Fatalf("adopted acknowledgement count = %d: %s", count, output)
			}
			wantDebug := 0
			if debug {
				wantDebug = 2
			}
			if count := strings.Count(output, "DEBUG controller acknowledged"); count != wantDebug {
				t.Fatalf("debug acknowledgement count = %d, want %d", count, wantDebug)
			}
		})
	}
}
