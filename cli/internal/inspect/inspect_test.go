package inspect_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/inspect"
)

var update = flag.Bool("update", false, "update golden files")

func catalogPath(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	return filepath.Join(abs, "catalog", "example")
}

// examplesPath returns docs/spec/examples, home of the canonical
// manifest example.
func examplesPath(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	return filepath.Join(abs, "docs", "spec", "examples")
}

// TestInspect_Goldens renders each named document and compares against
// a checked-in golden file under testdata/. Run `go test -update` to
// rewrite goldens after intentional rendering changes.
//
// The "source:" line carries an absolute filesystem path that varies
// per checkout (especially under git worktrees), so we normalize it
// before comparing — the golden stores a placeholder.
func TestInspect_Goldens(t *testing.T) {
	cases := []struct{ path, golden string }{
		{filepath.Join(catalogPath(t), "test-pattern.manifest.airchain.yaml"), "test-pattern.golden.txt"},
		{filepath.Join(catalogPath(t), "file-record.manifest.airchain.yaml"), "file-record.golden.txt"},
		// The worked example of node-manifest.md section 11.
		{filepath.Join(examplesPath(t), "test-pattern.node.airchain.yaml"), "test-pattern-example.golden.txt"},
		// An airchain file: the quickstart of the open reference set.
		{filepath.Join(catalogPath(t), "quickstart.airchain"), "quickstart-airchain.golden.txt"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(filepath.Base(tc.path), func(t *testing.T) {
			path := tc.path
			var buf bytes.Buffer
			if err := inspect.File(path, &buf); err != nil {
				t.Fatalf("inspect: %v", err)
			}
			got := normalizeSource(buf.Bytes(), path)

			golden := filepath.Join("testdata", tc.golden)
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatalf("write golden: %v", err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("read golden (run with -update first): %v", err)
			}
			want = normalizeSource(want, path)
			if !bytes.Equal(got, want) {
				t.Fatalf("golden mismatch for %s\n--- got ---\n%s\n--- want ---\n%s",
					filepath.Base(tc.path), got, want)
			}
		})
	}
}

// normalizeSource replaces any literal source-path string in body with
// the placeholder "<SOURCE>", so goldens compare clean across
// worktrees / checkouts where the absolute path differs.
func normalizeSource(body []byte, path string) []byte {
	out := bytes.ReplaceAll(body, []byte(path), []byte("<SOURCE>"))
	// Also collapse any other absolute source-line content that might
	// have been hard-coded into an older golden snapshot.
	lines := bytes.Split(out, []byte("\n"))
	for i, ln := range lines {
		if bytes.HasPrefix(bytes.TrimLeft(ln, " "), []byte("source:")) {
			// Force the canonical placeholder regardless of what the
			// rendered value was.
			lines[i] = []byte("  source:     <SOURCE>")
		}
	}
	return bytes.Join(lines, []byte("\n"))
}

// TestInspect_RenderShape checks specific load-bearing fields appear
// in the inspect output for the file-record manifest. This is a coarser
// guard than goldens but resilient to minor rendering tweaks.
func TestInspect_RenderShape(t *testing.T) {
	path := filepath.Join(catalogPath(t), "file-record.manifest.airchain.yaml")
	var buf bytes.Buffer
	if err := inspect.File(path, &buf); err != nil {
		t.Fatalf("inspect: %v", err)
	}
	out := buf.String()

	mustContain := []string{
		"Record an MXL Flow to File", // spec.ui.displayName
		"example/file-record@0.1.0",  // ref + version
		"sink",                       // role
		"Inputs: 2",                  // input port count
		"Outputs: 0",                 // output port count
		"Config params:",             // section header
		"Integrations:",              // integrations summary
		"entitlement: none",          // spec.license.entitlement
	}
	for _, want := range mustContain {
		if !strings.Contains(out, want) {
			t.Errorf("inspect output missing %q\n--- output ---\n%s", want, out)
		}
	}
	// The manifest declares no spec.health, so no Health line is printed.
	if strings.Contains(out, "Health:") {
		t.Errorf("inspect output has a Health line for a manifest with no spec.health\n--- output ---\n%s", out)
	}
}

// TestInspect_EntitlementRenderShape covers the entitlement model with
// onMissingLicense, spec.requires,
// spec.runtimePackages, spec.externalServices, provisioning sidecars,
// and a vendor port's requiresSdkExtension beside its media type.
func TestInspect_EntitlementRenderShape(t *testing.T) {
	manifest := `apiVersion: airchain.io/v1
kind: Node
metadata:
  name: vlg-upscaler
  version: 2.0.0
  manifestVersion: "0.1"
  publisher: acme
  license:
    kind: commercial
    contact: licensing@acme.example
spec:
  role: transform
  provisioning:
    type: container
    image: registry.example.com/acme/vlg-upscaler:2.0.0
    sidecars:
      - id: telemetry-agent
        image: registry.example.com/acme/vlg-telemetry:2.0.0
        purpose: Ships usage counts to the vendor.
  requires: [gpu, st2110]
  runtimePackages:
    - id: weights
      kind: volume
      ref: registry.example.com/acme/vlg-weights:2.0.0
      mountPath: /models
    - id: codec
      kind: prestart
      ref: registry.example.com/acme/vlg-codec:1.4.0
      mountPath: /opt/codec
      optional: true
  externalServices:
    - kind: telemetry
      provider: Acme
      endpoint: https://telemetry.acme.example
      purpose: Usage reporting.
      dataSent: Frame counts and uptime. No pictures or audio.
  inputs:
    - id: video_in
      required: true
      media:
        type: application/x-acme-vlg
        flowType: video
        requiresSdkExtension: acme-mxl-vlg/1
  outputs:
    - id: video_out
      media:
        type: video/v210
  integrations:
    mxl:
      role: [reader, writer]
    nmos:
      endpoint:
        port: 8080
  license:
    entitlement:
      model: byol
      onMissingLicense: DEGRADE
      byol:
        secretRef: {format: jwt}
`
	tmp := filepath.Join(t.TempDir(), "vlg.manifest.airchain.yaml")
	if err := os.WriteFile(tmp, []byte(manifest), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	var buf bytes.Buffer
	if err := inspect.File(tmp, &buf); err != nil {
		t.Fatalf("inspect: %v", err)
	}
	out := buf.String()
	mustHave := []string{
		"manifest:   v0.1",
		"entitlement: byol (onMissingLicense: DEGRADE)",
		"requires:   gpu, st2110",
		"runtimePackages:",
		"- weights (volume) registry.example.com/acme/vlg-weights:2.0.0 at /models",
		"- codec (prestart) registry.example.com/acme/vlg-codec:1.4.0 at /opt/codec (optional)",
		"sidecars:\n    - telemetry-agent registry.example.com/acme/vlg-telemetry:2.0.0 — Ships usage counts to the vendor.",
		"externalServices:\n    - telemetry (Acme)\n      endpoint: https://telemetry.acme.example",
		"sends:    Frame counts and uptime. No pictures or audio.",
		"(video_in) — application/x-acme-vlg [requires sdk extension acme-mxl-vlg/1] (required)",
		"(video_out) — video/v210\n",
	}
	for _, want := range mustHave {
		if !strings.Contains(out, want) {
			t.Errorf("inspect output missing %q\n--- output ---\n%s", want, out)
		}
	}
	if strings.Contains(out, "tier") {
		t.Errorf("output must not mention a tier\n--- output ---\n%s", out)
	}
}

func TestInspect_HandlesMinimalManifest(t *testing.T) {
	abs, err := filepath.Abs("../../testdata/valid/minimal.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	var buf bytes.Buffer
	if err := inspect.File(abs, &buf); err != nil {
		t.Fatalf("inspect: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "minimal-node") {
		t.Errorf("expected minimal-node name in output, got:\n%s", out)
	}
	if !strings.Contains(out, "generator") {
		t.Errorf("expected role 'generator' in output, got:\n%s", out)
	}
}

func TestInspect_ErrorOnMissingFile(t *testing.T) {
	var buf bytes.Buffer
	if err := inspect.File("/nonexistent/path.yaml", &buf); err == nil {
		t.Fatal("expected error on missing file")
	}
}

// TestInspect_LicenseAndImage_v013 covers the four license-rendering
// branches of the inspect renderer:
//
//   - structured commercial license with terms + contact (continuation
//     lines aligned under the License: column)
//   - structured free license, summary only
//   - missing metadata.license — renders "License: Unspecified"
//   - metadata.image present — renders the canonical ref on its own line
//
// Each fixture is a small YAML written to a temp file.
func TestInspect_LicenseAndImage_v013(t *testing.T) {
	cases := []struct {
		name        string
		manifest    string
		mustHave    []string
		mustNotHave []string
	}{
		{
			name: "commercial-with-terms-and-contact",
			manifest: `apiVersion: airchain.io/v1
kind: Node
metadata:
  name: commercial-node
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  license:
    kind: commercial
    terms_url: https://acme.example/licensing
    contact: licensing@acme.example
  image:
    ref: acme/commercial-node:1.0.0
spec:
  role: generator
  provisioning:
    type: container
    image: registry.example.com/x:1.0.0
  outputs:
    - id: video_out
      media:
        type: video/v210
  integrations:
    mxl:
      role: [writer]
      flowTypes: [video]
    nmos:
      endpoint:
        port: 8080
`,
			mustHave: []string{
				"License: Commercial — terms https://acme.example/licensing",
				"           contact licensing@acme.example",
				"Image:   acme/commercial-node:1.0.0",
			},
		},
		{
			name: "free-with-summary",
			manifest: `apiVersion: airchain.io/v1
kind: Node
metadata:
  name: free-node
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  license:
    kind: free
    summary: "Apache-2.0 — anyone may pull and run."
spec:
  role: generator
  provisioning:
    type: container
    image: registry.example.com/x:1.0.0
  outputs:
    - id: video_out
      media:
        type: video/v210
  integrations:
    mxl:
      role: [writer]
      flowTypes: [video]
    nmos:
      endpoint:
        port: 8080
`,
			mustHave: []string{
				"License: Free — Apache-2.0 — anyone may pull and run.",
			},
			mustNotHave: []string{
				// no image block declared
				"Image:",
			},
		},
		{
			name: "absent-license-renders-unspecified",
			manifest: `apiVersion: airchain.io/v1
kind: Node
metadata:
  name: bare-node
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
spec:
  role: generator
  provisioning:
    type: container
    image: registry.example.com/x:1.0.0
  outputs:
    - id: video_out
      media:
        type: video/v210
  integrations:
    mxl:
      role: [writer]
      flowTypes: [video]
    nmos:
      endpoint:
        port: 8080
`,
			mustHave: []string{
				"License: Unspecified",
			},
			mustNotHave: []string{
				"terms ", "contact ", "Image:",
			},
		},
		{
			name: "structured-commercial-with-summary-and-terms",
			manifest: `apiVersion: airchain.io/v1
kind: Node
metadata:
  name: commercial-summary-node
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  license:
    kind: commercial
    summary: "Per-instance commercial license."
    terms_url: https://acme.example/licensing
spec:
  role: generator
  provisioning:
    type: container
    image: registry.example.com/x:1.0.0
  outputs:
    - id: video_out
      media:
        type: video/v210
  integrations:
    mxl:
      role: [writer]
      flowTypes: [video]
    nmos:
      endpoint:
        port: 8080
`,
			mustHave: []string{
				"License: Commercial — Per-instance commercial license.",
				"           terms https://acme.example/licensing",
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			tmp := filepath.Join(t.TempDir(), "fixture.manifest.airchain.yaml")
			if err := os.WriteFile(tmp, []byte(tc.manifest), 0o644); err != nil {
				t.Fatalf("write fixture: %v", err)
			}
			var buf bytes.Buffer
			if err := inspect.File(tmp, &buf); err != nil {
				t.Fatalf("inspect: %v", err)
			}
			out := buf.String()
			for _, want := range tc.mustHave {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q\n--- output ---\n%s", want, out)
				}
			}
			for _, banned := range tc.mustNotHave {
				if strings.Contains(out, banned) {
					t.Errorf("output unexpectedly contained %q\n--- output ---\n%s", banned, out)
				}
			}
		})
	}
}

// TestInspect_RefusesSubchain asserts inspect refuses a sub-chain
// document with an error that names the kind, and writes no summary.
func TestInspect_RefusesSubchain(t *testing.T) {
	path := filepath.Join(examplesPath(t), "source-conditioning.subchain.airchain.yaml")
	var buf bytes.Buffer
	err := inspect.File(path, &buf)
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{
		"inspect renders node manifests (kind: Node) and airchain files (kind: Airchain)",
		path + " is kind Subchain",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q in the error, got: %s", want, err)
		}
	}
	if buf.Len() != 0 {
		t.Errorf("no summary should be written, got: %s", buf.String())
	}
}

// TestInspect_Airchain renders the sub-chain example of the spec, which
// has every part an airchain summary prints: nodes and sub-chain
// instances with their refs, a local definition, connections, open
// inputs and a secret.
func TestInspect_Airchain(t *testing.T) {
	path := filepath.Join(examplesPath(t), "studio-b.airchain")
	var buf bytes.Buffer
	if err := inspect.File(path, &buf); err != nil {
		t.Fatalf("inspect: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"studio-b\n",
		"  ref:        acme/studio-b@1.0.0\n",
		"  kind:       Airchain\n",
		"  publisher:  acme\n",
		"  author:     example-operations\n",
		"Nodes: 5\n",
		"  - Camera 1 (cam1) — acme/st2110-receive@1.0.0\n",
		"Sub-chain instances: 3\n",
		"  - Camera 1 conditioning (cam1_cond) — acme/source-conditioning@0.1.0\n",
		"  - Wide conform (cam3_wide) — local:wide-conform\n",
		"Local definitions: 1\n  - wide-conform\n",
		"Connections: 11\n",
		"  - cam1_cond.vcam-0 → switcher.video_in_0\n",
		"Open inputs: 2\n  - switcher.video_in_7\n  - switcher.video_in_8\n",
		"Parameters: 0\n",
		"Secrets: 1\n  - perception_license (used by cam1_cond, cam2_cond)\n" +
			"    Licence key for acme/perception-tap, issued by the vendor.\n",
		"Tags: example, subchain, virtual-camera\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n--- output ---\n%s", want, out)
		}
	}
	// A licence belongs to a media function: the summary of an airchain
	// has no licence line.
	if strings.Contains(out, "License:") {
		t.Errorf("an airchain summary has no licence line\n--- output ---\n%s", out)
	}
}

// An airchain file that is never published has a name and nothing else
// in its metadata. The summary prints what the file says: no ref and no
// version. Parameters show their defaults, and a secret shows what uses
// it and what it is for. A description is printed as one paragraph,
// wrapped under the name.
func TestInspect_AirchainThatIsNeverPublished(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "local.airchain")
	doc := `apiVersion: airchain.io/v1
kind: Airchain
metadata:
  name: local-test
  manifestVersion: "0.1"
spec:
  parameters:
    - { id: caption_language, type: enum, values: [en, fr], default: en }
    - { id: destination, type: string }
  nodes:
    - id: captioner
      ref: acme/whisper-captioner@0.9.0
      openInputs: [audio_in]
  secrets:
    - id: captioner_license
      usedBy: [captioner]
      description: >
        Licence key for acme/whisper-captioner. The vendor issues one
        key per site, and the captioner reads it at start.
    - id: archive_token
`
	if err := os.WriteFile(tmp, []byte(doc), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	var buf bytes.Buffer
	if err := inspect.File(tmp, &buf); err != nil {
		t.Fatalf("inspect: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"local-test\n  name:       local-test\n",
		"  publisher:  -\n",
		"Nodes: 1\n  - captioner — acme/whisper-captioner@0.9.0\n",
		"Sub-chain instances: 0\n",
		"Connections: 0\n",
		"Open inputs: 1\n  - captioner.audio_in\n",
		"Parameters: 2\n  - caption_language [enum] default en\n  - destination [string]\n",
		"Secrets: 2\n  - captioner_license (used by captioner)\n" +
			"    Licence key for acme/whisper-captioner. The vendor issues one key per\n" +
			"    site, and the captioner reads it at start.\n" +
			"  - archive_token\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n--- output ---\n%s", want, out)
		}
	}
	for _, banned := range []string{"License:", "ref:  ", "Tags:", "Local definitions"} {
		if strings.Contains(out, banned) {
			t.Errorf("output unexpectedly contained %q\n--- output ---\n%s", banned, out)
		}
	}
}

