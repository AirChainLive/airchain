// Package validate parses an airchain document and validates it
// against the JSON Schema for its kind: a node manifest against
// node-manifest.schema.json, an airchain file against
// airchain-spec.schema.json and a sub-chain against subchain.schema.json.
// The three schemas are built into the binary (schemas.go), as copies of
// the files in docs/spec; a caller may name one schema file instead. The
// draft spec has one version, 0.1.
//
// This is the schema check only. Rules that need the referenced
// manifests resolved (airchain-spec.md Part 5, the resolver- and
// runtime-level rules) are not checked here.
package validate

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"gopkg.in/yaml.v3"
)

// Issue is one validation problem with line/column info when the
// underlying YAML parser surfaces it.
type Issue struct {
	Path    string // JSON pointer-ish path inside the document
	Line    int    // 1-based, 0 when not known
	Column  int    // 1-based, 0 when not known
	Message string
}

func (i Issue) String() string {
	loc := ""
	switch {
	case i.Line > 0 && i.Column > 0:
		loc = fmt.Sprintf("line %d, col %d: ", i.Line, i.Column)
	case i.Line > 0:
		loc = fmt.Sprintf("line %d: ", i.Line)
	}
	if i.Path != "" {
		return fmt.Sprintf("  %s%s — %s", loc, i.Path, i.Message)
	}
	return fmt.Sprintf("  %s%s", loc, i.Message)
}

// Result captures a validation outcome.
type Result struct {
	File   string
	Valid  bool
	Issues []Issue
	// Kind is the document's top-level kind ("" when it declares none),
	// which picks the schema.
	Kind string
	// ManifestVersion is the declared metadata.manifestVersion ("" when
	// the manifest does not declare one), recorded once parsing
	// succeeded.
	ManifestVersion string
	// Decoded holds the parsed YAML tree when parsing succeeded. It's
	// useful for inspect callers that already have a Result in hand.
	Decoded any
}

// Options modify validation behavior.
type Options struct {
	// SchemaPath is an explicit schema file, used whatever the
	// document's kind. When empty, the built-in schema for the
	// document's kind (SchemaFiles) is used.
	SchemaPath string
}

// File validates the YAML document at path against the schema for its
// kind, or against opts.SchemaPath when that is set. A document with no
// kind is checked as a node manifest, so the schema reports the missing
// field.
func File(path string, opts Options) (*Result, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	res := &Result{File: path}

	// Parse YAML preserving line/column info via yaml.Node so we can
	// surface actionable line pointers on parse errors.
	var docNode yaml.Node
	if err := yaml.Unmarshal(raw, &docNode); err != nil {
		// gopkg.in/yaml.v3 errors look like:
		//   "yaml: line 12: did not find expected key"
		// Try to extract a line number for the issue table.
		line, msg := splitYAMLError(err)
		res.Issues = append(res.Issues, Issue{Line: line, Message: "YAML parse: " + msg})
		return res, nil
	}
	keepTimestampsAsStrings(&docNode)

	// Convert to plain Go data for the schema validator.
	decoded, err := nodeToInterface(&docNode)
	if err != nil {
		res.Issues = append(res.Issues, Issue{Message: "YAML decode: " + err.Error()})
		return res, nil
	}
	res.Decoded = decoded
	top, _ := decoded.(map[string]any)
	res.Kind, _ = top["kind"].(string)

	// The version marker is checked first so an unknown or mistyped
	// version gets one clear message instead of a schema const error.
	declared, derr := DeclaredManifestVersion(decoded)
	res.ManifestVersion = declared
	if derr == nil && declared != "" && declared != ManifestVersion {
		derr = fmt.Errorf("unsupported metadata.manifestVersion %q; the spec defines only %q", declared, ManifestVersion)
	}
	if derr != nil {
		line, col := lookupYAMLPos(&docNode, "/metadata/manifestVersion")
		res.Issues = append(res.Issues, Issue{
			Path: "/metadata/manifestVersion", Line: line, Column: col, Message: derr.Error(),
		})
		return res, nil
	}
	kind := res.Kind
	if kind == "" {
		kind = KindNode
	}
	if _, known := SchemaFiles[kind]; !known && opts.SchemaPath == "" {
		line, col := lookupYAMLPos(&docNode, "/kind")
		res.Issues = append(res.Issues, Issue{
			Path: "/kind", Line: line, Column: col,
			Message: fmt.Sprintf("unknown kind %q; expected Node, Airchain or Subchain", kind),
		})
		return res, nil
	}

	var schema *jsonschema.Schema
	if opts.SchemaPath != "" {
		schema, err = compileFile(opts.SchemaPath)
	} else {
		var schemas map[string]*jsonschema.Schema
		schemas, err = SpecSchemas()
		schema = schemas[kind]
	}
	if err != nil {
		return nil, err
	}

	if err := schema.Validate(decoded); err != nil {
		var verr *jsonschema.ValidationError
		if errors.As(err, &verr) {
			collectIssues(verr, &docNode, res)
		} else {
			res.Issues = append(res.Issues, Issue{Message: err.Error()})
		}
		return res, nil
	}

	res.Valid = true
	return res, nil
}

