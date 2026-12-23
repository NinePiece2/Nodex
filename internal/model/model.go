package model

import (
	"net/url"
	"time"

	"unifi-dell-emc-adapter/internal/config"
)

type Device struct {
	MAC          string
	IP           string
	Netmask      string
	Name         string
	Model        string
	ModelDisplay string
	Version      string
	InformURL    string
	StartedAt    time.Time
	Ports        []Port
}

type Port struct {
	Index      int
	Name       string
	Media      string
	Up         bool
	Speed      int
	RXBytes    uint64
	TXBytes    uint64
	FullDuplex bool
	IsUplink   bool
}

func FakeSwitch(cfg config.Config) Device {
	ports := make([]Port, 54)
	for i := range ports {
		index := i + 1
		media := "SFP28"
		speed := 25000
		if index > 48 {
			media = "QSFP28"
			speed = 100000
		}
		ports[i] = Port{
			Index:      index,
			Name:       "Port " + itoa(index),
			Media:      media,
			Speed:      0,
			FullDuplex: false,
			IsUplink:   index == 49,
		}
		if index == 1 || index == 49 {
			ports[i].Up = true
			ports[i].Speed = speed
			ports[i].FullDuplex = true
		}
	}
	return Device{
		MAC:          cfg.DeviceMAC,
		IP:           cfg.DeviceIP,
		Netmask:      cfg.Netmask,
		Name:         cfg.Hostname,
		Model:        cfg.Model,
		ModelDisplay: cfg.ModelDisplay,
		Version:      cfg.Version,
		InformURL:    cfg.ControllerURL,
		StartedAt:    time.Now(),
		Ports:        ports,
	}
}

func InformIP(informURL string) string {
	parsed, err := url.Parse(informURL)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[i:])
}
