package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupHidesTerminalSecrets(t *testing.T) {
	expect, err := exec.LookPath("expect")
	if err != nil {
		t.Skip("expect not installed")
	}
	root := setupFixture(t)
	program := `
		set timeout 15
		proc answer {prompt input} {
			expect {
				-exact $prompt {}
				timeout { exit 2 }
				eof { exit 3 }
			}
			send -- "$input\r"
		}
		spawn -noecho sh $env(TEST_SETUP_SCRIPT)
		answer {Switch management MAC (e.g. 00:11:22:33:44:55): } {02:00:5e:20:22:40}
		answer {Switch management IPv4 address: } {192.0.2.1}
		answer {Switch management IPv4 netmask [255.255.255.0]: } {}
		answer {Reported device hostname [S5048F-ON]: } {}
		answer {Controller URL: } {http://192.0.2.10:8080}
		answer {UNIFI_MODEL [US48PRO]: } {}
		answer {UNIFI_MODEL_DISPLAY [USW-Pro-48-PoE]: } {}
		answer {UNIFI_VERSION [7.6.11.17272]: } {}
		answer {Custom 32-hex-character UNIFI_KEY (Enter to use default): } {1234567890abcdef1234567890abcdef}
		if {$env(TEST_SETUP_GENERATOR_AVAILABLE) == "true"} {
			answer {Generate a random private SNMP community? (y/N) [N]: } {n}
		}
		answer {SNMP_COMMUNITY (Enter for synthetic port data): } {privatesnmp987}
		answer {SNMP timeout (positive whole seconds, minutes, or hours) [5s]: } {}
		answer {UPLINK_PORT (optional): } {51}
		answer {Enable repeated acknowledgement debug logs? (y/N) [N]: } {}
		expect {
			eof {}
			timeout { exit 4 }
		}
		set result [wait]
		exit [lindex $result 3]
	`
	cmd := exec.Command(expect, "-c", program)
	generatorAvailable := "false"
	if setupGeneratorAvailable() {
		generatorAvailable = "true"
	}
	cmd.Env = append(os.Environ(), "TEST_SETUP_SCRIPT="+filepath.Join(root, "scripts", "setup.sh"), "TEST_SETUP_GENERATOR_AVAILABLE="+generatorAvailable)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("interactive setup failed: %v\n%s", err, output)
	}
	if strings.Contains(string(output), "1234567890abcdef1234567890abcdef") ||
		strings.Contains(string(output), "privatesnmp987") {
		t.Fatal("terminal echoed secret input")
	}
	data, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil || !strings.Contains(string(data), "SNMP_COMMUNITY='privatesnmp987'") {
		t.Fatal("terminal setup did not save the requested community")
	}
}
