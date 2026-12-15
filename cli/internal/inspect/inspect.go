// Package inspect renders a human-readable summary of an airchain
// document. It renders node manifests and airchain files: a sub-chain
// document is refused with an error that names its kind.
package inspect

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/AirChainLive/airchain/cli/internal/manifest"
)

// The two kinds inspect renders: a node manifest and an airchain file.
const (
	kindNode     = "Node"
	kindAirchain = "Airchain"
)

// File loads the document at path and writes a formatted summary to w:
// of a node manifest, or of an airchain file. A document of another
// kind (a sub-chain) is an error and nothing is written. A document
// that declares no kind is read as a node manifest.
func File(path string, w io.Writer) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var top struct {
		Kind string `yaml:"kind"`
	}
	if err := yaml.Unmarshal(raw, &top); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}
	switch top.Kind {
	case kindAirchain:
		var a airchainFile
		if err := yaml.Unmarshal(raw, &a); err != nil {
			return fmt.Errorf("parse airchain file: %w", err)
		}
		writeAirchain(w, &a, path)
	case kindNode, "":
		var m manifest.Manifest
		if err := yaml.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("parse manifest: %w", err)
		}
		Write(w, &m, path)
	default:
		return fmt.Errorf("inspect renders node manifests (kind: %s) and airchain files (kind: %s), and %s is kind %s; run `airchain validate` to check a document of that kind", kindNode, kindAirchain, path, top.Kind)
	}
	return nil
}

// Write renders the summary for an already-parsed manifest. source is
// the originating path or ref, shown in the header.
func Write(w io.Writer, m *manifest.Manifest, source string) {
	display := uiDisplayName(m, m.Metadata.Name)
	role := orDash(m.Spec.Role)
	ref := m.Metadata.Ref
	if ref == "" && m.Metadata.Publisher != "" && m.Metadata.Name != "" {
		ref = m.Metadata.Publisher + "/" + m.Metadata.Name
	}

	fmt.Fprintf(w, "%s\n", display)
	if ref != "" {
		fmt.Fprintf(w, "  ref:        %s@%s\n", ref, orDash(m.Metadata.Version))
	} else {
		fmt.Fprintf(w, "  name:       %s@%s\n", orDash(m.Metadata.Name), orDash(m.Metadata.Version))
	}
	fmt.Fprintf(w, "  source:     %s\n", source)
	fmt.Fprintf(w, "  role:       %s\n", role)
	fmt.Fprintf(w, "  publisher:  %s\n", orDash(m.Metadata.Publisher))
	fmt.Fprintf(w, "  apiVersion: %s\n", orDash(m.APIVersion))
	if m.Metadata.ManifestVersion != "" {
		fmt.Fprintf(w, "  manifest:   v%s\n", m.Metadata.ManifestVersion)
	}
	if m.Spec.Provisioning.Type != "" {
		img := m.Spec.Provisioning.Image
		if img == "" {
			img = "(image unset)"
		}
		fmt.Fprintf(w, "  provision:  %s — %s\n", m.Spec.Provisioning.Type, img)
	}
	writeSidecars(w, m.Spec.Provisioning.Sidecars)
	writeRequires(w, m.Spec.Requires)
	writeRuntimePackages(w, m.Spec.RuntimePackages)
	writeExternalServices(w, m.Spec.ExternalServices)
	if src := m.Metadata.SourceLicense(); src != "" {
		fmt.Fprintf(w, "  license:    %s (source)\n", src)
	}
	writeEntitlement(w, m.Spec.License)

	// metadata.license (structured) and metadata.image (canonical ref).
	// The License line is rendered for absent / unspecified too so
	// operators see the registry's licensing-posture interpretation up
	// front, alongside the spec.license entitlement.
	writeMetadataLicense(w, m.Metadata.StructuredLicense())
	writeMetadataImage(w, m.Metadata.Image)

	// metadata.deprecated. Rendered ahead of the description
	// because it changes what the reader should do with everything below
	// it — an operator who reads the ports and config first and the
	// deprecation last has already written the node into a graph.
	writeMetadataDeprecated(w, m.Metadata.Deprecated)

	if desc := firstNonEmpty(uiShortDesc(m), m.Metadata.Description); desc != "" {
		fmt.Fprintf(w, "\n%s\n", wrap(strings.TrimSpace(desc), 76))
	}

	// Inputs / Outputs.
	fmt.Fprintln(w)
	writePorts(w, "Inputs", m.Spec.Inputs)
	writePorts(w, "Outputs", m.Spec.Outputs)

	// Config params.
	fmt.Fprintf(w, "Config params: %d\n", len(m.Spec.Config))
	if len(m.Spec.Config) > 0 {
		shown := m.Spec.Config
		if len(shown) > 8 {
			shown = shown[:8]
		}
		for _, c := range shown {
			label := firstNonEmpty(c.DisplayName, c.ID)
			fmt.Fprintf(w, "  - %s (%s) [%s]\n", label, c.ID, orDash(c.Type))
		}
		if len(m.Spec.Config) > len(shown) {
			fmt.Fprintf(w, "  … %d more\n", len(m.Spec.Config)-len(shown))
		}
	}

	// Actions.
	if len(m.Spec.Actions) > 0 {
		fmt.Fprintf(w, "\nActions: %d\n", len(m.Spec.Actions))
		shown := m.Spec.Actions
		if len(shown) > 8 {
			shown = shown[:8]
		}
		for _, a := range shown {
			label := firstNonEmpty(a.DisplayName, a.ID)
			fmt.Fprintf(w, "  - %s (%s)\n", label, a.ID)
		}
		if len(m.Spec.Actions) > len(shown) {
			fmt.Fprintf(w, "  … %d more\n", len(m.Spec.Actions)-len(shown))
		}
	}

	// Integrations.
	if len(m.Spec.Integrations) > 0 {
		fmt.Fprintf(w, "\nIntegrations: %s\n", summarizeIntegrations(m.Spec.Integrations))
	}

	// Health metrics count.
	if m.Spec.Health != nil {
		fmt.Fprintf(w, "\nHealth: %d probe(s), %d metric(s), %d event(s)\n",
			len(m.Spec.Health.Probes),
			len(m.Spec.Health.Metrics),
			len(m.Spec.Health.Events))
	}

	// Tags.
	if len(m.Metadata.Tags) > 0 {
		fmt.Fprintf(w, "\nTags: %s\n", strings.Join(m.Metadata.Tags, ", "))
	}
}

