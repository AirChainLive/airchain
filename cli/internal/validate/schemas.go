package validate

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

// embeddedSchemas holds the three schemas of the specification, so the
// CLI validates a document wherever it runs. schemas/ keeps copies of
// the files in docs/spec, which go:embed cannot reach from this module;
// TestEmbeddedSchemasMatchSpec fails when a copy differs from its
// docs/spec original.
//
//go:embed schemas/*.schema.json
var embeddedSchemas embed.FS

var (
	embeddedOnce     sync.Once
	embeddedCompiled map[string]*jsonschema.Schema
	embeddedErr      error
)

// EmbeddedSchema returns the bytes of the built-in copy of the schema
// file name (a value of SchemaFiles).
func EmbeddedSchema(name string) ([]byte, error) {
	return embeddedSchemas.ReadFile("schemas/" + name)
}

// SpecSchemas returns the built-in schemas compiled, keyed by kind. They
// are compiled once, on first use.
func SpecSchemas() (map[string]*jsonschema.Schema, error) {
	embeddedOnce.Do(func() {
		embeddedCompiled, embeddedErr = compileSchemas(EmbeddedSchema)
	})
	return embeddedCompiled, embeddedErr
}

// compileSchemas compiles every schema in SchemaFiles, read by read,
// each registered under its $id so the cross-file $refs between them
// resolve without network access. The result is keyed by kind.
func compileSchemas(read func(name string) ([]byte, error)) (map[string]*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	compiler.Draft = jsonschema.Draft2020
	ids := make(map[string]string, len(SchemaFiles))
	for kind, name := range SchemaFiles {
		raw, err := read(name)
		if err != nil {
			return nil, fmt.Errorf("read schema %s: %w", name, err)
		}
		var head struct {
			ID string `json:"$id"`
		}
		if err := json.Unmarshal(raw, &head); err != nil || head.ID == "" {
			return nil, fmt.Errorf("schema %s has no $id", name)
		}
		if err := compiler.AddResource(head.ID, bytes.NewReader(raw)); err != nil {
			return nil, fmt.Errorf("register schema %s: %w", name, err)
		}
		ids[kind] = head.ID
	}
	out := make(map[string]*jsonschema.Schema, len(ids))
	for kind, id := range ids {
		s, err := compiler.Compile(id)
		if err != nil {
			return nil, fmt.Errorf("compile schema %s: %w", SchemaFiles[kind], err)
		}
		out[kind] = s
	}
	return out, nil
}
