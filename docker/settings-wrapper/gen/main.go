// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

// Command gen writes the settings description of each reference image from
// the image's manifest in the catalog.
//
// The settings wrapper reads docker/<name>/settings.json to know where to
// serve the settings endpoint, which port the NMOS APIs take, the group name
// of the node's group hints and what each setting accepts. That file is the
// manifest's metadata.ref, metadata.name, spec.settingsEndpoint,
// spec.integrations.nmos.endpoint and spec.config, with each config entry
// reduced to the fields a value is checked against.
//
//	go run .          writes the four files
//	go run . -check   changes nothing, and fails when a file differs from
//	                  its manifest
//
// The test in this module runs the same check.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// The generator runs in its own directory, docker/settings-wrapper/gen.
const (
	catalog = "../../../catalog/example" // the manifests
	images  = "../.."                    // one directory for each image
)

func main() {
	check := flag.Bool("check", false, "write nothing; fail when a description differs from its manifest")
	flag.Parse()

	stale, err := generate(!*check)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *check && len(stale) > 0 {
		for _, path := range stale {
			fmt.Fprintf(os.Stderr, "%s differs from its manifest; run `go run .` in docker/settings-wrapper/gen\n", path)
		}
		os.Exit(1)
	}
}

// generate builds the description for every manifest in the catalog. It
// returns the descriptions that differ from what their manifest gives, and
// writes those when write is set.
func generate(write bool) ([]string, error) {
	manifests, err := filepath.Glob(filepath.Join(catalog, "*.manifest.airchain.yaml"))
	if err != nil {
		return nil, err
	}
	if len(manifests) == 0 {
		return nil, fmt.Errorf("%s: no manifest found", catalog)
	}

	var stale []string
	for _, manifest := range manifests {
		name, want, err := describe(manifest)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(images, name, "settings.json")
		have, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if bytes.Equal(have, want) {
			continue
		}
		stale = append(stale, path)
		if write {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				return nil, err
			}
		}
	}
	return stale, nil
}

type description struct {
	Source   string        `json:"source"`
	Ref      string        `json:"ref"`
	Name     string        `json:"name"`
	Endpoint endpoint      `json:"settingsEndpoint"`
	NMOS     *nmosEndpoint `json:"nmosEndpoint,omitempty"`
	Config   []setting     `json:"config"`
}

type endpoint struct {
	Port int    `json:"port" yaml:"port"`
	Path string `json:"path" yaml:"path"`
}

type nmosEndpoint struct {
	Port int `json:"port" yaml:"port"`
}

type setting struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	Default  *any   `json:"default,omitempty"`
	Values   []any  `json:"values,omitempty"`
	Range    []any  `json:"range,omitempty"`
}

// describe returns the name of the node a manifest declares and the
// description of its settings.
func describe(manifest string) (string, []byte, error) {
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return "", nil, err
	}
	var doc struct {
		Metadata struct {
			Name string `yaml:"name"`
			Ref  string `yaml:"ref"`
		} `yaml:"metadata"`
		Spec struct {
			Endpoint     *endpoint        `yaml:"settingsEndpoint"`
			Config       []map[string]any `yaml:"config"`
			Integrations struct {
				NMOS struct {
					Endpoint *nmosEndpoint `yaml:"endpoint"`
				} `yaml:"nmos"`
			} `yaml:"integrations"`
		} `yaml:"spec"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return "", nil, fmt.Errorf("%s: %w", manifest, err)
	}
	if doc.Spec.Endpoint == nil {
		return "", nil, fmt.Errorf("%s: no spec.settingsEndpoint", manifest)
	}

	out := description{
		Source:   filepath.ToSlash(filepath.Join("catalog", "example", filepath.Base(manifest))),
		Ref:      doc.Metadata.Ref,
		Name:     doc.Metadata.Name,
		Endpoint: *doc.Spec.Endpoint,
		NMOS:     doc.Spec.Integrations.NMOS.Endpoint,
	}
	if out.Endpoint.Path == "" {
		out.Endpoint.Path = "/settings"
	}
	for _, entry := range doc.Spec.Config {
		s := setting{}
		s.ID, _ = entry["id"].(string)
		s.Type, _ = entry["type"].(string)
		s.Required, _ = entry["required"].(bool)
		if value, present := entry["default"]; present {
			s.Default = &value
		}
		s.Values, _ = entry["values"].([]any)
		s.Range, _ = entry["range"].([]any)
		out.Config = append(out.Config, s)
	}

	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", manifest, err)
	}
	return doc.Metadata.Name, append(encoded, '\n'), nil
}
