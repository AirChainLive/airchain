// Package catalog resolves airchain refs (e.g. "mxl-examples/test-pattern") to
// local manifest files within a catalog directory tree.
//
// On-disk catalog resolution. Registry-backed refs (search, pull) live in internal/registry.
// The resolver is intentionally tiny — once the registry HTTP API
// lands (F1) this package gains an HTTP backend.
package catalog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Resolve takes either an absolute/relative file path or a "publisher/
// node" ref and returns the path of the matching manifest file.
//
// catalogDir is the root under which refs are looked up. If empty,
// resolve falls back to "./catalog" relative to cwd when that path
// exists.
func Resolve(target, catalogDir string) (string, error) {
	if target == "" {
		return "", errors.New("empty target")
	}

	// File path? (Has a path separator, looks like a file extension,
	// or already exists on disk.)
	if isFilePath(target) {
		if _, err := os.Stat(target); err == nil {
			return target, nil
		}
		// Looked like a path but didn't exist — surface a clear error
		// rather than silently treating it as a ref.
		return "", fmt.Errorf("file not found: %s", target)
	}

	// Treat as a ref. Refs look like "publisher/node" or
	// "publisher/node@version". the on-disk resolver ignores the version suffix —
	// we always resolve to the manifest file present on disk.
	if !strings.Contains(target, "/") {
		return "", fmt.Errorf("not a ref or file path: %q (expected publisher/node)", target)
	}

	publisher, node := splitRef(target)
	if publisher == "" || node == "" {
		return "", fmt.Errorf("malformed ref: %q", target)
	}

	root := catalogDir
	if root == "" {
		root = defaultCatalogRoot()
	}
	if root == "" {
		return "", fmt.Errorf("no catalog directory; pass --catalog-dir or run from the airchain repo root")
	}

	// Resolve relative to root. Two layouts supported:
	//   <root>/<publisher>/<node>.manifest.airchain.yaml
	//   <root>/<node>.manifest.airchain.yaml          (when root already names a publisher)
	candidates := []string{
		filepath.Join(root, publisher, node+".manifest.airchain.yaml"),
		filepath.Join(root, node+".manifest.airchain.yaml"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}

	return "", fmt.Errorf("ref %q not found under catalog dir %s (looked for %s)",
		target, root, candidates[0])
}

func splitRef(ref string) (publisher, node string) {
	// strip optional @version
	if at := strings.IndexByte(ref, '@'); at >= 0 {
		ref = ref[:at]
	}
	slash := strings.IndexByte(ref, '/')
	if slash < 0 {
		return "", ""
	}
	return ref[:slash], ref[slash+1:]
}

func isFilePath(s string) bool {
	if strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "/") {
		return true
	}
	if strings.HasSuffix(s, ".yaml") || strings.HasSuffix(s, ".yml") || strings.HasSuffix(s, ".airchain") {
		return true
	}
	return false
}

// defaultCatalogRoot returns "./catalog" when it exists, else "". Refs
// resolve under it as <publisher>/<node>.manifest.airchain.yaml, so in
// the airchain repo mxl-examples/test-pattern resolves against the open
// reference set. Vendor manifests come from a registry, not this tree.
func defaultCatalogRoot() string {
	if _, err := os.Stat("catalog"); err == nil {
		return "catalog"
	}
	return ""
}
