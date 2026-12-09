// Package quality implements airchain.live-registry-implementation-specific
// publish-time quality gates: rules that go beyond schema validity and
// catch common low-effort manifests before they hit the registry.
//
// The rules are documented in docs/spec/registry-api.md §10. They
// are explicitly NOT new constraints on the manifest schema — every
// finding here is something a manifest can correct without bumping
// metadata.manifestVersion. Other registry implementations may apply
// different (or no) gates.
//
// The CLI runs Check() in two places:
//   - `airchain validate --quality <file>` — standalone lint
//   - `airchain publish <file>` (and its --dry-run mode) — pre-flight
//     before contacting the registry, so authors get immediate feedback
//     instead of waiting for an HTTP 422.
//
// Errors block (the CLI exits non-zero before publishing); warnings are
// advisory and don't fail unless --strict is passed.
//
// The gates cover the three kinds a registry publishes (registry-api.md,
// "Graph documents: sub-chains and airchains"). A node manifest gets
// every gate except the two on refs. A sub-chain document gets the gates
// on its description, tags, homepage and spec.ui, plus
// subchain_unpinned_ref. An airchain gets the gates on its description,
// tags and homepage, plus airchain_unpinned_ref; it has no spec.ui, so
// the gates that read one do not apply to it. The gates on the licence
// posture, images, health and examples apply to a node manifest only: a
// licence belongs to a media function, and a graph document carries
// none.
package quality

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Severity classifies a finding as a hard-stop error or an advisory
// warning.
type Severity string

const (
	// SeverityError findings block publish (exit code 1).
	SeverityError Severity = "error"
	// SeverityWarning findings are surfaced but don't fail the publish
	// unless the caller passes --strict.
	SeverityWarning Severity = "warning"
)

// Finding describes a single quality-gate result with enough context for
// the CLI / server to format a useful human + machine response.
type Finding struct {
	Code     string   // stable rule id, e.g. "description_too_short"
	Severity Severity // error or warning
	Path     string   // JSON pointer into the manifest, e.g. "/metadata/description"
	Message  string   // one-line human-readable explanation
	// Actual / Required are optional structured detail used by the CLI
	// to render "(42 chars, required ≥ 80)" lines and by the server to
	// echo back enforceable bounds.
	Actual   any
	Required any
}

// Min description length used by description_too_short. Matches the
// threshold documented in registry-api §10.1.
const minDescriptionLen = 80

// Min Levenshtein distance between displayName and name to consider the
// pair non-trivial. Threshold documented in §10.1.
const minDisplayNameEdits = 3

// imageTagSemverPattern matches the tag portion (after ':') we accept
// for a published image ref. Mutable tags like :latest / :main / :edge
// are rejected. Optional pre-release suffix is allowed but the major /
// minor / patch trio is required. See §10.1 image_ref_mutable_tag.
var imageTagSemverPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(-[A-Za-z0-9.-]+)?$`)

// The kinds of the two graph documents: a sub-chain and an airchain.
const (
	kindSubchain = "Subchain"
	kindAirchain = "Airchain"
)

// The noun a finding uses for the document it describes.
const (
	nounNode     = "node"
	nounSubchain = "sub-chain"
	nounAirchain = "airchain"
)

// pinnedSpecifierPattern matches the version specifiers that keep a ref
// inside one patch series: an exact version, a tilde range that names
// at least major.minor (~1.2.0, ~1.2) and a patch wildcard (1.2.x,
// 1.2.*). Every other specifier (a caret range, latest, a wider
// wildcard) lets the ref move to a later minor or major version. See
// subchain_unpinned_ref.
var pinnedSpecifierPattern = regexp.MustCompile(
	`^(?:~?\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?|~\d+\.\d+|\d+\.\d+\.[xX*])$`)

// exactVersionPattern matches the one version specifier that names a
// single version: MAJOR.MINOR.PATCH with an optional pre-release and
// build metadata. See airchain_unpinned_ref.
var exactVersionPattern = regexp.MustCompile(
	`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

// Check runs the quality gates that apply to the document's kind and
// returns a flat list of findings (errors first, then warnings, in rule
// order). `m` is the result of yaml.Unmarshal into `any` (i.e.
// map[string]any trees), which is what validate.File already produces
// in Result.Decoded. A document of kind Subchain gets the sub-chain
// gates and one of kind Airchain the airchain gates; any other document
// is checked as a node manifest.
func Check(m any) []Finding {
	switch kind, _ := getString(m, "kind"); kind {
	case kindSubchain:
		return checkSubchain(m)
	case kindAirchain:
		return checkAirchain(m)
	}
	return checkNode(m)
}

