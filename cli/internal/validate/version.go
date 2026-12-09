package validate

import (
	"fmt"
	"os"
	"path/filepath"
)

// ManifestVersion is the only metadata.manifestVersion the draft spec
// defines. The schema's manifestVersion is const "0.1".
const ManifestVersion = "0.1"

// SchemaRelPath is where the Node Manifest schema lives relative to the
// airchain repo root. Callers may override it via Options.SchemaPath.
const SchemaRelPath = "docs/spec/node-manifest.schema.json"

// DeclaredManifestVersion reads metadata.manifestVersion from a decoded
// manifest tree (the map[string]any form validate.File produces).
// Returns "" when the field is absent and an error when it is present
// but not a string: an unquoted `manifestVersion: 0.1` parses as a YAML
// float.
func DeclaredManifestVersion(decoded any) (string, error) {
	top, _ := decoded.(map[string]any)
	meta, _ := top["metadata"].(map[string]any)
	v, present := meta["manifestVersion"]
	if !present || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("metadata.manifestVersion must be the quoted string \"%s\" (got %v)", ManifestVersion, v)
	}
	return s, nil
}

// FindSchemaRoot walks up from start looking for a directory that holds
// the Node Manifest schema at SchemaRelPath: the airchain repo root, or
// a release artifact laid out the same way. Returns "" when none is
// found within a few levels.
func FindSchemaRoot(start string) string {
	dir := start
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	// A relative start (`airchain validate ../foo.yaml`) must climb
	// the real tree, not stop at "." after two filepath.Dir calls.
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, SchemaRelPath)); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// FindSchemaPath walks up from start and returns the path of the Node
// Manifest schema, or "" when none is found.
func FindSchemaPath(start string) string {
	root := FindSchemaRoot(start)
	if root == "" {
		return ""
	}
	return filepath.Join(root, SchemaRelPath)
}

// findSchema returns the schema under the first schema root reachable
// from any of the start directories (empty starts are skipped), so a
// caller's working directory wins over the manifest's own location.
func findSchema(starts ...string) string {
	for _, start := range starts {
		if start == "" {
			continue
		}
		if p := FindSchemaPath(start); p != "" {
			return p
		}
	}
	return ""
}
