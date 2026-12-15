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
	return filepath.Join(repoRoot(t), "docs", "spec", "node-manifest.schema.json")
}

// The ports and the integrations block that complete the skeleton in
// manifest. Every node declares integrations.mxl and integrations.nmos;
// fixtureNMOS is the smallest nmos block, and a test that adds to it
// appends keys at the same indent.
const (
	fixtureInputs       = "  inputs:\n    - id: in\n      media: {type: video/v210}\n"
	fixtureOutputs      = "  outputs:\n    - id: out\n      media: {type: video/v210}\n"
	fixtureMXL          = "  integrations:\n    mxl:\n      role: [writer]\n      flowTypes: [video]\n"
	fixtureNMOS         = "    nmos:\n      endpoint: {port: 8080}\n"
	fixtureIntegrations = fixtureMXL + fixtureNMOS
)

// manifest returns a node manifest: fixed valid metadata plus
// metadataExtra, then a spec with the given role, a provisioning block
// and specLines. specLines follows the provisioning block, so it may
// extend it; it supplies the ports and the integrations block.
func manifest(role, metadataExtra, specLines string) string {
	return "" +
		"apiVersion: airchain.io/v1\n" +
		"kind: Node\n" +
		"metadata:\n" +
		"  name: fixture\n" +
		"  version: 1.0.0\n" +
		"  manifestVersion: \"0.1\"\n" +
		"  publisher: acme\n" +
		"  ref: acme/fixture\n" +
		metadataExtra +
		"spec:\n" +
		"  role: " + role + "\n" +
		"  provisioning:\n" +
		"    type: container\n" +
		"    image: registry.example.com/x:1.0.0\n" +
		specLines
}

// fixture writes a manifest built from a fixed valid generator-node
// skeleton (one video output, the MXL block) plus extra metadata and
// spec lines, and returns its path. The temp dir is outside the repo,
// which the built-in schemas do not mind.
func fixture(t *testing.T, metadataExtra, specExtra string) string {
	t.Helper()
	return writeDoc(t, manifest("generator", metadataExtra, specExtra+fixtureOutputs+fixtureIntegrations))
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
// catalog/example/ and the canonical example validate with no
// SchemaPath, against the built-in schemas.
func TestValidate_OpenReferenceSetPasses(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "catalog", "example", "*.manifest.airchain.yaml"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) < 4 {
		t.Fatalf("expected at least 4 manifests in catalog/example, got %d", len(files))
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

// TestValidate_OpenReferenceAirchainsPass asserts every airchain file in
// catalog/example/ validates against the chain schema and carries the
// metadata a registry requires on a published airchain.
func TestValidate_OpenReferenceAirchainsPass(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "catalog", "example", "*.airchain"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) < 2 {
		t.Fatalf("expected at least 2 airchain files in catalog/example, got %d", len(files))
	}
	for _, f := range files {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			res := mustValid(t, f, validate.Options{})
			if res.Kind != validate.KindAirchain {
				t.Errorf("kind = %q, want %q", res.Kind, validate.KindAirchain)
			}
			if missing := validate.MissingPublishMetadata(res.Decoded); len(missing) != 0 {
				t.Errorf("missing publish metadata: %v", missing)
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
				"  ref: acme/fixture\n" +
				"spec:\n" +
				"  role: generator\n" +
				"  provisioning:\n" +
				"    type: container\n" +
				"    image: registry.example.com/x:1.0.0\n" +
				fixtureOutputs + fixtureIntegrations
			for _, opts := range []validate.Options{{}, pinned(t)} {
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
	// One output of the media under test, on a generator that declares
	// every flow type.
	doc := func(media string) string {
		return manifest("generator", "", ""+
			"  outputs:\n    - id: out\n      media: "+media+"\n"+
			"  integrations:\n    mxl:\n      role: [writer]\n      flowTypes: [video, audio, ancillary, data, event]\n"+fixtureNMOS)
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
			mustValid(t, writeDoc(t, doc(media)), pinned(t))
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
			mustInvalid(t, writeDoc(t, doc(media)), pinned(t))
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
// closed (airchain-spec rule 12 refuses any deprecated ref in a new or
// edited file).
func TestValidate_MetadataDeprecated(t *testing.T) {
	ok := "  deprecated:\n" +
		"    since: \"2026-08-17\"\n" +
		"    reason: Superseded by a sender that supports ST 2022-7 and audio.\n" +
		"    replacement: \"acme/st2110-send with mode: sender\"\n"
	mustValid(t, fixture(t, ok, ""), pinned(t))
	for name, block := range map[string]string{
		"unknown key":         ok + "    until: \"2027-01-01\"\n",
		"missing replacement": "  deprecated:\n    since: \"2026-08-17\"\n    reason: Because.\n",
		"missing reason":      "  deprecated:\n    since: \"2026-08-17\"\n    replacement: acme/other\n",
	} {
		block := block
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, block, ""), pinned(t))
		})
	}
}

// metadata.ref is required and has the form <publisher>/<name>.
func TestValidate_MetadataRef(t *testing.T) {
	doc := func(refLine string) string {
		return "" +
			"apiVersion: airchain.io/v1\n" +
			"kind: Node\n" +
			"metadata:\n" +
			"  name: fixture\n" +
			"  version: 1.0.0\n" +
			"  manifestVersion: \"0.1\"\n" +
			"  publisher: acme\n" +
			refLine +
			"spec:\n" +
			"  role: generator\n" +
			"  provisioning:\n" +
			"    type: container\n" +
			"    image: registry.example.com/x:1.0.0\n" +
			fixtureOutputs + fixtureIntegrations
	}
	mustValid(t, writeDoc(t, doc("  ref: acme/fixture\n")), pinned(t))
	res := mustInvalid(t, writeDoc(t, doc("")), pinned(t))
	if !strings.Contains(joinIssues(res.Issues), "'ref'") {
		t.Errorf("expected the missing ref to be named, got:\n%s", joinIssues(res.Issues))
	}
	for name, line := range map[string]string{
		"no publisher":     "  ref: fixture\n",
		"uppercase":        "  ref: Acme/fixture\n",
		"with a version":   "  ref: acme/fixture@1.0.0\n",
		"not a string":     "  ref: 42\n",
		"three components": "  ref: acme/media/fixture\n",
	} {
		line := line
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, doc(line)), pinned(t))
		})
	}
}

