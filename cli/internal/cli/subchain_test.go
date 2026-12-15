package cli

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/manifestdigest"
)

// goodSubchain is a sub-chain document that validates against
// docs/spec/subchain.schema.json and passes every quality gate a
// sub-chain gets, with no warning: a description over 80 characters,
// tags, a homepage, a display name that is not a copy of the name, a
// long description, and inner refs pinned to an exact version or a
// patch range.
const goodSubchain = `apiVersion: airchain.io/v1
kind: Subchain
metadata:
  name: camera-conditioning
  version: 0.1.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/camera-conditioning
  description: >
    Conforms a camera to the house format and reframes it into a family
    of virtual cameras that a switcher can take as separate sources.
  homepage: https://example.com/acme/camera-conditioning
  tags: [conditioning, reframe]
spec:
  params:
    - id: virtual_cameras
      type: integer
      default: 2
      range: [1, 8]
  inputs:
    - id: video_in
      required: true
      media:
        type: video/v210
  outputs:
    - id: vcam
      media:
        type: video/v210
      cardinality:
        param: virtual_cameras
        indexPattern: "vcam-{index}"
  nodes:
    - id: conform
      ref: acme/frame-conform@~1.2.0
    - id: reframe
      ref: acme/reframer@2.0.1
      config:
        cameras: { $param: virtual_cameras }
  connections:
    - { from: $inputs.video_in, to: conform.video_in }
    - { from: conform.video_out, to: reframe.video_in }
    - { from: reframe.vcam_out, to: $outputs.vcam }
  ui:
    displayName: House Camera Profile
    longDescription: Conform and reframe a camera before it reaches the switcher.
`

// subchainShortDescription is goodSubchain's description cut down to
// one that fails description_too_short.
func subchainShortDescription(t *testing.T) string {
	t.Helper()
	return swap(t, "  description: >\n    Conforms a camera to the house format and reframes it into a family\n    of virtual cameras that a switcher can take as separate sources.\n", "  description: A camera profile.\n")
}

