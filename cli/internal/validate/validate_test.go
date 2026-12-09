package validate_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/validate"
)

// repoRoot is the airchain repo root (cli/internal/validate → ../../..).
func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	return abs
}

func schemaPath(t *testing.T) string {
	return filepath.Join(repoRoot(t), validate.SchemaRelPath)
}

// fixture writes a manifest built from a fixed valid utility-node
// skeleton plus extra metadata and spec lines, and returns its path.
// The temp dir is outside the repo, so callers pass Options with
// SchemaPath (or SearchDir) set.
func fixture(t *testing.T, metadataExtra, specExtra string) string {
	t.Helper()
	doc := "" +
		"apiVersion: airchain.io/v1\n" +
		"kind: Node\n" +
		"metadata:\n" +
		"  name: fixture\n" +
		"  version: 1.0.0\n" +
		"  manifestVersion: \"0.1\"\n" +
		"  publisher: acme\n" +
		metadataExtra +
		"spec:\n" +
		"  role: utility\n" +
		"  provisioning:\n" +
		"    type: container\n" +
		"    image: registry.example.com/x:1.0.0\n" +
		specExtra
	return writeDoc(t, doc)
}

func writeDoc(t *testing.T, doc string) string {
	t.Helper()
	tmp := filepath.Join(t.TempDir(), "fixture.yaml")
	if err := os.WriteFile(tmp, []byte(doc), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return tmp
}

func pinned(t *testing.T) validate.Options {
	return validate.Options{SchemaPath: schemaPath(t)}
}

func mustValid(t *testing.T, path string, opts validate.Options) *validate.Result {
	t.Helper()
	res, err := validate.File(path, opts)
	if err != nil {
		t.Fatalf("validate error: %v", err)
	}
	if !res.Valid {
		t.Fatalf("expected %s to validate; issues:\n%s", path, joinIssues(res.Issues))
	}
	return res
}

func mustInvalid(t *testing.T, path string, opts validate.Options) *validate.Result {
	t.Helper()
	res, err := validate.File(path, opts)
	if err != nil {
		t.Fatalf("validate error: %v", err)
	}
	if res.Valid {
		t.Fatalf("expected %s to be rejected", path)
	}
	if len(res.Issues) == 0 {
		t.Fatalf("expected at least one issue for %s", path)
	}
	return res
}

func joinIssues(issues []validate.Issue) string {
	var b strings.Builder
	for _, i := range issues {
		b.WriteString(i.String())
		b.WriteString("\n")
	}
	return b.String()
}

// ----- the open reference set and the example -------------------------

// TestValidate_OpenReferenceSetPasses asserts every manifest in
// catalog/mxl-examples/ and the canonical example validate with no
// SchemaPath: the walker finds the schema by climbing to the repo root.
func TestValidate_OpenReferenceSetPasses(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "catalog", "mxl-examples", "*.manifest.airchain.yaml"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) < 6 {
		t.Fatalf("expected at least 6 manifests in catalog/mxl-examples, got %d", len(files))
	}
	files = append(files, filepath.Join(repoRoot(t), "docs", "spec", "examples", "test-pattern.node.airchain.yaml"))
	for _, f := range files {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			res := mustValid(t, f, validate.Options{})
			if res.ManifestVersion != validate.ManifestVersion {
				t.Errorf("ManifestVersion = %q, want %q", res.ManifestVersion, validate.ManifestVersion)
			}
		})
	}
}

func TestValidate_MinimalFixture(t *testing.T) {
	abs, err := filepath.Abs("../../testdata/valid/minimal.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	mustValid(t, abs, pinned(t))
}

func TestValidate_InvalidFixtures(t *testing.T) {
	files, err := filepath.Glob("../../testdata/invalid/*.yaml")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no invalid fixtures found")
	}
	for _, f := range files {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			mustInvalid(t, f, pinned(t))
		})
	}
}

// ----- the version marker ----------------------------------------------

