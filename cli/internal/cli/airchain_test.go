package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/manifestdigest"
)

// goodAirchain is an airchain file that validates against
// docs/spec/airchain-spec.schema.json, carries the metadata a registry
// requires on a published airchain, and passes every quality gate an
// airchain gets with no warning: a description over 80 characters,
// tags, a homepage, and every ref pinned to an exact version, the ref
// inside the local definition included.
const goodAirchain = `apiVersion: airchain.io/v1
kind: Airchain
metadata:
  name: studio-c
  version: 1.2.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/studio-c
  description: >
    One conditioned camera and one wide camera into a vision switcher that
    feeds the gallery monitor wall. Two switcher inputs are left open.
  homepage: https://example.com/acme/studio-c
  tags: [studio, virtual-camera]
spec:
  parameters:
    - id: framing
      type: enum
      values: [faces, action, wide]
      default: faces
  definitions:
    subchains:
      wide-conform:
        inputs:
          - { id: video_in, required: true, media: { type: video/v210 } }
        outputs:
          - { id: conformed, media: { type: video/v210 } }
        nodes:
          - id: conform
            ref: acme/frame-conform@1.2.0
        connections:
          - { from: $inputs.video_in, to: conform.video_in }
          - { from: conform.video_out, to: $outputs.conformed }
  subchains:
    - id: cam1_cond
      ref: acme/source-conditioning@0.1.0
      params: { framing: "${parameters.framing}", model_key: perception_model_key }
    - id: cam2_wide
      ref: local:wide-conform
  nodes:
    - id: cam1
      ref: acme/st2110-receive@1.0.0
      displayName: Camera 1
    - id: cam2
      ref: acme/st2110-receive@1.0.0
    - id: switcher
      ref: acme/vision-switcher@3.0.0
      openInputs: [video_in_6, video_in_7]
    - id: monitor_wall
      ref: acme/st2110-send@1.0.0
  connections:
    - { from: cam1.video_out, to: cam1_cond.video_in }
    - { from: cam2.video_out, to: cam2_wide.video_in }
    - { from: cam1_cond.vcam-0, to: switcher.video_in_0 }
    - { from: cam2_wide.conformed, to: switcher.video_in_1 }
    - { from: switcher.video_out, to: monitor_wall.video_in }
  secrets:
    - id: perception_model_key
      description: API key for the perception model service.
      usedBy: [cam1_cond]
`

// writeAirchainFile stashes an airchain file in a temp dir. The schema
// is found from the test's working directory, inside the repo.
func writeAirchainFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "studio-c.airchain")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

// swapAirchain replaces exactly one occurrence of old in goodAirchain.
func swapAirchain(t *testing.T, old, new string) string {
	t.Helper()
	if strings.Count(goodAirchain, old) != 1 {
		t.Fatalf("fixture does not hold %q exactly once", old)
	}
	return strings.Replace(goodAirchain, old, new, 1)
}

// catalogAirchain is the quickstart of the open reference set.
func catalogAirchain(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../../../catalog/example/quickstart.airchain")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	return abs
}

// ----- validate --quality ---------------------------------------------

