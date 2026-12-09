// Package licenses manages the airchain CLI's license-token store.
//
// File format (TOML):
//
//	[[license]]
//	registry_url = "http://localhost:3000"
//	token        = "airchain_lic_..."
//	prefix       = "airchain_lic_xxxxxxx"
//	scope_kind   = "publisher"
//	publisher    = "acme"
//	node_ref     = ""
//	expires_at   = "2027-04-26T00:00:00Z"
//	created_at   = "2026-04-26T13:30:40Z"
//
// Path resolution mirrors the credentials package:
//  1. $AIRCHAIN_LICENSES (explicit override)
//  2. $XDG_CONFIG_HOME/airchain/licenses.toml when set
//  3. ~/.config/airchain/licenses.toml on Linux / when ~/.config exists
//  4. ~/.airchain/licenses.toml as a fallback
//
// File mode is enforced to 0600 on every write.
package licenses

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// PrefixLen is the number of leading characters of a plaintext license
// token that we surface to humans. Keeping this consistent across local
// and server-side storage makes "revoke by prefix" predictable.
const PrefixLen = 24

// ScopeKind values are the three license scopes the registry mints.
const (
	ScopeNode      = "node"
	ScopePublisher = "publisher"
	ScopeCatalog   = "catalog"
)

// StoredLicense is one entry in licenses.toml.
type StoredLicense struct {
	RegistryURL string     `toml:"registry_url"`
	Token       string     `toml:"token"`
	Prefix      string     `toml:"prefix"`
	ScopeKind   string     `toml:"scope_kind"`
	Publisher   string     `toml:"publisher"`
	NodeRef     string     `toml:"node_ref,omitempty"`
	ExpiresAt   *time.Time `toml:"expires_at,omitempty"`
	CreatedAt   time.Time  `toml:"created_at"`
}

// Active returns true iff the license is not expired (relative to now).
// Licenses with no expiry are considered active.
func (l StoredLicense) Active() bool {
	if l.ExpiresAt == nil {
		return true
	}
	return l.ExpiresAt.After(time.Now())
}

// Covers reports whether this license covers the given (publisher, name)
// pair on the given registry URL. Scope rules:
//   - catalog   → covers any publisher/name on the registry
//   - publisher → covers only nodes whose publisher matches
//   - node      → covers only the exact NodeRef "<publisher>/<name>"
//
// Expired licenses never cover anything.
func (l StoredLicense) Covers(registryURL, publisher, name string) bool {
	if !l.Active() {
		return false
	}
	if !sameRegistry(l.RegistryURL, registryURL) {
		return false
	}
	switch l.ScopeKind {
	case ScopeCatalog:
		return true
	case ScopePublisher:
		return l.Publisher == publisher
	case ScopeNode:
		want := publisher + "/" + name
		return l.NodeRef == want
	default:
		return false
	}
}

// fileShape is the on-disk top-level TOML container.
type fileShape struct {
	Licenses []StoredLicense `toml:"license"`
}

// DefaultPath returns the path used when no override is supplied. The
// chosen directory is created lazily on save, not here.
func DefaultPath() (string, error) {
	if env := os.Getenv("AIRCHAIN_LICENSES"); env != "" {
		return env, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home dir: %w", err)
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "airchain", "licenses.toml"), nil
	}
	xdgDir := filepath.Join(home, ".config")
	if runtime.GOOS == "linux" {
		return filepath.Join(xdgDir, "airchain", "licenses.toml"), nil
	}
	if _, err := os.Stat(xdgDir); err == nil {
		return filepath.Join(xdgDir, "airchain", "licenses.toml"), nil
	}
	return filepath.Join(home, ".airchain", "licenses.toml"), nil
}

// Load reads licenses from path. Missing file → empty slice + nil err.
func Load(path string) ([]StoredLicense, error) {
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
			return nil, nil
		}
		return nil, fmt.Errorf("read licenses: %w", err)
	}
	var f fileShape
	if err := toml.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("parse licenses %s: %w", path, err)
	}
	return f.Licenses, nil
}

