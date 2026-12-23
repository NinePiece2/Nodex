package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func setupToolPath(t *testing.T, root string, extra ...string) string {
	t.Helper()
	dir := filepath.Join(root, "bin")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	tools := append([]string{"dirname", "grep", "awk", "cat", "mktemp", "mkdir", "mv", "rm", "cp"}, extra...)
	for _, name := range tools {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Skipf("%s is unavailable", name)
		}
		if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runSetupWithPath(root, path, input string) (string, error) {
	cmd := exec.Command("/bin/sh", filepath.Join(root, "scripts", "setup.sh"))
	cmd.Env = append(os.Environ(), "PATH="+path)
	cmd.Stdin = strings.NewReader(input)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func setupGenerationInput(choice ...string) string {
	answers := []string{
		"02:00:5e:20:22:40", "192.0.2.1", "", "",
		"http://192.0.2.10:8080", "USWF066", "", "", "",
	}
	answers = append(answers, choice...)
	answers = append(answers, "", "51", "n", "")
	return strings.Join(answers, "\n")
}

func TestSetupGeneratesPrivateCommunity(t *testing.T) {
	for _, test := range []struct {
		name    string
		tools   []string
		choice  []string
		pattern string
	}{
		{name: "openssl", tools: []string{"openssl"}, choice: []string{"y"}, pattern: `^[0-9a-fA-F]{20}$`},
		{name: "base64", tools: []string{"base64", "dd", "tr"}, choice: []string{"y"}, pattern: `^[a-zA-Z0-9_-]{20}$`},
		{name: "both choose base64", tools: []string{"openssl", "base64", "dd", "tr"}, choice: []string{"y", "base64"}, pattern: `^[a-zA-Z0-9_-]{20}$`},
		{name: "both choose openssl after invalid choice", tools: []string{"openssl", "base64", "dd", "tr"}, choice: []string{"y", "invalid", "openssl"}, pattern: `^[0-9a-fA-F]{20}$`},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := setupFixture(t)
			path := setupToolPath(t, root, test.tools...)
			output, err := runSetupWithPath(root, path, setupGenerationInput(test.choice...))
			if err != nil {
				t.Fatalf("setup failed: %v\n%s", err, output)
			}
			data, err := os.ReadFile(filepath.Join(root, ".env"))
			if err != nil {
				t.Fatal(err)
			}
			matches := regexp.MustCompile(`(?m)^SNMP_COMMUNITY='([^']*)'$`).FindStringSubmatch(string(data))
			if len(matches) != 2 || !regexp.MustCompile(test.pattern).MatchString(matches[1]) {
				t.Fatal("generated community has an invalid format or length")
			}
			if strings.Contains(output, matches[1]) {
				t.Fatal("generated community was printed")
			}
			if !strings.Contains(output, "read it privately from .env") {
				t.Fatal("missing instructions for configuring the switch")
			}
			if files, err := filepath.Glob(filepath.Join(root, ".env.setup.*")); err != nil || len(files) != 0 {
				t.Fatal("setup left a temporary file")
			}
		})
	}
}

func TestSetupWithoutCommunityGenerator(t *testing.T) {
	root := setupFixture(t)
	path := setupToolPath(t, root)
	output, err := runSetupWithPath(root, path, setupGenerationInput("private-community"))
	if err != nil {
		t.Fatalf("setup failed: %v\n%s", err, output)
	}
	if strings.Contains(output, "Generate a random private SNMP community?") ||
		!strings.Contains(output, "Install OpenSSL or base64") ||
		!strings.Contains(output, "on another trusted system run: openssl rand -hex 10") {
		t.Fatal("missing fallback instructions or unexpected generation prompt")
	}
	data, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil || !strings.Contains(string(data), "SNMP_COMMUNITY='private-community'") {
		t.Fatal("manual community was not retained")
	}
}

func TestSetupStopsWhenCommunityGenerationFails(t *testing.T) {
	for _, name := range []string{"openssl", "base64"} {
		t.Run(name, func(t *testing.T) {
			root := setupFixture(t)
			var extras []string
			if name == "base64" {
				extras = []string{"dd", "tr"}
			}
			path := setupToolPath(t, root, extras...)
			broken := filepath.Join(path, name)
			if err := os.WriteFile(broken, []byte("#!/bin/sh\nprintf 'abcdefghijklmnopqrst'\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
			output, err := runSetupWithPath(root, path, setupGenerationInput("y"))
			if err == nil || !strings.Contains(output, "setup stopped") {
				t.Fatal("failed generator did not stop setup")
			}
			if _, err := os.Stat(filepath.Join(root, ".env")); !os.IsNotExist(err) {
				t.Fatal("setup wrote configuration after generator failure")
			}
			if files, err := filepath.Glob(filepath.Join(root, ".env.setup.*")); err != nil || len(files) != 0 {
				t.Fatal("setup left a temporary file after generator failure")
			}
		})
	}
}
