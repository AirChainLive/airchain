// Package credentials manages the airchain CLI's PAT credentials file.
//
// File format (TOML):
//
//	[registry."airchain.live"]
//	token = "airchain_pat_..."
//	default = true
//
//	[registry."localhost:3000"]
//	token = "dev_pat_..."
//
// Path resolution (in order):
//  1. $XDG_CONFIG_HOME/airchain/credentials.toml when XDG_CONFIG_HOME is set
//  2. ~/.config/airchain/credentials.toml on Linux / when ~/.config exists
//  3. ~/.airchain/credentials.toml as a fallback (matches the spec's
//     §A.1 worked example)
//
// File mode is enforced to 0600 on every write — we explicitly Chmod
// after the initial create so a permissive umask doesn't widen the
// file.
package credentials

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Entry is a single registry credential.
type Entry struct {
	Token   string `toml:"token"`
	Default bool   `toml:"default,omitempty"`
}

// Store is the in-memory representation of credentials.toml.
type Store struct {
	// Registry is keyed by host (e.g. "airchain.live", "localhost:3000").
	// We use a TOML inline-table-of-tables structure so the file reads
	// nicely on disk: [registry."<host>"].
	Registry map[string]Entry `toml:"registry"`
}

// Get returns the entry for host, or (zero, false) if absent.
func (s *Store) Get(host string) (Entry, bool) {
	if s == nil || s.Registry == nil {
		return Entry{}, false
	}
	e, ok := s.Registry[host]
	return e, ok
}

// Set stores an entry for host. If isDefault is true, all other
// entries are demoted to default=false.
func (s *Store) Set(host string, e Entry, isDefault bool) {
	if s.Registry == nil {
		s.Registry = make(map[string]Entry)
	}
	if isDefault {
		for k, v := range s.Registry {
			v.Default = false
			s.Registry[k] = v
		}
		e.Default = true
	}
	s.Registry[host] = e
}

// Delete removes the entry for host. No-op if absent.
func (s *Store) Delete(host string) {
	if s.Registry != nil {
		delete(s.Registry, host)
	}
}

// DefaultHost returns the host marked default=true, or "" if none.
// When multiple entries claim default, the lexicographically-first
// host wins (deterministic + matches what the user sees on disk).
func (s *Store) DefaultHost() string {
	if s == nil || len(s.Registry) == 0 {
		return ""
	}
	var hosts []string
	for h, e := range s.Registry {
		if e.Default {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 {
		return ""
	}
	sort.Strings(hosts)
	return hosts[0]
}

// DefaultPath returns the path used when CredentialsPath is not
// overridden. The chosen directory is created lazily on save, not
// here.
func DefaultPath() (string, error) {
	if env := os.Getenv("AIRCHAIN_CREDENTIALS"); env != "" {
		return env, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home dir: %w", err)
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "airchain", "credentials.toml"), nil
	}
	// On Linux the convention is ~/.config; on macOS without XDG set,
	// fall back to ~/.airchain per spec §A.1's worked example.
	xdgDir := filepath.Join(home, ".config")
	if runtime.GOOS == "linux" {
		return filepath.Join(xdgDir, "airchain", "credentials.toml"), nil
	}
	if _, err := os.Stat(xdgDir); err == nil {
		return filepath.Join(xdgDir, "airchain", "credentials.toml"), nil
	}
	return filepath.Join(home, ".airchain", "credentials.toml"), nil
}

// Load reads credentials from path. If the file does not exist,
// returns an empty Store and (nil) error — callers should treat the
// missing file as the user not having logged in yet.
func Load(path string) (*Store, error) {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &Store{Registry: make(map[string]Entry)}, nil
		}
		return nil, fmt.Errorf("read credentials: %w", err)
	}
	s := &Store{}
	if err := toml.Unmarshal(raw, s); err != nil {
		return nil, fmt.Errorf("parse credentials %s: %w", path, err)
	}
	if s.Registry == nil {
		s.Registry = make(map[string]Entry)
	}
	return s, nil
}

// Save writes the store to path with mode 0600. Parent directories
// are created with mode 0700.
func Save(path string, s *Store) error {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return err
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("mkdir credentials dir: %w", err)
	}
	// Try to keep the directory tight too, in case it already existed
	// with broader perms.
	_ = os.Chmod(dir, 0o700)

	// Marshal to TOML.
	var b strings.Builder
	enc := toml.NewEncoder(&b)
	if err := enc.Encode(s); err != nil {
		return fmt.Errorf("marshal credentials: %w", err)
	}
	body := []byte(b.String())

	// Write atomically via a temp file in the same dir, then rename.
	// This avoids leaving a half-written credentials file on disk.
	tmp, err := os.CreateTemp(dir, "credentials.*.toml.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("write credentials: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close credentials: %w", err)
	}
	// Force 0600 *before* the rename in case umask widened it.
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod credentials: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		cleanup()
		return fmt.Errorf("install credentials: %w", err)
	}
	// Belt-and-suspenders: re-chmod the final path. Some filesystems
	// (and editors) preserve old modes through a rename.
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod final: %w", err)
	}
	return nil
}
