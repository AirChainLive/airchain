package quality

import (
	"strings"
	"testing"
)

// helper: build a minimally-valid manifest tree with overrides applied.
// Each opt is a path-then-value pair: opt("metadata.name", "foo").
type opt func(map[string]any)

func mk(opts ...opt) map[string]any {
	m := map[string]any{
		"apiVersion": "airchain.io/v1",
		"kind":       "Node",
		"metadata": map[string]any{
			"name":      "compositor",
			"version":   "1.0.0",
			"publisher": "acme",
			"description": strings.Repeat(
				"GPU-accelerated video compositor with motion graphics. ", 3,
			),
			"homepage": "https://example.com/compositor",
			"tags":     []any{"video", "transform"},
			"license": map[string]any{
				"kind":    "commercial",
				"contact": "licensing@acme.example",
			},
			"image": map[string]any{
				"ref": "acme/compositor:1.0.0",
			},
		},
		"spec": map[string]any{
			"role": "transform",
			"ui": map[string]any{
				"displayName":     "Acme Compositor",
				"longDescription": "A long description of the compositor.",
			},
			"health": map[string]any{
				"probes": []any{
					map[string]any{"id": "liveness", "type": "http"},
				},
			},
		},
		"examples": []any{
			map[string]any{"name": "basic", "config": map[string]any{}},
		},
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

// setPath walks .-separated keys, creating intermediate maps when they
// don't exist, and assigns v at the leaf. Used by setAt(...) below.
func setPath(m map[string]any, path string, v any) {
	keys := strings.Split(path, ".")
	cur := m
	for i, k := range keys {
		if i == len(keys)-1 {
			cur[k] = v
			return
		}
		next, ok := cur[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[k] = next
		}
		cur = next
	}
}

func setAt(path string, v any) opt {
	return func(m map[string]any) { setPath(m, path, v) }
}

func deleteAt(path string) opt {
	return func(m map[string]any) {
		keys := strings.Split(path, ".")
		cur := m
		for i, k := range keys {
			if i == len(keys)-1 {
				delete(cur, k)
				return
			}
			next, ok := cur[k].(map[string]any)
			if !ok {
				return
			}
			cur = next
		}
	}
}

// hasFinding asserts a specific code is present in findings (ignoring
// severity unless severity != "").
func hasFinding(t *testing.T, fs []Finding, code string, severity Severity) Finding {
	t.Helper()
	for _, f := range fs {
		if f.Code == code && (severity == "" || f.Severity == severity) {
			return f
		}
	}
	codes := make([]string, 0, len(fs))
	for _, f := range fs {
		codes = append(codes, string(f.Severity)+":"+f.Code)
	}
	t.Fatalf("expected finding %s (severity %q); got %v", code, severity, codes)
	return Finding{}
}

func mustNotHaveFinding(t *testing.T, fs []Finding, code string) {
	t.Helper()
	for _, f := range fs {
		if f.Code == code {
			t.Fatalf("did not expect finding %q, got: %+v", code, f)
		}
	}
}

// ----- Clean baseline -------------------------------------------------

func TestCheck_CleanManifestHasNoErrors(t *testing.T) {
	fs := Check(mk())
	if HasErrors(fs) {
		var errs []string
		for _, f := range fs {
			if f.Severity == SeverityError {
				errs = append(errs, f.Code+": "+f.Message)
			}
		}
		t.Fatalf("clean manifest produced errors: %v", errs)
	}
}

// ----- description_too_short ------------------------------------------

func TestCheck_DescriptionTooShort(t *testing.T) {
	fs := Check(mk(setAt("metadata.description", "too short")))
	hasFinding(t, fs, "description_too_short", SeverityError)
}

func TestCheck_DescriptionMissing(t *testing.T) {
	fs := Check(mk(deleteAt("metadata.description")))
	hasFinding(t, fs, "description_too_short", SeverityError)
}

func TestCheck_DescriptionExactly80Chars_Passes(t *testing.T) {
	fs := Check(mk(setAt("metadata.description", strings.Repeat("a", 80))))
	mustNotHaveFinding(t, fs, "description_too_short")
}

// ----- displayName_trivial -------------------------------------------

func TestCheck_DisplayNameMatchesName(t *testing.T) {
	fs := Check(mk(setAt("spec.ui.displayName", "compositor")))
	hasFinding(t, fs, "displayName_trivial", SeverityError)
}

func TestCheck_DisplayNameCaseInsensitiveMatch(t *testing.T) {
	fs := Check(mk(setAt("spec.ui.displayName", "Compositor")))
	hasFinding(t, fs, "displayName_trivial", SeverityError)
}

func TestCheck_DisplayNameTrivialWhenOneEditAway(t *testing.T) {
	// "compositor" -> "compositors": one edit. < 3 threshold.
	fs := Check(mk(setAt("spec.ui.displayName", "compositors")))
	hasFinding(t, fs, "displayName_trivial", SeverityError)
}

func TestCheck_DisplayNameMissing(t *testing.T) {
	fs := Check(mk(deleteAt("spec.ui.displayName")))
	hasFinding(t, fs, "displayName_trivial", SeverityError)
}

func TestCheck_DisplayNameEqualToPublisher(t *testing.T) {
	fs := Check(mk(setAt("spec.ui.displayName", "Acme")))
	hasFinding(t, fs, "displayName_trivial", SeverityError)
}

// ----- license_not_set + license_string_form -------------------------

func TestCheck_LicenseAbsent(t *testing.T) {
	fs := Check(mk(deleteAt("metadata.license")))
	hasFinding(t, fs, "license_not_set", SeverityError)
}

func TestCheck_LicenseStringFormWarns(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", "Apache-2.0")))
	mustNotHaveFinding(t, fs, "license_not_set")
	hasFinding(t, fs, "license_string_form", SeverityWarning)
}

func TestCheck_LicenseUnknownKind(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", map[string]any{"kind": "weird"})))
	hasFinding(t, fs, "license_not_set", SeverityError)
}

func TestCheck_LicenseFreeKindAccepted(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", map[string]any{"kind": "free"})))
	mustNotHaveFinding(t, fs, "license_not_set")
}

func TestCheck_LicenseUnspecifiedKindAccepted(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", map[string]any{"kind": "unspecified"})))
	mustNotHaveFinding(t, fs, "license_not_set")
}

// ----- commercial_license_no_contact ---------------------------------

func TestCheck_CommercialLicenseRequiresContact(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", map[string]any{"kind": "commercial"})))
	hasFinding(t, fs, "commercial_license_no_contact", SeverityError)
}

func TestCheck_CommercialLicenseEmptyContactStringFails(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", map[string]any{
		"kind":    "commercial",
		"contact": "   ",
	})))
	hasFinding(t, fs, "commercial_license_no_contact", SeverityError)
}

