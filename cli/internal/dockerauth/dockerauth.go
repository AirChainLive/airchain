// Package dockerauth manages the airchain-managed entries in
// ~/.docker/config.json.
//
// Why we touch ~/.docker/config.json:
//
//	When `airchain license accept` runs, the user has a license token
//	that a registry OCI proxy will accept as the password for a
//	`docker pull` against the registry hostname. We mirror the token
//	into ~/.docker/config.json so subsequent `docker pull` /
//	`docker compose up` image pulls Just Work without the user
//	needing to learn `docker login` or pipe secrets through helpers.
//
// The writeback is in place so a registry that fronts its images with
// such a proxy works without further CLI changes.
//
// File shape (Docker uses RFC-7159 JSON, no comments):
//
//	{
//	  "auths": {
//	    "airchain.live": { "auth": "<base64('license:<token>')>" }
//	  }
//	}
//
// We preserve every other key in the file (other registries, helper
// configs, credsStore, etc.) — read+merge+atomic-write.
package dockerauth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// AirchainUsername is the canonical username we put in the auth blob.
// The OCI proxy accepts any non-empty username; we pick a
// literal value because some Docker installations reject empty
// usernames during decode.
const AirchainUsername = "license"

// authEntry mirrors the per-host shape inside `auths.<host>`.
type authEntry struct {
	Auth string `json:"auth,omitempty"`
}

// DefaultConfigPath returns the platform-default Docker config path:
//   - $DOCKER_CONFIG/config.json if DOCKER_CONFIG is set
//   - ~/.docker/config.json otherwise
//
// Note: the directory is created on first write, not here.
func DefaultConfigPath() (string, error) {
	if env := strings.TrimSpace(os.Getenv("DOCKER_CONFIG")); env != "" {
		return filepath.Join(env, "config.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home dir: %w", err)
	}
	return filepath.Join(home, ".docker", "config.json"), nil
}

// HostFromRegistryURL extracts the bare host:port from a registry
// URL the way Docker keys its config:
//
//	https://airchain.live    → "airchain.live"
//	http://localhost:3000    → "localhost:3000"
//	airchain.live            → "airchain.live"
//
// Returns an error if the input is empty.
func HostFromRegistryURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("empty registry URL")
	}
	// If the input lacks a scheme, url.Parse stuffs the host into Path.
	// Force a scheme so we get the host correctly.
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse registry URL %q: %w", raw, err)
	}
	if u.Host == "" {
		return "", fmt.Errorf("registry URL %q has no host", raw)
	}
	return u.Host, nil
}

// EncodeAuth returns the base64("<username>:<password>") shape Docker
// uses inside `auths.<host>.auth`.
func EncodeAuth(username, password string) string {
	return base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
}

// loadConfig reads path and returns the parsed JSON as a generic map.
// Missing file → empty map + nil error.
func loadConfig(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("read docker config: %w", err)
	}
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("parse docker config %s: %w", path, err)
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

// saveConfig writes the JSON map atomically with mode 0600.
func saveConfig(path string, cfg map[string]any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("mkdir docker config dir: %w", err)
	}
	// Don't widen if the dir already exists (e.g. created by Docker
	// Desktop with 0755) — we leave that mode in place to avoid
	// breaking other tools, but the file itself is locked to 0600.

	body, err := json.MarshalIndent(cfg, "", "\t")
	if err != nil {
		return fmt.Errorf("marshal docker config: %w", err)
	}
	body = append(body, '\n')

	tmp, err := os.CreateTemp(dir, "config.*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("write docker config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close docker config: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0o600); err != nil {
			cleanup()
			return fmt.Errorf("chmod docker config: %w", err)
		}
	}
	if err := os.Rename(tmpPath, path); err != nil {
		cleanup()
		return fmt.Errorf("install docker config: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o600); err != nil {
			return fmt.Errorf("chmod final: %w", err)
		}
	}
	return nil
}

// authsMap returns (and lazily creates) the `auths` sub-map of cfg.
// Existing values in the cfg["auths"] are preserved when convertible.
func authsMap(cfg map[string]any) map[string]any {
	if existing, ok := cfg["auths"].(map[string]any); ok {
		return existing
	}
	m := map[string]any{}
	cfg["auths"] = m
	return m
}

// WriteAirchainAuth writes (or replaces) the per-host auth entry for
// registryHost in dockerConfigPath. The username is the constant
// AirchainUsername; the password is token. Other keys in the file —
// other registries, "credsStore", "credHelpers", "currentContext",
// etc. — are preserved verbatim.
//
// Pass an empty dockerConfigPath to use DefaultConfigPath().
func WriteAirchainAuth(dockerConfigPath, registryHost, token string) error {
	registryHost = strings.TrimSpace(registryHost)
	token = strings.TrimSpace(token)
	if registryHost == "" {
		return errors.New("registry host is required")
	}
	if token == "" {
		return errors.New("token is required")
	}
	path := dockerConfigPath
	if path == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return err
		}
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	auths := authsMap(cfg)
	entry, _ := json.Marshal(authEntry{Auth: EncodeAuth(AirchainUsername, token)})
	var asMap map[string]any
	_ = json.Unmarshal(entry, &asMap)
	auths[registryHost] = asMap
	return saveConfig(path, cfg)
}

// RemoveAirchainAuth deletes the per-host entry for registryHost. If
// the entry is absent, returns nil. If after removal the `auths` map
// is empty, the key is left as an empty map (Docker tolerates this and
// it preserves predictable disk shape for tests).
func RemoveAirchainAuth(dockerConfigPath, registryHost string) error {
	registryHost = strings.TrimSpace(registryHost)
	if registryHost == "" {
		return errors.New("registry host is required")
	}
	path := dockerConfigPath
	if path == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return err
		}
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	if _, ok := cfg["auths"]; !ok {
		// Nothing to remove; don't bother rewriting the file.
		return nil
	}
	auths, ok := cfg["auths"].(map[string]any)
	if !ok {
		// Don't touch an unexpected shape — let the caller see a clean
		// no-op rather than corrupting the file.
		return nil
	}
	if _, exists := auths[registryHost]; !exists {
		return nil
	}
	delete(auths, registryHost)
	return saveConfig(path, cfg)
}
