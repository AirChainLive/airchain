package validate

// Conformance harness for chain files (.airchain). It checks the fixtures
// under cli/testdata/conformance against the spec schemas, the same
// check `airchain validate` runs. It is not a resolver: fixtures that
// need one are listed and skipped.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"gopkg.in/yaml.v3"
)

const conformanceDir = "../../testdata/conformance"

// lastRule is the highest rule number in airchain-spec.md Part 5.
const lastRule = 21

type conformanceIndex struct {
	Gaps []struct {
		Rule   int    `yaml:"rule"`
		Reason string `yaml:"reason"`
	} `yaml:"gaps"`
	RegistryInvalid []struct {
		File   string `yaml:"file"`
		Rule   int    `yaml:"rule"`
		Reason string `yaml:"reason"`
	} `yaml:"registryInvalid"`
	Fixtures []conformanceFixture `yaml:"fixtures"`
}

type conformanceFixture struct {
	File      string `yaml:"file"`
	Rule      int    `yaml:"rule"`
	Level     string `yaml:"level"`
	Expect    string `yaml:"expect"`
	AlsoFails []int  `yaml:"alsoFails"`
}

// specDir is docs/spec in the airchain repo, from this package.
const specDir = "../../../docs/spec"

// specSchemas compiles the three spec schemas from docs/spec, keyed by
// kind.
func specSchemas(t *testing.T) map[string]*jsonschema.Schema {
	t.Helper()
	schemas, err := compileSchemas(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(specDir, name))
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	return schemas
}

// decodeDoc parses a YAML document into the form the schema validator
// takes and returns its top-level kind.
func decodeDoc(t *testing.T, path string) (any, string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var n yaml.Node
	if err := yaml.Unmarshal(raw, &n); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	keepTimestampsAsStrings(&n)
	doc, err := nodeToInterface(&n)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	top, _ := doc.(map[string]any)
	kind, _ := top["kind"].(string)
	return doc, kind
}

// schemaCheck validates path against the schema for its kind and returns
// the leaf errors, nil when the document is valid.
func schemaCheck(t *testing.T, schemas map[string]*jsonschema.Schema, path string) []string {
	t.Helper()
	doc, kind := decodeDoc(t, path)
	s, ok := schemas[kind]
	if !ok {
		t.Fatalf("%s: unknown kind %q", path, kind)
	}
	err := s.Validate(doc)
	if err == nil {
		return nil
	}
	var verr *jsonschema.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("%s: %v", path, err)
	}
	var msgs []string
	for _, leaf := range leafErrors(verr) {
		msgs = append(msgs, fmt.Sprintf("%s: %s", leaf.InstanceLocation, leaf.Message))
	}
	return msgs
}

func loadConformanceIndex(t *testing.T) conformanceIndex {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "index.yaml"))
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	var idx conformanceIndex
	if err := yaml.Unmarshal(raw, &idx); err != nil {
		t.Fatalf("parse index: %v", err)
	}
	return idx
}

// TestConformance_ExamplesPass asserts every document in docs/spec/examples
// validates against the schema for its kind.
func TestConformance_ExamplesPass(t *testing.T) {
	schemas := specSchemas(t)
	dir := filepath.Join(specDir, "examples")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read examples: %v", err)
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !(strings.HasSuffix(name, ".airchain") || strings.HasSuffix(name, ".airchain.yaml")) {
			continue
		}
		n++
		t.Run(name, func(t *testing.T) {
			if errs := schemaCheck(t, schemas, filepath.Join(dir, name)); errs != nil {
				t.Errorf("expected valid; issues:\n  %s", strings.Join(errs, "\n  "))
			}
		})
	}
	if n < 5 {
		t.Fatalf("expected at least 5 examples, found %d", n)
	}
}