// writeSubchain stashes a sub-chain document in a temp dir. The schema
// is found from the test's working directory, inside the repo.
func writeSubchain(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "camera-conditioning.subchain.airchain.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

// swap replaces exactly one occurrence of old in goodSubchain.
func swap(t *testing.T, old, new string) string {
	t.Helper()
	if strings.Count(goodSubchain, old) != 1 {
		t.Fatalf("fixture does not hold %q exactly once", old)
	}
	return strings.Replace(goodSubchain, old, new, 1)
}

// noNetwork is a registry that fails the test when it is reached.
func noNetwork(t *testing.T, why string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("registry was reached (%s): %s %s", why, r.Method, r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func exitError(t *testing.T, err error) *ExitError {
	t.Helper()
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if ee.Code != 1 {
		t.Errorf("expected exit code 1, got %d", ee.Code)
	}
	return ee
}

// ----- validate --quality ---------------------------------------------

func TestValidate_Quality_SubchainRunsItsGates(t *testing.T) {
	path := writeSubchain(t, goodSubchain)
	stdout, stderr, err := runRoot(t, "validate", path, "--quality", "--strict")
	if err != nil {
		t.Fatalf("validate --quality --strict: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("expected ✓ valid line, got: %s", stdout)
	}
	// A clean sub-chain has no finding at all: the node-only gates on
	// images, health and examples do not run for it.
	if stderr != "" {
		t.Errorf("expected no findings and no skip notice, got: %s", stderr)
	}
}

func TestValidate_Quality_SubchainErrorFails(t *testing.T) {
	path := writeSubchain(t, swap(t, "displayName: House Camera Profile", "displayName: Camera Conditioning"))
	_, stderr, err := runRoot(t, "validate", path, "--quality")
	ee := exitError(t, err)
	if !strings.Contains(stderr, "✗ displayName_trivial") {
		t.Errorf("expected displayName_trivial on stderr, got: %s", stderr)
	}
	if ee.Error() != "sub-chain failed quality gates" {
		t.Errorf("unexpected message %q", ee.Error())
	}
}

func TestValidate_Quality_SubchainUnpinnedRef(t *testing.T) {
	path := writeSubchain(t, swap(t, "acme/reframer@2.0.1", "acme/reframer@^2.0.0"))

	stdout, stderr, err := runRoot(t, "validate", path, "--quality")
	if err != nil {
		t.Fatalf("a warning must not fail validate --quality: %v", err)
	}
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("expected ✓ valid line, got: %s", stdout)
	}
	for _, want := range []string{"⚠ subchain_unpinned_ref", `spec.nodes[1].ref "acme/reframer@^2.0.0"`} {
		if !strings.Contains(stderr, want) {
			t.Errorf("expected %q on stderr, got: %s", want, stderr)
		}
	}

	_, _, err = runRoot(t, "validate", path, "--quality", "--strict")
	if ee := exitError(t, err); ee.Error() != "sub-chain has quality warnings (--strict)" {
		t.Errorf("unexpected --strict message %q", ee.Error())
	}
}

// The published example is checked by its gates, not skipped. Its own
// findings are the example's business, so the outcome is not asserted.
func TestValidate_Quality_RunsOnTheSubchainExample(t *testing.T) {
	abs, err := filepath.Abs("../../../docs/spec/examples/source-conditioning.subchain.airchain.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	stdout, stderr, _ := runRoot(t, "validate", "--quality", abs)
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("expected ✓ valid line, got: %s", stdout)
	}
	if strings.Contains(stderr, "--quality skipped") {
		t.Errorf("the quality gates must run on a sub-chain, got: %s", stderr)
	}
}

// ----- publish ----------------------------------------------------------

func TestPublish_Subchain_DryRun(t *testing.T) {
	path := writeSubchain(t, goodSubchain)
	srv := noNetwork(t, "--dry-run")

	stdout, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--insecure")
	if err != nil {
		t.Fatalf("publish --dry-run: %v\n%s", err, stderr)
	}
	for _, want := range []string{
		"DRY RUN — would POST to " + srv.URL + "/api/v1/nodes/acme/camera-conditioning/versions",
		"  metadata.version: 0.1.0",
		"  X-Airchain-Schema-Version: 0.1",
		"  Content-Type: application/yaml",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("dry-run output missing %q\n%s", want, stdout)
		}
	}
	if stderr != "" {
		t.Errorf("a clean sub-chain has no findings, got: %s", stderr)
	}
}

// A sub-chain is sent exactly as a node manifest is: the same endpoint
// and headers, and the file's bytes as the body.
func TestPublish_Subchain_SendsTheNodeRequest(t *testing.T) {
	path := writeSubchain(t, goodSubchain)
	digest, err := manifestdigest.Digest([]byte(goodSubchain))
	if err != nil {
		t.Fatal(err)
	}

	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/nodes/acme/camera-conditioning/versions" {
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
		if !bytes.Equal(body, []byte(goodSubchain)) {
			t.Errorf("body is not the file's bytes")
		}
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"ref":"acme/camera-conditioning@0.1.0","publisher":"acme","name":"camera-conditioning","version":"0.1.0","kind":"Subchain","manifest_url":"https://registry.example/api/v1/nodes/acme/camera-conditioning@0.1.0/manifest.yaml","manifest_digest":"` + digest + `","warnings":[{"code":"no_homepage_url","message":"from the registry"}]}`))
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
		"publishing acme/camera-conditioning@0.1.0 to " + srv.URL,
		"✓ published acme/camera-conditioning@0.1.0",
		"digest:   " + digest,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output missing %q\n%s", want, stdout)
		}
	}
	if !strings.Contains(stderr, "warning [no_homepage_url]: from the registry") {
		t.Errorf("expected the registry's warning on stderr, got: %s", stderr)
	}
	if strings.Contains(stderr, "differs from the local digest") {
		t.Errorf("the local digest of a sub-chain should match the registry's, got: %s", stderr)
	}
}

func TestPublish_Subchain_QualityErrorBlocksBeforeNetwork(t *testing.T) {
	path := writeSubchain(t, subchainShortDescription(t))
	srv := noNetwork(t, "quality gate failed")
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, stderr, err := runRoot(t, "publish", path, "--insecure")
	ee := exitError(t, err)
	if !strings.Contains(stderr, "✗ description_too_short") {
		t.Errorf("expected description_too_short on stderr, got: %s", stderr)
	}
	if ee.Error() != "sub-chain failed publish-time quality gates; refusing to publish" {
		t.Errorf("unexpected message %q", ee.Error())
	}
}

func TestPublish_Subchain_UnpinnedRefWarnsAndStrictRefuses(t *testing.T) {
	path := writeSubchain(t, swap(t, "acme/frame-conform@~1.2.0", "acme/frame-conform@latest"))
	srv := noNetwork(t, "--dry-run")

	stdout, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--insecure")
	if err != nil {
		t.Fatalf("a warning must not block a publish: %v", err)
	}
	if !strings.Contains(stderr, "⚠ subchain_unpinned_ref") || !strings.Contains(stdout, "DRY RUN") {
		t.Errorf("expected the warning and the dry run, got:\n%s\n%s", stderr, stdout)
	}

	_, _, err = runRootWithEnv(t, srv, "publish", path, "--dry-run", "--strict", "--insecure")
	if ee := exitError(t, err); ee.Error() != "sub-chain has quality warnings (--strict); refusing to publish" {
		t.Errorf("unexpected --strict message %q", ee.Error())
	}
}

func TestPublish_Subchain_NoQualitySkipsGates(t *testing.T) {
	path := writeSubchain(t, subchainShortDescription(t))
	srv := noNetwork(t, "--dry-run")
	stdout, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--no-quality", "--insecure")
	if err != nil {
		t.Fatalf("publish --dry-run --no-quality: %v", err)
	}
	if stderr != "" || !strings.Contains(stdout, "DRY RUN — would POST to "+srv.URL+"/api/v1/nodes/acme/camera-conditioning/versions") {
		t.Errorf("expected a dry run with no findings, got:\n%s\n%s", stderr, stdout)
	}
}

// A sub-chain is validated against the sub-chain schema: a node inside
// a body takes no placement.
func TestPublish_Subchain_SchemaErrorRefused(t *testing.T) {
	path := writeSubchain(t, swap(t,
		"    - id: conform\n      ref: acme/frame-conform@~1.2.0\n",
		"    - id: conform\n      ref: acme/frame-conform@~1.2.0\n      placement: { zone: machine-room }\n"))
	srv := noNetwork(t, "schema validation failed")
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, stderr, err := runRoot(t, "publish", path, "--insecure")
	ee := exitError(t, err)
	if !strings.Contains(stderr, "✗ invalid") || !strings.Contains(stderr, "/spec/nodes/0") {
		t.Errorf("expected the schema issue on stderr, got: %s", stderr)
	}
	if ee.Error() != "sub-chain failed local validation; refusing to publish" {
		t.Errorf("unexpected message %q", ee.Error())
	}
}

// A name keeps the kind of its first version. The registry answers a
// publish of another kind with 409 KIND_MISMATCH, which is not a
// version collision.
func TestPublish_Subchain_KindMismatchHint(t *testing.T) {
	path := writeSubchain(t, goodSubchain)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"error":{"code":"CONFLICT","message":"acme/camera-conditioning is a Node","details":[{"code":"KIND_MISMATCH","path":"/kind","message":"the name holds a Node"}],"request_id":"req_k3v5m2x7q4zt"}}`))
	}))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, _, err := runRoot(t, "publish", path, "--insecure")
	ee := exitError(t, err)
	for _, want := range []string{"registry returned 409: CONFLICT", "acme/camera-conditioning is already published as another kind", "publish this sub-chain under another name"} {
		if !strings.Contains(ee.Error(), want) {
			t.Errorf("expected %q in the error, got: %s", want, ee.Error())
		}
	}
	if strings.Contains(ee.Error(), "bump metadata.version") {
		t.Errorf("a kind mismatch is not a version collision, got: %s", ee.Error())
	}
}

