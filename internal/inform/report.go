package inform

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"time"

	"nodex/internal/model"
)

func BuildReport(device model.Device, state *State, full bool) ([]byte, error) {
	if state == nil || len(state.Key) != 16 {
		return nil, fmt.Errorf("report requires a valid state key")
	}
	now := time.Now().Unix()
	managementPort := len(device.Ports) + 1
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
			"max_aggregate_sessions": 54,
			"feature_caps":           557100,
			"vlan_caps":              6,
		},
		"total_max_power": 0,
		"if_table": []map[string]any{{
			"name": "eth0", "mac": device.MAC, "ip": device.IP, "netmask": device.Netmask,
			"num_port": managementPort, "speed": 1000, "up": true, "full_duplex": true,
		}},
		"ethernet_table": []map[string]any{{
			"mac": device.MAC, "name": "eth0", "num_port": managementPort, "other_macs": []string{},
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
		lagsByPort := make(map[int]model.LAG)
		groups := make([]map[string]any, 0, len(device.LAGs))
		portsByIndex := make(map[int]model.Port, len(device.Ports))
		for _, port := range device.Ports {
			portsByIndex[port.Index] = port
		}
		for _, lag := range device.LAGs {
			if lag.ID > 0 && len(lag.Members) > 0 {
				groups = append(groups, map[string]any{"lag_idx": lag.ID, "aggregate_members": lag.Members, "type": "lag"})
			}
			for _, port := range lag.Members {
				lagsByPort[port] = lag
			}
		}
		if len(groups) > 0 {
			report["link_aggregation_groups"] = groups
		}
		report["port_table"] = make([]map[string]any, 0, len(device.Ports))
		for _, port := range device.Ports {
			entry := makePortReport(port)
			if lag := lagsByPort[port.Index]; len(lag.Members) > 0 {
				members := lag.Members
				entry["op_mode"] = "aggregate"
				entry["lag_member"] = true
				if lag.ID > 0 {
					entry["lag_idx"] = lag.ID
				}
				if members[0] == port.Index {
					entry["aggregated_by"] = false
					entry["aggregate_members"] = members
					entry["aggregate_num_ports"] = len(members)
					entry["service_mac_table"] = []map[string]any{}
					macs := append([]model.LearnedMAC(nil), lag.MACs...)
					memberSet := make(map[int]bool, len(members))
					states := make([]map[string]any, 0, len(members))
					for _, index := range members {
						member, ok := portsByIndex[index]
						if !ok {
							return nil, fmt.Errorf("LAG references unknown physical port %d", index)
						}
						state := map[string]any{"member_port": index, "speed": member.Speed}
						if member.LACPActive != nil {
							state["active"] = *member.LACPActive
						}
						states = append(states, state)
						macs = append(macs, member.MACs...)
						memberSet[index] = true
					}
					neighborMACs := make(map[string]bool)
					for _, neighbor := range device.LLDPNeighbors {
						if memberSet[neighbor.PortIndex] && neighbor.ChassisIDSubtype == 4 {
							if mac, err := net.ParseMAC(neighbor.ChassisID); err == nil && len(mac) == 6 {
								neighborMACs[mac.String()] = true
							}
						}
					}
					entry["mac_table"] = makeMACReport(uniqueSortedMACs(macs, neighborMACs))
					entry["lacp_state"] = states
				} else {
					entry["aggregated_by"] = members[0]
				}
			}
			report["port_table"] = append(report["port_table"].([]map[string]any), entry)
		}
		report["lldp_table"] = makeLLDPReport(device.LLDPNeighbors)
	}
	for _, port := range device.Ports {
		if port.IsUplink && port.Up {
			report["uplink"] = "eth0"
			break
		}
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		return nil, fmt.Errorf("encode inform report: %w", err)
	}
	return encoded, nil
}

func uniqueSortedMACs(macs []model.LearnedMAC, neighborMACs map[string]bool) []model.LearnedMAC {
	seen := make(map[model.LearnedMAC]struct{}, len(macs))
	unique := make([]model.LearnedMAC, 0, len(macs))
	for _, mac := range macs {
		if _, ok := seen[mac]; !ok {
			seen[mac] = struct{}{}
			unique = append(unique, mac)
		}
	}
	sort.Slice(unique, func(i, j int) bool {
		if neighborMACs[unique[i].MAC] != neighborMACs[unique[j].MAC] {
			return neighborMACs[unique[i].MAC]
		}
		if unique[i].VLAN != unique[j].VLAN {
			return unique[i].VLAN < unique[j].VLAN
		}
		return unique[i].MAC < unique[j].MAC
	})
	return unique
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
		"ifname":       portInterfaceName(port.Index),
		"media":        port.Media,
		"up":           port.Up,
		"enable":       port.Enabled,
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
		"mac_table":    makeMACReport(port.MACs),
	}
	switch {
	case port.SNMPOptic != nil, port.Media == "SFP", port.Media == "SFP+", port.Media == "SFP28", port.Media == "QSFP+", port.Media == "QSFP28":
		entry["port_poe"] = false
		if port.SNMPOptic != nil {
			entry["sfp_found"] = true
			optic := port.SNMPOptic
			if optic.Compliance != "" {
				entry["sfp_compliance"] = optic.Compliance
			}
			if optic.Vendor != "" {
				entry["sfp_vendor"] = optic.Vendor
			}
			if optic.Part != "" {
				entry["sfp_part"] = optic.Part
			}
			if optic.Serial != "" {
				entry["sfp_serial"] = optic.Serial
			}
			for _, reading := range []struct {
				name      string
				value     *float64
				precision int
			}{
				{"sfp_temperature", optic.Temperature, 3},
				{"sfp_voltage", optic.Voltage, 3},
				{"sfp_current", optic.Current, 3},
				{"sfp_txpower", optic.TXPower, 2},
				{"sfp_rxpower", optic.RXPower, 2},
			} {
				if reading.value != nil {
					value := *reading.value
					if math.Round(value*math.Pow10(reading.precision)) == 0 {
						value = 0
					}
					entry[reading.name] = strconv.FormatFloat(value, 'f', reading.precision, 64)
				}
			}
		} else if port.OpticsPolled {
			entry["sfp_found"] = false
		} else {
			entry["sfp_found"] = port.Up
		}
	}
	return entry
}

func makeMACReport(macs []model.LearnedMAC) []map[string]any {
	entries := make([]map[string]any, 0, len(macs))
	for _, mac := range macs {
		entries = append(entries, map[string]any{
			"mac":  mac.MAC,
			"vlan": mac.VLAN,
		})
	}
	return entries
}

func makeLLDPReport(neighbors []model.LLDPNeighbor) []map[string]any {
	entries := make([]map[string]any, 0, len(neighbors))
	for _, neighbor := range neighbors {
		entries = append(entries, map[string]any{
			"local_port_idx":     neighbor.PortIndex,
			"local_port_name":    portInterfaceName(neighbor.PortIndex),
			"is_wired":           true,
			"chassis_id":         neighbor.ChassisID,
			"port_id":            neighbor.PortID,
			"port_descr":         neighbor.PortDescription,
			"system_name":        neighbor.SystemName,
			"system_description": neighbor.SystemDescription,
		})
	}
	return entries
}

func portInterfaceName(index int) string {
	return "Ethernet" + strconv.Itoa(index-1)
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