// checkNode runs the gates of a node manifest.
func checkNode(m any) []Finding {
	var out []Finding
	out = append(out, checkDescriptionLength(m)...)
	out = append(out, checkDisplayName(m, nounNode)...)
	out = append(out, checkLicense(m)...)
	out = append(out, checkLicenseContact(m)...)
	out = append(out, checkImageRefTag(m)...)
	out = append(out, checkHealthEndpoints(m)...)
	out = append(out, checkExamples(m)...)
	out = append(out, checkHomepage(m)...)
	out = append(out, checkTags(m, nounNode)...)
	out = append(out, checkLongDescription(m, nounNode)...)
	out = append(out, checkHealthBlock(m)...)
	return out
}

// checkSubchain runs the gates of a sub-chain document. A sub-chain is
// not a container and has no licence posture, health or examples of its
// own, so the licence, image, health and examples gates are not among
// them.
func checkSubchain(m any) []Finding {
	var out []Finding
	out = append(out, checkDescriptionLength(m)...)
	out = append(out, checkDisplayName(m, nounSubchain)...)
	out = append(out, checkHomepage(m)...)
	out = append(out, checkTags(m, nounSubchain)...)
	out = append(out, checkLongDescription(m, nounSubchain)...)
	out = append(out, checkUnpinnedRefs(m)...)
	return out
}

// checkAirchain runs the gates of an airchain. Each reads metadata: an
// airchain has no spec.ui, no licence posture, no image, and no health
// or examples of its own, so the gates on those are not among them.
func checkAirchain(m any) []Finding {
	var out []Finding
	out = append(out, checkDescriptionLength(m)...)
	out = append(out, checkHomepage(m)...)
	out = append(out, checkTags(m, nounAirchain)...)
	out = append(out, checkAirchainRefs(m)...)
	return out
}

// HasErrors reports whether any finding has Severity == SeverityError.
func HasErrors(findings []Finding) bool {
	for _, f := range findings {
		if f.Severity == SeverityError {
			return true
		}
	}
	return false
}

// HasWarnings reports whether any finding has Severity == SeverityWarning.
func HasWarnings(findings []Finding) bool {
	for _, f := range findings {
		if f.Severity == SeverityWarning {
			return true
		}
	}
	return false
}

// ----- Errors --------------------------------------------------------

func checkDescriptionLength(m any) []Finding {
	desc, _ := getString(m, "metadata", "description")
	desc = strings.TrimSpace(desc)
	if len([]rune(desc)) >= minDescriptionLen {
		return nil
	}
	return []Finding{{
		Code:     "description_too_short",
		Severity: SeverityError,
		Path:     "/metadata/description",
		Message: fmt.Sprintf("metadata.description is %d chars (required ≥ %d)",
			len([]rune(desc)), minDescriptionLen),
		Actual:   len([]rune(desc)),
		Required: minDescriptionLen,
	}}
}

func checkDisplayName(m any, noun string) []Finding {
	name, _ := getString(m, "metadata", "name")
	publisher, _ := getString(m, "metadata", "publisher")
	// displayName lives in spec.ui.displayName; metadata is closed.
	dn, _ := getString(m, "spec", "ui", "displayName")
	const dnPath = "/spec/ui/displayName"

	if strings.TrimSpace(dn) == "" {
		msg := "displayName is missing; set spec.ui.displayName to a human-readable name"
		return []Finding{{
			Code:     "displayName_trivial",
			Severity: SeverityError,
			Path:     dnPath,
			Message:  msg,
		}}
	}
	if normalizeName(dn) == normalizeName(name) && name != "" {
		return []Finding{{
			Code:     "displayName_trivial",
			Severity: SeverityError,
			Path:     dnPath,
			Message:  fmt.Sprintf("displayName %q is identical to metadata.name %q (case/format-insensitive); use a human-readable label", dn, name),
		}}
	}
	if publisher != "" && normalizeName(dn) == normalizeName(publisher) {
		return []Finding{{
			Code:     "displayName_trivial",
			Severity: SeverityError,
			Path:     dnPath,
			Message:  fmt.Sprintf("displayName %q is identical to metadata.publisher %q; use a human-readable %s label", dn, publisher, noun),
		}}
	}
	if name != "" {
		dist := levenshtein(normalizeName(dn), normalizeName(name))
		if dist < minDisplayNameEdits {
			return []Finding{{
				Code:     "displayName_trivial",
				Severity: SeverityError,
				Path:     dnPath,
				Message: fmt.Sprintf("displayName %q is too close to metadata.name %q (%d edits, required ≥ %d)",
					dn, name, dist, minDisplayNameEdits),
				Actual:   dist,
				Required: minDisplayNameEdits,
			}}
		}
	}
	return nil
}

