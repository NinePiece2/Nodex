package snmp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"nodex/internal/model"
)

type Poller struct {
	host      string
	port      uint16
	community string
	timeout   time.Duration
}

type PollResult struct {
	Device   model.Device
	Warnings []error
}

func NewPoller(target, community string, timeout time.Duration) (*Poller, error) {
	host, portText, err := net.SplitHostPort(target)
	if err != nil || host == "" {
		return nil, errors.New("SNMP target must be a host and UDP port")
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return nil, errors.New("SNMP target port must be between 1 and 65535")
	}
	if strings.TrimSpace(community) == "" || len(community) > 20 {
		return nil, errors.New("SNMP community must contain 1 to 20 characters")
	}
	if timeout <= 0 {
		return nil, errors.New("SNMP timeout must be positive")
	}
	return &Poller{host: host, port: uint16(port), community: community, timeout: timeout}, nil
}

func (p *Poller) Poll(ctx context.Context, base model.Device) (PollResult, error) {
	if err := ctx.Err(); err != nil {
		return PollResult{}, err
	}
	client := &gosnmp.GoSNMP{
		Target:         p.host,
		Port:           p.port,
		Transport:      "udp",
		Community:      p.community,
		Version:        gosnmp.Version2c,
		Timeout:        p.timeout,
		Retries:        0,
		MaxRepetitions: 25,
		Context:        ctx,
	}
	if err := client.Connect(); err != nil {
		return PollResult{}, fmt.Errorf("connect to SNMP agent %s:%d: %w", p.host, p.port, err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			log.Printf("close SNMP connection: %v", err)
		}
	}()

	names, nameErr := walkTable(client, ifNameOID)
	var descriptions map[int]any
	var descrErr error
	if nameErr != nil || !mapsPhysicalPorts(names, len(base.Ports)) {
		nameRows := len(names)
		nameRecognized := countPhysicalPorts(names, len(base.Ports))
		nameSample := interfaceNameSample(names, len(base.Ports))
		descriptions, descrErr = walkTable(client, ifDescrOID)
		if descrErr == nil {
			if names == nil {
				names = make(map[int]any, len(descriptions))
			}
			for ifIndex, value := range descriptions {
				if current, ok := names[ifIndex]; !ok || !isPhysicalPortName(stringValue(current)) {
					if isPhysicalPortName(stringValue(value)) {
						names[ifIndex] = value
					}
				}
			}
		}
		if !mapsPhysicalPorts(names, len(base.Ports)) {
			return PollResult{}, fmt.Errorf(
				"SNMP agent did not expose all physical ports through ifName or ifDescr (ifName rows=%d, recognized=%d; ifDescr rows=%d, recognized=%d; missing ports=%s; unmatched ifName=%s; unmatched ifDescr=%s; errors: ifName=%v, ifDescr=%v)",
				nameRows, nameRecognized,
				len(descriptions), countPhysicalPorts(descriptions, len(base.Ports)),
				missingPhysicalPorts(names, len(base.Ports)),
				nameSample, interfaceNameSample(descriptions, len(base.Ports)), nameErr, descrErr,
			)
		}
	}

	operStatus, err := walkTable(client, ifOperStatusOID)
	if err != nil {
		return PollResult{}, fmt.Errorf("read SNMP interface operational states: %w", err)
	}
	adminStatus, err := walkTable(client, ifAdminStatusOID)
	if err != nil {
		return PollResult{}, fmt.Errorf("read SNMP interface administrative states: %w", err)
	}

	highSpeed, highSpeedErr := walkTable(client, ifHighSpeedOID)
	speed, speedErr := walkTable(client, ifSpeedOID)
	if highSpeedErr != nil && speedErr != nil {
		return PollResult{}, fmt.Errorf("read SNMP interface speeds: ifHighSpeed: %v; ifSpeed: %w", highSpeedErr, speedErr)
	}

	hcIn, hcInErr := walkTable(client, ifHCInOctetsOID)
	hcOut, hcOutErr := walkTable(client, ifHCOutOctetsOID)
	inOctets, inErr := walkTable(client, ifInOctetsOID)
	outOctets, outErr := walkTable(client, ifOutOctetsOID)
	duplex, duplexErr := walkTable(client, duplexStatusOID)

	device := base
	device.Ports = append([]model.Port(nil), base.Ports...)
	device.LAGs = append([]model.LAG(nil), base.LAGs...)
	for i := range device.LAGs {
		device.LAGs[i].MACs = nil
	}
	device.LLDPNeighbors = nil
	ifIndexToPort, err := applyInterfaces(
		&device, names, operStatus, adminStatus, highSpeed, speed,
		hcIn, hcOut, inOctets, outOctets, duplex,
	)
	if err != nil {
		return PollResult{}, err
	}

	result := PollResult{Device: device}
	if highSpeedErr != nil || speedErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("some interface speed values may be unavailable: ifHighSpeed: %v; ifSpeed: %v", highSpeedErr, speedErr))
	}
	if hcInErr != nil && inErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("interface receive-byte counters unavailable: ifHCInOctets: %v; ifInOctets: %v", hcInErr, inErr))
	}
	if hcOutErr != nil && outErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("interface transmit-byte counters unavailable: ifHCOutOctets: %v; ifOutOctets: %v", hcOutErr, outErr))
	}
	if duplexErr != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("interface duplex values unavailable: %w", duplexErr))
	}

	pollOpticIdentity(client, &result, ifIndexToPort)
	if err := pollLAGs(client, &result.Device, ifIndexToPort); err != nil {
		result.Warnings = append(result.Warnings, fmt.Errorf("read LAG membership; retaining previous membership: %w", err))
	}
	if len(result.Device.LAGs) > 0 {
		if err := pollLAGIDs(client, &result.Device); err != nil {
			result.Warnings = append(result.Warnings, fmt.Errorf("read LAG identifiers: %w", err))
		}
		if err := pollLACPState(client, &result.Device, ifIndexToPort); err != nil {
			result.Warnings = append(result.Warnings, fmt.Errorf("read LACP member state: %w", err))
		}
	}
	if err := pollLLDP(client, &result, names, ifIndexToPort); err != nil {
		result.Warnings = append(result.Warnings, err)
	}
	if err := pollMACs(client, &result, ifIndexToPort); err != nil {
		result.Warnings = append(result.Warnings, err)
	}
	return result, nil
}