// ----- pull -------------------------------------------------------------

// subchainRegistry serves /resolve with the given JSON and body as the
// document of every version, and counts the requests it gets.
func subchainRegistry(t *testing.T, resolveJSON, body string) (*httptest.Server, map[string]int) {
	t.Helper()
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/resolve":
			hits["resolve"]++
			_, _ = w.Write([]byte(resolveJSON))
		case strings.HasPrefix(r.URL.Path, "/api/v1/nodes/") && strings.HasSuffix(r.URL.Path, "/manifest.yaml"):
			hits["manifest"]++
			w.Header().Set("X-Airchain-Schema-Version", "0.1")
			_, _ = w.Write([]byte(body))
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

// pullEnv isolates the licence and credential stores and points the CLI
// at srv.
func pullEnv(t *testing.T, srv *httptest.Server) {
	t.Helper()
	licenseEnv(t)
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
}

func TestPull_Subchain_ExactVersion(t *testing.T) {
	srv, hits := subchainRegistry(t, "", goodSubchain)
	pullEnv(t, srv)

	stdout, stderr, err := runRoot(t, "pull", "acme/camera-conditioning@0.1.0", "--insecure")
	if err != nil {
		t.Fatalf("pull: %v\n%s", err, stderr)
	}
	if stdout != goodSubchain {
		t.Errorf("expected the document on stdout, got: %s", stdout)
	}
	if !strings.Contains(stderr, "fetched acme/camera-conditioning@0.1.0 (kind=Subchain, schema=0.1, ") {
		t.Errorf("stderr missing the fetched line\n%s", stderr)
	}
	if strings.Contains(stderr, "License") {
		t.Errorf("a sub-chain has no licence line, got: %s", stderr)
	}
	if hits["resolve"] != 0 || hits["manifest"] != 1 {
		t.Errorf("an exact version is fetched without a resolve, got %v", hits)
	}
}

func TestPull_Subchain_ResolveCarriesKindAndDigest(t *testing.T) {
	digest, err := manifestdigest.Digest([]byte(goodSubchain))
	if err != nil {
		t.Fatal(err)
	}
	// What a registry returns for a sub-chain: kind, no role, no
	// licence tier and no image fields.
	resolve := `{"ref":"acme/camera-conditioning@0.1.0","publisher":"acme","name":"camera-conditioning","version":"0.1.0","kind":"Subchain","manifest_url":"https://registry.example/api/v1/nodes/acme/camera-conditioning@0.1.0/manifest.yaml","manifest_digest":"` + digest + `","yanked":false,"deprecated":false}`
	srv, hits := subchainRegistry(t, resolve, goodSubchain)
	pullEnv(t, srv)

	out := filepath.Join(t.TempDir(), "pulled.subchain.airchain.yaml")
	_, stderr, err := runRoot(t, "pull", "acme/camera-conditioning@^0.1.0", "-o", out, "--insecure")
	if err != nil {
		t.Fatalf("pull: %v\n%s", err, stderr)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != goodSubchain {
		t.Errorf("expected the document in %s (err %v)", out, err)
	}
	if !strings.Contains(stderr, "kind=Subchain") {
		t.Errorf("expected the kind on stderr, got: %s", stderr)
	}
	if hits["resolve"] != 1 || hits["manifest"] != 1 {
		t.Errorf("expected one resolve and one fetch, got %v", hits)
	}
}

// The kind the registry resolved must be the kind of the document it
// serves. --no-validate does not waive that.
func TestPull_ResolvedKindMustMatchDocument(t *testing.T) {
	resolve := `{"ref":"acme/camera-conditioning@0.1.0","publisher":"acme","name":"camera-conditioning","version":"0.1.0","kind":"Node"}`
	for _, extra := range [][]string{nil, {"--no-validate"}} {
		srv, _ := subchainRegistry(t, resolve, goodSubchain)
		pullEnv(t, srv)
		out := filepath.Join(t.TempDir(), "x.yaml")
		args := append([]string{"pull", "acme/camera-conditioning", "-o", out, "--insecure"}, extra...)
		_, _, err := runRoot(t, args...)
		ee := exitError(t, err)
		if !strings.Contains(ee.Error(), "resolved the ref as kind Node but served a document of kind Subchain") {
			t.Errorf("%v: expected the kind mismatch, got %q", extra, ee.Error())
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Errorf("%v: output file written despite the kind mismatch", extra)
		}
	}
}

func TestPull_Node_PrintsItsKind(t *testing.T) {
	resolve := `{"ref":"acme/test-node@1.0.0","publisher":"acme","name":"test-node","version":"1.0.0","kind":"Node"}`
	srv, _ := subchainRegistry(t, resolve, validSPDXManifest)
	pullEnv(t, srv)
	_, stderr, err := runRoot(t, "pull", "acme/test-node", "--insecure")
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if !strings.Contains(stderr, "fetched acme/test-node@1.0.0 (kind=Node, schema=0.1, ") {
		t.Errorf("expected the kind on stderr, got: %s", stderr)
	}
}

// The fetched document is validated against the schema of its own kind:
// a sub-chain that breaks the sub-chain schema is refused, and so is a
// node manifest body that calls itself a sub-chain.
func TestPull_Subchain_ValidatedAgainstItsSchema(t *testing.T) {
	bodies := map[string]string{
		"local ref in a published sub-chain": swap(t,
			"  connections:\n",
			"  subchains:\n    - id: grade\n      ref: local:house-grade\n  connections:\n"),
		"node manifest body": strings.Replace(validSPDXManifest, "kind: Node", "kind: Subchain", 1),
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			srv, _ := subchainRegistry(t, "", body)
			pullEnv(t, srv)
			out := filepath.Join(t.TempDir(), "x.yaml")
			_, _, err := runRoot(t, "pull", "acme/camera-conditioning@0.1.0", "-o", out, "--insecure")
			ee := exitError(t, err)
			if !strings.Contains(ee.Error(), "sub-chain invalid") {
				t.Errorf("expected a sub-chain schema failure, got %q", ee.Error())
			}
			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Errorf("output file written despite the validation failure")
			}
		})
	}
}

