package registry_test

// Checks docs/spec/registry-api.openapi.yaml against the prose document
// it describes, registry-api.md: the file parses, every $ref in it
// resolves, and it holds exactly the endpoints the prose names. The
// prose is the definition; this test keeps the OpenAPI description from
// drifting away from it.

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// specDir is docs/spec, from cli/internal/registry.
const specDir = "../../../docs/spec"

// proseEndpoint matches "METHOD /path" in the prose, for a path under
// one of the three roots a registry serves. The prose writes the API
// root as /v1; the registry serves it at /api/v1.
var proseEndpoint = regexp.MustCompile("\\b(GET|HEAD|POST|PUT|PATCH|DELETE)\\s+(/(?:v1|v2|\\.well-known)/[^\\s`|)]*)")

// templateParam matches a path parameter as the prose writes it,
// {name} or <name>.
var templateParam = regexp.MustCompile(`\{[^}]*\}|<[^>]*>`)

// notInAPI lists endpoints the prose shows and the API does not define.
var notInAPI = map[string]string{
	"GET /api/v1/auth/github/authorize": "registry-api.md Appendix B, one operator's sign-in",
	"GET /api/v1/auth/github/callback":  "registry-api.md Appendix B, one operator's sign-in",
	"GET /api/v1/auth/logout":           "registry-api.md Appendix B, one operator's sign-in",
	"GET /.well-known/security.txt":     "registry-api.md Appendix B, one operator's security contact",
}

// normalizePath drops a query string, maps the prose's /v1 root to
// /api/v1 and replaces every path parameter with {}.
func normalizePath(p string) string {
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	p = strings.TrimRight(p, ".,;:")
	p = templateParam.ReplaceAllString(p, "{}")
	if strings.HasPrefix(p, "/v1/") {
		p = "/api" + p
	}
	return p
}

func proseEndpoints(t *testing.T, files ...string) map[string]bool {
	t.Helper()
	found := map[string]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(specDir, f))
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		for _, m := range proseEndpoint.FindAllStringSubmatch(string(raw), -1) {
			found[m[1]+" "+normalizePath(m[2])] = true
		}
	}
	return found
}

func loadOpenAPI(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(specDir, "registry-api.openapi.yaml"))
	if err != nil {
		t.Fatalf("read OpenAPI file: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("the OpenAPI file is not valid YAML: %v", err)
	}
	return doc
}

func TestOpenAPI_IsVersion31(t *testing.T) {
	doc := loadOpenAPI(t)
	v, _ := doc["openapi"].(string)
	if !strings.HasPrefix(v, "3.1.") {
		t.Fatalf("openapi: %q, want 3.1.x", v)
	}
	for _, key := range []string{"info", "paths", "components"} {
		if _, ok := doc[key].(map[string]any); !ok {
			t.Errorf("missing top-level %s object", key)
		}
	}
}

// resolvePointer follows a local JSON pointer ("#/a/b") through doc.
func resolvePointer(doc map[string]any, ref string) bool {
	if !strings.HasPrefix(ref, "#/") {
		return false
	}
	var cur any = doc
	for _, tok := range strings.Split(ref[2:], "/") {
		tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
		m, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		if cur, ok = m[tok]; !ok {
			return false
		}
	}
	return true
}

func TestOpenAPI_EveryRefResolves(t *testing.T) {
	doc := loadOpenAPI(t)
	refs := 0
	var walk func(at string, v any)
	walk = func(at string, v any) {
		switch x := v.(type) {
		case map[string]any:
			if ref, ok := x["$ref"].(string); ok {
				refs++
				if !resolvePointer(doc, ref) {
					t.Errorf("%s: $ref %q does not resolve", at, ref)
				}
			}
			for k, child := range x {
				walk(at+"/"+k, child)
			}
		case []any:
			for _, child := range x {
				walk(at+"[]", child)
			}
		}
	}
	walk("", doc)
	if refs == 0 {
		t.Fatal("found no $ref; the walk is broken")
	}
}

// TestOpenAPI_MatchesTheProse asserts every method and path the prose
// document names is in the OpenAPI file, and the reverse.
func TestOpenAPI_MatchesTheProse(t *testing.T) {
	prose := proseEndpoints(t, "registry-api.md")
	for e := range notInAPI {
		if !prose[e] {
			t.Errorf("notInAPI lists %q, which the prose does not name", e)
		}
		delete(prose, e)
	}

	doc := loadOpenAPI(t)
	paths, _ := doc["paths"].(map[string]any)
	described := map[string]bool{}
	methods := map[string]bool{"get": true, "head": true, "post": true, "put": true, "patch": true, "delete": true}
	for p, item := range paths {
		ops, _ := item.(map[string]any)
		for m := range ops {
			if methods[m] {
				described[strings.ToUpper(m)+" "+normalizePath(p)] = true
			}
		}
	}
	if len(described) == 0 {
		t.Fatal("the OpenAPI file describes no operation")
	}

	var missing, extra []string
	for e := range prose {
		if !described[e] {
			missing = append(missing, e)
		}
	}
	for e := range described {
		if !prose[e] {
			extra = append(extra, e)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 {
		t.Errorf("in the prose, not in the OpenAPI file:\n  %s", strings.Join(missing, "\n  "))
	}
	if len(extra) > 0 {
		t.Errorf("in the OpenAPI file, not in the prose:\n  %s", strings.Join(extra, "\n  "))
	}
}
