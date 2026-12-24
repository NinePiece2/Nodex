package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nodex/internal/config"
	"nodex/internal/inform"
	"nodex/internal/model"
	"nodex/internal/snmp"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	state, err := inform.LoadState(cfg.StatePath, cfg.InitialKey)
	if err != nil {
		log.Fatalf("load state: %v", err)
	}

	client, err := inform.NewClient(cfg.ControllerURL, cfg.DeviceMAC, cfg.HTTPTimeout)
	if err != nil {
		log.Fatalf("create inform client: %v", err)
	}
	device := model.FakeSwitch(cfg)
	var poller *snmp.Poller
	if cfg.SNMPCommunity != "" {
		poller, err = snmp.NewPoller(net.JoinHostPort(cfg.DeviceIP, "161"), cfg.SNMPCommunity, cfg.SNMPTimeout)
		if err != nil {
			log.Fatalf("configure SNMP poller: %v", err)
		}
		device.Ports = nil
	}
	log.Printf("starting read-only adapter for %s (%s), controller %s", device.Name, device.MAC, cfg.ControllerURL)
	if poller == nil {
		log.Print("SNMP_COMMUNITY is unset; using synthetic port data")
	} else {
		log.Printf("SNMPv2c polling enabled for %s", net.JoinHostPort(cfg.DeviceIP, "161"))
	}
	if cfg.UplinkPort != 0 {
		log.Printf("configured physical port %d as uplink when operationally up", cfg.UplinkPort)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	nextFullReport := time.Now()
	nextSNMPRetry := time.Time{}
	hasSNMPSnapshot := false
	ackLogs := &acknowledgementLogger{debug: cfg.DebugLogs}
	for {
		now := time.Now()
		fullDue := !now.Before(nextFullReport)
		if fullDue && poller != nil && !now.Before(nextSNMPRetry) {
			result, err := poller.Poll(ctx, device)
			if err != nil {
				if hasSNMPSnapshot {
					log.Printf("SNMP poll failed; retaining last successful telemetry snapshot: %v", err)
				} else {
					log.Printf("SNMP poll failed; skipping full report: %v", err)
				}
				nextSNMPRetry = time.Now().Add(cfg.CheckinInterval)
			} else {
				device = result.Device
				hasSNMPSnapshot = true
				nextSNMPRetry = time.Now().Add(cfg.FullReportInterval)
				nextFullReport = time.Now().Add(cfg.FullReportInterval)
				if cfg.UplinkPort > len(device.Ports) {
					log.Printf("SNMP poll warning: configured uplink port %d is not in the discovered %d-port layout", cfg.UplinkPort, len(device.Ports))
				}
				for _, warning := range result.Warnings {
					log.Printf("SNMP poll warning: %v", warning)
				}
			}
		}
		if poller == nil && fullDue {
			nextFullReport = time.Now().Add(cfg.FullReportInterval)
		}
		if cfg.UplinkPort != 0 {
			setUplink(&device, cfg.UplinkPort)
		}
		fullReport := shouldIncludeFullTelemetry(poller != nil, hasSNMPSnapshot, fullDue)
		if err := sendReport(ctx, client, device, state, fullReport, ackLogs); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("inform failed: %v", err)
		}

		timer := time.NewTimer(cfg.CheckinInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			log.Print("stopping")
			return
		case <-timer.C:
		}
	}
}

func setUplink(device *model.Device, uplinkPort int) {
	for i := range device.Ports {
		port := &device.Ports[i]
		port.IsUplink = port.Index == uplinkPort && port.Up
	}
}

func shouldIncludeFullTelemetry(snmpEnabled, hasSNMPSnapshot, fullDue bool) bool {
	if snmpEnabled {
		return hasSNMPSnapshot
	}
	return fullDue
}

type acknowledgementLogger struct {
	debug            bool
	loggedAdoptedAck bool
}

func (l *acknowledgementLogger) logUnchanged(state *inform.State) {
	if state.Adopted && l.loggedAdoptedAck {
		if l.debug {
			log.Printf("DEBUG controller acknowledged inform (HTTP 200, no adoption-state changes; adopted=%t, cfgversion=%s)", state.Adopted, state.ConfigVer)
		}
		return
	}
	log.Printf("controller acknowledged inform (HTTP 200, no adoption-state changes; adopted=%t, cfgversion=%s)", state.Adopted, state.ConfigVer)
	if state.Adopted {
		l.loggedAdoptedAck = true
	}
}

func sendReport(ctx context.Context, client *inform.Client, device model.Device, state *inform.State, full bool, ackLogs *acknowledgementLogger) error {
	payload, err := inform.BuildReport(device, state, full)
	if err != nil {
		return err
	}
	response, err := client.Post(ctx, payload, state.Key)
	if err != nil {
		return err
	}
	switch response.StatusCode {
	case 404:
		log.Print("controller has seen the device; adoption is pending")
	case 200:
		if len(response.Body) == 0 {
			log.Print("controller acknowledged inform (HTTP 200, empty reply; adoption state unchanged)")
			break
		}
		changed, err := inform.ApplyAdoptionReply(response.Body, device.MAC, state)
		if err != nil {
			return err
		}
		if changed {
			if err := inform.SaveState(state); err != nil {
				return err
			}
			log.Printf("saved adoption state (adopted=%t, cfgversion=%s)", state.Adopted, state.ConfigVer)
		} else {
			ackLogs.logUnchanged(state)
		}
	default:
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return errors.New("controller returned HTTP " + response.Status)
		}
	}
	return nil
}
