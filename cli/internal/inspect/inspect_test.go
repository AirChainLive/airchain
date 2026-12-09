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
	return filepath.Join(abs, "catalog", "mxl-examples")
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

// TestInspect_Goldens renders each named manifest and compares against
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
		{filepath.Join(catalogPath(t), "hello-broadcast.manifest.airchain.yaml"), "hello-broadcast.golden.txt"},
		// Entitlement model, schematized nmos, flow definitions.
		{filepath.Join(examplesPath(t), "test-pattern.node.airchain.yaml"), "test-pattern-example.golden.txt"},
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
		"Record an MXL Flow to File",     // spec.ui.displayName
		"mxl-examples/file-record@0.1.0", // ref + version
		"sink",                           // role
		"Inputs: 2",                      // input port count
		"Outputs: 0",                     // output port count
		"Config params:",                 // section header
		"Integrations:",                  // integrations summary
		"Health:",                        // health metrics block
		"entitlement: none",              // spec.license.entitlement
	}
	for _, want := range mustContain {
		if !strings.Contains(out, want) {
			t.Errorf("inspect output missing %q\n--- output ---\n%s", want, out)
		}
	}
}

// TestInspect_EntitlementRenderShape covers the entitlement model with
// onMissingLicense, spec.requires,
// spec.runtimePackages, and a vendor port's requiresSdkExtension beside
// its media type.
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
  requires: [gpu, st2110]
  runtimePackages:
    - id: weights
      kind: image-volume
      ref: registry.example.com/acme/vlg-weights:2.0.0
      mountPath: /models
    - id: codec
      kind: init-container
      ref: registry.example.com/acme/vlg-codec:1.4.0
      optional: true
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
  license:
    entitlement:
      model: byol
      onMissingLicense: DEGRADE
      byol:
        secretRef: {path: k8s://acme-vlg-license}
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
		"- weights (image-volume) registry.example.com/acme/vlg-weights:2.0.0 at /models",
		"- codec (init-container) registry.example.com/acme/vlg-codec:1.4.0 (optional)",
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
	if !strings.Contains(out, "utility") {
		t.Errorf("expected role 'utility' in output, got:\n%s", out)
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
  role: utility
  provisioning:
    type: container
    image: registry.example.com/x:1.0.0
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
  role: utility
  provisioning:
    type: container
    image: registry.example.com/x:1.0.0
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
  role: utility
  provisioning:
    type: container
    image: registry.example.com/x:1.0.0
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
  role: utility
  provisioning:
    type: container
    image: registry.example.com/x:1.0.0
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