func TestCheck_FreeLicenseDoesNotRequireContact(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", map[string]any{"kind": "free"})))
	mustNotHaveFinding(t, fs, "commercial_license_no_contact")
}

// ----- image_ref_mutable_tag -----------------------------------------

func TestCheck_ImageRefLatestRejected(t *testing.T) {
	fs := Check(mk(setAt("metadata.image", map[string]any{"ref": "acme/compositor:latest"})))
	hasFinding(t, fs, "image_ref_mutable_tag", SeverityError)
}

func TestCheck_ImageRefMainRejected(t *testing.T) {
	fs := Check(mk(setAt("metadata.image", map[string]any{"ref": "acme/compositor:main"})))
	hasFinding(t, fs, "image_ref_mutable_tag", SeverityError)
}

func TestCheck_ImageRefNoTagRejected(t *testing.T) {
	fs := Check(mk(setAt("metadata.image", map[string]any{"ref": "acme/compositor"})))
	hasFinding(t, fs, "image_ref_mutable_tag", SeverityError)
}

func TestCheck_ImageRefSemverAccepted(t *testing.T) {
	fs := Check(mk(setAt("metadata.image", map[string]any{"ref": "acme/compositor:1.2.3"})))
	mustNotHaveFinding(t, fs, "image_ref_mutable_tag")
}