// Save writes the slice to path with mode 0600. Parent directories are
// created with mode 0700.
func Save(path string, licenses []StoredLicense) error {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return err
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("mkdir licenses dir: %w", err)
	}
	_ = os.Chmod(dir, 0o700)

	var b strings.Builder
	enc := toml.NewEncoder(&b)
	if err := enc.Encode(fileShape{Licenses: licenses}); err != nil {
		return fmt.Errorf("marshal licenses: %w", err)
	}
	body := []byte(b.String())

	tmp, err := os.CreateTemp(dir, "licenses.*.toml.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("write licenses: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close licenses: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod licenses: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		cleanup()
		return fmt.Errorf("install licenses: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod final: %w", err)
	}
	return nil
}

// Add upserts a license keyed on (registry_url, prefix). When the same
// (registry_url, prefix) already exists, the new entry replaces it
// in-place (CreatedAt of the earlier record is preserved when the new
// CreatedAt is zero).
func Add(path string, l StoredLicense) error {
	existing, err := Load(path)
	if err != nil {
		return err
	}
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now().UTC()
	}
	if l.Prefix == "" {
		l.Prefix = derivePrefix(l.Token)
	}
	out := make([]StoredLicense, 0, len(existing)+1)
	replaced := false
	for _, cur := range existing {
		if sameRegistry(cur.RegistryURL, l.RegistryURL) && cur.Prefix == l.Prefix {
			if l.CreatedAt.IsZero() && !cur.CreatedAt.IsZero() {
				l.CreatedAt = cur.CreatedAt
			}
			out = append(out, l)
			replaced = true
			continue
		}
		out = append(out, cur)
	}
	if !replaced {
		out = append(out, l)
	}
	return Save(path, out)
}

// Remove deletes the license with the matching prefix. Returns the
// removed entry (zero StoredLicense + ok=false if not found).
func Remove(path, prefix string) (StoredLicense, bool, error) {
	existing, err := Load(path)
	if err != nil {
		return StoredLicense{}, false, err
	}
	out := make([]StoredLicense, 0, len(existing))
	var removed StoredLicense
	found := false
	for _, cur := range existing {
		if !found && strings.HasPrefix(cur.Prefix, prefix) {
			removed = cur
			found = true
			continue
		}
		out = append(out, cur)
	}
	if !found {
		return StoredLicense{}, false, nil
	}
	if err := Save(path, out); err != nil {
		return removed, true, err
	}
	return removed, true, nil
}

// FindCovering returns all stored licenses whose scope covers the given
// "<publisher>/<name>" ref against the registryURL. Inactive (expired)
// entries are excluded.
func FindCovering(path, registryURL, ref string) ([]StoredLicense, error) {
	publisher, name, err := splitRef(ref)
	if err != nil {
		return nil, err
	}
	all, err := Load(path)
	if err != nil {
		return nil, err
	}
	var matches []StoredLicense
	for _, l := range all {
		if l.Covers(registryURL, publisher, name) {
			matches = append(matches, l)
		}
	}
	return matches, nil
}

// CountForRegistry returns how many stored licenses live on the given
// registry. Used by the revoke flow to decide whether to clear the
// Docker auth entry too.
func CountForRegistry(path, registryURL string) (int, error) {
	all, err := Load(path)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, l := range all {
		if sameRegistry(l.RegistryURL, registryURL) {
			n++
		}
	}
	return n, nil
}

// derivePrefix returns the first PrefixLen runes of token. Short tokens
// pass through unchanged.
func derivePrefix(token string) string {
	if len(token) <= PrefixLen {
		return token
	}
	return token[:PrefixLen]
}

// DerivePrefix exposes the prefix derivation rule for callers (e.g. the
// CLI's accept handler).
func DerivePrefix(token string) string { return derivePrefix(token) }

// CanonicalRegistryURL strips trailing slashes and lower-cases the
// scheme/host so equality checks survive cosmetic differences.
func CanonicalRegistryURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return strings.TrimRight(raw, "/")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	u.Fragment = ""
	u.RawQuery = ""
	return u.String()
}

func sameRegistry(a, b string) bool {
	return CanonicalRegistryURL(a) == CanonicalRegistryURL(b)
}

func splitRef(ref string) (publisher, name string, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", "", fmt.Errorf("empty ref")
	}
	if at := strings.IndexByte(ref, '@'); at >= 0 {
		ref = ref[:at]
	}
	slash := strings.IndexByte(ref, '/')
	if slash <= 0 || slash == len(ref)-1 {
		return "", "", fmt.Errorf("malformed ref %q", ref)
	}
	return ref[:slash], ref[slash+1:], nil
}