func TestValidate_Quality_AirchainRunsItsGates(t *testing.T) {
	path := writeAirchainFile(t, goodAirchain)
	stdout, stderr, err := runRoot(t, "validate", path, "--quality", "--strict")
	if err != nil {
		t.Fatalf("validate --quality --strict: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("expected ✓ valid line, got: %s", stdout)
	}
	// A clean airchain has no finding at all: the gates on spec.ui,
	// images, health and examples do not run for it.
	if stderr != "" {
		t.Errorf("expected no findings and no skip notice, got: %s", stderr)
	}
}

func TestValidate_Quality_AirchainErrorFails(t *testing.T) {
	path := writeAirchainFile(t, swapAirchain(t,
		"  description: >\n    One conditioned camera and one wide camera into a vision switcher that\n    feeds the gallery monitor wall. Two switcher inputs are left open.\n",
		"  description: A studio.\n"))
	_, stderr, err := runRoot(t, "validate", path, "--quality")
	ee := exitError(t, err)
	if !strings.Contains(stderr, "✗ description_too_short") {
		t.Errorf("expected description_too_short on stderr, got: %s", stderr)
	}
	if ee.Error() != "airchain file failed quality gates" {
		t.Errorf("unexpected message %q", ee.Error())
	}
}

// Only an exact version passes airchain_unpinned_ref. A patch range,
// which a sub-chain may use, gets the warning in an airchain, and so
// does a ref inside a local definition.
func TestValidate_Quality_AirchainUnpinnedRef(t *testing.T) {
	body := swapAirchain(t, "acme/vision-switcher@3.0.0", "acme/vision-switcher@^3.0.0")
	body = strings.Replace(body, "acme/source-conditioning@0.1.0", "acme/source-conditioning@~0.1.0", 1)
	body = strings.Replace(body, "acme/frame-conform@1.2.0", "acme/frame-conform@latest", 1)
	path := writeAirchainFile(t, body)

	stdout, stderr, err := runRoot(t, "validate", path, "--quality")
	if err != nil {
		t.Fatalf("a warning must not fail validate --quality: %v", err)
	}
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("expected ✓ valid line, got: %s", stdout)
	}
	for _, want := range []string{
		`⚠ airchain_unpinned_ref — spec.nodes[2].ref "acme/vision-switcher@^3.0.0" is not an exact version`,
		`⚠ airchain_unpinned_ref — spec.subchains[0].ref "acme/source-conditioning@~0.1.0" is not an exact version`,
		`⚠ airchain_unpinned_ref — spec.definitions.subchains.wide-conform.nodes[0].ref "acme/frame-conform@latest" is not an exact version`,
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("expected %q on stderr, got: %s", want, stderr)
		}
	}
	if got := strings.Count(stderr, "airchain_unpinned_ref"); got != 3 {
		t.Errorf("expected three warnings (a local: ref is not checked), got %d: %s", got, stderr)
	}

	_, _, err = runRoot(t, "validate", path, "--quality", "--strict")
	if ee := exitError(t, err); ee.Error() != "airchain file has quality warnings (--strict)" {
		t.Errorf("unexpected --strict message %q", ee.Error())
	}
}

// A file that is never published needs no publisher and no
// description, and plain validate accepts it. --quality asks whether a
// registry would take it: a registry requires the metadata, so the
// command names what is missing and runs no gate.
func TestValidate_Quality_AirchainWithoutPublishMetadata(t *testing.T) {
	body := swapAirchain(t, "  publisher: acme\n  ref: acme/studio-c\n", "")
	body = strings.Replace(body, "  description: >\n    One conditioned camera and one wide camera into a vision switcher that\n    feeds the gallery monitor wall. Two switcher inputs are left open.\n", "", 1)
	path := writeAirchainFile(t, body)

	stdout, stderr, err := runRoot(t, "validate", path)
	if err != nil || !strings.Contains(stdout, "✓ valid") || stderr != "" {
		t.Fatalf("a file with no publisher is valid: %v\n%s\n%s", err, stdout, stderr)
	}

	stdout, stderr, err = runRoot(t, "validate", path, "--quality")
	ee := exitError(t, err)
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("the file is still valid against its schema, got: %s", stdout)
	}
	for _, want := range []string{
		"✗ missing publish metadata: " + path,
		"  /metadata/publisher — a registry requires metadata.publisher on a published airchain",
		"  /metadata/description — a registry requires metadata.description on a published airchain",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("expected %q on stderr, got: %s", want, stderr)
		}
	}
	if strings.Contains(stderr, "description_too_short") {
		t.Errorf("the gates must not run on a file a registry refuses outright, got: %s", stderr)
	}
	if ee.Error() != "airchain file lacks metadata a registry requires on a published airchain" {
		t.Errorf("unexpected message %q", ee.Error())
	}
}