func TestCheck_ImageRefSemverWithPrereleaseAccepted(t *testing.T) {
	fs := Check(mk(setAt("metadata.image", map[string]any{"ref": "acme/compositor:1.2.3-rc.1"})))
	mustNotHaveFinding(t, fs, "image_ref_mutable_tag")
}

func TestCheck_ImageRefAbsentSkipsRule(t *testing.T) {
	fs := Check(mk(deleteAt("metadata.image")))
	mustNotHaveFinding(t, fs, "image_ref_mutable_tag")
}

// ----- health rules ---------------------------------------------------

func TestCheck_HealthBlockEmptyIsError(t *testing.T) {
	fs := Check(mk(setAt("spec.health", map[string]any{})))
	hasFinding(t, fs, "health_no_endpoints", SeverityError)
}

func TestCheck_HealthBlockAbsentIsWarning(t *testing.T) {
	fs := Check(mk(deleteAt("spec.health")))
	hasFinding(t, fs, "no_health_block", SeverityWarning)
	mustNotHaveFinding(t, fs, "health_no_endpoints")
}

func TestCheck_HealthMetricsOnlyAccepted(t *testing.T) {
	fs := Check(mk(setAt("spec.health", map[string]any{
		"metrics": []any{map[string]any{"id": "x", "type": "gauge"}},
	})))
	mustNotHaveFinding(t, fs, "health_no_endpoints")
}

func TestCheck_HealthEventsOnlyAccepted(t *testing.T) {
	fs := Check(mk(setAt("spec.health", map[string]any{
		"events": []any{map[string]any{"id": "x", "severity": "warning"}},
	})))
	mustNotHaveFinding(t, fs, "health_no_endpoints")
}

// ----- warnings -------------------------------------------------------

func TestCheck_NoExamplesWarns(t *testing.T) {
	fs := Check(mk(deleteAt("examples")))
	hasFinding(t, fs, "no_examples", SeverityWarning)
}

func TestCheck_EmptyExamplesArrayWarns(t *testing.T) {
	fs := Check(mk(setAt("examples", []any{})))
	hasFinding(t, fs, "no_examples", SeverityWarning)
}

func TestCheck_NoHomepageWarns(t *testing.T) {
	fs := Check(mk(deleteAt("metadata.homepage")))
	hasFinding(t, fs, "no_homepage_url", SeverityWarning)
}

func TestCheck_NoTagsWarns(t *testing.T) {
	fs := Check(mk(deleteAt("metadata.tags")))
	hasFinding(t, fs, "no_tags", SeverityWarning)
}

func TestCheck_EmptyTagsWarns(t *testing.T) {
	fs := Check(mk(setAt("metadata.tags", []any{})))
	hasFinding(t, fs, "no_tags", SeverityWarning)
}

func TestCheck_NoLongDescriptionWarns(t *testing.T) {
	fs := Check(mk(deleteAt("spec.ui.longDescription")))
	hasFinding(t, fs, "no_long_description", SeverityWarning)
}

// ----- canonical keys and wording -------------------------------------

func TestCheck_LicenseAbsentSaysTreatedAsCommercial(t *testing.T) {
	fs := Check(mk(deleteAt("metadata.license")))
	f := hasFinding(t, fs, "license_not_set", SeverityError)
	if !strings.Contains(f.Message, "treated as commercial") {
		t.Errorf("license_not_set should say how an absent posture is read, got %q", f.Message)
	}
}

func TestCheck_LicenseSPDXStringWording(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", "Apache-2.0")))
	f := hasFinding(t, fs, "license_string_form", SeverityWarning)
	if !strings.Contains(f.Message, "Apache-2.0") || !strings.Contains(f.Message, "object form") {
		t.Errorf("license_string_form should name the SPDX id and the object form, got %q", f.Message)
	}
}

// TestCheck_CanonicalKeys asserts the gates read the keys a closed
// manifest can carry: spec.ui.displayName, metadata.homepage and
// spec.ui.longDescription. The mk fixture sets exactly those.
func TestCheck_CanonicalKeys(t *testing.T) {
	fs := Check(mk())
	mustNotHaveFinding(t, fs, "displayName_trivial")
	mustNotHaveFinding(t, fs, "no_homepage_url")
	mustNotHaveFinding(t, fs, "no_long_description")
}