func TestValidate_ManifestVersion(t *testing.T) {
	cases := map[string]struct {
		line    string
		wantMsg string
	}{
		"older version": {"  manifestVersion: \"0.1.4\"\n", `unsupported metadata.manifestVersion "0.1.4"`},
		"newer version": {"  manifestVersion: \"0.2\"\n", `unsupported metadata.manifestVersion "0.2"`},
		"unquoted":      {"  manifestVersion: 0.1\n", "must be the quoted string"},
		"absent":        {"", "manifestVersion"},
	}
	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			doc := "" +
				"apiVersion: airchain.io/v1\n" +
				"kind: Node\n" +
				"metadata:\n" +
				"  name: fixture\n" +
				"  version: 1.0.0\n" +
				tc.line +
				"  publisher: acme\n" +
				"spec:\n" +
				"  role: utility\n" +
				"  provisioning:\n" +
				"    type: container\n" +
				"    image: registry.example.com/x:1.0.0\n"
			for _, opts := range []validate.Options{{SearchDir: repoRoot(t)}, pinned(t)} {
				res := mustInvalid(t, writeDoc(t, doc), opts)
				if !strings.Contains(joinIssues(res.Issues), tc.wantMsg) {
					t.Errorf("expected %q in issues, got:\n%s", tc.wantMsg, joinIssues(res.Issues))
				}
			}
		})
	}
}

func TestDeclaredManifestVersion(t *testing.T) {
	if v, err := validate.DeclaredManifestVersion(map[string]any{"metadata": map[string]any{}}); v != "" || err != nil {
		t.Errorf("absent: got %q, %v", v, err)
	}
	if v, err := validate.DeclaredManifestVersion(map[string]any{"metadata": map[string]any{"manifestVersion": "0.1"}}); v != "0.1" || err != nil {
		t.Errorf("declared: got %q, %v", v, err)
	}
	if _, err := validate.DeclaredManifestVersion(map[string]any{"metadata": map[string]any{"manifestVersion": 0.1}}); err == nil {
		t.Error("float: expected an error")
	}
}

// ----- media types -----------------------------------------------------

func TestValidate_MediaTypes(t *testing.T) {
	port := func(media string) string {
		return "  outputs:\n    - id: out\n      media: " + media + "\n"
	}
	valid := map[string]string{
		"video/v210":     "{type: video/v210}",
		"video/v210a":    "{type: video/v210a}",
		"audio/float32":  "{type: audio/float32}",
		"video/smpte291": "{type: video/smpte291}",
		"vendor type":    "{type: application/x-acme-telemetry, flowType: data, requiresSdkExtension: acme-mxl-vlg/1}",
		"vendor urn":     "{type: \"urn:x-acme:format:splat\", flowType: data, requiresSdkExtension: acme-mxl-vlg/1}",
		"event smpte":    "{type: \"event/smpte:000101\", flowType: event}",
		"event vendor":   "{type: \"event/x-acme:cue\"}",
	}
	for name, media := range valid {
		media := media
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, "", port(media)), pinned(t))
		})
	}
	invalid := map[string]string{
		"video/uncompressed":                "{type: video/uncompressed, flowType: video}",
		"audio/pcm":                         "{type: audio/pcm, flowType: audio}",
		"ancillary/st291":                   "{type: ancillary/st291, flowType: ancillary}",
		"data/json":                         "{type: data/json, flowType: data}",
		"data/binary":                       "{type: data/binary, flowType: data}",
		"vendor type without sdk extension": "{type: application/x-acme-telemetry, flowType: data}",
		"vendor type without flowType":      "{type: application/x-acme-telemetry, requiresSdkExtension: acme-mxl-vlg/1}",
		"event with a non-event flowType":   "{type: \"event/x-acme:cue\", flowType: data}",
		"unregistered string":               "{type: video/h264}",
	}
	for name, media := range invalid {
		media := media
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, "", port(media)), pinned(t))
		})
	}
}

// ----- metadata blocks -------------------------------------------------

