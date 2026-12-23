package inform

import (
	"encoding/json"
	"fmt"
	"time"

	"unifi-dell-emc-adapter/internal/model"
)

func BuildReport(device model.Device, state *State, full bool) ([]byte, error) {
	if state == nil || len(state.Key) != 16 {
		return nil, fmt.Errorf("report requires a valid state key")
	}
	now := time.Now().Unix()
	report := map[string]any{
		"mac":                  device.MAC,
		"serial":               serialFromMAC(device.MAC),
		"model":                device.Model,
		"version":              device.Version,
		"ip":                   device.IP,
		"inform_url":           device.InformURL,
		"inform_ip":            model.InformIP(device.InformURL),
		"cfgversion":           state.ConfigVer,
		"default":              !state.Adopted,
		"state":                adoptionState(state.Adopted),
		"locating":             false,
		"hostname":             device.Name,
		"bootrom_version":      "1.0.0",
		"model_display":        device.ModelDisplay,
		"manufacturer_id":      86,
		"required_version":     "4.0.0",
		"selfrun_beacon":       true,
		"discovery_response":   false,
		"isolated":             false,
		"connect_request_ip":   device.IP,
		"connect_request_port": "36800",
		"netmask":              device.Netmask,
		"fw_caps":              1073741824,
		"hw_caps":              0,
		"sys_error_caps":       0,
		"has_speaker":          false,
		"ever_crash":           false,
		"ever_recovery":        false,
		"has_eth1":             false,
		"has_fan":              false,
		"has_temperature":      false,
		"reboot_duration":      120,
		"update_duration":      600,
		"switch_caps": map[string]any{
			"max_mirror_sessions":    1,
			"max_aggregate_sessions": 0,
			"feature_caps":           557100,
			"vlan_caps":              6,
		},
		"total_max_power": 0,
		"if_table": []map[string]any{{
			"name": "eth0", "mac": device.MAC, "ip": device.IP, "netmask": device.Netmask,
			"num_port": 55, "speed": 1000, "up": true, "full_duplex": true,
		}},
		"ethernet_table": []map[string]any{{
			"mac": device.MAC, "name": "eth0", "num_port": 55, "other_macs": []string{},
		}},
		"stp_version":  "rstp",
		"stp_priority": "32768",
		"time":         now,
		"uptime":       fmt.Sprintf("%d", int64(time.Since(device.StartedAt).Seconds())),
		"system-stats": map[string]string{"cpu": "0.0", "mem": "0.0"},
		"sys_stats": map[string]any{
			"loadavg_1": "0.00", "loadavg_5": "0", "loadavg_15": "0",
			"mem_total": 0, "mem_used": 0, "mem_buffer": 0,
		},
	}
	if full {
		report["port_table"] = make([]map[string]any, 0, len(device.Ports))
		for _, port := range device.Ports {
			report["port_table"] = append(report["port_table"].([]map[string]any), makePortReport(port))
		}
		report["lldp_table"] = []map[string]any{}
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		return nil, fmt.Errorf("encode inform report: %w", err)
	}
	return encoded, nil
}

func makePortReport(port model.Port) map[string]any {
	speed := port.Speed
	state := "disabled"
	if port.Up {
		state = "forwarding"
	}
	entry := map[string]any{
		"port_idx":     port.Index,
		"name":         port.Name,
		"media":        port.Media,
		"up":           port.Up,
		"enable":       true,
		"speed_caps":   1048608,
		"is_uplink":    port.IsUplink,
		"speed":        speed,
		"full_duplex":  port.FullDuplex,
		"autoneg":      true,
		"jumbo":        false,
		"flowctrl_rx":  false,
		"flowctrl_tx":  false,
		"stp_state":    state,
		"stp_pathcost": 20000,
		"rx_bytes":     port.RXBytes,
		"tx_bytes":     port.TXBytes,
		"rx_packets":   0,
		"tx_packets":   0,
		"rx_multicast": 0,
		"rx_broadcast": 0,
		"tx_multicast": 0,
		"tx_broadcast": 0,
		"rx_errors":    0,
		"tx_errors":    0,
		"rx_dropped":   0,
		"tx_dropped":   0,
		"rx_rate":      0,
		"tx_rate":      0,
		"rx_rate-max":  0,
		"tx_rate-max":  0,
		"mac_table":    []map[string]any{},
	}
	if port.Index > 48 {
		entry["port_poe"] = false
		entry["sfp_found"] = port.Up
	}
	return entry
}

func serialFromMAC(mac string) string {
	var serial [12]byte
	j := 0
	for i := 0; i < len(mac); i++ {
		if mac[i] != ':' {
			serial[j] = mac[i]
			j++
		}
	}
	for i := range serial {
		if serial[i] >= 'a' && serial[i] <= 'f' {
			serial[i] -= 'a' - 'A'
		}
	}
	return string(serial[:])
}

func adoptionState(adopted bool) int {
	if adopted {
		return 2
	}
	return 0
}
