// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSettingChecksItsType(t *testing.T) {
	object := map[string]any{"numerator": 60000.0, "denominator": 1001.0}
	array := []any{"a", "b"}

	tests := []struct {
		name    string
		setting setting
		value   any
		want    string
	}{
		{"string", setting{Type: "string"}, "clip.mp4", ""},
		{"string given a number", setting{Type: "string"}, 5.0, "must be a string"},
		{"string given null", setting{Type: "string"}, nil, "must be a string"},

		{"number", setting{Type: "number"}, 1000.5, ""},
		{"number given a string", setting{Type: "number"}, "1000", "must be a number"},

		{"integer", setting{Type: "integer"}, 1920.0, ""},
		{"integer given a fraction", setting{Type: "integer"}, 1920.5, "must be an integer"},
		{"integer given a string", setting{Type: "integer"}, "1920", "must be an integer"},
		{"integer given true", setting{Type: "integer"}, true, "must be an integer"},

		{"boolean", setting{Type: "boolean"}, false, ""},
		{"boolean given a string", setting{Type: "boolean"}, "true", "must be true or false"},
		{"boolean given a number", setting{Type: "boolean"}, 1.0, "must be true or false"},

		{"object", setting{Type: "object"}, object, ""},
		{"object given an array", setting{Type: "object"}, array, "must be an object"},
		{"array", setting{Type: "array"}, array, ""},
		{"array given an object", setting{Type: "array"}, object, "must be an array"},

		{"node-ref", setting{Type: "node-ref"}, "camera-1", ""},
		{"node-ref given a number", setting{Type: "node-ref"}, 1.0, "must be a string"},

		{"secret-ref", setting{Type: "secret-ref"}, "/run/secrets/api-key", ""},
		{"secret-ref given a bare value", setting{Type: "secret-ref"}, "hunter2",
			"must be the absolute path of the file that holds the secret"},
		{"secret-ref given a number", setting{Type: "secret-ref"}, 1.0,
			"must be the absolute path of the file that holds the secret"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.setting.check(test.value); got != test.want {
				t.Errorf("check(%v) = %q, want %q", test.value, got, test.want)
			}
		})
	}
}

func TestSettingChecksItsRange(t *testing.T) {
	tone := setting{Type: "integer", Range: []float64{20, 20000}}
	gain := setting{Type: "number", Range: []float64{-12.5, 12.5}}

	tests := []struct {
		setting setting
		value   float64
		want    string
	}{
		{tone, 20, ""},
		{tone, 20000, ""},
		{tone, 19, "must be between 20 and 20000"},
		{tone, 20001, "must be between 20 and 20000"},
		{gain, -12.5, ""},
		{gain, 0.25, ""},
		{gain, 12.6, "must be between -12.5 and 12.5"},
		{setting{Type: "number"}, 1e9, ""},
	}
	for _, test := range tests {
		if got := test.setting.check(test.value); got != test.want {
			t.Errorf("check(%v) with range %v = %q, want %q", test.value, test.setting.Range, got, test.want)
		}
	}
}