func TestValidate_MetadataLicense(t *testing.T) {
	valid := map[string]string{
		"spdx string":       "  license: Apache-2.0\n",
		"free":              "  license:\n    kind: free\n",
		"commercial":        "  license:\n    kind: commercial\n    terms_url: https://example.com/terms\n    contact: licensing@example.com\n",
		"commercial mailto": "  license:\n    kind: commercial\n    contact: \"mailto:licensing@example.com\"\n",
		"unspecified":       "  license:\n    kind: unspecified\n",
	}
	for name, block := range valid {
		block := block
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, block, ""), pinned(t))
		})
	}
	invalid := map[string]string{
		"bad kind":     "  license:\n    kind: paid-tier\n",
		"missing kind": "  license:\n    summary: no kind\n",
		"long summary": "  license:\n    kind: free\n    summary: \"" + strings.Repeat("x", 201) + "\"\n",
		"unknown key":  "  license:\n    kind: free\n    price: 10\n",
	}
	for name, block := range invalid {
		block := block
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, block, ""), pinned(t))
		})
	}
}

func TestValidate_MetadataImage(t *testing.T) {
	mustValid(t, fixture(t, "  image:\n    ref: acme/fixture:1.0.0\n", ""), pinned(t))
	mustValid(t, fixture(t, "  image:\n    ref: acme/fixture:1.0.0-rc.1\n", ""), pinned(t))
	for name, block := range map[string]string{
		"uppercase publisher": "  image:\n    ref: Acme/fixture:1.0.0\n",
		"no version":          "  image:\n    ref: acme/fixture\n",
		"no publisher":        "  image:\n    ref: fixture:1.0.0\n",
		"missing ref":         "  image: {}\n",
	} {
		block := block
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, block, ""), pinned(t))
		})
	}
}

// TestValidate_MetadataDeprecated covers the publisher's deprecation
// block: since, reason and replacement are required, and the block is
// closed (retiredIn is not a field; airchain-spec rule 14 refuses any
// deprecated ref in a new or edited file).
func TestValidate_MetadataDeprecated(t *testing.T) {
	ok := "  deprecated:\n" +
		"    since: \"2026-08-17\"\n" +
		"    reason: ST 2110 egress is a transport bridge, not a media function.\n" +
		"    replacement: \"spec.sinks[] entry with kind: nmos-receiver\"\n"
	mustValid(t, fixture(t, ok, ""), pinned(t))
	for name, block := range map[string]string{
		"retiredIn":           ok + "    retiredIn: \"0.1\"\n",
		"missing replacement": "  deprecated:\n    since: \"2026-08-17\"\n    reason: Because.\n",
		"missing reason":      "  deprecated:\n    since: \"2026-08-17\"\n    replacement: acme/other\n",
	} {
		block := block
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, block, ""), pinned(t))
		})
	}
}

// ----- spec blocks -----------------------------------------------------

func TestValidate_NonUtilityRoleNeedsMXL(t *testing.T) {
	doc := func(integrations string) string {
		return "" +
			"apiVersion: airchain.io/v1\n" +
			"kind: Node\n" +
			"metadata:\n" +
			"  name: fixture\n" +
			"  version: 1.0.0\n" +
			"  manifestVersion: \"0.1\"\n" +
			"  publisher: acme\n" +
			"spec:\n" +
			"  role: transform\n" +
			"  provisioning:\n" +
			"    type: container\n" +
			"    image: registry.example.com/x:1.0.0\n" +
			integrations
	}
	for name, integ := range map[string]string{
		"absent":           "",
		"unsupported":      "  integrations:\n    mxl:\n      supported: false\n",
		"scalar role":      "  integrations:\n    mxl:\n      role: reader\n      flowTypes: [video]\n",
		"hyphenated role":  "  integrations:\n    mxl:\n      role: [reader-writer]\n      flowTypes: [video]\n",
		"missing flowType": "  integrations:\n    mxl:\n      role: [reader]\n",
	} {
		integ := integ
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, doc(integ)), pinned(t))
		})
	}
	mustValid(t, writeDoc(t, doc("  integrations:\n    mxl:\n      role: [reader, writer]\n      flowTypes: [video]\n      domain: {env: MXL_DOMAIN}\n")), pinned(t))
}

