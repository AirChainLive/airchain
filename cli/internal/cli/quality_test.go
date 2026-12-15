package cli

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goodManifest is the YAML payload tests publish/validate against.
// It mirrors the catalog shape (license object form, semver image tag, > 80-char description, distinct displayName) so the
// quality gates pass clean.
const goodManifest = `apiVersion: airchain.io/v1
kind: Node
metadata:
  ref: acme/widget
  name: widget
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  license:
    kind: commercial
    contact: "licensing@example.com"
  image:
    ref: "acme/widget:1.0.0"
  homepage: https://example.com/widget
  description: >
    The widget is a thoroughly engineered transform that takes inputs and
    produces outputs while remaining a delight to operate in production.
  tags:
    - transform
    - widget
spec:
  role: transform
  provisioning:
    type: container
    image: registry.example.com/widget:1.0.0
  inputs:
    - id: video_in
      media:
        type: video/v210
  outputs:
    - id: video_out
      media:
        type: video/v210
  integrations:
    mxl:
      role: [reader, writer]
      flowTypes: [video]
    nmos:
      endpoint:
        port: 8080
  health:
    probes:
      - kind: liveness
        type: http
        path: /healthz
        port: 8080
  ui:
    displayName: "Production Widget Transformer"
    longDescription: "A long description for the widget."
`

// writeManifest helps tests stash a synthetic manifest in a temp dir
// alongside the real schema (auto-discovered from the worktree root).
func writeManifest(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "widget.manifest.airchain.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

// ----- validate --quality --------------------------------------------

func TestValidate_Quality_CleanManifestPasses(t *testing.T) {
	path := writeManifest(t, goodManifest)
	stdout, _, err := runRoot(t, "validate", path, "--quality")
	if err != nil {
		t.Fatalf("validate --quality: %v", err)
	}
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("expected ✓ valid line, got: %s", stdout)
	}
}

func TestValidate_Quality_DescriptionTooShort(t *testing.T) {
	bad := strings.Replace(goodManifest,
		"The widget is a thoroughly engineered transform that takes inputs and\n    produces outputs while remaining a delight to operate in production.",
		"too short",
		1)
	path := writeManifest(t, bad)

	_, stderr, err := runRoot(t, "validate", path, "--quality")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if ee.Code != 1 {
		t.Errorf("expected exit code 1, got %d", ee.Code)
	}
	if !strings.Contains(stderr, "description_too_short") {
		t.Errorf("expected description_too_short in stderr, got: %s", stderr)
	}
}

func TestValidate_Quality_StrictWarningFails(t *testing.T) {
	// Valid + clean of errors but missing examples → warning only.
	path := writeManifest(t, goodManifest)
	_, stderr, err := runRoot(t, "validate", path, "--quality", "--strict")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError for warning under --strict, got %v", err)
	}
	if !strings.Contains(stderr, "no_examples") {
		t.Errorf("expected no_examples warning surfaced, got: %s", stderr)
	}
	_ = ee
}

func TestValidate_NoQualityFlag_DoesNotRunGates(t *testing.T) {
	// Even with description too short, plain `validate` (no
	// --quality) should pass because it only runs schema validation
	// and the schema doesn't constrain description length.
	bad := strings.Replace(goodManifest,
		"The widget is a thoroughly engineered transform that takes inputs and\n    produces outputs while remaining a delight to operate in production.",
		"short",
		1)
	path := writeManifest(t, bad)
	if _, _, err := runRoot(t, "validate", path); err != nil {
		t.Fatalf("validate (without --quality) should pass: %v", err)
	}
}

// ----- publish quality pre-flight ------------------------------------

func TestPublish_Quality_BlocksOnError_DryRun(t *testing.T) {
	// Manifest with mutable :latest tag — error.
	bad := strings.Replace(goodManifest,
		`"acme/widget:1.0.0"`, `"acme/widget:latest"`, 1)
	path := writeManifest(t, bad)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit when quality gates fail")
	}))
	defer srv.Close()

	_, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if ee.Code != 1 {
		t.Errorf("expected exit 1, got %d", ee.Code)
	}
	if !strings.Contains(stderr, "image_ref_mutable_tag") {
		t.Errorf("expected image_ref_mutable_tag in stderr, got: %s", stderr)
	}
}

func TestPublish_Quality_DryRun_CleanProducesNoErrors(t *testing.T) {
	path := writeManifest(t, goodManifest)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit in --dry-run")
	}))
	defer srv.Close()

	stdout, _, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--insecure")
	if err != nil {
		t.Fatalf("publish --dry-run: %v", err)
	}
	if !strings.Contains(stdout, "DRY RUN") {
		t.Errorf("expected DRY RUN output, got: %s", stdout)
	}
}

func TestPublish_Quality_StrictTreatsWarningsAsErrors(t *testing.T) {
	// goodManifest has no examples (warning) — under --strict this
	// should fail before any network I/O.
	path := writeManifest(t, goodManifest)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit when --strict gates fire")
	}))
	defer srv.Close()

	_, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--strict", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError under --strict, got %v", err)
	}
	if !strings.Contains(stderr, "no_examples") {
		t.Errorf("expected no_examples warning, got: %s", stderr)
	}
	_ = ee
}

func TestPublish_Quality_BlocksRealPublishBeforeNetwork(t *testing.T) {
	// description too short → error → must NOT hit the registry.
	bad := strings.Replace(goodManifest,
		"The widget is a thoroughly engineered transform that takes inputs and\n    produces outputs while remaining a delight to operate in production.",
		"too short",
		1)
	path := writeManifest(t, bad)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("registry was hit before quality gates ran: %s", r.URL.Path)
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, stderr, err := runRoot(t, "publish", path, "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(stderr, "description_too_short") {
		t.Errorf("expected description_too_short in stderr, got: %s", stderr)
	}
}

func TestPublish_NoQualityFlagSkipsGates(t *testing.T) {
	// description too short BUT --no-quality means we skip the
	// pre-flight; the request should reach the (mock) server.
	bad := strings.Replace(goodManifest,
		"The widget is a thoroughly engineered transform that takes inputs and\n    produces outputs while remaining a delight to operate in production.",
		"too short",
		1)
	path := writeManifest(t, bad)

	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"ref":"acme/widget@1.0.0","version":"1.0.0","manifest_url":"x","manifest_digest":"sha256:x"}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	if _, _, err := runRoot(t, "publish", path, "--no-quality", "--insecure"); err != nil {
		t.Fatalf("publish --no-quality: %v", err)
	}
	if !hit {
		t.Errorf("registry was never hit; --no-quality should let the publish proceed")
	}
}

// ----- publish output formatting -------------------------------------

func TestPublish_DryRun_PrintsFindings(t *testing.T) {
	// Use a manifest with one warning (no examples) and confirm the
	// CLI prints the warning bullet even when no errors fire.
	path := writeManifest(t, goodManifest)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit in --dry-run")
	}))
	defer srv.Close()

	_, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--insecure")
	if err != nil {
		t.Fatalf("publish --dry-run: %v", err)
	}
	if !strings.Contains(stderr, "no_examples") {
		t.Errorf("expected no_examples warning in stderr, got: %s", stderr)
	}
	if !strings.Contains(stderr, "⚠") {
		t.Errorf("expected ⚠ symbol for warning, got: %s", stderr)
	}
}