// TestConformance_BaseAndRegistry asserts the base chain and every
// registry document validate, except those the index marks invalid,
// which must fail.
func TestConformance_BaseAndRegistry(t *testing.T) {
	schemas := specSchemas(t)
	idx := loadConformanceIndex(t)
	invalid := map[string]bool{}
	for _, r := range idx.RegistryInvalid {
		invalid[r.File] = true
	}
	files := []string{"base.airchain"}
	err := filepath.WalkDir(filepath.Join(conformanceDir, "registry"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(conformanceDir, p)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walk registry: %v", err)
	}
	for _, f := range files {
		t.Run(f, func(t *testing.T) {
			errs := schemaCheck(t, schemas, filepath.Join(conformanceDir, f))
			switch {
			case invalid[f] && errs == nil:
				t.Errorf("expected %s to fail its schema", f)
			case !invalid[f] && errs != nil:
				t.Errorf("expected valid; issues:\n  %s", strings.Join(errs, "\n  "))
			}
		})
	}
}

var ruleHeader = regexp.MustCompile(`(?m)\A# Conformance fixture: rule (\d+)\.\n`)

// ruleFileName matches a fixture's path and captures the rule number in
// its name.
var ruleFileName = regexp.MustCompile(`\Achains/rule-(\d+)-[a-z0-9-]+\.airchain\z`)

// TestConformance_IndexCoversEveryRule asserts every rule 1-lastRule
// has a fixture or a recorded gap, every fixture, gap and registry
// document names a rule of Part 5, every fixture file is indexed, and
// every file name and header names the rule its index entry does.
func TestConformance_IndexCoversEveryRule(t *testing.T) {
	idx := loadConformanceIndex(t)
	covered := map[int]bool{}
	for _, g := range idx.Gaps {
		if g.Rule < 1 || g.Rule > lastRule {
			t.Errorf("gap names %d, which is not a rule of Part 5", g.Rule)
		}
		covered[g.Rule] = true
	}
	for _, r := range idx.RegistryInvalid {
		if r.Rule < 1 || r.Rule > lastRule {
			t.Errorf("%s: rule %d is not a rule of Part 5", r.File, r.Rule)
		}
	}
	indexed := map[string]bool{}
	levels := map[string]bool{"schema": true, "validator": true, "resolver": true, "runtime": true}
	for _, f := range idx.Fixtures {
		if f.Rule < 1 || f.Rule > lastRule {
			t.Errorf("%s: rule %d is not a rule of Part 5", f.File, f.Rule)
		}
		for _, also := range f.AlsoFails {
			if also < 1 || also > lastRule {
				t.Errorf("%s: alsoFails names %d, which is not a rule of Part 5", f.File, also)
			}
		}
		covered[f.Rule] = true
		if m := ruleFileName.FindStringSubmatch(f.File); m == nil {
			t.Errorf("%s: file name is not chains/rule-NN-<what>.airchain", f.File)
		} else if got, _ := strconv.Atoi(m[1]); got != f.Rule {
			t.Errorf("%s: file name says rule %d, index says %d", f.File, got, f.Rule)
		}
		if indexed[f.File] {
			t.Errorf("%s indexed twice", f.File)
		}
		indexed[f.File] = true
		if !levels[f.Level] {
			t.Errorf("%s: unknown level %q", f.File, f.Level)
		}
		raw, err := os.ReadFile(filepath.Join(conformanceDir, f.File))
		if err != nil {
			t.Errorf("%s: %v", f.File, err)
			continue
		}
		m := ruleHeader.FindSubmatch(raw)
		if m == nil {
			t.Errorf("%s: missing \"# Conformance fixture: rule N.\" header", f.File)
			continue
		}
		if got, _ := strconv.Atoi(string(m[1])); got != f.Rule {
			t.Errorf("%s: header says rule %d, index says %d", f.File, got, f.Rule)
		}
	}
	var missing []int
	for r := 1; r <= lastRule; r++ {
		if !covered[r] {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		t.Errorf("rules with no fixture and no recorded gap: %v", missing)
	}
	files, _ := filepath.Glob(filepath.Join(conformanceDir, "chains", "*.airchain"))
	sort.Strings(files)
	for _, f := range files {
		rel, _ := filepath.Rel(conformanceDir, f)
		if !indexed[filepath.ToSlash(rel)] {
			t.Errorf("%s is not in index.yaml", rel)
		}
	}
}

// TestConformance_Fixtures asserts every schema-level fixture fails the
// chain schema. Every other fixture must pass the schema, since its fault
// is one only a resolving validator or the runtime can see; with no such
// validator in cli/ yet, those subtests then skip.
func TestConformance_Fixtures(t *testing.T) {
	schemas := specSchemas(t)
	idx := loadConformanceIndex(t)
	for _, f := range idx.Fixtures {
		f := f
		t.Run(strings.TrimSuffix(filepath.Base(f.File), ".airchain"), func(t *testing.T) {
			errs := schemaCheck(t, schemas, filepath.Join(conformanceDir, f.File))
			if f.Level == "schema" {
				if errs == nil {
					t.Fatalf("rule %d: expected the chain schema to reject %s", f.Rule, f.File)
				}
				t.Logf("rejected:\n  %s", strings.Join(errs, "\n  "))
				return
			}
			if errs != nil {
				t.Fatalf("rule %d (%s-level): expected the schema to accept %s; issues:\n  %s",
					f.Rule, f.Level, f.File, strings.Join(errs, "\n  "))
			}
			t.Skipf("rule %d is %s-level (expect %s): needs a resolving validator, which cli/ does not have yet",
				f.Rule, f.Level, f.Expect)
		})
	}
}