func checkLicense(m any) []Finding {
	lic, ok := get(m, "metadata", "license")
	if !ok || lic == nil {
		// An undeclared posture is locked, so an author
		// who leaves this out is publishing a node nobody can pull
		// anonymously; say so rather than just "required".
		msg := "metadata.license is required; declare {kind: free|commercial}. An absent or unspecified posture is locked (treated as commercial) by registries and by airchain pull"
		return []Finding{{
			Code:     "license_not_set",
			Severity: SeverityError,
			Path:     "/metadata/license",
			Message:  msg,
		}}
	}
	switch v := lic.(type) {
	case string:
		// SPDX string form. Counts as set, but warn: only the object
		// form lets a registry gate acquisition.
		msg := fmt.Sprintf("metadata.license is the SPDX-string form (%q); declare the object form {kind: free|commercial} and keep the SPDX identifier in summary so registries can gate acquisition", v)
		return []Finding{{
			Code:     "license_string_form",
			Severity: SeverityWarning,
			Path:     "/metadata/license",
			Message:  msg,
			Actual:   v,
		}}
	case map[string]any:
		kindRaw, ok := v["kind"]
		if !ok {
			return []Finding{{
				Code:     "license_not_set",
				Severity: SeverityError,
				Path:     "/metadata/license/kind",
				Message:  "metadata.license.kind is required — one of {free, commercial, unspecified}",
			}}
		}
		kind, _ := kindRaw.(string)
		switch kind {
		case "free", "commercial", "unspecified":
			return nil
		default:
			return []Finding{{
				Code:     "license_not_set",
				Severity: SeverityError,
				Path:     "/metadata/license/kind",
				Message:  fmt.Sprintf("metadata.license.kind must be one of {free, commercial, unspecified}, got %q", kind),
				Actual:   kind,
			}}
		}
	default:
		return []Finding{{
			Code:     "license_not_set",
			Severity: SeverityError,
			Path:     "/metadata/license",
			Message:  "metadata.license must be an object {kind: ...} or an SPDX string",
		}}
	}
}

func checkLicenseContact(m any) []Finding {
	lic, ok := get(m, "metadata", "license")
	if !ok || lic == nil {
		return nil // license_not_set covers the missing case
	}
	obj, ok := lic.(map[string]any)
	if !ok {
		return nil // string form and type mismatch are handled by checkLicense
	}
	kind, _ := obj["kind"].(string)
	if kind != "commercial" {
		return nil
	}
	contact, _ := obj["contact"].(string)
	if strings.TrimSpace(contact) != "" {
		return nil
	}
	return []Finding{{
		Code:     "commercial_license_no_contact",
		Severity: SeverityError,
		Path:     "/metadata/license/contact",
		Message:  "metadata.license.kind is 'commercial' — metadata.license.contact must be a non-empty email or URL for licensing inquiries",
	}}
}

func checkImageRefTag(m any) []Finding {
	ref, ok := getString(m, "metadata", "image", "ref")
	if !ok || strings.TrimSpace(ref) == "" {
		return nil // metadata.image is optional
	}
	colon := strings.LastIndexByte(ref, ':')
	if colon < 0 {
		return []Finding{{
			Code:     "image_ref_mutable_tag",
			Severity: SeverityError,
			Path:     "/metadata/image/ref",
			Message:  fmt.Sprintf("metadata.image.ref %q has no tag — append :<semver> (e.g. :%s)", ref, "1.0.0"),
			Actual:   ref,
		}}
	}
	tag := ref[colon+1:]
	if imageTagSemverPattern.MatchString(tag) {
		return nil
	}
	return []Finding{{
		Code:     "image_ref_mutable_tag",
		Severity: SeverityError,
		Path:     "/metadata/image/ref",
		Message:  fmt.Sprintf("metadata.image.ref tag %q is not a semver shape (must match \\d+.\\d+.\\d+); pin a concrete version like :1.0.0 instead of :latest / :main / :edge", tag),
		Actual:   tag,
		Required: "<major>.<minor>.<patch>[-prerelease]",
	}}
}