// ----- spec blocks -----------------------------------------------------

// Every node reads or writes MXL flows, so every role declares
// integrations.mxl with supported true or absent, a role array and
// flowTypes.
func TestValidate_EveryNodeNeedsMXL(t *testing.T) {
	doc := func(integrations string) string {
		return manifest("generator", "", fixtureOutputs+integrations)
	}
	for name, integ := range map[string]string{
		"absent":           "",
		"no mxl block":     "  integrations:\n" + fixtureNMOS,
		"unsupported":      "  integrations:\n    mxl:\n      supported: false\n      role: [writer]\n      flowTypes: [video]\n" + fixtureNMOS,
		"scalar role":      "  integrations:\n    mxl:\n      role: writer\n      flowTypes: [video]\n" + fixtureNMOS,
		"hyphenated role":  "  integrations:\n    mxl:\n      role: [reader-writer]\n      flowTypes: [video]\n" + fixtureNMOS,
		"missing role":     "  integrations:\n    mxl:\n      flowTypes: [video]\n" + fixtureNMOS,
		"missing flowType": "  integrations:\n    mxl:\n      role: [writer]\n" + fixtureNMOS,
	} {
		integ := integ
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, doc(integ)), pinned(t))
		})
	}
	mustValid(t, writeDoc(t, doc("  integrations:\n    mxl:\n      role: [writer]\n      flowTypes: [video]\n      domain: {env: MXL_DOMAIN}\n"+fixtureNMOS)), pinned(t))
	mustValid(t, writeDoc(t, doc("  integrations:\n    mxl:\n      supported: true\n      role: [writer]\n      flowTypes: [video]\n"+fixtureNMOS)), pinned(t))
	// The Domain's UUID is read from domain_def.json by every node, so
	// the domain block has no field for it.
	mustInvalid(t, writeDoc(t, doc("  integrations:\n    mxl:\n      role: [writer]\n      flowTypes: [video]\n      domain: {readsDomainDefinition: true}\n"+fixtureNMOS)), pinned(t))
}

// A platform takes every node live over NMOS, so every node declares
// integrations.nmos with the endpoint its NMOS APIs are served at: a
// port, and the container when a sidecar serves them. The block has no
// flag for what every node does: serving NMOS, implementing BCP-007-03
// and declaring Receiver Capabilities.
func TestValidate_EveryNodeNeedsNMOS(t *testing.T) {
	doc := func(nmos string) string {
		return manifest("generator", "", fixtureOutputs+fixtureMXL+nmos)
	}
	valid := map[string]string{
		"a port":                   "    nmos:\n      endpoint: {port: 8080}\n",
		"a port and a container":   "    nmos:\n      endpoint: {port: 3212, container: nmos-agent}\n",
		"a vendor key in endpoint": "    nmos:\n      endpoint: {port: 8080, x-acme-tls: false}\n",
		"versions stated":          "    nmos:\n      endpoint: {port: 8080}\n      is04: {version: \">=1.3\"}\n      is05: {version: \">=1.2\"}\n",
	}
	for name, nmos := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, writeDoc(t, doc(nmos)), pinned(t))
		})
	}
	invalid := map[string]string{
		"no nmos block":               "",
		"an empty nmos block":         "    nmos: {}\n",
		"no endpoint":                 "    nmos:\n      is04: {version: \">=1.3\"}\n",
		"endpoint without a port":     "    nmos:\n      endpoint: {container: nmos-agent}\n",
		"port zero":                   "    nmos:\n      endpoint: {port: 0}\n",
		"port out of range":           "    nmos:\n      endpoint: {port: 70000}\n",
		"port a string":               "    nmos:\n      endpoint: {port: \"8080\"}\n",
		"a path":                      "    nmos:\n      endpoint: {port: 8080, path: /x-nmos}\n",
		"container not an id":         "    nmos:\n      endpoint: {port: 8080, container: NMOS Agent}\n",
		"a bcp00703 flag":             "    nmos:\n      endpoint: {port: 8080}\n      bcp00703: true\n",
		"a receiverCapabilities flag": "    nmos:\n      endpoint: {port: 8080}\n      receiverCapabilities: false\n",
	}
	for name, nmos := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, doc(nmos)), pinned(t))
		})
	}
}

// TestValidate_RolePorts covers the ports each role declares
// (node-manifest section 1.1): a source at least one output; a
// generator at least one output and no input; a transform at least one
// input and at least one output; a sink at least one input and no
// output. An empty array declares no port.
func TestValidate_RolePorts(t *testing.T) {
	const (
		in       = fixtureInputs
		out      = fixtureOutputs
		emptyIn  = "  inputs: []\n"
		emptyOut = "  outputs: []\n"
		mxl      = "  integrations:\n    mxl:\n      role: [reader, writer]\n      flowTypes: [video]\n" + fixtureNMOS
	)
	cases := []struct {
		role, name, ports string
		valid             bool
	}{
		{"source", "an output", out, true},
		{"source", "an output and a return-feed input", in + out, true},
		{"source", "no ports", "", false},
		{"source", "an input only", in, false},
		{"source", "empty outputs", emptyOut, false},

		{"generator", "an output", out, true},
		{"generator", "an output and empty inputs", emptyIn + out, true},
		{"generator", "an input and an output", in + out, false},
		{"generator", "no ports", "", false},
		{"generator", "empty outputs", emptyOut, false},

		{"transform", "an input and an output", in + out, true},
		{"transform", "an input only", in, false},
		{"transform", "an output only", out, false},
		{"transform", "empty inputs", emptyIn + out, false},
		{"transform", "empty outputs", in + emptyOut, false},

		{"sink", "an input", in, true},
		{"sink", "an input and empty outputs", in + emptyOut, true},
		{"sink", "an input and an output", in + out, false},
		{"sink", "no ports", "", false},
		{"sink", "empty inputs", emptyIn, false},
	}
	for _, c := range cases {
		c := c
		t.Run(c.role+"/"+c.name, func(t *testing.T) {
			path := writeDoc(t, manifest(c.role, "", c.ports+mxl))
			if c.valid {
				mustValid(t, path, pinned(t))
			} else {
				mustInvalid(t, path, pinned(t))
			}
		})
	}
}

