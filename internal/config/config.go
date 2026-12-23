package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DeviceMAC          string
	DeviceIP           string
	Netmask            string
	Hostname           string
	ControllerURL      string
	Model              string
	ModelDisplay       string
	Version            string
	StatePath          string
	InitialKey         []byte
	SNMPCommunity      string
	SNMPTimeout        time.Duration
	UplinkPort         int
	CheckinInterval    time.Duration
	FullReportInterval time.Duration
	HTTPTimeout        time.Duration
	DebugLogs          bool
}

func Load() (Config, error) {
	var cfg Config
	var err error

	cfg.DeviceMAC = strings.ToLower(strings.TrimSpace(os.Getenv("DEVICE_MAC")))
	hw, err := net.ParseMAC(cfg.DeviceMAC)
	if err != nil || len(hw) != 6 {
		return cfg, errors.New("DEVICE_MAC must be a six-byte MAC address for the management interface")
	}
	cfg.DeviceMAC = hw.String()

	cfg.DeviceIP, err = requiredIPv4("DEVICE_IP")
	if err != nil {
		return cfg, err
	}
	cfg.Netmask = envOr("DEVICE_NETMASK", "255.255.255.0")
	if ip := net.ParseIP(cfg.Netmask); ip == nil || ip.To4() == nil {
		return cfg, errors.New("DEVICE_NETMASK must be an IPv4 netmask")
	}
	cfg.Hostname = envOr("DEVICE_HOSTNAME", "S5048F-ON")
	cfg.ControllerURL, err = controllerURL(os.Getenv("UNIFI_CONTROLLER_URL"))
	if err != nil {
		return cfg, err
	}

	cfg.Model = envOr("UNIFI_MODEL", "US48PRO")
	cfg.ModelDisplay = envOr("UNIFI_MODEL_DISPLAY", "USW-Pro-48-PoE")
	cfg.Version = envOr("UNIFI_VERSION", "7.6.11.17272")
	cfg.StatePath = envOr("STATE_PATH", "/data/state.json")
	keyHex := envOr("UNIFI_KEY", "ba86f2bbe107c7c57eb5f2690775c712")
	cfg.InitialKey, err = hex.DecodeString(keyHex)
	if err != nil || len(cfg.InitialKey) != 16 {
		return cfg, errors.New("UNIFI_KEY must be 32 hexadecimal characters (AES-128)")
	}

	cfg.SNMPCommunity = strings.TrimSpace(os.Getenv("SNMP_COMMUNITY"))
	if len(cfg.SNMPCommunity) > 20 {
		return cfg, errors.New("SNMP_COMMUNITY must be at most 20 characters")
	}
	cfg.SNMPTimeout, err = durationEnv("SNMP_TIMEOUT", 5*time.Second)
	if err != nil {
		return cfg, err
	}
	if value := strings.TrimSpace(os.Getenv("UPLINK_PORT")); value != "" {
		cfg.UplinkPort, err = strconv.Atoi(value)
		if err != nil || cfg.UplinkPort < 1 || cfg.UplinkPort > 54 {
			return cfg, errors.New("UPLINK_PORT must be a physical port number from 1 to 54")
		}
	}
	cfg.CheckinInterval, err = durationEnv("CHECKIN_INTERVAL", 3*time.Second)
	if err != nil {
		return cfg, err
	}
	cfg.FullReportInterval, err = durationEnv("FULL_REPORT_INTERVAL", time.Minute)
	if err != nil {
		return cfg, err
	}
	cfg.HTTPTimeout, err = durationEnv("HTTP_TIMEOUT", 10*time.Second)
	if err != nil {
		return cfg, err
	}
	if cfg.SNMPTimeout <= 0 || cfg.CheckinInterval <= 0 || cfg.FullReportInterval <= 0 || cfg.HTTPTimeout <= 0 {
		return cfg, errors.New("SNMP_TIMEOUT, CHECKIN_INTERVAL, FULL_REPORT_INTERVAL, and HTTP_TIMEOUT must be positive")
	}
	if value := strings.TrimSpace(os.Getenv("DEBUG_LOGS")); value != "" {
		cfg.DebugLogs, err = strconv.ParseBool(value)
		if err != nil {
			return cfg, errors.New("DEBUG_LOGS must be a boolean (true or false)")
		}
	}
	return cfg, nil
}

func requiredIPv4(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	ip := net.ParseIP(value)
	if value == "" || ip == nil || ip.To4() == nil {
		return "", fmt.Errorf("%s must be a valid IPv4 address", name)
	}
	return ip.To4().String(), nil
}

func controllerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("UNIFI_CONTROLLER_URL is required")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("UNIFI_CONTROLLER_URL must be an http URL without credentials, query, or fragment")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/inform"
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration (for example 3s): %w", name, err)
	}
	if _, err := strconv.Atoi(value); err == nil {
		return 0, fmt.Errorf("%s must include a unit such as s or m", name)
	}
	return d, nil
}