// writeEntitlement renders spec.license.entitlement: the model (none /
// byol / dsl), with onMissingLicense when declared. Skips silently when
// absent.
func writeEntitlement(w io.Writer, lic *manifest.License) {
	if lic == nil || lic.Entitlement == nil || lic.Entitlement.Model == "" {
		return
	}
	line := lic.Entitlement.Model
	if lic.Entitlement.OnMissingLicense != "" {
		line += " (onMissingLicense: " + lic.Entitlement.OnMissingLicense + ")"
	}
	fmt.Fprintf(w, "  entitlement: %s\n", line)
}

// writeRequires renders the spec.requires[] feature list on one
// line. Skips silently when absent.
func writeRequires(w io.Writer, requires []string) {
	if len(requires) == 0 {
		return
	}
	fmt.Fprintf(w, "  requires:   %s\n", strings.Join(requires, ", "))
}

// writeRuntimePackages renders the spec.runtimePackages[] list,
// one package per line: id, kind, ref, mount path and whether the node
// runs (degraded) without it. Skips silently when absent.
func writeRuntimePackages(w io.Writer, pkgs []manifest.RuntimePackage) {
	if len(pkgs) == 0 {
		return
	}
	fmt.Fprintln(w, "  runtimePackages:")
	for _, p := range pkgs {
		line := fmt.Sprintf("    - %s (%s) %s", orDash(p.ID), orDash(p.Kind), orDash(p.Ref))
		if p.MountPath != "" {
			line += " at " + p.MountPath
		}
		if p.Optional {
			line += " (optional)"
		}
		fmt.Fprintln(w, line)
	}
}

// writeSidecars renders spec.provisioning.sidecars[], one container
// per line: id, image and purpose. Skips silently when absent.
func writeSidecars(w io.Writer, sidecars []manifest.Sidecar) {
	if len(sidecars) == 0 {
		return
	}
	fmt.Fprintln(w, "  sidecars:")
	for _, c := range sidecars {
		line := fmt.Sprintf("    - %s %s", orDash(c.ID), orDash(c.Image))
		if c.Purpose != "" {
			line += " — " + c.Purpose
		}
		fmt.Fprintln(w, line)
	}
}

// writeExternalServices renders spec.externalServices[], one service
// per entry: kind, name and provider when given, the endpoint, and what
// is sent. A registry and the CLI surface every external service so an
// operator sees before deploying what leaves the node. Skips silently
// when absent.
func writeExternalServices(w io.Writer, svcs []manifest.ExternalService) {
	if len(svcs) == 0 {
		return
	}
	fmt.Fprintln(w, "  externalServices:")
	for _, s := range svcs {
		line := fmt.Sprintf("    - %s", orDash(s.Kind))
		if s.Name != "" {
			line += " " + s.Name
		}
		if s.Provider != "" {
			line += " (" + s.Provider + ")"
		}
		fmt.Fprintln(w, line)
		if s.Endpoint != "" {
			fmt.Fprintf(w, "      endpoint: %s\n", strings.Join(strings.Fields(s.Endpoint), " "))
		}
		if s.Purpose != "" {
			fmt.Fprintf(w, "      purpose:  %s\n", strings.Join(strings.Fields(s.Purpose), " "))
		}
		if s.DataSent != "" {
			fmt.Fprintf(w, "      sends:    %s\n", strings.Join(strings.Fields(s.DataSent), " "))
		}
		if s.TermsURL != "" {
			fmt.Fprintf(w, "      terms:    %s\n", s.TermsURL)
		}
	}
}