// The two airchain files of the open reference set and the three of the
// spec are published examples: none has a gate error.
func TestValidate_Quality_PassesOnThePublishedExamples(t *testing.T) {
	var files []string
	for _, pattern := range []string{"../../../catalog/example/*.airchain", "../../../docs/spec/examples/*.airchain"} {
		found, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatalf("glob: %v", err)
		}
		files = append(files, found...)
	}
	if len(files) < 5 {
		t.Fatalf("expected at least 5 airchain files, got %d", len(files))
	}
	for _, f := range files {
		abs, err := filepath.Abs(f)
		if err != nil {
			t.Fatalf("abs: %v", err)
		}
		stdout, stderr, err := runRoot(t, "validate", "--quality", abs)
		if err != nil {
			t.Errorf("%s: %v\n%s", f, err, stderr)
		}
		if !strings.Contains(stdout, "✓ valid") || strings.Contains(stderr, "--quality skipped") || strings.Contains(stderr, "✗") {
			t.Errorf("%s: expected the gates to run with no error, got:\n%s\n%s", f, stdout, stderr)
		}
		if strings.Contains(stderr, "airchain_unpinned_ref") {
			t.Errorf("%s: a published example pins exact versions, got: %s", f, stderr)
		}
	}

	// The two in the catalog have no warning either.
	for _, name := range []string{"quickstart", "file-playout"} {
		abs, err := filepath.Abs("../../../catalog/example/" + name + ".airchain")
		if err != nil {
			t.Fatalf("abs: %v", err)
		}
		if _, stderr, err := runRoot(t, "validate", "--quality", "--strict", abs); err != nil || stderr != "" {
			t.Errorf("%s: expected no finding, got %v\n%s", name, err, stderr)
		}
	}
}

// ----- publish ----------------------------------------------------------

func TestPublish_Airchain_DryRun(t *testing.T) {
	path := writeAirchainFile(t, goodAirchain)
	srv := noNetwork(t, "--dry-run")

	stdout, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--insecure")
	if err != nil {
		t.Fatalf("publish --dry-run: %v\n%s", err, stderr)
	}
	for _, want := range []string{
		"DRY RUN — would POST to " + srv.URL + "/api/v1/nodes/acme/studio-c/versions",
		"  metadata.version: 1.2.0",
		"  X-Airchain-Schema-Version: 0.1",
		"  Content-Type: application/yaml",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("dry-run output missing %q\n%s", want, stdout)
		}
	}
	if stderr != "" {
		t.Errorf("a clean airchain has no findings, got: %s", stderr)
	}
}

func TestPublish_Airchain_DryRunOfTheCatalogQuickstart(t *testing.T) {
	srv := noNetwork(t, "--dry-run")
	stdout, stderr, err := runRootWithEnv(t, srv, "publish", catalogAirchain(t), "--dry-run", "--strict", "--insecure")
	if err != nil {
		t.Fatalf("publish --dry-run --strict: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "DRY RUN — would POST to "+srv.URL+"/api/v1/nodes/example/quickstart/versions") ||
		!strings.Contains(stdout, "  metadata.version: 0.1.0") {
		t.Errorf("unexpected dry-run output:\n%s", stdout)
	}
	if stderr != "" {
		t.Errorf("the catalog quickstart has no findings, got: %s", stderr)
	}
}

// An airchain is sent exactly as a node manifest and a sub-chain are:
// the same endpoint and headers, and the file's bytes as the body. The
// kind travels in the body.
func TestPublish_Airchain_SendsTheNodeRequest(t *testing.T) {
	path := writeAirchainFile(t, goodAirchain)
	digest, err := manifestdigest.Digest([]byte(goodAirchain))
	if err != nil {
		t.Fatal(err)
	}

	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/nodes/acme/studio-c/versions" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		for header, want := range map[string]string{
			"Authorization":             "Bearer the-pat",
			"Content-Type":              "application/yaml",
			"X-Airchain-Schema-Version": "0.1",
			"Accept":                    "application/json",
		} {
			if got := r.Header.Get(header); got != want {
				t.Errorf("%s = %q, want %q", header, got, want)
			}
		}
		body, _ := io.ReadAll(r.Body)
		if !bytes.Equal(body, []byte(goodAirchain)) {
			t.Errorf("body is not the file's bytes")
		}
		// What a registry answers for an airchain: kind Airchain, and
		// the products in its expansion that need an entitlement.
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"ref":"acme/studio-c@1.2.0","kind":"Airchain","publisher":"acme","name":"studio-c","version":"1.2.0","manifest_url":"https://registry.example/api/v1/nodes/acme/studio-c@1.2.0/manifest.yaml","manifest_digest":"` + digest + `","published_at":"2026-04-25T12:00:00.000Z","warnings":[{"code":"no_homepage_url","message":"from the registry"}],"required_entitlements":[{"ref":"acme/perception-tap","model":"byol"}]}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "the-pat")

	stdout, stderr, err := runRoot(t, "publish", path, "--insecure")
	if err != nil {
		t.Fatalf("publish: %v\n%s", err, stderr)
	}
	if hits != 1 {
		t.Errorf("expected one request, got %d", hits)
	}
	for _, want := range []string{
		"publishing acme/studio-c@1.2.0 to " + srv.URL,
		"✓ published acme/studio-c@1.2.0",
		"manifest: https://registry.example/api/v1/nodes/acme/studio-c@1.2.0/manifest.yaml",
		"digest:   " + digest,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output missing %q\n%s", want, stdout)
		}
	}
	// The response carries no url, so the CLI prints no page line.
	if strings.Contains(stdout, "page:") {
		t.Errorf("expected no page line without a url in the response, got:\n%s", stdout)
	}
	if !strings.Contains(stderr, "warning [no_homepage_url]: from the registry") {
		t.Errorf("expected the registry's warning on stderr, got: %s", stderr)
	}
	if strings.Contains(stderr, "differs from the local digest") {
		t.Errorf("the local digest of an airchain should match the registry's, got: %s", stderr)
	}
}

