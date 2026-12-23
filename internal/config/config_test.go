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
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "UPLINK_PORT") {
		t.Fatalf("invalid uplink error = %v", err)
	}
}
