package validate

import (
	"fmt"
	"strings"
)

// ManifestVersion is the only metadata.manifestVersion the draft spec
// defines. The schema's manifestVersion is const "0.1".
const ManifestVersion = "0.1"

// The three document kinds: a node manifest, an airchain file (a chain
// file) and a sub-chain document.
const (
	KindNode     = "Node"
	KindAirchain = "Airchain"
	KindSubchain = "Subchain"
)

// Published reports whether a registry publishes documents of kind: a
// node manifest, a sub-chain or an airchain (registry-api.md, "Graph
// documents: sub-chains and airchains"). The registry commands (publish,
// pull) take these three kinds and no other.
func Published(kind string) bool {
	return kind == KindNode || kind == KindSubchain || kind == KindAirchain
}

// airchainPublishMetadata lists the metadata fields a registry requires
// on a published airchain. The chain schema leaves them optional,
// because a file that is never published needs none of them.
var airchainPublishMetadata = []string{"publisher", "version", "description"}

// MissingPublishMetadata returns one Issue for each metadata field a
// registry requires on a published document of this kind that the
// document lacks and its schema does not require. Only an airchain has
// such fields: metadata.publisher, version and description
// (registry-api.md, "Graph documents: sub-chains and airchains"). A
// field that is null, or an empty or blank string, is missing. decoded
// is the tree validate.File returns in Result.Decoded.
func MissingPublishMetadata(decoded any) []Issue {
	top, _ := decoded.(map[string]any)
	if kind, _ := top["kind"].(string); kind != KindAirchain {
		return nil
	}
	meta, _ := top["metadata"].(map[string]any)
	var out []Issue
	for _, field := range airchainPublishMetadata {
		v, present := meta[field]
		if s, isString := v.(string); present && v != nil && (!isString || strings.TrimSpace(s) != "") {
			continue
		}
		out = append(out, Issue{
			Path:    "/metadata/" + field,
			Message: fmt.Sprintf("a registry requires metadata.%s on a published airchain", field),
		})
	}
	return out
}

// SchemaFiles maps each document kind to its schema file, by its name in
// docs/spec and in the built-in copies (schemas.go). The chain and
// sub-chain schemas $ref each other and the manifest schema, so all
// three load together.
var SchemaFiles = map[string]string{
	KindAirchain: "airchain-spec.schema.json",
	KindSubchain: "subchain.schema.json",
	KindNode:     "node-manifest.schema.json",
}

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