func TestValidate_Entitlement(t *testing.T) {
	mustValid(t, fixture(t, "", "  license:\n    entitlement:\n      model: none\n"), pinned(t))
	mustInvalid(t, fixture(t, "", "  license:\n    tier: tier0\n"), pinned(t))
	// byol: the manifest states the secret's format; where the secret
	// is kept is the platform's business, so a path is rejected.
	mustValid(t, fixture(t, "", "  license:\n    entitlement:\n      model: byol\n"), pinned(t))
	mustValid(t, fixture(t, "", "  license:\n    entitlement:\n      model: byol\n      byol:\n        secretRef: {format: jwt}\n"), pinned(t))
	mustInvalid(t, fixture(t, "", "  license:\n    entitlement:\n      model: byol\n      byol:\n        secretRef: {path: /run/secrets/licence}\n"), pinned(t))
}

func TestValidate_Lifecycle(t *testing.T) {
	mustValid(t, fixture(t, "", "  lifecycle:\n    startup: {typicalSeconds: 2, maxSeconds: 10, readinessSignal: first frame}\n    shutdown: {graceful: true, typicalSeconds: 1, signal: SIGTERM}\n"), pinned(t))
	mustInvalid(t, fixture(t, "", "  lifecycle:\n    shutdown: {signal: SIGKILL}\n"), pinned(t))
}

// An IS-12 control block describes one object of the node's own control
// API and names its role path, by which the object is addressed. Other
// keys stay open.
func TestValidate_IS12ControlBlocks(t *testing.T) {
	doc := func(entry string) string {
		return manifest("generator", "", fixtureOutputs+fixtureIntegrations+
			"      is12:\n        supported: true\n        controlBlocks:\n"+entry)
	}
	mustValid(t, writeDoc(t, doc("          - role: switcher.me1\n            classId: 1.2.1\n            label: Mix effect 1\n            properties:\n              - {name: programInput, bindsConfig: programme_input, dataType: NcUint16}\n")), pinned(t))
	for name, entry := range map[string]string{
		"no role":                 "          - label: Mix effect 1\n",
		"role with a space":       "          - role: mix effect\n",
		"class id not dotted":     "          - {role: me1, classId: mixer}\n",
		"property without name":   "          - role: me1\n            properties:\n              - {bindsConfig: programme_input}\n",
		"binding not a config id": "          - role: me1\n            properties:\n              - {name: programInput, bindsConfig: Programme-Input}\n",
	} {
		entry := entry
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, doc(entry)), pinned(t))
		})
	}
}

// The operator surface declares the GUI a container of the node serves:
// a port, a path that begins with "/", and optionally the sidecar that
// serves it. The block and the gui object are closed.
func TestValidate_OperatorSurface(t *testing.T) {
	gui := func(body string) string {
		return "  operatorSurface:\n    gui:\n" + body
	}
	sidecar := "    sidecars:\n      - {id: panel, image: registry.example.com/panel:1.0.0, purpose: Serves the operator GUI.}\n"
	valid := map[string]string{
		"port only":         gui("      port: 8080\n"),
		"port and path":     gui("      port: 8080\n      path: /panel/\n"),
		"served by sidecar": sidecar + gui("      port: 8443\n      path: /\n      container: panel\n      description: Switcher panel.\n"),
		"vendor key":        gui("      port: 8080\n      x-acme-theme: dark\n"),
	}
	for name, block := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, "", block), pinned(t))
		})
	}
	invalid := map[string]string{
		"port 0":                     gui("      port: 0\n"),
		"port above 65535":           gui("      port: 65536\n"),
		"port as a string":           gui("      port: \"8080\"\n"),
		"no port":                    gui("      path: /panel/\n"),
		"path without leading slash": gui("      port: 8080\n      path: panel/\n"),
		"container not an id":        gui("      port: 8080\n      container: Panel_1\n"),
		"unknown key in gui":         gui("      port: 8080\n      url: http://localhost:8080/\n"),
		"unknown key in the block":   "  operatorSurface:\n    api: {port: 9000}\n",
	}
	for name, block := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, "", block), pinned(t))
		})
	}
}

// A node that has settings declares the endpoint the platform pushes
// them to: a port, a path that begins with "/" and optionally the
// sidecar that serves it. The schema requires the block whenever
// spec.config has at least one entry. The block is closed.
func TestValidate_SettingsEndpoint(t *testing.T) {
	const config = "  config:\n    - {id: gain_db, type: number, default: 0}\n"
	endpoint := func(body string) string {
		return "  settingsEndpoint:\n" + body
	}
	sidecar := "    sidecars:\n      - {id: control, image: registry.example.com/control:1.0.0, purpose: Serves the settings endpoint.}\n"
	valid := map[string]string{
		"settings and a port":         config + endpoint("    port: 8080\n"),
		"settings, port and path":     config + endpoint("    port: 8080\n    path: /settings\n"),
		"a path of the node's choice": config + endpoint("    port: 8080\n    path: /api/v1/settings\n"),
		"served by a sidecar":         sidecar + config + endpoint("    port: 9090\n    container: control\n"),
		"vendor key":                  config + endpoint("    port: 8080\n    x-acme-timeout-ms: 500\n"),
		"no settings, no endpoint":    "",
		"empty config, no endpoint":   "  config: []\n",
	}
	for name, block := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, "", block), pinned(t))
		})
	}
	invalid := map[string]string{
		"settings without an endpoint": config,
		"port 0":                       config + endpoint("    port: 0\n"),
		"port above 65535":             config + endpoint("    port: 65536\n"),
		"port as a string":             config + endpoint("    port: \"8080\"\n"),
		"no port":                      config + endpoint("    path: /settings\n"),
		"path without leading slash":   config + endpoint("    port: 8080\n    path: settings\n"),
		"container not an id":          config + endpoint("    port: 8080\n    container: Control_1\n"),
		"unknown key":                  config + endpoint("    port: 8080\n    method: POST\n"),
	}
	for name, block := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, "", block), pinned(t))
		})
	}
	res := mustInvalid(t, fixture(t, "", config), pinned(t))
	if !strings.Contains(joinIssues(res.Issues), "'settingsEndpoint'") {
		t.Errorf("expected the missing settingsEndpoint to be named, got:\n%s", joinIssues(res.Issues))
	}
}

