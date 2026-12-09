package validate_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The airchain files in catalog/example/ name nodes of the open
// reference set. The schema check does not resolve a ref, so this test
// reads the node manifests beside them and checks what a resolving
// validator would: every ref names a manifest in the catalog at its
// exact version, every connection joins an output to an input of the
// same media type, every setting is one the node declares with a value
// it accepts, and every required input and setting is supplied.

type catalogAirchain struct {
	Metadata struct {
		Name      string `yaml:"name"`
		Publisher string `yaml:"publisher"`
		Ref       string `yaml:"ref"`
	} `yaml:"metadata"`
	Spec struct {
		Parameters []struct {
			ID   string `yaml:"id"`
			Type string `yaml:"type"`
		} `yaml:"parameters"`
		Nodes []struct {
			ID         string         `yaml:"id"`
			Ref        string         `yaml:"ref"`
			Config     map[string]any `yaml:"config"`
			OpenInputs []string       `yaml:"openInputs"`
		} `yaml:"nodes"`
		Subchains   []any `yaml:"subchains"`
		Connections []struct {
			From string `yaml:"from"`
			To   string `yaml:"to"`
		} `yaml:"connections"`
	} `yaml:"spec"`
}

type catalogPort struct {
	ID       string `yaml:"id"`
	Required bool   `yaml:"required"`
	Media    struct {
		Type string `yaml:"type"`
	} `yaml:"media"`
}

type catalogManifest struct {
	Metadata struct {
		Version string `yaml:"version"`
	} `yaml:"metadata"`
	Spec struct {
		Inputs  []catalogPort `yaml:"inputs"`
		Outputs []catalogPort `yaml:"outputs"`
		Config  []struct {
			ID       string    `yaml:"id"`
			Type     string    `yaml:"type"`
			Required bool      `yaml:"required"`
			Default  any       `yaml:"default"`
			Values   []any     `yaml:"values"`
			Range    []float64 `yaml:"range"`
		} `yaml:"config"`
	} `yaml:"spec"`
}

var (
	catalogNodeRef   = regexp.MustCompile(`^example/([a-z][a-z0-9-]*)@(\d+\.\d+\.\d+)$`)
	parameterRefOnly = regexp.MustCompile(`^\$\{parameters\.([A-Za-z_][A-Za-z0-9_]*)\}$`)
)

