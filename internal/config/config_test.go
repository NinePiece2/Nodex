package config

import (
	"strings"
	"testing"
)

func TestUplinkConfiguration(t *testing.T) {
	t.Setenv("DEVICE_MAC", "02:00:5e:20:22:40")
	t.Setenv("DEVICE_IP", "192.0.2.1")
	t.Setenv("UNIFI_CONTROLLER_URL", "http://192.0.2.2:8080")
	t.Setenv("UPLINK_PORT", "51")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UplinkPort != 51 {
		t.Fatalf("configuration = %+v", cfg)
	}
	t.Setenv("UPLINK_PORT", "55")
	if cfg, err := Load(); err != nil || cfg.UplinkPort != 55 {
		t.Fatalf("uplink above 54: configuration = %+v, error = %v", cfg, err)
	}
	for _, value := range []string{"0", "-1", "invalid"} {
		t.Setenv("UPLINK_PORT", value)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "UPLINK_PORT") {
			t.Fatalf("UPLINK_PORT=%q: invalid uplink error = %v", value, err)
		}
	}
}

func TestDebugLogsConfiguration(t *testing.T) {
	t.Setenv("DEVICE_MAC", "02:00:5e:20:22:40")
	t.Setenv("DEVICE_IP", "192.0.2.1")
	t.Setenv("UNIFI_CONTROLLER_URL", "http://192.0.2.2:8080")
	for _, test := range []struct {
		value string
		want  bool
		bad   bool
	}{
		{value: ""},
		{value: "false"},
		{value: "true", want: true},
		{value: "invalid", bad: true},
	} {
		t.Run(test.value, func(t *testing.T) {
			t.Setenv("DEBUG_LOGS", test.value)
			cfg, err := Load()
			if test.bad {
				if err == nil || !strings.Contains(err.Error(), "DEBUG_LOGS") {
					t.Fatalf("invalid debug configuration error = %v", err)
				}
			} else if err != nil || cfg.DebugLogs != test.want {
				t.Fatalf("debug configuration = %t, error = %v", cfg.DebugLogs, err)
			}
		})
	}
}
