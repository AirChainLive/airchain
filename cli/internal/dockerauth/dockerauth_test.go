package dockerauth_test

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/dockerauth"
)

func tmpConfig(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "docker", "config.json")
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return out
}

func TestWrite_ToMissingFile_CreatesAuths(t *testing.T) {
	path := tmpConfig(t)
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", "airchain_lic_TOKEN"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	cfg := readJSON(t, path)
	auths, ok := cfg["auths"].(map[string]any)
	if !ok || auths == nil {
		t.Fatal("expected auths map")
	}
	host, ok := auths["localhost:3000"].(map[string]any)
	if !ok {
		t.Fatalf("expected host entry, got: %v", auths)
	}
	enc, _ := host["auth"].(string)
	dec, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		t.Fatalf("decode auth: %v", err)
	}
	if string(dec) != "license:airchain_lic_TOKEN" {
		t.Errorf("auth payload = %q, want license:airchain_lic_TOKEN", string(dec))
	}
}

func TestWrite_PreservesOtherEntries(t *testing.T) {
	path := tmpConfig(t)
	// Seed an existing config with another registry + a top-level
	// credsStore key — both should survive the write.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	seed := map[string]any{
		"credsStore":     "osxkeychain",
		"currentContext": "default",
		"auths": map[string]any{
			"ghcr.io": map[string]any{"auth": "X"},
		},
	}
	body, _ := json.Marshal(seed)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := dockerauth.WriteAirchainAuth(path, "airchain.live", "airchain_lic_NEW"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	cfg := readJSON(t, path)
	if cfg["credsStore"] != "osxkeychain" {
		t.Errorf("credsStore was clobbered: %v", cfg["credsStore"])
	}
	if cfg["currentContext"] != "default" {
		t.Errorf("currentContext was clobbered: %v", cfg["currentContext"])
	}
	auths := cfg["auths"].(map[string]any)
	if _, ok := auths["ghcr.io"]; !ok {
		t.Errorf("ghcr.io entry was lost")
	}
	if _, ok := auths["airchain.live"]; !ok {
		t.Errorf("airchain.live entry missing")
	}
}

func TestWrite_OverwritesSameHost(t *testing.T) {
	path := tmpConfig(t)
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", "tokA"); err != nil {
		t.Fatalf("Write A: %v", err)
	}
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", "tokB"); err != nil {
		t.Fatalf("Write B: %v", err)
	}
	cfg := readJSON(t, path)
	auths := cfg["auths"].(map[string]any)
	host := auths["localhost:3000"].(map[string]any)
	enc := host["auth"].(string)
	dec, _ := base64.StdEncoding.DecodeString(enc)
	if !strings.HasSuffix(string(dec), "tokB") {
		t.Errorf("expected tokB to win, got %q", string(dec))
	}
}

func TestWrite_FileMode0600(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX only")
	}
	path := tmpConfig(t)
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", "t"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected 0600, got %o", info.Mode().Perm())
	}
}

func TestWrite_TightensPermissivePerms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX only")
	}
	path := tmpConfig(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", "t"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected 0600, got %o", info.Mode().Perm())
	}
}

func TestRemove_OnlyTargetsHost(t *testing.T) {
	path := tmpConfig(t)
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", "tA"); err != nil {
		t.Fatalf("Write 1: %v", err)
	}
	if err := dockerauth.WriteAirchainAuth(path, "airchain.live", "tB"); err != nil {
		t.Fatalf("Write 2: %v", err)
	}
	if err := dockerauth.RemoveAirchainAuth(path, "localhost:3000"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	cfg := readJSON(t, path)
	auths := cfg["auths"].(map[string]any)
	if _, ok := auths["localhost:3000"]; ok {
		t.Errorf("expected localhost entry to be gone")
	}
	if _, ok := auths["airchain.live"]; !ok {
		t.Errorf("expected airchain.live entry to remain")
	}
}

func TestRemove_AbsentEntry_NoOp(t *testing.T) {
	path := tmpConfig(t)
	if err := dockerauth.RemoveAirchainAuth(path, "localhost:3000"); err != nil {
		t.Fatalf("Remove on missing file: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expected file to remain absent, got %v", err)
	}
}

func TestRemove_PreservesOtherKeys(t *testing.T) {
	path := tmpConfig(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	seed := map[string]any{
		"credsStore": "osxkeychain",
		"auths": map[string]any{
			"localhost:3000": map[string]any{"auth": "X"},
			"ghcr.io":        map[string]any{"auth": "Y"},
		},
	}
	body, _ := json.Marshal(seed)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := dockerauth.RemoveAirchainAuth(path, "localhost:3000"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	cfg := readJSON(t, path)
	if cfg["credsStore"] != "osxkeychain" {
		t.Errorf("credsStore was clobbered")
	}
	auths := cfg["auths"].(map[string]any)
	if _, ok := auths["ghcr.io"]; !ok {
		t.Errorf("ghcr.io entry should have survived removal of unrelated host")
	}
}

func TestHostFromRegistryURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"http://localhost:3000", "localhost:3000"},
		{"https://airchain.live", "airchain.live"},
		{"airchain.live", "airchain.live"},
		{"https://airchain.live/api/v1", "airchain.live"},
	}
	for _, c := range cases {
		got, err := dockerauth.HostFromRegistryURL(c.in)
		if err != nil {
			t.Errorf("Host(%q) error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("Host(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if _, err := dockerauth.HostFromRegistryURL(""); err == nil {
		t.Error("expected error on empty input")
	}
}

func TestEncodeAuth(t *testing.T) {
	got := dockerauth.EncodeAuth("license", "airchain_lic_X")
	dec, err := base64.StdEncoding.DecodeString(got)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(dec) != "license:airchain_lic_X" {
		t.Errorf("decoded %q, want license:airchain_lic_X", string(dec))
	}
}

func TestWrite_RejectsEmptyHost(t *testing.T) {
	path := tmpConfig(t)
	if err := dockerauth.WriteAirchainAuth(path, "", "t"); err == nil {
		t.Error("expected error for empty host")
	}
}

func TestWrite_RejectsEmptyToken(t *testing.T) {
	path := tmpConfig(t)
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", ""); err == nil {
		t.Error("expected error for empty token")
	}
}

func TestDefaultConfigPath_RespectsDOCKER_CONFIG(t *testing.T) {
	t.Setenv("DOCKER_CONFIG", "/tmp/docker-test")
	got, err := dockerauth.DefaultConfigPath()
	if err != nil {
		t.Fatalf("DefaultConfigPath: %v", err)
	}
	if got != "/tmp/docker-test/config.json" {
		t.Errorf("DefaultConfigPath = %q", got)
	}
}

func TestWrite_AtomicSwap_NoTempLeftBehind(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX only")
	}
	path := tmpConfig(t)
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", "t"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func TestRemove_LastEntry_LeavesEmptyAuths(t *testing.T) {
	path := tmpConfig(t)
	if err := dockerauth.WriteAirchainAuth(path, "localhost:3000", "t"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := dockerauth.RemoveAirchainAuth(path, "localhost:3000"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	cfg := readJSON(t, path)
	auths, _ := cfg["auths"].(map[string]any)
	if len(auths) != 0 {
		t.Errorf("expected empty auths map, got %v", auths)
	}
}
