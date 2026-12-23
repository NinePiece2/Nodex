package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"unifi-dell-emc-adapter/internal/config"
	"unifi-dell-emc-adapter/internal/inform"
	"unifi-dell-emc-adapter/internal/model"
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
	log.Printf("starting read-only adapter for %s (%s), controller %s", device.Name, device.MAC, cfg.ControllerURL)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	nextFullReport := time.Now()
	for {
		fullReport := !time.Now().Before(nextFullReport)
		if err := sendReport(ctx, client, device, state, fullReport); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("inform failed: %v", err)
		}
		if fullReport {
			nextFullReport = time.Now().Add(cfg.FullReportInterval)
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

func sendReport(ctx context.Context, client *inform.Client, device model.Device, state *inform.State, full bool) error {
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
		if len(response.Body) != 0 {
			changed, err := inform.ApplyAdoptionReply(response.Body, device.MAC, state)
			if err != nil {
				return err
			}
			if changed {
				if err := inform.SaveState(state); err != nil {
					return err
				}
				log.Print("saved adoption state")
			}
		}
	default:
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return errors.New("controller returned HTTP " + response.Status)
		}
	}
	return nil
}