// compileFile compiles one schema file, resolving any relative $refs
// against the file's own location.
func compileFile(path string) (*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	compiler.Draft = jsonschema.Draft2020
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read schema: %w", err)
	}
	if err := compiler.AddResource(path, bytes.NewReader(raw)); err != nil {
		return nil, fmt.Errorf("register schema %s: %w", path, err)
	}
	schema, err := compiler.Compile(path)
	if err != nil {
		return nil, fmt.Errorf("compile schema %s: %w", path, err)
	}
	return schema, nil
}

// keepTimestampsAsStrings retags plain timestamp scalars (metadata.created:
// 2026-08-17T09:00:00Z) as strings. yaml.v3 would decode them to
// time.Time, which is not a JSON type; the schema expects a date-time
// string, which is what a YAML-to-JSON conversion produces.
func keepTimestampsAsStrings(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!timestamp" {
		n.Tag = "!!str"
	}
	for _, c := range n.Content {
		keepTimestampsAsStrings(c)
	}
}

// collectIssues flattens the jsonschema ValidationError tree into our
// Issue slice and looks up the line/column from the YAML node when
// possible.
func collectIssues(err *jsonschema.ValidationError, root *yaml.Node, res *Result) {
	// Walk only leaf causes — those carry the precise messages. The
	// outer node almost always says "doesn't validate with ...".
	leaves := leafErrors(err)
	for _, leaf := range leaves {
		ptr := leaf.InstanceLocation
		line, col := lookupYAMLPos(root, ptr)
		res.Issues = append(res.Issues, Issue{
			Path:    ptr,
			Line:    line,
			Column:  col,
			Message: leaf.Message,
		})
	}
	if len(res.Issues) == 0 {
		// Defensive: if there were no leaves, at least surface the
		// root message so callers see *something*.
		res.Issues = append(res.Issues, Issue{Message: err.Message})
	}
}

func leafErrors(e *jsonschema.ValidationError) []*jsonschema.ValidationError {
	if len(e.Causes) == 0 {
		return []*jsonschema.ValidationError{e}
	}
	var out []*jsonschema.ValidationError
	for _, c := range e.Causes {
		out = append(out, leafErrors(c)...)
	}
	return out
}

// lookupYAMLPos resolves a JSON-Pointer-ish instance path (e.g.
// "/spec/inputs/0/id") to a (line, col) on the original YAML doc.
// Returns (0, 0) if not found.
func lookupYAMLPos(root *yaml.Node, ptr string) (int, int) {
	if root == nil || ptr == "" || ptr == "/" {
		if root != nil {
			return root.Line, root.Column
		}
		return 0, 0
	}
	// Top-level yaml.Node wraps a document; descend to the mapping.
	cur := root
	if cur.Kind == yaml.DocumentNode && len(cur.Content) > 0 {
		cur = cur.Content[0]
	}
	parts := strings.Split(strings.TrimPrefix(ptr, "/"), "/")
	for _, p := range parts {
		if cur == nil {
			return 0, 0
		}
		// Decode JSON-pointer escapes.
		p = strings.ReplaceAll(p, "~1", "/")
		p = strings.ReplaceAll(p, "~0", "~")
		switch cur.Kind {
		case yaml.MappingNode:
			found := false
			for i := 0; i+1 < len(cur.Content); i += 2 {
				k := cur.Content[i]
				if k.Value == p {
					cur = cur.Content[i+1]
					found = true
					break
				}
			}
			if !found {
				return 0, 0
			}
		case yaml.SequenceNode:
			idx := 0
			fmt.Sscanf(p, "%d", &idx)
			if idx < 0 || idx >= len(cur.Content) {
				return 0, 0
			}
			cur = cur.Content[idx]
		default:
			return 0, 0
		}
	}
	if cur == nil {
		return 0, 0
	}
	return cur.Line, cur.Column
}

// nodeToInterface converts a yaml.Node tree into native Go types
// (map[string]any / []any / scalars) that jsonschema/v5 can validate.
func nodeToInterface(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return nodeToInterface(n.Content[0])
	case yaml.MappingNode:
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			v := n.Content[i+1]
			val, err := nodeToInterface(v)
			if err != nil {
				return nil, err
			}
			out[k.Value] = val
		}
		return out, nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			val, err := nodeToInterface(c)
			if err != nil {
				return nil, err
			}
			out = append(out, val)
		}
		return out, nil
	case yaml.ScalarNode:
		var v any
		if err := n.Decode(&v); err != nil {
			return nil, err
		}
		return v, nil
	case yaml.AliasNode:
		return nodeToInterface(n.Alias)
	}
	return nil, fmt.Errorf("unsupported yaml node kind: %d", n.Kind)
}

// splitYAMLError pulls a line number out of yaml.v3's error string
// when present.
func splitYAMLError(err error) (int, string) {
	msg := err.Error()
	const tag = "yaml: line "
	if !strings.HasPrefix(msg, tag) {
		return 0, msg
	}
	rest := msg[len(tag):]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return 0, msg
	}
	line := 0
	fmt.Sscanf(rest[:colon], "%d", &line)
	return line, strings.TrimSpace(rest[colon+1:])
}