// writeMetadataLicense renders the metadata.license object. When
// the manifest does not declare metadata.license at all, ml is nil and
// we render "License: Unspecified" so operators see the registry's
// default treatment up front.
func writeMetadataLicense(w io.Writer, ml *manifest.MetadataLicense) {
	kind := "unspecified"
	var summary, terms, contact string
	if ml != nil {
		if ml.Kind != "" {
			kind = ml.Kind
		}
		summary = ml.Summary
		terms = ml.TermsURL
		contact = ml.Contact
	}

	// First line: "  License: <Title-cased kind>[ — <summary>]".
	// The terms / contact extras go on continuation lines aligned under
	// the license value (2 leading spaces + "License: " = 11 chars
	// pre-value, so 11 spaces indent the continuation).
	first := titleCase(kind)
	if summary != "" {
		first += " — " + summary
	}
	// Inline-tag terms after the first line when there is no summary,
	// matching the brief's worked example.
	if summary == "" && terms != "" {
		first += " — terms " + terms
	}
	fmt.Fprintf(w, "  License: %s\n", first)

	// Continuation lines for terms (when we put summary inline) and
	// contact (always on its own line when present). The continuation
	// indent is 11 spaces — 2 leading + 9 for "License: ".
	const cont = "           "
	if summary != "" && terms != "" {
		fmt.Fprintf(w, "%sterms %s\n", cont, terms)
	}
	if contact != "" {
		fmt.Fprintf(w, "%scontact %s\n", cont, contact)
	}
}

// writeMetadataImage renders the metadata.image canonical ref.
// Skips silently when the block is absent — the registry computes a
// default in that case (publisher/name:version) and there is nothing
// to surface.
func writeMetadataImage(w io.Writer, img *manifest.MetadataImage) {
	if img == nil || img.Ref == "" {
		return
	}
	fmt.Fprintf(w, "  Image:   %s\n", img.Ref)
}

// writeMetadataDeprecated renders the metadata.deprecated block.
// Skips silently when absent, which is the common case.
//
// The replacement is printed before the reason: an operator who reaches
// for a deprecated node needs the thing to type next, and the rationale
// second.
func writeMetadataDeprecated(w io.Writer, dep *manifest.MetadataDeprecated) {
	if dep == nil {
		return
	}

	header := "DEPRECATED"
	if dep.Since != "" {
		header += " since " + dep.Since
	}
	fmt.Fprintf(w, "\n%s\n", header)

	if dep.Replacement != "" {
		fmt.Fprintf(w, "  Use instead: %s\n", dep.Replacement)
	}
	if reason := strings.TrimSpace(dep.Reason); reason != "" {
		for _, line := range strings.Split(wrap(reason, 74), "\n") {
			fmt.Fprintf(w, "  %s\n", line)
		}
	}
}

// titleCase upper-cases the first letter of s. ASCII-only — kind values
// are restricted to free / commercial / unspecified.
func titleCase(s string) string {
	if s == "" {
		return s
	}
	if c := s[0]; c >= 'a' && c <= 'z' {
		return string(c-32) + s[1:]
	}
	return s
}

func writePorts(w io.Writer, label string, ports []manifest.Port) {
	fmt.Fprintf(w, "%s: %d\n", label, len(ports))
	for _, p := range ports {
		req := ""
		if p.Required {
			req = " (required)"
		}
		display := firstNonEmpty(p.DisplayName, p.ID)
		media := orDash(p.Media.Type)
		if p.Media.RequiresSdkExtension != "" {
			// The port cannot be read or written by the stock
			// MXL SDK; the operator needs to know before connecting it.
			media += " [requires sdk extension " + p.Media.RequiresSdkExtension + "]"
		}
		fmt.Fprintf(w, "  - %s (%s) — %s%s\n", display, p.ID, media, req)
	}
}

func summarizeIntegrations(in map[string]any) string {
	keys := make([]string, 0, len(in))
	for k := range in {
		// Skip x-* keys — they're vendor extensions, not the
		// integration list users care about.
		if strings.HasPrefix(k, "x-") {
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return "(none)"
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}

func uiDisplayName(m *manifest.Manifest, fallback string) string {
	if m.Spec.UI != nil && m.Spec.UI.DisplayName != "" {
		return m.Spec.UI.DisplayName
	}
	return fallback
}

func uiShortDesc(m *manifest.Manifest) string {
	if m.Spec.UI == nil {
		return ""
	}
	return m.Spec.UI.ShortDescription
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// wrap soft-wraps text at width by inserting newlines on word
// boundaries. It preserves existing paragraph breaks (blank lines).
func wrap(s string, width int) string {
	if width <= 0 {
		return s
	}
	var out strings.Builder
	for i, para := range strings.Split(s, "\n\n") {
		if i > 0 {
			out.WriteString("\n\n")
		}
		out.WriteString(wrapParagraph(strings.Join(strings.Fields(para), " "), width))
	}
	return out.String()
}

func wrapParagraph(s string, width int) string {
	if len(s) <= width {
		return s
	}
	var out strings.Builder
	line := 0
	for i, w := range strings.Fields(s) {
		if i > 0 {
			if line+1+len(w) > width {
				out.WriteByte('\n')
				line = 0
			} else {
				out.WriteByte(' ')
				line++
			}
		}
		out.WriteString(w)
		line += len(w)
	}
	return out.String()
}
