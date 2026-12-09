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

// ----- license_not_set + license_legacy_form -------------------------

func TestCheck_LicenseAbsent(t *testing.T) {
	fs := Check(mk(deleteAt("metadata.license")))
	hasFinding(t, fs, "license_not_set", SeverityError)
}

func TestCheck_LicenseLegacyStringWarns(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", "Apache-2.0")))
	mustNotHaveFinding(t, fs, "license_not_set")
	hasFinding(t, fs, "license_legacy_form", SeverityWarning)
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

func TestCheck_LicenseAbsentSaysLocked(t *testing.T) {
	fs := Check(mk(deleteAt("metadata.license")))
	f := hasFinding(t, fs, "license_not_set", SeverityError)
	if !strings.Contains(f.Message, "locked") {
		t.Errorf("license_not_set should explain the locked posture, got %q", f.Message)
	}
}

func TestCheck_LicenseSPDXStringWording(t *testing.T) {
	fs := Check(mk(setAt("metadata.license", "Apache-2.0")))
	f := hasFinding(t, fs, "license_legacy_form", SeverityWarning)
	if !strings.Contains(f.Message, "Apache-2.0") || !strings.Contains(f.Message, "object form") {
		t.Errorf("license_legacy_form should name the SPDX id and the object form, got %q", f.Message)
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