// The chain schema leaves metadata open, so a file can carry a key the
// specification does not define. metadata.license is such a key on an
// airchain, and the summary prints nothing for it.
func TestInspect_AirchainPrintsNoLicenceLine(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "keyed.airchain")
	doc := `apiVersion: airchain.io/v1
kind: Airchain
metadata:
  name: keyed
  manifestVersion: "0.1"
  license: { kind: commercial, contact: sales@acme.example }
spec:
  nodes:
    - id: bars
      ref: example/test-pattern@0.1.0
`
	if err := os.WriteFile(tmp, []byte(doc), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	var buf bytes.Buffer
	if err := inspect.File(tmp, &buf); err != nil {
		t.Fatalf("inspect: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "Nodes: 1\n  - bars — example/test-pattern@0.1.0\n") {
		t.Errorf("expected the summary of the graph, got:\n%s", out)
	}
	for _, banned := range []string{"License", "license", "Commercial", "sales@acme.example"} {
		if strings.Contains(out, banned) {
			t.Errorf("output unexpectedly contained %q\n--- output ---\n%s", banned, out)
		}
	}
}

// A document that declares no kind is read as a node manifest.
func TestInspect_NoKindIsRenderedAsNode(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "no-kind.yaml")
	doc := "apiVersion: airchain.io/v1\nmetadata:\n  name: no-kind\n  version: 1.0.0\n"
	if err := os.WriteFile(tmp, []byte(doc), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	var buf bytes.Buffer
	if err := inspect.File(tmp, &buf); err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if !strings.Contains(buf.String(), "no-kind@1.0.0") {
		t.Errorf("expected a summary, got: %s", buf.String())
	}
}