func TestSettingChecksItsEnumValues(t *testing.T) {
	mode := setting{Type: "enum", Values: []any{"seek-to-zero", "once"}}
	rate := setting{Type: "enum", Values: []any{29.97, 59.94, 25.0, 50.0, 24.0}}

	tests := []struct {
		setting setting
		value   any
		want    string
	}{
		{mode, "once", ""},
		{mode, "twice", "must be one of seek-to-zero, once"},
		{mode, 1.0, "must be one of seek-to-zero, once"},
		{rate, 59.94, ""},
		{rate, 25.0, ""},
		{rate, 30.0, "must be one of 29.97, 59.94, 25, 50, 24"},
		{rate, "59.94", "must be one of 29.97, 59.94, 25, 50, 24"},
	}
	for _, test := range tests {
		if got := test.setting.check(test.value); got != test.want {
			t.Errorf("check(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestValidateWantsTheCompleteSet(t *testing.T) {
	desc := &description{Config: []setting{
		{ID: "input_file", Type: "string", Required: true},
		{ID: "width", Type: "integer", Default: json.RawMessage("1920"), Range: []float64{320, 3840}},
		{ID: "loop", Type: "boolean", Default: json.RawMessage("false")},
		{ID: "label", Type: "string"},
	}}

	tests := []struct {
		name   string
		values map[string]any
		want   map[string]string
	}{
		{
			name:   "complete",
			values: map[string]any{"input_file": "/media/clip.mp4", "width": 1280.0, "loop": true, "label": "A"},
			want:   map[string]string{},
		},
		{
			name:   "a setting with no default and no value may be absent",
			values: map[string]any{"input_file": "/media/clip.mp4", "width": 1280.0, "loop": true},
			want:   map[string]string{},
		},
		{
			name:   "a required setting is absent",
			values: map[string]any{"width": 1280.0, "loop": true},
			want:   map[string]string{"input_file": "required"},
		},
		{
			name:   "a setting with a default is absent",
			values: map[string]any{"input_file": "/media/clip.mp4"},
			want: map[string]string{
				"width": "missing: a PUT carries the complete set of settings",
				"loop":  "missing: a PUT carries the complete set of settings",
			},
		},
		{
			name:   "an id the node does not declare",
			values: map[string]any{"input_file": "/media/clip.mp4", "width": 1280.0, "loop": true, "height": 720.0},
			want:   map[string]string{"height": "not a setting of this node"},
		},
		{
			name:   "every refused value is named",
			values: map[string]any{"input_file": 7.0, "width": 100.0, "loop": "yes", "label": false},
			want: map[string]string{
				"input_file": "must be a string",
				"width":      "must be between 320 and 3840",
				"loop":       "must be true or false",
				"label":      "must be a string",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := desc.validate(test.values); !reflect.DeepEqual(got, test.want) {
				t.Errorf("validate = %v, want %v", got, test.want)
			}
		})
	}
}

func TestLoadDescription(t *testing.T) {
	write := func(t *testing.T, content string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	t.Run("reads the endpoint and the settings", func(t *testing.T) {
		desc, err := loadDescription(write(t, `{
			"ref": "acme/tone",
			"name": "tone",
			"settingsEndpoint": {"port": 9090, "path": "/config"},
			"nmosEndpoint": {"port": 3212},
			"config": [
				{"id": "tone_hz", "type": "integer", "default": 1000, "range": [20, 20000]},
				{"id": "pattern", "type": "enum", "values": ["smpte", "snow"], "required": true}
			]
		}`))
		if err != nil {
			t.Fatal(err)
		}
		if desc.Ref != "acme/tone" || desc.Name != "tone" || desc.Endpoint != (endpoint{Port: 9090, Path: "/config"}) {
			t.Errorf("read ref %q, name %q and endpoint %+v", desc.Ref, desc.Name, desc.Endpoint)
		}
		if desc.NMOS == nil || desc.NMOS.Port != 3212 {
			t.Errorf("read NMOS endpoint %+v, want port 3212", desc.NMOS)
		}
		if len(desc.Config) != 2 || !desc.Config[0].hasDefault() || desc.Config[1].hasDefault() || !desc.Config[1].Required {
			t.Errorf("read settings %+v", desc.Config)
		}
	})

	t.Run("the path defaults to /settings", func(t *testing.T) {
		desc, err := loadDescription(write(t, `{"ref": "acme/tone", "name": "tone", "settingsEndpoint": {"port": 8080}, "config": []}`))
		if err != nil {
			t.Fatal(err)
		}
		if desc.Endpoint.Path != "/settings" {
			t.Errorf("path = %q, want /settings", desc.Endpoint.Path)
		}
	})

	refused := map[string]string{
		"no ref":          `{"name": "tone", "settingsEndpoint": {"port": 8080}}`,
		"no name":         `{"ref": "acme/tone", "settingsEndpoint": {"port": 8080}}`,
		"colon in name":   `{"ref": "acme/tone", "name": "tone:a", "settingsEndpoint": {"port": 8080}}`,
		"no port":         `{"ref": "acme/tone", "name": "tone", "settingsEndpoint": {}}`,
		"relative path":   `{"ref": "acme/tone", "name": "tone", "settingsEndpoint": {"port": 8080, "path": "settings"}}`,
		"no NMOS port":    `{"ref": "acme/tone", "name": "tone", "settingsEndpoint": {"port": 8080}, "nmosEndpoint": {}}`,
		"shared port":     `{"ref": "acme/tone", "name": "tone", "settingsEndpoint": {"port": 8080}, "nmosEndpoint": {"port": 8080}}`,
		"unknown type":    `{"ref": "acme/tone", "name": "tone", "settingsEndpoint": {"port": 8080}, "config": [{"id": "a", "type": "colour"}]}`,
		"repeated id":     `{"ref": "acme/tone", "name": "tone", "settingsEndpoint": {"port": 8080}, "config": [{"id": "a", "type": "string"}, {"id": "a", "type": "string"}]}`,
		"one-sided range": `{"ref": "acme/tone", "name": "tone", "settingsEndpoint": {"port": 8080}, "config": [{"id": "a", "type": "integer", "range": [1]}]}`,
		"not JSON":        `ref: acme/tone`,
	}
	for name, content := range refused {
		t.Run(name, func(t *testing.T) {
			if _, err := loadDescription(write(t, content)); err == nil {
				t.Error("loadDescription accepted it")
			}
		})
	}
}

// Every image's description names a mapping, and the mapping takes the
// manifest's own defaults.
func TestEveryImageMapsItsManifestDefaults(t *testing.T) {
	descriptions, err := filepath.Glob("../*/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(descriptions) != len(images) {
		t.Fatalf("found %d descriptions %v for %d mappings", len(descriptions), descriptions, len(images))
	}

	env := func(name string) string {
		return map[string]string{"MXL_DOMAIN": "/mxl-domain"}[name]
	}

	for _, path := range descriptions {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			desc, err := loadDescription(path)
			if err != nil {
				t.Fatal(err)
			}
			img, known := images[desc.Ref]
			if !known {
				t.Fatalf("no mapping for %s", desc.Ref)
			}
			if !strings.HasSuffix(desc.Ref, "/"+filepath.Base(filepath.Dir(path))) || !strings.HasSuffix(desc.Ref, "/"+desc.Name) {
				t.Errorf("%s describes %s, named %s", path, desc.Ref, desc.Name)
			}
			if desc.NMOS == nil {
				t.Fatalf("%s gives no NMOS endpoint", path)
			}

			values := map[string]any{}
			for _, s := range desc.Config {
				switch {
				case s.hasDefault():
					var value any
					if err := json.Unmarshal(s.Default, &value); err != nil {
						t.Fatal(err)
					}
					values[s.ID] = value
				case s.Type == "string":
					values[s.ID] = "/media/" + s.ID + ".mp4"
				default:
					t.Fatalf("setting %s has no default: give this test a value for it", s.ID)
				}
			}
			if refused := desc.validate(values); len(refused) > 0 {
				t.Errorf("the description refuses its own defaults: %v", refused)
			}
			n := node{name: desc.Name, seed: "seed", nmos: desc.NMOS.Port, env: env, stat: paths(t, "/recordings"), dir: t.TempDir()}
			next, refused, err := img.build(values, n)
			if err != nil || len(refused) > 0 {
				t.Fatalf("the mapping refuses the defaults: %v %v", refused, err)
			}
			if len(next.Args) == 0 {
				t.Error("the mapping names no tool")
			}
		})
	}
}
