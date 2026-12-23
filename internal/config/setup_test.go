package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setupFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "setup.sh"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "scripts")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "setup.sh"), script, 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func runSetup(root, input string) (string, error) {
	cmd := exec.Command("sh", filepath.Join(root, "scripts", "setup.sh"))
	cmd.Stdin = strings.NewReader(input)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func setupGeneratorAvailable() bool {
	if _, err := exec.LookPath("openssl"); err == nil {
		return true
	}
	for _, name := range []string{"base64", "dd", "tr"} {
		if _, err := exec.LookPath(name); err != nil {
			return false
		}
	}
	random, err := os.Open("/dev/urandom")
	if err != nil {
		return false
	}
	return random.Close() == nil
}

func setupAnswers() string {
	answers := []string{
		"invalid-mac", "02:00:5e:20:22:40",
		"999.0.0.1", "192.0.2.1",
		"",
		"Dell Test",
		"https://invalid", "http://192.0.2.10:8080",
		"USWF066",
		"",
		"",
		"",
	}
	if setupGeneratorAvailable() {
		answers = append(answers, "n")
	}
	answers = append(answers,
		"bad'community", "private$#test",
		"0s", "99999999999s", "5s",
		"55", "51",
		"y",
		"",
	)
	return strings.Join(answers, "\n")
}

func TestSetupCreatesValidPrivateConfiguration(t *testing.T) {
	root := setupFixture(t)
	output, err := runSetup(root, setupAnswers())
	if err != nil {
		t.Fatalf("setup failed: %v\n%s", err, output)
	}
	if strings.Contains(output, "private$#test") {
		t.Fatal("setup printed the SNMP community")
	}
	if !strings.Contains(output, "Nodex has not been started") ||
		!strings.Contains(output, "Docker and Docker Compose must be installed") ||
		!strings.Contains(output, "From "+root+", start Nodex with: docker compose up -d") {
		t.Fatal("setup did not explain how to start Nodex")
	}
	path := filepath.Join(root, ".env")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("configuration permissions = %o, want 600", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok || len(value) < 2 || value[0] != '\'' || value[len(value)-1] != '\'' {
			t.Fatalf("invalid environment line for %q", key)
		}
		t.Setenv(key, value[1:len(value)-1])
	}
	t.Setenv("CHECKIN_INTERVAL", "")
	t.Setenv("FULL_REPORT_INTERVAL", "")
	t.Setenv("HTTP_TIMEOUT", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("generated configuration rejected: %v", err)
	}
	if cfg.DeviceMAC != "02:00:5e:20:22:40" || cfg.DeviceIP != "192.0.2.1" ||
		cfg.Model != "USWF066" || cfg.ModelDisplay != "ECS-Aggregation" ||
		cfg.Version != "4.0.4.1100" || cfg.SNMPCommunity != "private$#test" ||
		cfg.UplinkPort != 51 || !cfg.DebugLogs {
		t.Fatal("generated configuration did not retain the requested settings")
	}
}

func TestSetupProtectsExistingConfiguration(t *testing.T) {
	root := setupFixture(t)
	path := filepath.Join(root, ".env")
	original := []byte("existing private configuration\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := runSetup(root, "n\n"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(original) {
		t.Fatal("declining replacement changed the existing configuration")
	}
	if _, err := runSetup(root, "y\nincomplete\n"); err == nil {
		t.Fatal("interrupted setup should fail")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(original) {
		t.Fatal("interrupted setup changed the existing configuration")
	}
	if output, err := runSetup(root, "y\n"+setupAnswers()); err != nil {
		t.Fatalf("confirmed setup failed: %v\n%s", err, output)
	}
	backups, err := filepath.Glob(filepath.Join(root, ".local", "env-backup.*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("expected one backup, got %d: %v", len(backups), err)
	}
	data, err := os.ReadFile(backups[0])
	if err != nil || string(data) != string(original) {
		t.Fatal("backup does not contain the original configuration")
	}
	info, err := os.Stat(backups[0])
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("backup is not private")
	}
}

func TestSetupAllowsSyntheticDataAndCustomModel(t *testing.T) {
	root := setupFixture(t)
	key := "0123456789abcdef0123456789abcdef"
	answers := []string{
		"02:00:5e:20:22:40", "192.0.2.1", "", "",
		"http://192.0.2.10:8080", "CUSTOM", "Custom Switch", "1.2.3",
		key,
	}
	if setupGeneratorAvailable() {
		answers = append(answers, "n")
	}
	input := strings.Join(append(answers, "", "y", "", "", "n", ""), "\n")
	output, err := runSetup(root, input)
	if err != nil {
		t.Fatalf("setup failed: %v\n%s", err, output)
	}
	if strings.Contains(output, key) {
		t.Fatal("setup printed the initial inform key")
	}
	data, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"UNIFI_MODEL='CUSTOM'",
		"UNIFI_MODEL_DISPLAY='Custom Switch'",
		"UNIFI_VERSION='1.2.3'",
		"UNIFI_KEY='" + key + "'",
		"SNMP_COMMUNITY=''",
		"UPLINK_PORT=''",
		"DEBUG_LOGS='false'",
	} {
		if !strings.Contains(string(data), line+"\n") {
			t.Fatalf("generated configuration is missing %q", strings.SplitN(line, "=", 2)[0])
		}
	}
}

func TestSetupComposeInterpolation(t *testing.T) {
	docker, err := exec.LookPath("docker")
	if err != nil {
		t.Skip("Docker CLI not installed")
	}
	if err := exec.Command(docker, "compose", "version").Run(); err != nil {
		t.Skip("Docker Compose not installed")
	}
	root := setupFixture(t)
	if output, err := runSetup(root, setupAnswers()); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, output)
	}
	compose, err := os.ReadFile(filepath.Join("..", "..", "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	composePath := filepath.Join(root, "compose.yaml")
	if err := os.WriteFile(composePath, compose, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(docker, "compose", "--env-file", filepath.Join(root, ".env"), "-f", composePath, "config", "--format", "json")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("Docker Compose rejected generated configuration: %v", err)
	}
	var result struct {
		Services map[string]struct {
			Environment map[string]string `json:"environment"`
		} `json:"services"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}
	env := result.Services["nodex"].Environment
	for key, want := range map[string]string{
		"SNMP_COMMUNITY": "private$#test", "UNIFI_MODEL": "USWF066",
		"UNIFI_MODEL_DISPLAY": "ECS-Aggregation", "UPLINK_PORT": "51", "DEBUG_LOGS": "true",
	} {
		// Compose escapes literal dollar signs in its rendered configuration.
		if strings.ReplaceAll(env[key], "$$", "$") != want {
			t.Errorf("Docker Compose did not retain %s", key)
		}
	}
	if len(env["UNIFI_KEY"]) != 32 {
		t.Error("Docker Compose did not supply the default initial key")
	}
}

func TestSetupRejectsExistingEnvSymlink(t *testing.T) {
	root := setupFixture(t)
	target := filepath.Join(root, "existing")
	if err := os.WriteFile(target, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, ".env")); err != nil {
		t.Fatal(err)
	}
	if _, err := runSetup(root, ""); err == nil {
		t.Fatal("expected setup to reject an existing .env symlink")
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "preserve" {
		t.Fatal("setup changed the symlink target")
	}
}