// A licence belongs to a media function, and a sub-chain carries none:
// pull applies no licence check to one and prints no licence line.
func TestPull_Subchain_NoLicenceCheck(t *testing.T) {
	gotAuth := "unset"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(goodSubchain))
	}))
	defer srv.Close()
	pullEnv(t, srv)
	stdout, stderr, err := runRoot(t, "pull", "acme/camera-conditioning@0.1.0", "--insecure")
	if err != nil {
		t.Fatalf("pull needs no licence token: %v\n%s", err, stderr)
	}
	if stdout != goodSubchain {
		t.Errorf("expected the document on stdout, got: %s", stdout)
	}
	if gotAuth != "" {
		t.Errorf("expected an anonymous fetch, got Authorization %q", gotAuth)
	}
	for _, banned := range []string{"License", "license", "locked"} {
		if strings.Contains(stderr, banned) {
			t.Errorf("stderr unexpectedly contained %q\n%s", banned, stderr)
		}
	}
}

// The sub-chain schema closes metadata, and metadata.license is not one
// of its keys: a document that carries it fails validation, on pull as
// on publish.
func TestSubchain_MetadataLicenseIsNotAKey(t *testing.T) {
	keyed := swap(t, "  tags: [conditioning, reframe]\n",
		"  tags: [conditioning, reframe]\n  license: { kind: free }\n")

	srv, _ := subchainRegistry(t, "", keyed)
	pullEnv(t, srv)
	stdout, _, err := runRoot(t, "pull", "acme/camera-conditioning@0.1.0", "--insecure")
	if ee := exitError(t, err); !strings.Contains(ee.Error(), "sub-chain invalid") || !strings.Contains(ee.Error(), "/metadata") {
		t.Errorf("expected a sub-chain schema failure at /metadata, got %q", ee.Error())
	}
	if stdout != "" {
		t.Errorf("an invalid document must not be written, got: %s", stdout)
	}

	path := writeSubchain(t, keyed)
	_, stderr, err := runRoot(t, "validate", path)
	exitError(t, err)
	if !strings.Contains(stderr, "✗ invalid") || !strings.Contains(stderr, "/metadata") {
		t.Errorf("expected the schema issue at /metadata on stderr, got: %s", stderr)
	}
}