func checkHealthEndpoints(m any) []Finding {
	h, ok := get(m, "spec", "health")
	if !ok || h == nil {
		return nil // absence is no_health_block, not no_endpoints
	}
	hm, ok := h.(map[string]any)
	if !ok {
		return nil
	}
	// health_no_endpoints fires only when the block declares zero
	// probes, zero metrics and zero events.
	if hasNonEmptySlice(hm, "probes") || hasNonEmptySlice(hm, "metrics") || hasNonEmptySlice(hm, "events") {
		return nil
	}
	return []Finding{{
		Code:     "health_no_endpoints",
		Severity: SeverityError,
		Path:     "/spec/health",
		Message:  "spec.health is present but declares no probes, metrics or events; remove the empty block or declare at least one",
	}}
}

// ----- Warnings ------------------------------------------------------

func checkExamples(m any) []Finding {
	v, ok := get(m, "examples")
	if ok && hasItems(v) {
		return nil
	}
	return []Finding{{
		Code:     "no_examples",
		Severity: SeverityWarning,
		Path:     "/examples",
		Message:  "examples block is missing or empty — recommended for new manifests so consumers can see realistic configurations",
	}}
}

func checkHomepage(m any) []Finding {
	if v, ok := getString(m, "metadata", "homepage"); ok && strings.TrimSpace(v) != "" {
		return nil
	}
	return []Finding{{
		Code:     "no_homepage_url",
		Severity: SeverityWarning,
		Path:     "/metadata/homepage",
		Message:  "metadata.homepage is missing — recommended so consumers can find docs / source",
	}}
}

func checkTags(m any, noun string) []Finding {
	v, ok := get(m, "metadata", "tags")
	if ok && hasItems(v) {
		return nil
	}
	return []Finding{{
		Code:     "no_tags",
		Severity: SeverityWarning,
		Path:     "/metadata/tags",
		Message:  fmt.Sprintf("metadata.tags is missing or empty — recommended so the %s surfaces in registry search", noun),
	}}
}

func checkLongDescription(m any, noun string) []Finding {
	if v, ok := getString(m, "spec", "ui", "longDescription"); ok && strings.TrimSpace(v) != "" {
		return nil
	}
	msg := fmt.Sprintf("spec.ui.longDescription is missing; recommended for richer %s detail pages", noun)
	return []Finding{{
		Code:     "no_long_description",
		Severity: SeverityWarning,
		Path:     "/spec/ui/longDescription",
		Message:  msg,
	}}
}

func checkHealthBlock(m any) []Finding {
	v, ok := get(m, "spec", "health")
	if ok && v != nil {
		return nil
	}
	return []Finding{{
		Code:     "no_health_block",
		Severity: SeverityWarning,
		Path:     "/spec/health",
		Message:  "spec.health is absent — recommended so the orchestrator has a liveness/readiness contract",
	}}
}

// checkUnpinnedRefs is the sub-chain gate subchain_unpinned_ref: one
// warning for each inner node ref and nested sub-chain ref whose version
// specifier is wider than a patch range. The refs inside a sub-chain are
// resolved when a chain file loads, so a wide specifier lets the
// sub-chain expand differently over time. A localhost://<name> ref
// carries no specifier and is not checked.
func checkUnpinnedRefs(m any) []Finding {
	var out []Finding
	for _, list := range []string{"nodes", "subchains"} {
		v, _ := get(m, "spec", list)
		items, _ := v.([]any)
		for i, item := range items {
			obj, _ := item.(map[string]any)
			ref, _ := obj["ref"].(string)
			at := strings.LastIndexByte(ref, '@')
			if at < 0 {
				continue
			}
			specifier := ref[at+1:]
			if pinnedSpecifierPattern.MatchString(specifier) {
				continue
			}
			out = append(out, Finding{
				Code:     "subchain_unpinned_ref",
				Severity: SeverityWarning,
				Path:     fmt.Sprintf("/spec/%s/%d/ref", list, i),
				Message: fmt.Sprintf("spec.%s[%d].ref %q has a version specifier wider than a patch range, so the sub-chain can expand differently over time; pin an exact version or a patch range (for example ~1.2.0)",
					list, i, ref),
				Actual:   specifier,
				Required: "an exact version or a patch range",
			})
		}
	}
	return out
}

