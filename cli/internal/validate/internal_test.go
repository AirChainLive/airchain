package validate

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func yamlParse(b []byte) (*yaml.Node, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(b, &n); err != nil {
		return nil, err
	}
	return &n, nil
}

func TestIssue_StringWithLineAndColumn(t *testing.T) {
	i := Issue{Line: 12, Column: 5, Path: "/spec/role", Message: "must be one of …"}
	got := i.String()
	if !strings.Contains(got, "line 12") || !strings.Contains(got, "col 5") {
		t.Errorf("missing line/col in %q", got)
	}
	if !strings.Contains(got, "/spec/role") {
		t.Errorf("missing path in %q", got)
	}
}

func TestIssue_StringLineOnly(t *testing.T) {
	i := Issue{Line: 9, Path: "/metadata/name", Message: "required"}
	got := i.String()
	if !strings.Contains(got, "line 9") || strings.Contains(got, "col") {
		t.Errorf("expected line-only formatting, got %q", got)
	}
}

func TestIssue_StringNoPath(t *testing.T) {
	i := Issue{Message: "freeform"}
	if !strings.Contains(i.String(), "freeform") {
		t.Errorf("expected message in output, got %q", i.String())
	}
}

func TestSplitYAMLError_NoLineTag(t *testing.T) {
	line, msg := splitYAMLError(stringErr("not a yaml-prefixed error"))
	if line != 0 {
		t.Errorf("expected line=0, got %d", line)
	}
	if !strings.Contains(msg, "not a yaml") {
		t.Errorf("expected pass-through msg, got %q", msg)
	}
}

func TestSplitYAMLError_WithLineTag(t *testing.T) {
	line, msg := splitYAMLError(stringErr("yaml: line 14: did not find expected key"))
	if line != 14 {
		t.Errorf("expected line=14, got %d", line)
	}
	if !strings.Contains(msg, "did not find") {
		t.Errorf("expected msg, got %q", msg)
	}
}

type stringErr string

func (e stringErr) Error() string { return string(e) }

func TestSplitYAMLError_MalformedTagFallsThrough(t *testing.T) {
	// "yaml: line " prefix but no colon after the number: should fall
	// back to the original message with line=0.
	line, msg := splitYAMLError(stringErr("yaml: line 12 missing colon"))
	if line != 0 {
		t.Errorf("expected line=0 on malformed tag, got %d", line)
	}
	if !strings.Contains(msg, "yaml:") {
		t.Errorf("expected pass-through message, got %q", msg)
	}
}

func TestNodeToInterface_RoundTripsScalarsAndCollections(t *testing.T) {
	yamlText := []byte(`
top:
  s: hello
  n: 42
  b: true
  arr: [1, 2, 3]
  nested:
    inner: value
`)
	parsed, err := yamlParse(yamlText)
	if err != nil {
		t.Fatalf("yaml parse: %v", err)
	}
	out, err := nodeToInterface(parsed)
	if err != nil {
		t.Fatalf("nodeToInterface: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any, got %T", out)
	}
	top, ok := m["top"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested map, got %T", m["top"])
	}
	if top["s"] != "hello" {
		t.Errorf("s=%v", top["s"])
	}
	if top["n"] != 42 {
		t.Errorf("n=%v", top["n"])
	}
	if top["b"] != true {
		t.Errorf("b=%v", top["b"])
	}
	if arr, ok := top["arr"].([]any); !ok || len(arr) != 3 {
		t.Errorf("arr=%v", top["arr"])
	}
}

func TestLookupYAMLPos_EdgeCases(t *testing.T) {
	parsed, err := yamlParse([]byte(`
top:
  arr:
    - first
    - second
  weird~key: ok
`))
	if err != nil {
		t.Fatalf("yaml: %v", err)
	}
	// Root pointer should land somewhere in the document.
	if l, _ := lookupYAMLPos(parsed, ""); l != 0 {
		// "" returns root line — could be 0 if doc is empty; at minimum
		// it shouldn't panic.
	}
	// Valid sequence index.
	if l, _ := lookupYAMLPos(parsed, "/top/arr/1"); l == 0 {
		t.Errorf("expected non-zero line for /top/arr/1")
	}
	// Out-of-bounds index → (0, 0).
	if l, c := lookupYAMLPos(parsed, "/top/arr/99"); l != 0 || c != 0 {
		t.Errorf("expected zero pos for OOB, got %d/%d", l, c)
	}
	// Missing key → (0, 0).
	if l, _ := lookupYAMLPos(parsed, "/top/missing"); l != 0 {
		t.Errorf("expected zero line for missing key")
	}
	// Nil root.
	if l, _ := lookupYAMLPos(nil, "/top"); l != 0 {
		t.Errorf("expected zero line on nil root")
	}
}

func TestNodeToInterface_HandlesAlias(t *testing.T) {
	yamlText := []byte(`
defaults: &d
  k: v
use: *d
`)
	parsed, err := yamlParse(yamlText)
	if err != nil {
		t.Fatalf("yaml parse: %v", err)
	}
	out, err := nodeToInterface(parsed)
	if err != nil {
		t.Fatalf("nodeToInterface: %v", err)
	}
	m := out.(map[string]any)
	use, ok := m["use"].(map[string]any)
	if !ok || use["k"] != "v" {
		t.Errorf("alias not resolved: %v", m["use"])
	}
}