// A listener is a port, or a contiguous range of ports, that a
// container of the node listens on for media or signalling from outside
// the platform: an id, tcp or udp, the port inside the container and a
// description. Entries are closed.
func TestValidate_Listeners(t *testing.T) {
	listeners := func(entry string) string {
		return "  listeners:\n    - " + entry + "\n"
	}
	sidecar := "    sidecars:\n      - {id: signalling, image: registry.example.com/signalling:1.0.0, purpose: Terminates guest signalling.}\n"
	valid := map[string]string{
		"udp port":               listeners("{id: srt, protocol: udp, port: 9000, description: SRT listener.}"),
		"tcp port":               listeners("{id: rtmp, protocol: tcp, port: 1935, description: RTMP ingest.}"),
		"a range":                listeners("{id: media, protocol: udp, port: 50000, endPort: 50099, description: Guest media.}"),
		"in a sidecar":           sidecar + listeners("{id: signalling, protocol: tcp, port: 8443, container: signalling, description: Guest signalling.}"),
		"vendor key":             listeners("{id: srt, protocol: udp, port: 9000, description: SRT listener., x-acme-dscp: 46}"),
		"two listeners":          "  listeners:\n    - {id: srt, protocol: udp, port: 9000, description: SRT listener.}\n    - {id: rtmp, protocol: tcp, port: 1935, description: RTMP ingest.}\n",
		"an empty list":          "  listeners: []\n",
		"the highest port":       listeners("{id: srt, protocol: udp, port: 65535, description: SRT listener.}"),
		"hyphenated id":          listeners("{id: srt-backup, protocol: udp, port: 9001, description: Backup SRT listener.}"),
		"listeners beside a GUI": "  operatorSurface:\n    gui: {port: 8080}\n" + listeners("{id: srt, protocol: udp, port: 9000, description: SRT listener.}"),
	}
	for name, block := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, "", block), pinned(t))
		})
	}
	invalid := map[string]string{
		"no id":               listeners("{protocol: udp, port: 9000, description: SRT listener.}"),
		"id not an id":        listeners("{id: SRT_1, protocol: udp, port: 9000, description: SRT listener.}"),
		"no protocol":         listeners("{id: srt, port: 9000, description: SRT listener.}"),
		"protocol sctp":       listeners("{id: srt, protocol: sctp, port: 9000, description: SRT listener.}"),
		"protocol uppercase":  listeners("{id: srt, protocol: UDP, port: 9000, description: SRT listener.}"),
		"no port":             listeners("{id: srt, protocol: udp, description: SRT listener.}"),
		"port 0":              listeners("{id: srt, protocol: udp, port: 0, description: SRT listener.}"),
		"port above 65535":    listeners("{id: srt, protocol: udp, port: 65536, description: SRT listener.}"),
		"port as a string":    listeners("{id: srt, protocol: udp, port: \"9000\", description: SRT listener.}"),
		"endPort above 65535": listeners("{id: media, protocol: udp, port: 50000, endPort: 70000, description: Guest media.}"),
		"no description":      listeners("{id: srt, protocol: udp, port: 9000}"),
		"empty description":   listeners("{id: srt, protocol: udp, port: 9000, description: \"\"}"),
		"container not an id": listeners("{id: srt, protocol: udp, port: 9000, container: Side_1, description: SRT listener.}"),
		"unknown key":         listeners("{id: srt, protocol: udp, port: 9000, hostPort: 9000, description: SRT listener.}"),
		"not a list":          "  listeners: {id: srt, protocol: udp, port: 9000, description: SRT listener.}\n",
	}
	for name, block := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, "", block), pinned(t))
		})
	}
}

// A storage entry is a directory the platform provides: an id, an
// absolute mount path, the access the node needs and a description.
// Entries are closed.
func TestValidate_Storage(t *testing.T) {
	storage := func(entry string) string {
		return "  storage:\n    - " + entry + "\n"
	}
	sidecar := "    sidecars:\n      - {id: indexer, image: registry.example.com/indexer:1.0.0, purpose: Indexes the recordings.}\n"
	valid := map[string]string{
		"read":         storage("{id: media, mountPath: /media, access: read, description: Media files to play.}"),
		"write":        storage("{id: recordings, mountPath: /recordings, access: write, description: Recorded files.}"),
		"read-write":   storage("{id: graphics, mountPath: /var/lib/graphics, access: read-write, description: Graphics packages.}"),
		"in a sidecar": sidecar + storage("{id: recordings, mountPath: /recordings, access: read, container: indexer, description: Recorded files.}"),
		"vendor key":   storage("{id: media, mountPath: /media, access: read, description: Media files to play., x-acme-class: fast}"),
		"two entries":  "  storage:\n    - {id: media, mountPath: /media, access: read, description: Media files to play.}\n    - {id: recordings, mountPath: /recordings, access: write, description: Recorded files.}\n",
		"beside a runtime package": "  runtimePackages:\n    - {id: weights, kind: volume, ref: registry.example.com/w:2.0.0, mountPath: /models}\n" +
			storage("{id: media, mountPath: /media, access: read, description: Media files to play.}"),
	}
	for name, block := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, "", block), pinned(t))
		})
	}
	invalid := map[string]string{
		"no id":               storage("{mountPath: /media, access: read, description: Media files to play.}"),
		"id not an id":        storage("{id: Media_1, mountPath: /media, access: read, description: Media files to play.}"),
		"no mountPath":        storage("{id: media, access: read, description: Media files to play.}"),
		"relative mountPath":  storage("{id: media, mountPath: media, access: read, description: Media files to play.}"),
		"no access":           storage("{id: media, mountPath: /media, description: Media files to play.}"),
		"access rw":           storage("{id: media, mountPath: /media, access: rw, description: Media files to play.}"),
		"access readwrite":    storage("{id: media, mountPath: /media, access: readwrite, description: Media files to play.}"),
		"no description":      storage("{id: media, mountPath: /media, access: read}"),
		"empty description":   storage("{id: media, mountPath: /media, access: read, description: \"\"}"),
		"container not an id": storage("{id: media, mountPath: /media, access: read, container: Side_1, description: Media files to play.}"),
		"unknown key":         storage("{id: media, mountPath: /media, access: read, size: 10Gi, description: Media files to play.}"),
		"not a list":          "  storage: {id: media, mountPath: /media, access: read, description: Media files to play.}\n",
	}
	for name, block := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, "", block), pinned(t))
		})
	}
}