func readYAML(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := yaml.Unmarshal(raw, into); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

func asNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func TestCatalogAirchainsAgreeWithTheirNodeManifests(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "catalog", "example")
	files, err := filepath.Glob(filepath.Join(dir, "*.airchain"))
	if err != nil || len(files) < 2 {
		t.Fatalf("expected at least 2 airchain files in catalog/example, got %d (err %v)", len(files), err)
	}
	for _, file := range files {
		file := file
		t.Run(filepath.Base(file), func(t *testing.T) {
			var chain catalogAirchain
			readYAML(t, file, &chain)

			stem := strings.TrimSuffix(filepath.Base(file), ".airchain")
			if chain.Metadata.Publisher != "example" || chain.Metadata.Name != stem || chain.Metadata.Ref != "example/"+stem {
				t.Errorf("identity is %s/%s (ref %q); want example/%s, as the file is named",
					chain.Metadata.Publisher, chain.Metadata.Name, chain.Metadata.Ref, stem)
			}
			if len(chain.Spec.Subchains) != 0 {
				t.Fatalf("this test does not expand sub-chain instances")
			}

			parameters := map[string]string{}
			for _, p := range chain.Spec.Parameters {
				parameters[p.ID] = p.Type
			}

			manifests := map[string]catalogManifest{}
			for _, node := range chain.Spec.Nodes {
				m := catalogNodeRef.FindStringSubmatch(node.Ref)
				if m == nil {
					t.Fatalf("node %s: ref %q is not example/<name>@<exact version>", node.ID, node.Ref)
				}
				var manifest catalogManifest
				readYAML(t, filepath.Join(dir, m[1]+".manifest.airchain.yaml"), &manifest)
				if manifest.Metadata.Version != m[2] {
					t.Errorf("node %s: ref pins %s, and the catalog holds %s@%s", node.ID, m[2], m[1], manifest.Metadata.Version)
				}
				manifests[node.ID] = manifest

				set := map[string]bool{}
				for key, value := range node.Config {
					set[key] = true
					var problem string
					found := false
					for _, setting := range manifest.Spec.Config {
						if setting.ID != key {
							continue
						}
						found = true
						if s, isString := value.(string); isString {
							if p := parameterRefOnly.FindStringSubmatch(s); p != nil {
								switch declared, ok := parameters[p[1]]; {
								case !ok:
									problem = "names an undeclared parameter"
								case declared != setting.Type:
									problem = fmt.Sprintf("parameter type %s is not the setting's type %s", declared, setting.Type)
								}
								break
							}
						}
						switch setting.Type {
						case "enum":
							ok := false
							for _, allowed := range setting.Values {
								if fmt.Sprint(allowed) == fmt.Sprint(value) {
									ok = true
								}
							}
							if !ok {
								problem = fmt.Sprintf("is not one of %v", setting.Values)
							}
						case "integer":
							n, isInt := value.(int)
							if !isInt {
								problem = "is not an integer"
							} else if len(setting.Range) == 2 && (float64(n) < setting.Range[0] || float64(n) > setting.Range[1]) {
								problem = fmt.Sprintf("is outside the range %v", setting.Range)
							}
						case "number":
							if _, ok := asNumber(value); !ok {
								problem = "is not a number"
							}
						case "string":
							if _, ok := value.(string); !ok {
								problem = "is not a string"
							}
						}
					}
					if !found {
						problem = "is not a setting the manifest declares"
					}
					if problem != "" {
						t.Errorf("node %s: config.%s = %v %s", node.ID, key, value, problem)
					}
				}
				for _, setting := range manifest.Spec.Config {
					if setting.Required && setting.Default == nil && !set[setting.ID] {
						t.Errorf("node %s: required setting %s has no default and is not set", node.ID, setting.ID)
					}
				}
			}

			port := func(endpoint string, outputs bool) (catalogPort, bool) {
				id, name, ok := strings.Cut(endpoint, ".")
				manifest, known := manifests[id]
				if !ok || !known {
					return catalogPort{}, false
				}
				ports := manifest.Spec.Inputs
				if outputs {
					ports = manifest.Spec.Outputs
				}
				for _, p := range ports {
					if p.ID == name {
						return p, true
					}
				}
				return catalogPort{}, false
			}

			fed := map[string]bool{}
			for _, c := range chain.Spec.Connections {
				from, okFrom := port(c.From, true)
				to, okTo := port(c.To, false)
				if !okFrom {
					t.Errorf("connection from %s: no such output", c.From)
				}
				if !okTo {
					t.Errorf("connection to %s: no such input", c.To)
				}
				if okFrom && okTo && from.Media.Type != to.Media.Type {
					t.Errorf("connection %s -> %s joins %s to %s", c.From, c.To, from.Media.Type, to.Media.Type)
				}
				if fed[c.To] {
					t.Errorf("input %s is fed twice", c.To)
				}
				fed[c.To] = true
			}

			for _, node := range chain.Spec.Nodes {
				open := map[string]bool{}
				for _, input := range node.OpenInputs {
					open[input] = true
				}
				for _, input := range manifests[node.ID].Spec.Inputs {
					endpoint := node.ID + "." + input.ID
					if input.Required && !fed[endpoint] && !open[input.ID] {
						t.Errorf("required input %s is neither connected nor open", endpoint)
					}
				}
			}
		})
	}
}

// quickstart.airchain is the quickstart as a file: its settings are the
// sets examples/quickstart/settings/ sends to the two nodes.
func TestQuickstartAirchainCarriesTheQuickstartSettings(t *testing.T) {
	var chain catalogAirchain
	readYAML(t, filepath.Join(repoRoot(t), "catalog", "example", "quickstart.airchain"), &chain)
	if len(chain.Spec.Nodes) != 2 {
		t.Fatalf("expected two nodes, got %d", len(chain.Spec.Nodes))
	}
	for _, node := range chain.Spec.Nodes {
		// JSON is YAML: the same decoder reads both with the same types.
		var sent map[string]any
		readYAML(t, filepath.Join(repoRoot(t), "examples", "quickstart", "settings", node.ID+".json"), &sent)
		if fmt.Sprint(sent) != fmt.Sprint(node.Config) {
			t.Errorf("node %s: config %v, and the quickstart sends %v", node.ID, node.Config, sent)
		}
	}
}