// TestCheck_MissingMessagesPointAtUI asserts the missing-field findings
// point at, and name, spec.ui keys only.
func TestCheck_MissingMessagesPointAtUI(t *testing.T) {
	fs := Check(mk(deleteAt("spec.ui")))
	f := hasFinding(t, fs, "displayName_trivial", SeverityError)
	if f.Path != "/spec/ui/displayName" || !strings.Contains(f.Message, "spec.ui.displayName") {
		t.Errorf("missing displayName should point at and name spec.ui.displayName, got %s %q", f.Path, f.Message)
	}
	w := hasFinding(t, fs, "no_long_description", SeverityWarning)
	if !strings.Contains(w.Message, "spec.ui.longDescription") {
		t.Errorf("no_long_description should name spec.ui.longDescription, got %q", w.Message)
	}
}

// ----- aggregate ------------------------------------------------------

func TestCheck_MultipleErrorsAllSurface(t *testing.T) {
	fs := Check(mk(
		setAt("metadata.description", "x"),
		setAt("spec.ui.displayName", "compositor"),
		deleteAt("metadata.license"),
		setAt("metadata.image", map[string]any{"ref": "acme/compositor:latest"}),
	))
	wantCodes := []string{
		"description_too_short",
		"displayName_trivial",
		"license_not_set",
		"image_ref_mutable_tag",
	}
	for _, code := range wantCodes {
		hasFinding(t, fs, code, SeverityError)
	}
}

func TestHasErrors_HasWarnings(t *testing.T) {
	fs := []Finding{
		{Code: "x", Severity: SeverityWarning},
	}
	if HasErrors(fs) {
		t.Errorf("expected no errors")
	}
	if !HasWarnings(fs) {
		t.Errorf("expected warnings")
	}

	fs = append(fs, Finding{Code: "y", Severity: SeverityError})
	if !HasErrors(fs) {
		t.Errorf("expected errors")
	}
}

// ----- levenshtein helper --------------------------------------------