// integrations.nmos types the interfaces a node declares beside IS-04
// and IS-05: is07, is08 and is11, each present only when the node
// supports it and each with a version, and the bcp008 receiver and
// sender status monitors. The objects are closed.
func TestValidate_NMOSInterfaces(t *testing.T) {
	nmos := func(body string) string {
		return fixtureOutputs + fixtureIntegrations + body
	}
	doc := func(body string) string {
		return manifest("generator", "", nmos(body))
	}
	valid := map[string]string{
		"is04 and is05 alone":  "      is04: {version: \">=1.3\"}\n      is05: {version: \">=1.2\"}\n",
		"is07":                 "      is07: {version: \">=1.0\"}\n",
		"is08":                 "      is08: {version: \">=1.0\"}\n",
		"is11":                 "      is11: {version: \">=1.0\"}\n",
		"all three":            "      is07: {version: \">=1.0\"}\n      is08: {version: \">=1.0\"}\n      is11: {version: \">=1.0\"}\n",
		"bcp008 receiver":      "      bcp008: {receiver: true}\n",
		"bcp008 sender":        "      bcp008: {sender: true}\n",
		"bcp008 both":          "      bcp008: {receiver: true, sender: false}\n",
		"bcp008 empty":         "      bcp008: {}\n",
		"vendor key in is07":   "      is07: {version: \">=1.0\", x-acme-transport: mqtt}\n",
		"vendor key in bcp008": "      bcp008: {receiver: true, x-acme-interval-ms: 500}\n",
	}
	for name, body := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, writeDoc(t, doc(body)), pinned(t))
		})
	}
	invalid := map[string]string{
		"is07 without a version":     "      is07: {}\n",
		"is08 without a version":     "      is08: {}\n",
		"is11 without a version":     "      is11: {}\n",
		"is07 as a boolean":          "      is07: true\n",
		"is07 version a number":      "      is07: {version: 1.0}\n",
		"is07 with supported":        "      is07: {version: \">=1.0\", supported: true}\n",
		"is08 unknown key":           "      is08: {version: \">=1.0\", channels: 16}\n",
		"is11 unknown key":           "      is11: {version: \">=1.0\", edid: true}\n",
		"bcp008 as a boolean":        "      bcp008: true\n",
		"bcp008 receiver a string":   "      bcp008: {receiver: \"yes\"}\n",
		"bcp008 unknown key":         "      bcp008: {receiver: true, monitor: true}\n",
		"an interface with no field": "      is09: {version: \">=1.0\"}\n",
	}
	for name, body := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, doc(body)), pinned(t))
		})
	}
}

// A node with an event/* port lists event in
// integrations.mxl.flowTypes, on an input as on an output.
func TestValidate_EventPortNeedsEventFlowType(t *testing.T) {
	const (
		eventOut = "  outputs:\n    - id: cues\n      media: {type: \"event/x-acme:cue\"}\n"
		smpteOut = "  outputs:\n    - id: cues\n      media: {type: \"event/smpte:000101\", flowType: event}\n"
		eventIn  = "  inputs:\n    - id: cues_in\n      media: {type: \"event/x-acme:cue\"}\n"
		videoIn  = fixtureInputs
		videoOut = fixtureOutputs
	)
	mxl := func(role, flowTypes string) string {
		return "  integrations:\n    mxl:\n      role: " + role + "\n      flowTypes: " + flowTypes + "\n" + fixtureNMOS
	}
	cases := []struct {
		name, role, body string
		valid            bool
	}{
		{"event output, event listed", "generator", eventOut + mxl("[writer]", "[event]"), true},
		{"smpte event output, event listed", "generator", smpteOut + mxl("[writer]", "[event]"), true},
		{"event output among others, event listed", "transform", videoIn + eventOut + mxl("[reader, writer]", "[video, event]"), true},
		{"event input, event listed", "transform", eventIn + videoOut + mxl("[reader, writer]", "[video, event]"), true},
		{"event input on a sink, event listed", "sink", eventIn + mxl("[reader]", "[event]"), true},
		{"no event port, event not listed", "transform", videoIn + videoOut + mxl("[reader, writer]", "[video]"), true},
		{"no event port, event listed", "transform", videoIn + videoOut + mxl("[reader, writer]", "[video, event]"), true},

		{"event output, event not listed", "generator", eventOut + mxl("[writer]", "[data]"), false},
		{"smpte event output, event not listed", "generator", smpteOut + mxl("[writer]", "[video]"), false},
		{"event output among others, event not listed", "transform", videoIn + eventOut + mxl("[reader, writer]", "[video]"), false},
		{"event input, event not listed", "transform", eventIn + videoOut + mxl("[reader, writer]", "[video]"), false},
		{"event input on a sink, event not listed", "sink", eventIn + mxl("[reader]", "[data]"), false},
		{"event output, empty flowTypes", "generator", eventOut + mxl("[writer]", "[]"), false},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			path := writeDoc(t, manifest(c.role, "", c.body))
			if c.valid {
				mustValid(t, path, pinned(t))
			} else {
				mustInvalid(t, path, pinned(t))
			}
		})
	}
}