// checkAirchainRefs is the airchain gate airchain_unpinned_ref: one
// warning for each node ref and each sub-chain ref that is not an exact
// version, in spec.nodes, in spec.subchains and in the body of every
// local definition (spec.definitions.subchains). A shared airchain is
// meant to reproduce: a range, a wildcard or latest lets it run
// different nodes at another site or at another time. A local:<name>
// ref names a definition in the same file and is not checked. A
// localhost://<name> ref has no version and resolves through no
// registry, so it gets the warning.
func checkAirchainRefs(m any) []Finding {
	var out []Finding
	spec, _ := get(m, "spec")
	out = append(out, unpinnedRefs(spec, "/spec", "spec")...)

	defs, _ := get(m, "spec", "definitions", "subchains")
	bodies, _ := defs.(map[string]any)
	names := make([]string, 0, len(bodies))
	for name := range bodies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out = append(out, unpinnedRefs(bodies[name],
			"/spec/definitions/subchains/"+name,
			"spec.definitions.subchains."+name)...)
	}
	return out
}

// unpinnedRefs returns an airchain_unpinned_ref warning for each entry
// of body's nodes and subchains lists whose ref is not an exact version.
// pointer and label name body in a JSON pointer and in a message.
func unpinnedRefs(body any, pointer, label string) []Finding {
	var out []Finding
	for _, list := range []string{"nodes", "subchains"} {
		v, _ := get(body, list)
		items, _ := v.([]any)
		for i, item := range items {
			obj, _ := item.(map[string]any)
			ref, _ := obj["ref"].(string)
			if ref == "" || strings.HasPrefix(ref, "local:") {
				continue
			}
			where := fmt.Sprintf("%s.%s[%d].ref %q", label, list, i, ref)
			f := Finding{
				Code:     "airchain_unpinned_ref",
				Severity: SeverityWarning,
				Path:     fmt.Sprintf("%s/%s/%d/ref", pointer, list, i),
				Required: "an exact version",
			}
			at := strings.LastIndexByte(ref, '@')
			switch {
			case strings.HasPrefix(ref, "localhost://"):
				f.Message = where + " names a node under local development, which no registry resolves, so the airchain cannot run at another site; publish the node and pin an exact version (for example 1.2.0)"
				f.Actual = ref
			case at >= 0 && exactVersionPattern.MatchString(ref[at+1:]):
				continue
			default:
				f.Message = where + " is not an exact version, so the airchain can run different nodes at another site or at another time; pin an exact version (for example 1.2.0)"
				f.Actual = ref[at+1:]
			}
			out = append(out, f)
		}
	}
	return out
}

// ----- helpers -------------------------------------------------------

// get walks a path of map keys through m. Returns the value at the leaf
// and a bool indicating whether the full path resolved.
func get(m any, path ...string) (any, bool) {
	cur := m
	for _, p := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		v, ok := obj[p]
		if !ok {
			return nil, false
		}
		cur = v
	}
	return cur, true
}

// getString resolves a path and returns its string content if scalar.
// Returns ("", false) for missing paths or non-string values.
func getString(m any, path ...string) (string, bool) {
	v, ok := get(m, path...)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return s, true
}

func hasItems(v any) bool {
	if v == nil {
		return false
	}
	if s, ok := v.([]any); ok {
		return len(s) > 0
	}
	return false
}

func hasNonEmptySlice(m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok {
		return false
	}
	return hasItems(v)
}

// normalizeName lowercases and strips non-alphanumerics so that
// "Compositor", "compositor", "compositor-v1" all collapse to the same
// canonical form. Used for displayName <=> name comparison.
func normalizeName(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// levenshtein computes the standard edit distance between two strings.
// Tiny implementation rather than pulling a dependency — strings are
// always short (node names are <= 64 chars per schema).
func levenshtein(a, b string) int {
	ar, br := []rune(a), []rune(b)
	la, lb := len(ar), len(br)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = min3(del, ins, sub)
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}