func TestLevenshtein_Smoke(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"a", "", 1},
		{"", "abc", 3},
		{"abc", "abc", 0},
		{"abc", "abd", 1},
		{"abc", "axc", 1},
		{"abc", "ab", 1},
		{"compositor", "compositors", 1},
		{"compositor", "video-compositor", 6},
		{"acme", "acme-compositor", 11},
	}
	for _, c := range cases {
		got := levenshtein(c.a, c.b)
		if got != c.want {
			t.Errorf("levenshtein(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestNormalizeName_StripsAndLowercases(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"Compositor", "compositor"},
		{"video-compositor", "videocompositor"},
		{"   spaced  ", "spaced"},
		{"Acme Compositor v1", "acmecompositorv1"},
	}
	for _, c := range cases {
		got := normalizeName(c.in)
		if got != c.want {
			t.Errorf("normalizeName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// ----- sub-chain documents --------------------------------------------

// mkSubchain builds a sub-chain document tree that passes every gate a
// sub-chain gets, with overrides applied.
func mkSubchain(opts ...opt) map[string]any {
	m := map[string]any{
		"apiVersion": "airchain.io/v1",
		"kind":       "Subchain",
		"metadata": map[string]any{
			"name":      "source-conditioning",
			"version":   "0.1.0",
			"publisher": "acme",
			"description": strings.Repeat(
				"Conforms a camera to the house format and reframes it. ", 2,
			),
			"homepage": "https://example.com/acme/source-conditioning",
			"tags":     []any{"conditioning", "reframe"},
		},
		"spec": map[string]any{
			"nodes": []any{
				map[string]any{"id": "conform", "ref": "acme/frame-conform@~1.2.0"},
				map[string]any{"id": "reframe", "ref": "acme/reframer@2.0.1"},
			},
			"subchains": []any{
				map[string]any{"id": "grade", "ref": "acme/house-grade@0.3.x"},
			},
			"ui": map[string]any{
				"displayName":     "Camera Conditioning Profile",
				"longDescription": "Conform, reframe and grade a camera before the switcher.",
			},
		},
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

func TestCheckSubchain_CleanDocumentHasNoFindings(t *testing.T) {
	if fs := Check(mkSubchain()); len(fs) != 0 {
		t.Fatalf("clean sub-chain produced findings: %+v", fs)
	}
}

// A sub-chain has no image, no health and no examples, so the gates on
// them never fire, whatever the tree carries.
func TestCheckSubchain_NodeOnlyGatesDoNotApply(t *testing.T) {
	fs := Check(mkSubchain(
		setAt("metadata.image", map[string]any{"ref": "acme/source-conditioning:latest"}),
		setAt("spec.health", map[string]any{}),
	))
	for _, code := range []string{"image_ref_mutable_tag", "health_no_endpoints", "no_health_block", "no_examples"} {
		mustNotHaveFinding(t, fs, code)
	}
	if len(fs) != 0 {
		t.Fatalf("expected no findings, got %+v", fs)
	}
}

// A licence belongs to a media function, so no licence gate reads a
// sub-chain. The clean document carries no metadata.license and has no
// finding; a tree that carries the key gets none for it either.
func TestCheckSubchain_LicenceGatesDoNotApply(t *testing.T) {
	for name, license := range map[string]any{
		"SPDX string":                "Apache-2.0",
		"commercial without contact": map[string]any{"kind": "commercial"},
		"unknown kind":               map[string]any{"kind": "weird"},
	} {
		t.Run(name, func(t *testing.T) {
			if fs := Check(mkSubchain(setAt("metadata.license", license))); len(fs) != 0 {
				t.Fatalf("expected no findings, got %+v", fs)
			}
		})
	}
}

func TestCheckSubchain_SharedGatesApply(t *testing.T) {
	cases := []struct {
		name     string
		opt      opt
		code     string
		severity Severity
	}{
		{"short description", setAt("metadata.description", "too short"), "description_too_short", SeverityError},
		{"no ui", deleteAt("spec.ui"), "displayName_trivial", SeverityError},
		{"display name copies the name", setAt("spec.ui.displayName", "Source Conditioning"), "displayName_trivial", SeverityError},
		{"no tags", deleteAt("metadata.tags"), "no_tags", SeverityWarning},
		{"no homepage", deleteAt("metadata.homepage"), "no_homepage_url", SeverityWarning},
		{"no long description", deleteAt("spec.ui.longDescription"), "no_long_description", SeverityWarning},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hasFinding(t, Check(mkSubchain(c.opt)), c.code, c.severity)
		})
	}
}

// The findings that name the document call it a sub-chain.
func TestCheckSubchain_MessagesNameTheSubchain(t *testing.T) {
	fs := Check(mkSubchain(
		deleteAt("metadata.tags"),
		deleteAt("spec.ui.longDescription"),
	))
	for _, code := range []string{"no_tags", "no_long_description"} {
		f := hasFinding(t, fs, code, SeverityWarning)
		if !strings.Contains(f.Message, "sub-chain") || strings.Contains(f.Message, "node") {
			t.Errorf("%s should name the sub-chain, got %q", code, f.Message)
		}
	}
	f := hasFinding(t, Check(mkSubchain(setAt("spec.ui.displayName", "Acme"))), "displayName_trivial", SeverityError)
	if !strings.Contains(f.Message, "sub-chain label") {
		t.Errorf("displayName_trivial should name the sub-chain, got %q", f.Message)
	}
}

func TestCheckSubchain_UnpinnedRefSpecifiers(t *testing.T) {
	pinned := []string{
		"2.0.1", "2.0.1-rc.1", "2.0.1+build.5", // exact
		"~1.2.0", "~1.2.0-rc.1", "~1.2", // tilde: patch updates only
		"0.3.x", "0.3.X", "0.3.*", // patch wildcard
	}
	for _, s := range pinned {
		fs := Check(mkSubchain(setAt("spec.nodes", []any{
			map[string]any{"id": "conform", "ref": "acme/frame-conform@" + s},
		})))
		mustNotHaveFinding(t, fs, "subchain_unpinned_ref")
	}
	unpinned := []string{
		"^1.2.0", "^0.4.0", "^1", "latest", // the two the gate names
		"~1", "1.x", "1.x.x", "1.*", "*", "x", "1", "1.2", // wider than a patch range, or not a pin
	}
	for _, s := range unpinned {
		fs := Check(mkSubchain(setAt("spec.nodes", []any{
			map[string]any{"id": "conform", "ref": "acme/frame-conform@" + s},
		})))
		f := hasFinding(t, fs, "subchain_unpinned_ref", SeverityWarning)
		if f.Path != "/spec/nodes/0/ref" || f.Actual != s {
			t.Errorf("specifier %q: path %q actual %v", s, f.Path, f.Actual)
		}
		if !strings.Contains(f.Message, "acme/frame-conform@"+s) {
			t.Errorf("specifier %q: message should quote the ref, got %q", s, f.Message)
		}
	}
}

// One warning per unpinned ref, for inner nodes and nested instances
// alike, each pointing at its own ref.
func TestCheckSubchain_UnpinnedRefPerRef(t *testing.T) {
	fs := Check(mkSubchain(
		setAt("spec.nodes", []any{
			map[string]any{"id": "conform", "ref": "acme/frame-conform@~1.2.0"},
			map[string]any{"id": "reframe", "ref": "acme/reframer@^2.0.0"},
			map[string]any{"id": "bench", "ref": "localhost://my-dev-node"},
		}),
		setAt("spec.subchains", []any{
			map[string]any{"id": "grade", "ref": "acme/house-grade@latest"},
		}),
	))
	var paths []string
	for _, f := range fs {
		if f.Code != "subchain_unpinned_ref" {
			t.Fatalf("unexpected finding %+v", f)
		}
		paths = append(paths, f.Path)
	}
	want := []string{"/spec/nodes/1/ref", "/spec/subchains/0/ref"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("unpinned ref paths = %v, want %v", paths, want)
	}
	if HasErrors(fs) || !HasWarnings(fs) {
		t.Errorf("subchain_unpinned_ref is a warning, got %+v", fs)
	}
}

// subchain_unpinned_ref is a sub-chain gate: a node manifest never gets
// it, and gets its own gates whatever else the tree carries.
func TestCheck_NodeManifestDoesNotGetSubchainGate(t *testing.T) {
	fs := Check(mk(setAt("spec.nodes", []any{
		map[string]any{"id": "x", "ref": "acme/frame-conform@latest"},
	})))
	mustNotHaveFinding(t, fs, "subchain_unpinned_ref")
	fs = Check(mk(deleteAt("examples"), deleteAt("metadata.tags")))
	hasFinding(t, fs, "no_examples", SeverityWarning)
	f := hasFinding(t, fs, "no_tags", SeverityWarning)
	if !strings.Contains(f.Message, "so the node surfaces") {
		t.Errorf("no_tags on a node manifest should name the node, got %q", f.Message)
	}
}

// ----- airchain files ---------------------------------------------------

// mkAirchain builds an airchain tree that passes every gate an airchain
// gets, with overrides applied. It has no spec.ui: an airchain has none.
func mkAirchain(opts ...opt) map[string]any {
	m := map[string]any{
		"apiVersion": "airchain.io/v1",
		"kind":       "Airchain",
		"metadata": map[string]any{
			"name":      "studio-b",
			"version":   "1.0.0",
			"publisher": "acme",
			"description": strings.Repeat(
				"Two conditioned cameras and a switcher feeding a monitor wall. ", 2,
			),
			"homepage": "https://example.com/acme/studio-b",
			"tags":     []any{"studio", "virtual-camera"},
		},
		"spec": map[string]any{
			"nodes": []any{
				map[string]any{"id": "cam1", "ref": "acme/st2110-receive@1.0.0"},
				map[string]any{"id": "switcher", "ref": "acme/vision-switcher@3.0.0"},
			},
			"subchains": []any{
				map[string]any{"id": "cam1_cond", "ref": "acme/source-conditioning@0.1.0"},
				map[string]any{"id": "cam3_wide", "ref": "local:wide-conform"},
			},
			"definitions": map[string]any{
				"subchains": map[string]any{
					"wide-conform": map[string]any{
						"nodes": []any{
							map[string]any{"id": "conform", "ref": "acme/frame-conform@1.2.0"},
						},
					},
				},
			},
		},
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

func TestCheckAirchain_CleanFileHasNoFindings(t *testing.T) {
	if fs := Check(mkAirchain()); len(fs) != 0 {
		t.Fatalf("clean airchain produced findings: %+v", fs)
	}
}

// An airchain has no spec.ui, no image, no health and no examples, so
// the gates on them never fire, whatever the tree carries. Its spec is
// open, so a spec.ui key is editor metadata, not a display name.
func TestCheckAirchain_NodeAndUIGatesDoNotApply(t *testing.T) {
	fs := Check(mkAirchain(
		setAt("metadata.image", map[string]any{"ref": "acme/studio-b:latest"}),
		setAt("spec.health", map[string]any{}),
		setAt("spec.ui", map[string]any{"displayName": "studio-b"}),
	))
	for _, code := range []string{
		"displayName_trivial", "no_long_description",
		"image_ref_mutable_tag", "health_no_endpoints", "no_health_block", "no_examples",
		"subchain_unpinned_ref",
	} {
		mustNotHaveFinding(t, fs, code)
	}
	if len(fs) != 0 {
		t.Fatalf("expected no findings, got %+v", fs)
	}
}

func TestCheckAirchain_MetadataGatesApply(t *testing.T) {
	cases := []struct {
		name     string
		opt      opt
		code     string
		severity Severity
	}{
		{"short description", setAt("metadata.description", "too short"), "description_too_short", SeverityError},
		{"no description", deleteAt("metadata.description"), "description_too_short", SeverityError},
		{"no tags", deleteAt("metadata.tags"), "no_tags", SeverityWarning},
		{"no homepage", deleteAt("metadata.homepage"), "no_homepage_url", SeverityWarning},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fs := Check(mkAirchain(c.opt))
			hasFinding(t, fs, c.code, c.severity)
			if len(fs) != 1 {
				t.Errorf("expected the one finding, got %+v", fs)
			}
		})
	}
}

// A licence belongs to a media function, so no licence gate reads an
// airchain. The clean file carries no metadata.license and has no
// finding. The chain schema leaves metadata open, so a file can carry
// the key as editor metadata; it gets no finding for it either.
func TestCheckAirchain_LicenceGatesDoNotApply(t *testing.T) {
	for name, license := range map[string]any{
		"SPDX string":                "Apache-2.0",
		"commercial without contact": map[string]any{"kind": "commercial"},
		"unknown kind":               map[string]any{"kind": "weird"},
	} {
		t.Run(name, func(t *testing.T) {
			if fs := Check(mkAirchain(setAt("metadata.license", license))); len(fs) != 0 {
				t.Fatalf("expected no findings, got %+v", fs)
			}
		})
	}
}

// The finding that names the document calls it an airchain.
func TestCheckAirchain_MessagesNameTheAirchain(t *testing.T) {
	f := hasFinding(t, Check(mkAirchain(deleteAt("metadata.tags"))), "no_tags", SeverityWarning)
	if !strings.Contains(f.Message, "so the airchain surfaces") {
		t.Errorf("no_tags should name the airchain, got %q", f.Message)
	}
}

// Only an exact version passes airchain_unpinned_ref: a shared airchain
// is meant to reproduce. The gate is stricter than the sub-chain's,
// which lets a patch range through.
func TestCheckAirchain_UnpinnedRefSpecifiers(t *testing.T) {
	one := func(specifier string) []Finding {
		return Check(mkAirchain(
			setAt("spec.nodes", []any{
				map[string]any{"id": "cam1", "ref": "acme/st2110-receive@" + specifier},
			}),
		))
	}
	for _, s := range []string{"2.0.1", "0.1.0", "2.0.1-rc.1", "2.0.1+build.5", "2.0.1-rc.1+build.5"} {
		mustNotHaveFinding(t, one(s), "airchain_unpinned_ref")
	}
	for _, s := range []string{
		"^1.2.0", "^1", "latest", // ranges and latest
		"~1.2.0", "~1.2", "~1", // a patch range is not exact
		"0.3.x", "1.x", "1.*", "*", "x", // wildcards
		"1", "1.2", "v1.2.0", // not MAJOR.MINOR.PATCH
	} {
		fs := one(s)
		f := hasFinding(t, fs, "airchain_unpinned_ref", SeverityWarning)
		if f.Path != "/spec/nodes/0/ref" || f.Actual != s || f.Required != "an exact version" {
			t.Errorf("specifier %q: path %q actual %v required %v", s, f.Path, f.Actual, f.Required)
		}
		if !strings.Contains(f.Message, `spec.nodes[0].ref "acme/st2110-receive@`+s+`" is not an exact version`) {
			t.Errorf("specifier %q: message should quote the ref, got %q", s, f.Message)
		}
		if len(fs) != 1 {
			t.Errorf("specifier %q: expected the one finding, got %+v", s, fs)
		}
	}
}

// One warning per ref that is not exact: for nodes, for sub-chain
// instances and for the refs inside every local definition, each
// pointing at its own ref. A local: ref names a definition in the same
// file and is never checked. A localhost:// ref resolves through no
// registry and gets the warning.
func TestCheckAirchain_UnpinnedRefPerRef(t *testing.T) {
	fs := Check(mkAirchain(
		setAt("spec.nodes", []any{
			map[string]any{"id": "cam1", "ref": "acme/st2110-receive@1.0.0"},
			map[string]any{"id": "switcher", "ref": "acme/vision-switcher@^3.0.0"},
			map[string]any{"id": "bench", "ref": "localhost://my-dev-node"},
		}),
		setAt("spec.subchains", []any{
			map[string]any{"id": "cam1_cond", "ref": "acme/source-conditioning@~0.1.0"},
			map[string]any{"id": "cam3_wide", "ref": "local:wide-conform"},
		}),
		setAt("spec.definitions.subchains", map[string]any{
			"wide-conform": map[string]any{
				"nodes": []any{
					map[string]any{"id": "conform", "ref": "acme/frame-conform@latest"},
				},
				"subchains": []any{
					map[string]any{"id": "grade", "ref": "acme/house-grade@0.3.x"},
					map[string]any{"id": "inner", "ref": "local:another"},
				},
			},
			"another": map[string]any{
				"nodes": []any{
					map[string]any{"id": "pass", "ref": "acme/passthrough@1.0.0"},
				},
			},
		}),
	))
	var paths []string
	for _, f := range fs {
		if f.Code != "airchain_unpinned_ref" {
			t.Fatalf("unexpected finding %+v", f)
		}
		paths = append(paths, f.Path)
	}
	want := []string{
		"/spec/nodes/1/ref",
		"/spec/nodes/2/ref",
		"/spec/subchains/0/ref",
		"/spec/definitions/subchains/wide-conform/nodes/0/ref",
		"/spec/definitions/subchains/wide-conform/subchains/0/ref",
	}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("unpinned ref paths = %v, want %v", paths, want)
	}
	if HasErrors(fs) || !HasWarnings(fs) {
		t.Errorf("airchain_unpinned_ref is a warning, got %+v", fs)
	}

	local := fs[1]
	if local.Actual != "localhost://my-dev-node" || !strings.Contains(local.Message, "which no registry resolves") {
		t.Errorf("a localhost ref should say no registry resolves it, got %+v", local)
	}
	inner := fs[3]
	if !strings.Contains(inner.Message, `spec.definitions.subchains.wide-conform.nodes[0].ref "acme/frame-conform@latest"`) {
		t.Errorf("a ref in a local definition should be named by its place, got %q", inner.Message)
	}
}

// airchain_unpinned_ref is an airchain gate: a node manifest and a
// sub-chain never get it.
func TestCheck_OtherKindsDoNotGetAirchainGate(t *testing.T) {
	mustNotHaveFinding(t, Check(mk(setAt("spec.nodes", []any{
		map[string]any{"id": "x", "ref": "acme/frame-conform@latest"},
	}))), "airchain_unpinned_ref")
	fs := Check(mkSubchain(setAt("spec.nodes", []any{
		map[string]any{"id": "conform", "ref": "acme/frame-conform@latest"},
	})))
	mustNotHaveFinding(t, fs, "airchain_unpinned_ref")
	hasFinding(t, fs, "subchain_unpinned_ref", SeverityWarning)
}