// spec.requires takes the seven well-known values and the vendor form
// x-<vendor>-<feature>, and nothing else.
func TestValidate_Requires(t *testing.T) {
	valid := map[string]string{
		"every well-known value": "  requires: [st2110, ptp, gpu, npu, dpu, fpga, fabrics]\n",
		"vendor value":           "  requires: [x-acme-timecode-bus]\n",
		"both":                   "  requires: [ptp, x-acme-timecode-bus]\n",
		"empty":                  "  requires: []\n",
	}
	for name, block := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, "", block), pinned(t))
		})
	}
	invalid := map[string]string{
		"a value outside the list":  "  requires: [ndi]\n",
		"vendor value, no feature":  "  requires: [x-acme]\n",
		"vendor value, no vendor":   "  requires: [x-timecode]\n",
		"uppercase":                 "  requires: [GPU]\n",
		"a value twice":             "  requires: [gpu, gpu]\n",
		"well-known value prefixed": "  requires: [gpu-nvidia]\n",
	}
	for name, block := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, "", block), pinned(t))
		})
	}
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

// A metric source is fetched from Prometheus or from a JSON field. The
// transport is one of those two; a metric without a source is a
// Prometheus metric named by its id.
func TestValidate_MetricSource(t *testing.T) {
	metric := func(source string) string {
		return "  health:\n    metrics:\n      - {id: frames_total, type: counter" + source + "}\n"
	}
	valid := map[string]string{
		"no source":            metric(""),
		"prometheus":           metric(", source: {transport: prometheus}"),
		"prometheus and name":  metric(", source: {transport: prometheus, locator: node_frames_total}"),
		"json-field":           metric(", source: {transport: json-field, locator: \"GET /healthz frames\"}"),
		"json-field a pointer": metric(", source: {transport: json-field, locator: \"/healthz#/frames\"}"),
	}
	for name, block := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, "", block), pinned(t))
		})
	}
	invalid := map[string]string{
		"statsd":                     metric(", source: {transport: statsd}"),
		"otlp":                       metric(", source: {transport: otlp}"),
		"transport uppercase":        metric(", source: {transport: Prometheus}"),
		"source without a transport": metric(", source: {locator: frames}"),
		"unknown key in source":      metric(", source: {transport: prometheus, interval: 5}"),
	}
	for name, block := range invalid {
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

// ----- the built-in schemas ---------------------------------------------

// TestValidate_OutsideRepo: the built-in schemas validate a document
// that lies outside the repository, from a working directory outside it
// too, and pick the schema by the document's kind.
func TestValidate_OutsideRepo(t *testing.T) {
	chain := filepath.Join(repoRoot(t), "cli", "testdata", "conformance", "base.airchain")
	t.Chdir(t.TempDir())
	mustValid(t, fixture(t, "", ""), validate.Options{})
	raw, err := os.ReadFile(chain)
	if err != nil {
		t.Fatalf("read %s: %v", chain, err)
	}
	if res := mustValid(t, writeDoc(t, string(raw)), validate.Options{}); res.Kind != validate.KindAirchain {
		t.Errorf("kind = %q, want %q", res.Kind, validate.KindAirchain)
	}
}

// TestValidate_ErrorOnMissingSchema: a --schema-path that names no file
// is an error that names the file.
func TestValidate_ErrorOnMissingSchema(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.json")
	_, err := validate.File(fixture(t, "", ""), validate.Options{SchemaPath: missing})
	if err == nil {
		t.Fatal("expected an error for a missing --schema-path")
	}
	if !strings.Contains(err.Error(), missing) {
		t.Errorf("error %q does not name %s", err, missing)
	}
}

func TestValidate_ErrorOnMissingFile(t *testing.T) {
	if _, err := validate.File(filepath.Join(t.TempDir(), "absent.yaml"), pinned(t)); err == nil {
		t.Fatal("expected an error for a missing manifest")
	}
}

// TestValidate_DeclaredContainersAndServices covers the provisioning
// sidecars list, runtime packages described by effect, the
// externalServices list, and the tag-or-digest rule on image refs.
func TestValidate_DeclaredContainersAndServices(t *testing.T) {
	valid := map[string]string{
		"sidecar":           "    sidecars:\n      - {id: agent, image: registry.example.com/agent:1.0.0, purpose: Ships usage counts.}\n",
		"volume package":    "  runtimePackages:\n    - {id: weights, kind: volume, ref: registry.example.com/w:2.0.0, mountPath: /models}\n",
		"prestart package":  "  runtimePackages:\n    - {id: lib, kind: prestart, ref: \"registry.example.com/lib@sha256:" + strings.Repeat("a", 64) + "\", mountPath: /opt/lib}\n",
		"ai-model service":  "  externalServices:\n    - {kind: ai-model, name: m, provider: p, endpoint: e, terms_url: https://example.com/t, purpose: ranks, dataSent: features}\n",
		"telemetry service": "  externalServices:\n    - {kind: telemetry, endpoint: e, purpose: usage, dataSent: counts}\n",
	}
	for name, block := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, fixture(t, "", block), pinned(t))
		})
	}
	invalid := map[string]string{
		"sidecar without purpose":   "    sidecars:\n      - {id: agent, image: registry.example.com/agent:1.0.0}\n",
		"sidecar image without tag": "    sidecars:\n      - {id: agent, image: registry.example.com/agent, purpose: p}\n",
		"old package kind":          "  runtimePackages:\n    - {id: weights, kind: image-volume, ref: registry.example.com/w:2.0.0, mountPath: /models}\n",
		"package without mountPath": "  runtimePackages:\n    - {id: lib, kind: prestart, ref: registry.example.com/lib:1.0.0}\n",
		"package ref without tag":   "  runtimePackages:\n    - {id: weights, kind: volume, ref: \"registry.example.com:5000/w\", mountPath: /models}\n",
		"ai-model without terms":    "  externalServices:\n    - {kind: ai-model, name: m, provider: p, endpoint: e, purpose: ranks, dataSent: features}\n",
		"service without dataSent":  "  externalServices:\n    - {kind: storage, endpoint: e, purpose: p}\n",
		"hostedModels":              "  hostedModels:\n    - {name: m, provider: p, endpoint: e, terms_url: https://example.com/t}\n",
	}
	for name, block := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, fixture(t, "", block), pinned(t))
		})
	}
}