func TestValidate_Entitlement(t *testing.T) {
	mustValid(t, fixture(t, "", "  license:\n    entitlement:\n      model: none\n"), pinned(t))
	mustInvalid(t, fixture(t, "", "  license:\n    tier: tier0\n"), pinned(t))
	mustInvalid(t, fixture(t, "", "  license:\n    entitlement:\n      model: byol\n"), pinned(t))
}

func TestValidate_Lifecycle(t *testing.T) {
	mustValid(t, fixture(t, "", "  lifecycle:\n    startup: {typicalSeconds: 2, maxSeconds: 10, readinessSignal: first frame}\n    shutdown: {graceful: true, typicalSeconds: 1, signal: SIGTERM}\n"), pinned(t))
	mustInvalid(t, fixture(t, "", "  lifecycle:\n    shutdown: {signal: SIGKILL}\n"), pinned(t))
}

func TestValidate_HealthShape(t *testing.T) {
	mustValid(t, fixture(t, "", "  health:\n    probes:\n      - {kind: liveness, type: http, path: /healthz, port: 8080}\n    metrics:\n      - {id: frames_total, type: counter, source: {transport: json-field, locator: \"GET /healthz frames\"}}\n"), pinned(t))
	for name, block := range map[string]string{
		"http probe without path": "  health:\n    probes:\n      - {kind: liveness, type: http, port: 8080}\n",
		"process probe type":      "  health:\n    probes:\n      - {kind: liveness, type: process}\n",
		"metrics outside health":  "  metrics:\n    - {id: m, type: counter}\n",
	} {
		block := block
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, "", block), pinned(t))
		})
	}
}

// ----- line pointers ---------------------------------------------------

func TestValidate_LinePointers(t *testing.T) {
	for _, name := range []string{"bad-yaml-syntax.yaml", "bad-role-enum.yaml"} {
		name := name
		t.Run(name, func(t *testing.T) {
			abs, err := filepath.Abs(filepath.Join("../../testdata/invalid", name))
			if err != nil {
				t.Fatalf("abs: %v", err)
			}
			res := mustInvalid(t, abs, pinned(t))
			for _, iss := range res.Issues {
				if iss.Line > 0 {
					return
				}
			}
			t.Fatalf("expected an issue with a line pointer; got %v", res.Issues)
		})
	}
}

// ----- schema discovery ------------------------------------------------

func TestFindSchemaPath(t *testing.T) {
	cat := filepath.Join(repoRoot(t), "catalog", "mxl-examples")
	if got, want := validate.FindSchemaPath(cat), schemaPath(t); got != want {
		t.Errorf("FindSchemaPath(%s) = %q, want %q", cat, got, want)
	}
	if got := validate.FindSchemaRoot(cat); got != repoRoot(t) {
		t.Errorf("FindSchemaRoot(%s) = %q, want %q", cat, got, repoRoot(t))
	}
	if got := validate.FindSchemaPath(t.TempDir()); got != "" {
		t.Errorf("expected no schema under a temp dir, got %q", got)
	}
}

// TestValidate_SearchDirResolvesManifestOutsideRepo: a manifest in a
// temp dir finds the schema through Options.SearchDir.
func TestValidate_SearchDirResolvesManifestOutsideRepo(t *testing.T) {
	mustValid(t, fixture(t, "", ""), validate.Options{SearchDir: repoRoot(t)})
}

func TestValidate_ErrorOnMissingSchema(t *testing.T) {
	if _, err := validate.File(fixture(t, "", ""), validate.Options{}); err == nil {
		t.Fatal("expected an error when no schema can be located")
	}
	if _, err := validate.File(fixture(t, "", ""), validate.Options{SchemaPath: filepath.Join(t.TempDir(), "nope.json")}); err == nil {
		t.Fatal("expected an error for a missing --schema-path")
	}
}

func TestValidate_ErrorOnMissingFile(t *testing.T) {
	if _, err := validate.File(filepath.Join(t.TempDir(), "absent.yaml"), pinned(t)); err == nil {
		t.Fatal("expected an error for a missing manifest")
	}
}
