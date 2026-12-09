// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"
)

// description is what the wrapper knows about a node: its name, where the
// settings endpoint and the NMOS APIs are served, and what each setting
// accepts. The file is generated from the node's manifest (metadata.ref,
// metadata.name, spec.settingsEndpoint, spec.integrations.nmos.endpoint and
// spec.config) by the generator in gen/.
type description struct {
	Ref      string        `json:"ref"`
	Name     string        `json:"name"`
	Endpoint endpoint      `json:"settingsEndpoint"`
	NMOS     *nmosEndpoint `json:"nmosEndpoint,omitempty"`
	Config   []setting     `json:"config"`
}

type endpoint struct {
	Port int    `json:"port"`
	Path string `json:"path"`
}

// nmosEndpoint is the port the node serves its NMOS APIs on.
type nmosEndpoint struct {
	Port int `json:"port"`
}

// setting is one spec.config[] entry, reduced to the fields a value is
// checked against.
type setting struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Required bool            `json:"required"`
	Default  json.RawMessage `json:"default"`
	Values   []any           `json:"values"`
	Range    []float64       `json:"range"`
}

// The setting types of node-manifest.md section 8.2.
var settingTypes = map[string]bool{
	"string": true, "number": true, "integer": true, "boolean": true, "enum": true,
	"object": true, "array": true, "secret-ref": true, "node-ref": true,
}

func loadDescription(path string) (*description, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d description
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if d.Endpoint.Path == "" {
		d.Endpoint.Path = "/settings"
	}
	switch {
	case d.Ref == "":
		return nil, fmt.Errorf("%s: ref is missing", path)
	case d.Name == "" || strings.Contains(d.Name, ":"):
		// The name is the group name of the node's group hints, which
		// holds no colon.
		return nil, fmt.Errorf("%s: name must be set and hold no colon", path)
	case d.Endpoint.Port < 1 || d.Endpoint.Port > 65535:
		return nil, fmt.Errorf("%s: settingsEndpoint.port must be between 1 and 65535", path)
	case !strings.HasPrefix(d.Endpoint.Path, "/"):
		return nil, fmt.Errorf("%s: settingsEndpoint.path must begin with /", path)
	case d.NMOS != nil && (d.NMOS.Port < 1 || d.NMOS.Port > 65535):
		return nil, fmt.Errorf("%s: nmosEndpoint.port must be between 1 and 65535", path)
	case d.NMOS != nil && d.NMOS.Port == d.Endpoint.Port:
		// The NMOS APIs are served by another process than the settings
		// endpoint, so the two cannot share a port.
		return nil, fmt.Errorf("%s: nmosEndpoint.port must differ from settingsEndpoint.port", path)
	}
	seen := map[string]bool{}
	for _, s := range d.Config {
		switch {
		case s.ID == "":
			return nil, fmt.Errorf("%s: a config entry has no id", path)
		case seen[s.ID]:
			return nil, fmt.Errorf("%s: setting %s is declared twice", path, s.ID)
		case !settingTypes[s.Type]:
			return nil, fmt.Errorf("%s: setting %s has unknown type %q", path, s.ID, s.Type)
		case s.Range != nil && len(s.Range) != 2:
			return nil, fmt.Errorf("%s: setting %s: range must hold two numbers", path, s.ID)
		}
		seen[s.ID] = true
	}
	return &d, nil
}

// validate checks a set of values against the description. It returns the
// reason for every value it refuses, keyed by setting id, and an empty map
// when the set is complete and every value fits its setting.
func (d *description) validate(values map[string]any) map[string]string {
	refused := map[string]string{}
	declared := map[string]bool{}
	for _, s := range d.Config {
		declared[s.ID] = true
		value, present := values[s.ID]
		switch {
		case present:
			if reason := s.check(value); reason != "" {
				refused[s.ID] = reason
			}
		case s.Required:
			refused[s.ID] = "required"
		case s.hasDefault():
			refused[s.ID] = "missing: a PUT carries the complete set of settings"
		}
	}
	for id := range values {
		if !declared[id] {
			refused[id] = "not a setting of this node"
		}
	}
	return refused
}

func (s setting) hasDefault() bool {
	return len(s.Default) > 0 && string(s.Default) != "null"
}

// check returns why the setting refuses the value, or "" when it accepts it.
func (s setting) check(value any) string {
	switch s.Type {
	case "string", "node-ref":
		if _, ok := value.(string); !ok {
			return "must be a string"
		}
	case "secret-ref":
		// The value is the path of the file that holds the secret, never
		// the secret itself (node-manifest.md section 8.2, rule 5).
		if path, ok := value.(string); !ok || !strings.HasPrefix(path, "/") {
			return "must be the absolute path of the file that holds the secret"
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return "must be true or false"
		}
	case "number":
		number, ok := value.(float64)
		if !ok {
			return "must be a number"
		}
		return s.checkRange(number)
	case "integer":
		number, ok := value.(float64)
		if !ok || number != math.Trunc(number) {
			return "must be an integer"
		}
		return s.checkRange(number)
	case "enum":
		for _, allowed := range s.Values {
			if reflect.DeepEqual(value, allowed) {
				return ""
			}
		}
		return "must be one of " + list(s.Values)
	case "object":
		if _, ok := value.(map[string]any); !ok {
			return "must be an object"
		}
	case "array":
		if _, ok := value.([]any); !ok {
			return "must be an array"
		}
	}
	return ""
}

func (s setting) checkRange(number float64) string {
	if len(s.Range) == 2 && (number < s.Range[0] || number > s.Range[1]) {
		return fmt.Sprintf("must be between %s and %s", plain(s.Range[0]), plain(s.Range[1]))
	}
	return ""
}

// plain writes a number the way a manifest does: 20000, not 20000.000000.
func plain(number float64) string {
	return strconv.FormatFloat(number, 'f', -1, 64)
}

func list(values []any) string {
	parts := make([]string, len(values))
	for i, value := range values {
		if number, ok := value.(float64); ok {
			parts[i] = plain(number)
		} else {
			parts[i] = fmt.Sprint(value)
		}
	}
	return strings.Join(parts, ", ")
}