func TestValidate_ChainKinds(t *testing.T) {
	opts := validate.Options{}
	cases := []struct {
		file  string
		kind  string
		valid bool
	}{
		{"docs/spec/examples/studio-b.airchain", "Airchain", true},
		{"docs/spec/examples/source-conditioning.subchain.airchain.yaml", "Subchain", true},
		{"docs/spec/examples/test-pattern.node.airchain.yaml", "Node", true},
		{"cli/testdata/conformance/chains/rule-08-used-by-expanded-id.airchain", "Airchain", false},
	}
	for _, c := range cases {
		res, err := validate.File(filepath.Join(repoRoot(t), c.file), opts)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if res.Kind != c.kind {
			t.Errorf("%s: kind %q, want %q", c.file, res.Kind, c.kind)
		}
		if res.Valid != c.valid {
			t.Errorf("%s: valid=%v, want %v; issues: %v", c.file, res.Valid, c.valid, res.Issues)
		}
	}
}

// instanceChain returns a chain file with one sub-chain instance, cond,
// of a local definition that holds one node and one nested instance.
// instanceExtra is added to cond, innerNodeExtra to the node inside a
// body and nestedExtra to the nested instance.
func instanceChain(instanceExtra, innerNodeExtra, nestedExtra string) string {
	return "" +
		"apiVersion: airchain.io/v1\n" +
		"kind: Airchain\n" +
		"metadata:\n" +
		"  name: fixture\n" +
		"  manifestVersion: \"0.1\"\n" +
		"spec:\n" +
		"  definitions:\n" +
		"    subchains:\n" +
		"      inner:\n" +
		"        inputs:\n" +
		"          - id: video_in\n" +
		"            media: {type: video/v210}\n" +
		"        outputs:\n" +
		"          - id: conformed\n" +
		"            media: {type: video/v210}\n" +
		"        nodes:\n" +
		"          - id: conform\n" +
		"            ref: acme/frame-conform@^1.0.0\n" +
		innerNodeExtra +
		"        connections:\n" +
		"          - {from: $inputs.video_in, to: conform.video_in}\n" +
		"          - {from: conform.video_out, to: $outputs.conformed}\n" +
		"      outer:\n" +
		"        inputs:\n" +
		"          - id: video_in\n" +
		"            media: {type: video/v210}\n" +
		"        outputs:\n" +
		"          - id: conformed\n" +
		"            media: {type: video/v210}\n" +
		"        subchains:\n" +
		"          - id: nested\n" +
		"            ref: local:inner\n" +
		nestedExtra +
		"        connections:\n" +
		"          - {from: $inputs.video_in, to: nested.video_in}\n" +
		"          - {from: nested.conformed, to: $outputs.conformed}\n" +
		"  subchains:\n" +
		"    - id: cond\n" +
		"      ref: local:outer\n" +
		instanceExtra
}

// TestValidate_InstanceDeploymentFields asserts a chain file's sub-chain
// instance takes placement, fabric and redundancy_mode with the shapes
// they have on a node instance, and that a node or a nested instance
// inside a sub-chain body takes none of them.
func TestValidate_InstanceDeploymentFields(t *testing.T) {
	opts := validate.Options{}
	const (
		onInstance = "      "
		inBody     = "            "
	)
	valid := map[string]string{
		"none":                       "",
		"placement":                  onInstance + "placement: {zone: machine-room, resources: {gpu: required}, affinity: spread}\n",
		"fabric":                     onInstance + "fabric: blue\n",
		"redundancy_mode st2022-7":   onInstance + "redundancy_mode: st2022-7\n",
		"fabric and redundancy none": onInstance + "fabric: red\n" + onInstance + "redundancy_mode: none\n",
		"placement and fabric":       onInstance + "placement: {zone: machine-room}\n" + onInstance + "fabric: red\n",
	}
	for name, extra := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, writeDoc(t, instanceChain(extra, "", "")), opts)
		})
	}
	invalid := map[string]string{
		"fabric and st2022-7":     onInstance + "fabric: red\n" + onInstance + "redundancy_mode: st2022-7\n",
		"unknown fabric":          onInstance + "fabric: green\n",
		"unknown redundancy_mode": onInstance + "redundancy_mode: both\n",
		"placement not an object": onInstance + "placement: machine-room\n",
	}
	for name, extra := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, instanceChain(extra, "", "")), opts)
		})
	}
	inside := map[string]string{
		"placement":       inBody + "placement: {zone: machine-room}\n",
		"fabric":          inBody + "fabric: red\n",
		"redundancy_mode": inBody + "redundancy_mode: st2022-7\n",
	}
	for name, extra := range inside {
		t.Run("invalid/inner node "+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, instanceChain("", extra, "")), opts)
		})
		t.Run("invalid/nested instance "+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, instanceChain("", "", extra)), opts)
		})
	}
}

// TestValidate_ChainSecrets asserts the shape of a spec.secrets[] entry:
// a name, what uses it and what it is for. The entry is open, like the
// other entries of a chain file.
func TestValidate_ChainSecrets(t *testing.T) {
	opts := validate.Options{}
	chain := func(secrets string) string {
		return instanceChain("", "", "") + "  secrets:\n" + secrets
	}
	valid := map[string]string{
		"id only":                "    - id: model_key\n",
		"usedBy and description": "    - id: model_key\n      usedBy: [cond]\n      description: API key for the model service.\n",
		"an undefined key":       "    - id: model_key\n      rotation: quarterly\n",
	}
	for name, secrets := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, writeDoc(t, chain(secrets)), opts)
		})
	}
	invalid := map[string]string{
		"no id":                    "    - description: API key for the model service.\n",
		"usedBy an expanded id":    "    - id: model_key\n      usedBy: [cond/nested]\n",
		"usedBy not a list":        "    - id: model_key\n      usedBy: cond\n",
		"description not a string": "    - id: model_key\n      description: [API key]\n",
	}
	for name, secrets := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, chain(secrets)), opts)
		})
	}
}