func TestDocumentKind(t *testing.T) {
	cases := map[string]string{
		goodSubchain:                     "Subchain",
		validSPDXManifest:                "Node",
		"metadata:\n  name: no-kind\n":   "Node",
		"kind: Airchain\n":               "Airchain",
		"kind: [not, a, string\n":        "Node",
		"apiVersion: airchain.io/v1\n":   "Node",
		"kind: Subchain\nmetadata: {}\n": "Subchain",
	}
	for body, want := range cases {
		if got := documentKind([]byte(body)); got != want {
			t.Errorf("documentKind(%q) = %q, want %q", body, got, want)
		}
	}
}

// ----- inspect ----------------------------------------------------------

// inspect renders node manifests and airchain files. A sub-chain gets a
// message that names its kind, and no summary.
func TestInspect_RefusesSubchain(t *testing.T) {
	abs, err := filepath.Abs("../../../docs/spec/examples/source-conditioning.subchain.airchain.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	stdout, _, err := runRoot(t, "inspect", abs)
	ee := exitError(t, err)
	for _, want := range []string{
		"inspect renders node manifests (kind: Node) and airchain files (kind: Airchain)",
		"is kind Subchain",
		"airchain validate",
	} {
		if !strings.Contains(ee.Error(), want) {
			t.Errorf("expected %q in the error, got: %s", want, ee.Error())
		}
	}
	if stdout != "" {
		t.Errorf("no summary should be printed, got: %s", stdout)
	}
}

// ----- exit reporting ---------------------------------------------------

// Every subcommand silences Cobra's error line, so Report is where the
// binary prints why a command failed.
func TestReport_PrintsTheErrorAndRoutesTheCode(t *testing.T) {
	var buf bytes.Buffer
	if code := Report(nil, &buf); code != 0 || buf.Len() != 0 {
		t.Errorf("nil error: code %d, output %q", code, buf.String())
	}

	buf.Reset()
	if code := Report(NewExit(2, "not implemented"), &buf); code != 2 || buf.String() != "error: not implemented\n" {
		t.Errorf("ExitError: code %d, output %q", code, buf.String())
	}

	buf.Reset()
	if code := Report(errors.New("boom"), &buf); code != 1 || buf.String() != "error: boom\n" {
		t.Errorf("plain error: code %d, output %q", code, buf.String())
	}

	// The refusal of a sub-chain reaches the person who ran the command.
	subchain, err := filepath.Abs("../../../docs/spec/examples/source-conditioning.subchain.airchain.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	_, _, runErr := runRoot(t, "inspect", subchain)
	buf.Reset()
	if code := Report(runErr, &buf); code != 1 || !strings.HasPrefix(buf.String(), "error: inspect renders node manifests") {
		t.Errorf("sub-chain: code %d, output %q", code, buf.String())
	}
}
