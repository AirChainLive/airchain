package validate

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// TestEmbeddedSchemasMatchSpec fails when a built-in copy under
// schemas/ differs from its original in docs/spec, or when schemas/
// holds a file that is not one of the three. Fix it by copying the
// docs/spec file over the copy.
func TestEmbeddedSchemasMatchSpec(t *testing.T) {
	want := make([]string, 0, len(SchemaFiles))
	for _, name := range SchemaFiles {
		want = append(want, name)
		embedded, err := EmbeddedSchema(name)
		if err != nil {
			t.Errorf("no built-in copy of %s: %v", name, err)
			continue
		}
		spec, err := os.ReadFile(filepath.Join(specDir, name))
		if err != nil {
			t.Fatalf("read docs/spec/%s: %v", name, err)
		}
		if !bytes.Equal(embedded, spec) {
			t.Errorf("cli/internal/validate/schemas/%s differs from docs/spec/%s; copy docs/spec/%s over it", name, name, name)
		}
	}
	entries, err := fs.ReadDir(embeddedSchemas, "schemas")
	if err != nil {
		t.Fatalf("read schemas/: %v", err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	sort.Strings(got)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("schemas/ holds %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("schemas/ holds %v, want %v", got, want)
		}
	}
}

// TestSpecSchemasCompile: the built-in schemas compile, one per kind.
func TestSpecSchemasCompile(t *testing.T) {
	schemas, err := SpecSchemas()
	if err != nil {
		t.Fatalf("compile built-in schemas: %v", err)
	}
	for kind := range SchemaFiles {
		if schemas[kind] == nil {
			t.Errorf("no compiled schema for kind %s", kind)
		}
	}
}