func TestValidate_UnknownKind(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.airchain")
	doc := "apiVersion: airchain.io/v1\nkind: Chain\nmetadata:\n  name: x\n"
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	res, err := validate.File(p, validate.Options{})
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if res.Valid || len(res.Issues) != 1 || res.Issues[0].Path != "/kind" || res.Issues[0].Line != 2 {
		t.Fatalf("expected one /kind issue on line 2, got %v", res.Issues)
	}
	if !strings.Contains(res.Issues[0].Message, "expected Node, Airchain or Subchain") {
		t.Errorf("message: %q", res.Issues[0].Message)
	}
}

// A registry publishes node manifests, sub-chains and airchains, and
// nothing else.
func TestPublished(t *testing.T) {
	for kind, want := range map[string]bool{
		validate.KindNode:     true,
		validate.KindSubchain: true,
		validate.KindAirchain: true,
		"":                    false,
		"Chain":               false,
		"node":                false,
		"airchain":            false,
	} {
		if got := validate.Published(kind); got != want {
			t.Errorf("Published(%q) = %v, want %v", kind, got, want)
		}
	}
	for _, kind := range []string{validate.KindNode, validate.KindSubchain, validate.KindAirchain} {
		if _, ok := validate.SchemaFiles[kind]; !ok {
			t.Errorf("no schema file for kind %s", kind)
		}
	}
}

// The chain schema leaves the metadata of a published airchain
// optional. A registry requires three fields of it, and
// MissingPublishMetadata names each one a file lacks.
func TestMissingPublishMetadata(t *testing.T) {
	airchain := func(metadata map[string]any) map[string]any {
		return map[string]any{"apiVersion": "airchain.io/v1", "kind": "Airchain", "metadata": metadata}
	}
	paths := func(issues []validate.Issue) string {
		var out []string
		for _, i := range issues {
			out = append(out, i.Path)
		}
		return strings.Join(out, " ")
	}
	complete := map[string]any{
		"name": "studio-b", "manifestVersion": "0.1",
		"publisher": "acme", "version": "1.0.0",
		"description": "A studio.",
	}
	without := func(keys ...string) map[string]any {
		m := map[string]any{}
		for k, v := range complete {
			m[k] = v
		}
		for _, k := range keys {
			delete(m, k)
		}
		return m
	}

	if got := validate.MissingPublishMetadata(airchain(complete)); len(got) != 0 {
		t.Errorf("a complete airchain lacks nothing, got %v", got)
	}
	all := "/metadata/publisher /metadata/version /metadata/description"
	// A licence belongs to a media function: metadata.license is not
	// among the fields a registry requires on an airchain, and a file
	// that carries the key lacks what it lacked without it.
	if got := paths(validate.MissingPublishMetadata(airchain(map[string]any{"name": "x", "license": "Apache-2.0"}))); got != all {
		t.Errorf("with a license key: missing = %q, want %q", got, all)
	}
	if got := paths(validate.MissingPublishMetadata(airchain(map[string]any{"name": "studio-b"}))); got != all {
		t.Errorf("missing = %q, want %q", got, all)
	}
	if got := paths(validate.MissingPublishMetadata(map[string]any{"kind": "Airchain"})); got != all {
		t.Errorf("no metadata at all: missing = %q, want %q", got, all)
	}
	for _, field := range []string{"publisher", "version", "description"} {
		got := validate.MissingPublishMetadata(airchain(without(field)))
		if len(got) != 1 || got[0].Path != "/metadata/"+field {
			t.Errorf("without %s: got %v", field, got)
			continue
		}
		if want := "a registry requires metadata." + field + " on a published airchain"; got[0].Message != want {
			t.Errorf("without %s: message %q, want %q", field, got[0].Message, want)
		}
	}
	blank := without()
	blank["description"] = "  \n"
	blank["version"] = nil
	if got := paths(validate.MissingPublishMetadata(airchain(blank))); got != "/metadata/version /metadata/description" {
		t.Errorf("a null version and a blank description are missing, got %q", got)
	}

	// The schemas of the other two kinds require their own metadata.
	for _, kind := range []string{"Node", "Subchain", ""} {
		if got := validate.MissingPublishMetadata(map[string]any{"kind": kind, "metadata": map[string]any{"name": "x"}}); len(got) != 0 {
			t.Errorf("kind %q: expected nothing, got %v", kind, got)
		}
	}
}

// The chain schema leaves the metadata of a published airchain
// optional, and checks its shape when a file carries it: the shapes are
// the sub-chain document's. The metadata object is open, so a key the
// schema does not define is accepted whatever its value;
// metadata.license is such a key.
func TestValidate_AirchainPublishingMetadataShapes(t *testing.T) {
	opts := validate.Options{}
	chain := func(metadataExtra string) string {
		return "" +
			"apiVersion: airchain.io/v1\n" +
			"kind: Airchain\n" +
			"metadata:\n" +
			"  name: fixture\n" +
			"  manifestVersion: \"0.1\"\n" +
			metadataExtra +
			"spec:\n" +
			"  nodes:\n" +
			"    - id: bars\n" +
			"      ref: example/test-pattern@0.1.0\n"
	}
	valid := map[string]string{
		"none of it":       "",
		"publisher alone":  "  publisher: acme\n",
		"an undefined key": "  license: { kind: open, price: 0 }\n",
		"everything": "  version: 1.0.0\n  publisher: acme\n  ref: acme/fixture\n  description: A fixture.\n" +
			"  homepage: https://example.com/acme/fixture\n  tags: [fixture]\n" +
			"  deprecated: { since: 2026-10-01, reason: Superseded., replacement: acme/fixture-two }\n",
	}
	for name, extra := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			mustValid(t, writeDoc(t, chain(extra)), opts)
		})
	}
	invalid := map[string]string{
		"publisher with capitals":        "  publisher: Acme\n",
		"publisher that is not a string": "  publisher: 7\n",
		"ref without a publisher":        "  ref: fixture\n",
		"ref with a version":             "  ref: acme/fixture@1.0.0\n",
		"deprecated without replacement": "  deprecated: { since: 2026-10-01, reason: Superseded. }\n",
		"homepage that is not a string":  "  homepage: [a, b]\n",
		"version that is not semver":     "  version: \"1.0\"\n",
	}
	for name, extra := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			mustInvalid(t, writeDoc(t, chain(extra)), opts)
		})
	}
}
