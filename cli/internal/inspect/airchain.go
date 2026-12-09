package inspect

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/AirChainLive/airchain/cli/internal/manifest"
)

// airchainFile is a permissive view of an airchain file (kind:
// Airchain): the fields the summary prints.
type airchainFile struct {
	APIVersion string           `yaml:"apiVersion"`
	Kind       string           `yaml:"kind"`
	Metadata   airchainMetadata `yaml:"metadata"`
	Spec       airchainSpec     `yaml:"spec"`
}

// airchainMetadata is the metadata of an airchain file. The fields a
// published airchain shares with a node manifest have the same shapes,
// so the manifest package's type reads them. The summary prints the
// identity, homepage, deprecation, description and tags among them.
type airchainMetadata struct {
	manifest.Metadata `yaml:",inline"`
	Author            string `yaml:"author"`
}

type airchainSpec struct {
	Parameters  []airchainParameter `yaml:"parameters"`
	Nodes       []airchainElement   `yaml:"nodes"`
	Subchains   []airchainElement   `yaml:"subchains"`
	Definitions struct {
		Subchains map[string]any `yaml:"subchains"`
	} `yaml:"definitions"`
	Connections []airchainConnection `yaml:"connections"`
	Secrets     []airchainSecret     `yaml:"secrets"`
}

// airchainElement is a node instance or a sub-chain instance: both have
// an id, a ref, an optional display name and optional open inputs.
type airchainElement struct {
	ID          string   `yaml:"id"`
	Ref         string   `yaml:"ref"`
	DisplayName string   `yaml:"displayName"`
	OpenInputs  []string `yaml:"openInputs"`
}

type airchainParameter struct {
	ID      string `yaml:"id"`
	Type    string `yaml:"type"`
	Default any    `yaml:"default"`
}

type airchainConnection struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

// airchainSecret is a secret the file names: its name, what uses it and
// what it is for. The file holds no value and nothing about where one
// is kept.
type airchainSecret struct {
	ID          string   `yaml:"id"`
	UsedBy      []string `yaml:"usedBy"`
	Description string   `yaml:"description"`
}

// writeAirchain renders the summary of an airchain file: its identity,
// then the graph it declares. source is the originating path or ref,
// shown in the header.
func writeAirchain(w io.Writer, a *airchainFile, source string) {
	md := a.Metadata

	fmt.Fprintf(w, "%s\n", orDash(md.Name))
	versioned := orDash(md.Name)
	if md.Version != "" {
		versioned += "@" + md.Version
	}
	if md.Publisher != "" && md.Name != "" {
		fmt.Fprintf(w, "  ref:        %s/%s\n", md.Publisher, versioned)
	} else {
		fmt.Fprintf(w, "  name:       %s\n", versioned)
	}
	fmt.Fprintf(w, "  source:     %s\n", source)
	fmt.Fprintf(w, "  kind:       %s\n", kindAirchain)
	fmt.Fprintf(w, "  publisher:  %s\n", orDash(md.Publisher))
	if md.Author != "" {
		fmt.Fprintf(w, "  author:     %s\n", md.Author)
	}
	fmt.Fprintf(w, "  apiVersion: %s\n", orDash(a.APIVersion))
	if md.ManifestVersion != "" {
		fmt.Fprintf(w, "  manifest:   v%s\n", md.ManifestVersion)
	}
	if md.Homepage != "" {
		fmt.Fprintf(w, "  homepage:   %s\n", md.Homepage)
	}

	// An airchain has no licence line: a licence belongs to a media
	// function, and each node the file names carries its own in its
	// manifest.
	writeMetadataDeprecated(w, md.Deprecated)

	if desc := strings.TrimSpace(md.Description); desc != "" {
		fmt.Fprintf(w, "\n%s\n", wrap(desc, 76))
	}

	fmt.Fprintln(w)
	writeElements(w, "Nodes", a.Spec.Nodes)
	writeElements(w, "Sub-chain instances", a.Spec.Subchains)
	if defs := a.Spec.Definitions.Subchains; len(defs) > 0 {
		names := make([]string, 0, len(defs))
		for name := range defs {
			names = append(names, name)
		}
		sort.Strings(names)
		fmt.Fprintf(w, "Local definitions: %d\n", len(names))
		for _, name := range names {
			fmt.Fprintf(w, "  - %s\n", name)
		}
	}

	fmt.Fprintf(w, "Connections: %d\n", len(a.Spec.Connections))
	for _, c := range a.Spec.Connections {
		fmt.Fprintf(w, "  - %s → %s\n", orDash(c.From), orDash(c.To))
	}

	var open []string
	for _, list := range [][]airchainElement{a.Spec.Nodes, a.Spec.Subchains} {
		for _, e := range list {
			for _, input := range e.OpenInputs {
				open = append(open, e.ID+"."+input)
			}
		}
	}
	fmt.Fprintf(w, "Open inputs: %d\n", len(open))
	for _, o := range open {
		fmt.Fprintf(w, "  - %s\n", o)
	}

	fmt.Fprintf(w, "Parameters: %d\n", len(a.Spec.Parameters))
	for _, p := range a.Spec.Parameters {
		line := fmt.Sprintf("  - %s [%s]", orDash(p.ID), orDash(p.Type))
		if p.Default != nil {
			line += fmt.Sprintf(" default %v", p.Default)
		}
		fmt.Fprintln(w, line)
	}

	fmt.Fprintf(w, "Secrets: %d\n", len(a.Spec.Secrets))
	for _, s := range a.Spec.Secrets {
		line := "  - " + orDash(s.ID)
		if len(s.UsedBy) > 0 {
			line += " (used by " + strings.Join(s.UsedBy, ", ") + ")"
		}
		fmt.Fprintln(w, line)
		// The description says what to supply for the secret. It is
		// printed as one paragraph under the name.
		if desc := strings.Join(strings.Fields(s.Description), " "); desc != "" {
			for _, l := range strings.Split(wrapParagraph(desc, 72), "\n") {
				fmt.Fprintf(w, "    %s\n", l)
			}
		}
	}

	if len(md.Tags) > 0 {
		fmt.Fprintf(w, "\nTags: %s\n", strings.Join(md.Tags, ", "))
	}
}

// writeElements lists node instances or sub-chain instances, one per
// line: the display name when the file gives one, the id, and the ref.
func writeElements(w io.Writer, label string, elements []airchainElement) {
	fmt.Fprintf(w, "%s: %d\n", label, len(elements))
	for _, e := range elements {
		name := orDash(e.ID)
		if e.DisplayName != "" {
			name = fmt.Sprintf("%s (%s)", e.DisplayName, orDash(e.ID))
		}
		fmt.Fprintf(w, "  - %s — %s\n", name, orDash(e.Ref))
	}
}