// A registry requires publisher, version and description on a
// published airchain, and the chain schema requires none of them. The
// check is validation, not a quality gate: --no-quality does not skip
// it, and nothing is sent.
func TestPublish_Airchain_MissingMetadataRefusedBeforeNetwork(t *testing.T) {
	cases := map[string]struct {
		body string
		want []string
	}{
		"no version": {
			swapAirchain(t, "  version: 1.2.0\n", ""),
			[]string{"/metadata/version"},
		},
		"no publisher, no description": {
			strings.Replace(swapAirchain(t, "  publisher: acme\n  ref: acme/studio-c\n", ""),
				"  description: >\n    One conditioned camera and one wide camera into a vision switcher that\n    feeds the gallery monitor wall. Two switcher inputs are left open.\n", "", 1),
			[]string{"/metadata/publisher", "/metadata/description"},
		},
	}
	for name, c := range cases {
		for _, extra := range [][]string{nil, {"--no-quality"}, {"--dry-run", "--no-quality"}} {
			path := writeAirchainFile(t, c.body)
			srv := noNetwork(t, "missing metadata")
			t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
			preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

			args := append([]string{"publish", path, "--insecure"}, extra...)
			stdout, stderr, err := runRoot(t, args...)
			ee := exitError(t, err)
			if !strings.Contains(stderr, "✗ missing publish metadata: "+path) {
				t.Errorf("%s %v: expected the refusal on stderr, got: %s", name, extra, stderr)
			}
			for _, want := range c.want {
				if !strings.Contains(stderr, "  "+want+" — a registry requires") {
					t.Errorf("%s %v: expected %s on stderr, got: %s", name, extra, want, stderr)
				}
			}
			if strings.Count(stderr, "a registry requires") != len(c.want) {
				t.Errorf("%s %v: expected %d missing fields, got: %s", name, extra, len(c.want), stderr)
			}
			if ee.Error() != "airchain file lacks metadata a registry requires on a published airchain; refusing to publish" {
				t.Errorf("%s %v: unexpected message %q", name, extra, ee.Error())
			}
			if strings.Contains(stdout, "DRY RUN") {
				t.Errorf("%s %v: nothing would be sent, got: %s", name, extra, stdout)
			}
		}
	}
}

func TestPublish_Airchain_QualityErrorBlocksBeforeNetwork(t *testing.T) {
	path := writeAirchainFile(t, swapAirchain(t, "  description: >\n    One conditioned camera and one wide camera into a vision switcher that\n    feeds the gallery monitor wall. Two switcher inputs are left open.\n", "  description: A studio.\n"))
	srv := noNetwork(t, "quality gate failed")
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, stderr, err := runRoot(t, "publish", path, "--insecure")
	ee := exitError(t, err)
	if !strings.Contains(stderr, "✗ description_too_short") {
		t.Errorf("expected description_too_short on stderr, got: %s", stderr)
	}
	if ee.Error() != "airchain file failed publish-time quality gates; refusing to publish" {
		t.Errorf("unexpected message %q", ee.Error())
	}
}

func TestPublish_Airchain_UnpinnedRefWarnsAndStrictRefuses(t *testing.T) {
	path := writeAirchainFile(t, swapAirchain(t, "acme/st2110-send@1.0.0", "acme/st2110-send@^1.0.0"))
	srv := noNetwork(t, "--dry-run")

	stdout, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--insecure")
	if err != nil {
		t.Fatalf("a warning must not block a publish: %v", err)
	}
	if !strings.Contains(stderr, `⚠ airchain_unpinned_ref — spec.nodes[3].ref "acme/st2110-send@^1.0.0"`) || !strings.Contains(stdout, "DRY RUN") {
		t.Errorf("expected the warning and the dry run, got:\n%s\n%s", stderr, stdout)
	}

	_, _, err = runRootWithEnv(t, srv, "publish", path, "--dry-run", "--strict", "--insecure")
	if ee := exitError(t, err); ee.Error() != "airchain file has quality warnings (--strict); refusing to publish" {
		t.Errorf("unexpected --strict message %q", ee.Error())
	}

	// --no-quality skips the gate.
	stdout, stderr, err = runRootWithEnv(t, srv, "publish", path, "--dry-run", "--no-quality", "--strict", "--insecure")
	if err != nil || stderr != "" || !strings.Contains(stdout, "DRY RUN") {
		t.Errorf("expected a dry run with no findings, got %v:\n%s\n%s", err, stderr, stdout)
	}
}

// An airchain is validated against the chain schema: a sub-chain
// instance is a closed object.
func TestPublish_Airchain_SchemaErrorRefused(t *testing.T) {
	path := writeAirchainFile(t, swapAirchain(t,
		"    - id: cam2_wide\n      ref: local:wide-conform\n",
		"    - id: cam2_wide\n      ref: local:wide-conform\n      inputs: { video_in: cam2.video_out }\n"))
	srv := noNetwork(t, "schema validation failed")
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, stderr, err := runRoot(t, "publish", path, "--insecure")
	ee := exitError(t, err)
	if !strings.Contains(stderr, "✗ invalid") || !strings.Contains(stderr, "/spec/subchains/1") {
		t.Errorf("expected the schema issue on stderr, got: %s", stderr)
	}
	if ee.Error() != "airchain file failed local validation; refusing to publish" {
		t.Errorf("unexpected message %q", ee.Error())
	}
}

// A name keeps the kind of its first version: a registry answers an
// airchain published under the name of a node with 409 KIND_MISMATCH.
func TestPublish_Airchain_KindMismatchHint(t *testing.T) {
	path := writeAirchainFile(t, goodAirchain)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"error":{"code":"CONFLICT","message":"acme/studio-c is a Node","details":[{"code":"KIND_MISMATCH","path":"/kind","message":"the name holds a Node"}],"request_id":"req_k3v5m2x7q4zt"}}`))
	}))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, _, err := runRoot(t, "publish", path, "--insecure")
	ee := exitError(t, err)
	for _, want := range []string{"registry returned 409: CONFLICT", "acme/studio-c is already published as another kind", "publish this airchain file under another name"} {
		if !strings.Contains(ee.Error(), want) {
			t.Errorf("expected %q in the error, got: %s", want, ee.Error())
		}
	}
	if strings.Contains(ee.Error(), "bump metadata.version") {
		t.Errorf("a kind mismatch is not a version collision, got: %s", ee.Error())
	}
}

// ----- pull -------------------------------------------------------------

func TestPull_Airchain_ExactVersion(t *testing.T) {
	srv, hits := subchainRegistry(t, "", goodAirchain)
	pullEnv(t, srv)

	stdout, stderr, err := runRoot(t, "pull", "acme/studio-c@1.2.0", "--insecure")
	if err != nil {
		t.Fatalf("pull: %v\n%s", err, stderr)
	}
	if stdout != goodAirchain {
		t.Errorf("expected the file on stdout, got: %s", stdout)
	}
	if !strings.Contains(stderr, "fetched acme/studio-c@1.2.0 (kind=Airchain, schema=0.1, ") {
		t.Errorf("stderr missing the fetched line\n%s", stderr)
	}
	if strings.Contains(stderr, "License") {
		t.Errorf("an airchain has no licence line, got: %s", stderr)
	}
	if hits["resolve"] != 0 || hits["manifest"] != 1 {
		t.Errorf("an exact version is fetched without a resolve, got %v", hits)
	}
}

// What a registry resolves for an airchain: kind Airchain and the
// digest of the file, which the pulled bytes must match.
func TestPull_Airchain_ResolveCarriesKindAndDigest(t *testing.T) {
	digest, err := manifestdigest.Digest([]byte(goodAirchain))
	if err != nil {
		t.Fatal(err)
	}
	resolve := `{"ref":"acme/studio-c@1.2.0","publisher":"acme","name":"studio-c","version":"1.2.0","kind":"Airchain","manifest_url":"https://registry.example/api/v1/nodes/acme/studio-c@1.2.0/manifest.yaml","manifest_digest":"` + digest + `","yanked":false,"deprecated":false,"required_entitlements":[]}`
	srv, hits := subchainRegistry(t, resolve, goodAirchain)
	pullEnv(t, srv)

	out := filepath.Join(t.TempDir(), "studio-c.airchain")
	_, stderr, err := runRoot(t, "pull", "acme/studio-c", "-o", out, "--insecure")
	if err != nil {
		t.Fatalf("pull: %v\n%s", err, stderr)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != goodAirchain {
		t.Errorf("expected the file in %s (err %v)", out, err)
	}
	if !strings.Contains(stderr, "kind=Airchain") {
		t.Errorf("expected the kind on stderr, got: %s", stderr)
	}
	if hits["resolve"] != 1 || hits["manifest"] != 1 {
		t.Errorf("expected one resolve and one fetch, got %v", hits)
	}

	// A file that was changed on the way does not have the digest.
	srv, _ = subchainRegistry(t, resolve, strings.Replace(goodAirchain, "acme/st2110-send@1.0.0", "acme/st2110-send@1.0.1", 1))
	pullEnv(t, srv)
	_, _, err = runRoot(t, "pull", "acme/studio-c", "--insecure")
	if ee := exitError(t, err); !strings.Contains(ee.Error(), "acme/studio-c@1.2.0") || !strings.Contains(ee.Error(), "digest") {
		t.Errorf("expected a digest mismatch, got %q", ee.Error())
	}
}

// The pulled file is one of the catalog's: what a registry serves for
// example/quickstart is what catalog/example/quickstart.airchain holds.
func TestPull_Airchain_TheCatalogQuickstart(t *testing.T) {
	body, err := os.ReadFile(catalogAirchain(t))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	srv, _ := subchainRegistry(t, "", string(body))
	pullEnv(t, srv)
	stdout, stderr, err := runRoot(t, "pull", "example/quickstart@0.1.0", "--insecure")
	if err != nil {
		t.Fatalf("pull: %v\n%s", err, stderr)
	}
	if stdout != string(body) || !strings.Contains(stderr, "fetched example/quickstart@0.1.0 (kind=Airchain, ") {
		t.Errorf("expected the file and its kind, got:\n%s", stderr)
	}
}

// The fetched file is validated against the chain schema, and the kind
// the registry resolved must be the kind of the file it serves.
func TestPull_Airchain_ValidatedAndKindChecked(t *testing.T) {
	broken := swapAirchain(t, "      ref: acme/st2110-send@1.0.0\n", "      ref: acme/st2110-send\n")
	srv, _ := subchainRegistry(t, "", broken)
	pullEnv(t, srv)
	out := filepath.Join(t.TempDir(), "x.airchain")
	_, _, err := runRoot(t, "pull", "acme/studio-c@1.2.0", "-o", out, "--insecure")
	if ee := exitError(t, err); !strings.Contains(ee.Error(), "airchain file invalid") {
		t.Errorf("expected a chain schema failure, got %q", ee.Error())
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Errorf("output file written despite the validation failure")
	}

	resolve := `{"ref":"acme/studio-c@1.2.0","publisher":"acme","name":"studio-c","version":"1.2.0","kind":"Subchain"}`
	srv, _ = subchainRegistry(t, resolve, goodAirchain)
	pullEnv(t, srv)
	_, _, err = runRoot(t, "pull", "acme/studio-c", "--insecure")
	if ee := exitError(t, err); !strings.Contains(ee.Error(), "resolved the ref as kind Subchain but served a document of kind Airchain") {
		t.Errorf("expected the kind mismatch, got %q", ee.Error())
	}
}

// A licence belongs to a media function, and an airchain carries none:
// pull applies no licence check to one and prints no licence line. The
// chain schema leaves metadata open, so a file can carry
// metadata.license as a key the specification does not define; pull
// reads nothing from it.
func TestPull_Airchain_NoLicenceCheck(t *testing.T) {
	keyed := swapAirchain(t, "  tags: [studio, virtual-camera]\n",
		"  tags: [studio, virtual-camera]\n  license:\n    kind: commercial\n    contact: licensing@acme.example\n")

	for name, body := range map[string]string{
		"an airchain":                         goodAirchain,
		"an airchain that carries the key":    keyed,
		"an airchain with an unspecified key": strings.Replace(keyed, "kind: commercial", "kind: unspecified", 1),
	} {
		t.Run(name, func(t *testing.T) {
			gotAuth := "unset"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("Authorization")
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			pullEnv(t, srv)
			stdout, stderr, err := runRoot(t, "pull", "acme/studio-c@1.2.0", "--insecure")
			if err != nil {
				t.Fatalf("pull needs no licence token: %v\n%s", err, stderr)
			}
			if stdout != body {
				t.Errorf("expected the file on stdout, got: %s", stdout)
			}
			if gotAuth != "" {
				t.Errorf("expected an anonymous fetch, got Authorization %q", gotAuth)
			}
			for _, banned := range []string{"License", "license", "locked", "commercial"} {
				if strings.Contains(stderr, banned) {
					t.Errorf("stderr unexpectedly contained %q\n%s", banned, stderr)
				}
			}
		})
	}
}

// ----- inspect ----------------------------------------------------------

func TestInspect_Airchain_File(t *testing.T) {
	path := writeAirchainFile(t, goodAirchain)
	stdout, stderr, err := runRoot(t, "inspect", path)
	if err != nil {
		t.Fatalf("inspect: %v\n%s", err, stderr)
	}
	for _, want := range []string{
		"studio-c\n",
		"  ref:        acme/studio-c@1.2.0\n",
		"  kind:       Airchain\n",
		"  publisher:  acme\n",
		"Nodes: 4\n  - Camera 1 (cam1) — acme/st2110-receive@1.0.0\n  - cam2 — acme/st2110-receive@1.0.0\n",
		"Sub-chain instances: 2\n  - cam1_cond — acme/source-conditioning@0.1.0\n  - cam2_wide — local:wide-conform\n",
		"Local definitions: 1\n  - wide-conform\n",
		"Connections: 5\n  - cam1.video_out → cam1_cond.video_in\n",
		"Open inputs: 2\n  - switcher.video_in_6\n  - switcher.video_in_7\n",
		"Parameters: 1\n  - framing [enum] default faces\n",
		"Secrets: 1\n  - perception_model_key (used by cam1_cond)\n    API key for the perception model service.\n",
		"Tags: studio, virtual-camera\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output missing %q\n--- output ---\n%s", want, stdout)
		}
	}
}

// A ref resolves against the catalog directory to an airchain file as
// it does to a node manifest.
func TestInspect_Airchain_RefAgainstCatalogDir(t *testing.T) {
	cat, err := filepath.Abs("../../../catalog")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	stdout, _, err := runRoot(t, "inspect", "example/quickstart", "--catalog-dir", cat)
	if err != nil {
		t.Fatalf("inspect ref failed: %v", err)
	}
	for _, want := range []string{
		"  ref:        example/quickstart@0.1.0\n",
		"  - Test Pattern (test-pattern) — example/test-pattern@0.1.0\n",
		"  - Recorder (file-record) — example/file-record@0.1.0\n",
		"  - test-pattern.video_out → file-record.video_in\n",
		"  - test-pattern.audio_out → file-record.audio_in\n",
		"Open inputs: 0\nParameters: 0\nSecrets: 0\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output missing %q\n--- output ---\n%s", want, stdout)
		}
	}
}
