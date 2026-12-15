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

// runRootWithEnv is like runRoot but sets the registry URL via the
// env var for the duration of the test. We also redirect
// AIRCHAIN_CREDENTIALS so login tests don't smash the user's real
// credentials file.
func runRootWithEnv(t *testing.T, srv *httptest.Server, args ...string) (string, string, error) {
	t.Helper()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	t.Setenv("AIRCHAIN_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.toml"))
	return runRoot(t, args...)
}

// ----- search ---------------------------------------------------------

func TestSearch_PrettyTableHappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/search") {
			t.Errorf("expected /api/v1/search, got %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
			"items":[
				{"ref":"acme/compositor","publisher":"acme","name":"compositor",
				 "display_name":"Compositor","description":"GPU video compositor.",
				 "latest_version":"0.1.1","tags":["video"]},
				{"ref":"acme/transcription","publisher":"acme","name":"transcription",
				 "display_name":"Transcription","description":"Live captions via ASR.",
				 "latest_version":"0.1.1","tags":["audio"]}
			],
			"pagination":{"next_cursor":""}
		}`))
	}))
	defer srv.Close()

	stdout, _, err := runRootWithEnv(t, srv, "search", "video", "--insecure")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	for _, want := range []string{"acme/compositor", "0.1.1", "GPU video compositor", "REF", "VERSION"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("search output missing %q\n%s", want, stdout)
		}
	}
}

func TestSearch_JSONFlag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[{"ref":"acme/foo","name":"foo","latest_version":"0.0.1"}],"pagination":{}}`))
	}))
	defer srv.Close()

	stdout, _, err := runRootWithEnv(t, srv, "search", "foo", "--json", "--insecure")
	if err != nil {
		t.Fatalf("search --json: %v", err)
	}
	if !strings.Contains(stdout, `"ref": "acme/foo"`) {
		t.Errorf("expected JSON output, got: %s", stdout)
	}
}

func TestSearch_FallbackToListWhenSearch404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/search"):
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"no search yet"}}`))
		case strings.HasPrefix(r.URL.Path, "/api/v1/nodes"):
			_, _ = w.Write([]byte(`{
				"items":[
					{"ref":"acme/compositor","name":"compositor","description":"video compositor",
					 "tags":["video"],"latest_version":"0.1.1"},
					{"ref":"acme/audio-analyzer","name":"audio-analyzer","description":"audio analyzer",
					 "tags":["audio"],"latest_version":"0.1.1"}
				],
				"pagination":{}
			}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	stdout, stderr, err := runRootWithEnv(t, srv, "search", "video", "--insecure")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	// Fallback hint goes to stderr.
	if !strings.Contains(stderr, "falling back") {
		t.Errorf("expected fallback warning on stderr, got: %s", stderr)
	}
	if !strings.Contains(stdout, "acme/compositor") {
		t.Errorf("expected substring-filtered hit for 'video', got: %s", stdout)
	}
	// Non-matching item filtered out.
	if strings.Contains(stdout, "audio-analyzer") {
		t.Errorf("expected 'audio-analyzer' to be filtered out for query 'video', got:\n%s", stdout)
	}
}

func TestSearch_NoFallbackFlag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"no"}}`))
	}))
	defer srv.Close()

	_, _, err := runRootWithEnv(t, srv, "search", "x", "--no-fallback", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if ee.Code != 1 {
		t.Errorf("expected exit code 1, got %d", ee.Code)
	}
}

func TestSearch_EmptyResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[],"pagination":{}}`))
	}))
	defer srv.Close()

	stdout, _, err := runRootWithEnv(t, srv, "search", "nope", "--insecure")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !strings.Contains(stdout, "no nodes match") {
		t.Errorf("expected 'no nodes match' message, got: %s", stdout)
	}
}

// ----- pull -----------------------------------------------------------

// The SPDX-string license form is read as free by pull, so these fixtures are not caught by the locked-license gate
// (absent / unspecified require a token; see pull_license_test.go).
const validSPDXManifest = `apiVersion: airchain.io/v1
kind: Node
metadata:
  name: test-node
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/test-node
  license: Apache-2.0
spec:
  role: generator
  provisioning:
    type: container
    image: registry.example.com/test:1.0.0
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
`

func TestPull_PinnedVersionToStdout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "manifest.yaml") {
			t.Errorf("expected manifest.yaml path, got %s", r.URL.Path)
		}
		w.Header().Set("X-Airchain-Schema-Version", "0.1")
		_, _ = w.Write([]byte(validSPDXManifest))
	}))
	defer srv.Close()

	stdout, stderr, err := runRootWithEnv(t, srv, "pull", "acme/test-node@1.0.0", "--insecure")
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if !strings.Contains(stdout, "apiVersion: airchain.io/v1") {
		t.Errorf("expected manifest body on stdout, got: %s", stdout)
	}
	if !strings.Contains(stderr, "schema=0.1") {
		t.Errorf("expected schema header on stderr, got: %s", stderr)
	}
}

func TestPull_UnpinnedUsesResolve(t *testing.T) {
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/resolve"):
			hits["resolve"]++
			if r.URL.Query().Get("ref") != "acme/test-node@latest" {
				t.Errorf("unexpected resolve ref: %s", r.URL.Query().Get("ref"))
			}
			_, _ = w.Write([]byte(`{"ref":"acme/test-node@1.0.0","publisher":"acme","name":"test-node","version":"1.0.0"}`))
		case strings.Contains(r.URL.Path, "manifest.yaml"):
			hits["manifest"]++
			if !strings.Contains(r.URL.Path, "@1.0.0") {
				t.Errorf("expected resolved version in manifest path, got: %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(validSPDXManifest))
		default:
			t.Errorf("unexpected: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	if _, _, err := runRootWithEnv(t, srv, "pull", "acme/test-node", "--insecure"); err != nil {
		t.Fatalf("pull: %v", err)
	}
	if hits["resolve"] != 1 || hits["manifest"] != 1 {
		t.Errorf("expected one /resolve and one /manifest hit, got %v", hits)
	}
}

// digestStub serves /resolve with the given manifest_digest and the
// manifest body for the resolved version.
func digestStub(digest string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/resolve"):
			_, _ = w.Write([]byte(`{"ref":"acme/test-node@1.0.0","publisher":"acme","name":"test-node","version":"1.0.0","manifest_digest":"` + digest + `"}`))
		case strings.Contains(r.URL.Path, "manifest.yaml"):
			_, _ = w.Write([]byte(validSPDXManifest))
		default:
			w.WriteHeader(404)
		}
	}))
}

func TestPull_VerifiesManifestDigest(t *testing.T) {
	want, err := manifestdigest.Digest([]byte(validSPDXManifest))
	if err != nil {
		t.Fatal(err)
	}
	srv := digestStub(want)
	defer srv.Close()
	stdout, _, err := runRootWithEnv(t, srv, "pull", "acme/test-node", "--insecure")
	if err != nil {
		t.Fatalf("pull with matching digest: %v", err)
	}
	if !strings.Contains(stdout, "name: test-node") {
		t.Errorf("expected manifest on stdout, got: %s", stdout)
	}
}

func TestPull_ManifestDigestMismatchFails(t *testing.T) {
	srv := digestStub("sha256:" + strings.Repeat("0", 64))
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "m.yaml")
	_, _, err := runRootWithEnv(t, srv, "pull", "acme/test-node@^1", "-o", out, "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) || !strings.Contains(ee.Error(), "manifest digest mismatch") {
		t.Fatalf("expected digest mismatch exit, got %v", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Errorf("output file written despite digest mismatch")
	}
}

func TestPull_OutputToFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(validSPDXManifest))
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "test.yaml")
	if _, _, err := runRootWithEnv(t, srv, "pull", "acme/test-node@1.0.0", "-o", out, "--insecure"); err != nil {
		t.Fatalf("pull: %v", err)
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(body, []byte(validSPDXManifest)) {
		t.Errorf("file content mismatch")
	}
}

func TestPull_ValidationFailureBlocksWrite(t *testing.T) {
	// Schema-invalid (no version, no spec); the free license keeps the
	// locked-license gate out of the picture so only validation is exercised.
	bad := []byte("apiVersion: airchain.io/v1\nkind: Node\nmetadata:\n  name: bad\n  license: Apache-2.0\n") // missing required fields
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bad)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "should-not-exist.yaml")
	_, _, err := runRootWithEnv(t, srv, "pull", "acme/bad@1.0.0", "-o", out, "--insecure")
	if err == nil {
		t.Fatal("expected validation failure")
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Errorf("expected output file to NOT be written on validation failure")
	}
}

func TestPull_NoValidateBypassesSchema(t *testing.T) {
	// Schema-invalid (no version, no spec); the free license keeps the
	// locked-license gate out of the picture so only validation is exercised.
	bad := []byte("apiVersion: airchain.io/v1\nkind: Node\nmetadata:\n  name: bad\n  license: Apache-2.0\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bad)
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "out.yaml")
	if _, _, err := runRootWithEnv(t, srv, "pull", "acme/bad@1.0.0", "-o", out, "--no-validate", "--insecure"); err != nil {
		t.Fatalf("pull --no-validate: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("expected file written with --no-validate, got %v", err)
	}
}

func TestPull_404FromManifest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"missing"}}`))
	}))
	defer srv.Close()

	_, _, err := runRootWithEnv(t, srv, "pull", "acme/missing@1.0.0", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if ee.Code != 1 {
		t.Errorf("expected exit code 1, got %d", ee.Code)
	}
}

func TestPull_InvalidRef(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit for invalid ref")
	}))
	defer srv.Close()

	for _, ref := range []string{"no-slash", "/leading-slash", "trailing/", "", "a/b/c"} {
		_, _, err := runRootWithEnv(t, srv, "pull", ref, "--insecure")
		if err == nil {
			t.Errorf("expected error for ref %q", ref)
		}
	}
}

// ----- login ----------------------------------------------------------

func TestLogin_HappyPathSavesCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/me" {
			t.Errorf("expected /api/v1/me, got %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer my-pat-token" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"id":"0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d","github_login":"alice","name":"Alice","email":"alice@example.com","image":null,"created_at":"2026-03-01T09:00:00.000Z","auth":{"source":"pat","scopes":["publish:write"]}}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	credsPath := filepath.Join(t.TempDir(), "creds.toml")
	t.Setenv("AIRCHAIN_CREDENTIALS", credsPath)

	root := newRoot("test")
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader("my-pat-token\n"))
	root.SetArgs([]string{"login", "--insecure"})
	if err := root.Execute(); err != nil {
		t.Fatalf("login: %v", err)
	}
	if !strings.Contains(stdout.String(), "authenticated as alice") {
		t.Errorf("expected 'authenticated as alice', got: %s", stdout.String())
	}
	body, err := os.ReadFile(credsPath)
	if err != nil {
		t.Fatalf("read creds: %v", err)
	}
	if !strings.Contains(string(body), "my-pat-token") {
		t.Errorf("expected token persisted, got: %s", body)
	}
	info, _ := os.Stat(credsPath)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected mode 0600, got %o", info.Mode().Perm())
	}
}

func TestLogin_BadTokenReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":{"code":"UNAUTHORIZED","message":"invalid token"}}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	t.Setenv("AIRCHAIN_CREDENTIALS", filepath.Join(t.TempDir(), "c.toml"))

	root := newRoot("test")
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader("bad-token\n"))
	root.SetArgs([]string{"login", "--insecure"})
	err := root.Execute()
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
}

func TestLogin_TokenFlagSkipsPrompt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d","github_login":"bob","name":"Bob","email":"bob@example.com","image":null,"created_at":"2026-03-01T09:00:00.000Z","auth":{"source":"pat","scopes":["publish:write"]}}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	t.Setenv("AIRCHAIN_CREDENTIALS", filepath.Join(t.TempDir(), "c.toml"))

	stdout, _, err := runRoot(t, "login", "--token", "mytoken", "--insecure")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if !strings.Contains(stdout, "authenticated as bob") {
		t.Errorf("expected github_login in output, got: %s", stdout)
	}
}

// github_login is one operator's field: a registry with another sign-in
// answers /v1/me without it.
func TestLogin_ResponseWithoutGitHubLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d","auth":{"source":"pat","scopes":["publish:write"]}}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	t.Setenv("AIRCHAIN_CREDENTIALS", filepath.Join(t.TempDir(), "c.toml"))

	stdout, _, err := runRoot(t, "login", "--token", "mytoken", "--insecure")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if !strings.Contains(stdout, "token validated on ") {
		t.Errorf("expected 'token validated on', got: %s", stdout)
	}
}

func TestLogin_NoValidateSkipsRoundtrip(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	t.Setenv("AIRCHAIN_CREDENTIALS", filepath.Join(t.TempDir(), "c.toml"))

	if _, _, err := runRoot(t, "login", "--token", "x", "--no-validate", "--insecure"); err != nil {
		t.Fatalf("login: %v", err)
	}
	if hit {
		t.Errorf("expected /me not to be hit with --no-validate")
	}
}

func TestLogin_RejectsEmptyToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit when token empty")
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	t.Setenv("AIRCHAIN_CREDENTIALS", filepath.Join(t.TempDir(), "c.toml"))

	root := newRoot("test")
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader("\n"))
	root.SetArgs([]string{"login", "--insecure"})
	err := root.Execute()
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError on empty token, got %v", err)
	}
}

// ----- publish --------------------------------------------------------

// findCatalogManifest returns an absolute path to a known-valid seed
// manifest the test can publish.
func findCatalogManifest(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../../../catalog/example/file-record.manifest.airchain.yaml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Skipf("seed manifest not present: %v", err)
	}
	return abs
}

func TestPublish_DryRunNoNetwork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit in --dry-run mode")
	}))
	defer srv.Close()

	manifest := findCatalogManifest(t)
	stdout, _, err := runRootWithEnv(t, srv, "publish", manifest, "--dry-run", "--insecure")
	if err != nil {
		t.Fatalf("publish --dry-run: %v", err)
	}
	for _, want := range []string{"DRY RUN", "X-Airchain-Schema-Version", "Content-Type"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("dry-run output missing %q\n%s", want, stdout)
		}
	}
}

func TestPublish_NotLoggedInGivesClearError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit when unauthenticated")
	}))
	defer srv.Close()

	manifest := findCatalogManifest(t)
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	t.Setenv("AIRCHAIN_CREDENTIALS", filepath.Join(t.TempDir(), "c.toml"))

	_, _, err := runRoot(t, "publish", manifest, "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "not logged in") {
		t.Errorf("expected 'not logged in', got %q", ee.Error())
	}
}

// preLogin writes a credentials.toml so subsequent commands have a
// token available.
func preLogin(t *testing.T, host, token string) string {
	t.Helper()
	creds := filepath.Join(t.TempDir(), "creds.toml")
	body := []byte(`[registry."` + host + `"]
token = "` + token + `"
default = true
`)
	if err := os.WriteFile(creds, body, 0o600); err != nil {
		t.Fatalf("write creds: %v", err)
	}
	t.Setenv("AIRCHAIN_CREDENTIALS", creds)
	return creds
}

func TestPublish_HappyPath(t *testing.T) {
	manifest := findCatalogManifest(t)
	manifestBody, _ := os.ReadFile(manifest)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if !strings.Contains(r.URL.Path, "/api/v1/nodes/example/file-record/versions") {
			t.Errorf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if !bytes.Equal(body, manifestBody) {
			t.Errorf("body mismatch")
		}
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"ref":"example/file-record@0.1.0","publisher":"example","name":"file-record","version":"0.1.0","manifest_url":"https://example.com/m.yaml","manifest_digest":"sha256:0123abc","url":"https://example.com/nodes/example/file-record"}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	host := strings.TrimPrefix(srv.URL, "http://")
	preLogin(t, host, "the-pat")

	stdout, _, err := runRoot(t, "publish", manifest, "--insecure")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if !strings.Contains(stdout, "✓ published example/file-record@0.1.0") {
		t.Errorf("expected success line, got: %s", stdout)
	}
	if !strings.Contains(stdout, "digest:   sha256:0123abc") {
		t.Errorf("expected manifest digest in output, got: %s", stdout)
	}
	// The response carries the node's page, so the CLI prints it.
	if !strings.Contains(stdout, "page:     https://example.com/nodes/example/file-record") {
		t.Errorf("expected the page address in output, got: %s", stdout)
	}
}

func TestPublish_409VersionCollisionGivesHint(t *testing.T) {
	manifest := findCatalogManifest(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"error":{"code":"CONFLICT","message":"version exists"}}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, _, err := runRoot(t, "publish", manifest, "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "bump metadata.version") {
		t.Errorf("expected version-bump hint, got: %s", ee.Error())
	}
}

func TestPublish_Private(t *testing.T) {
	manifest := findCatalogManifest(t)
	for _, tc := range []struct {
		name, reply, wantOut, wantErrOut, wantFail string
		status                                     int
	}{
		{name: "created private", status: 201,
			reply:   `{"ref":"example/file-record@0.1.0","visibility":"private"}`,
			wantOut: "visibility: private"},
		{name: "a registry that does not say so", status: 201,
			reply:      `{"ref":"example/file-record@0.1.0"}`,
			wantErrOut: "did not confirm"},
		{name: "already public", status: 409,
			reply:    `{"error":{"code":"CONFLICT","message":"refused","details":[{"code":"VISIBILITY_MISMATCH","message":"the node is public"}]}}`,
			wantFail: "nothing was published"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("visibility"); got != "private" {
					t.Errorf("visibility = %q", got)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.reply))
			}))
			defer srv.Close()
			t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
			preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

			stdout, stderr, err := runRoot(t, "publish", manifest, "--private", "--insecure")
			if tc.wantFail != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantFail) {
					t.Fatalf("expected %q, got %v", tc.wantFail, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("publish: %v", err)
			}
			if !strings.Contains(stdout, tc.wantOut) || !strings.Contains(stderr, tc.wantErrOut) {
				t.Errorf("stdout %s\nstderr %s", stdout, stderr)
			}
		})
	}
}

func TestPublish_422ManifestInvalidShowsDetails(t *testing.T) {
	manifest := findCatalogManifest(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{
			"error":{
				"code":"MANIFEST_INVALID","message":"bad",
				"details":[
					{"path":"/spec/role","message":"invalid"},
					{"path":"/metadata/name","message":"required"}
				]
			}
		}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, _, err := runRoot(t, "publish", manifest, "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "/spec/role") || !strings.Contains(ee.Error(), "/metadata/name") {
		t.Errorf("expected detail paths in error, got: %s", ee.Error())
	}
}

func TestPublish_LocalValidationFailsBeforeNetwork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit when local validation fails")
	}))
	defer srv.Close()

	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("apiVersion: airchain.io/v1\nkind: Node\nmetadata: {}\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	_, stderr, err := runRoot(t, "publish", bad, "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(stderr, "✗ invalid") {
		t.Errorf("expected ✗ invalid line, got: %s", stderr)
	}
}

// TestPublish_FlagOverrides asserts --publisher / --node override
// metadata when flagged.
func TestPublish_FlagOverridesPublisherName(t *testing.T) {
	manifest := findCatalogManifest(t)
	gotPath := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"ref":"acme/widget@1.0.0","version":"1.0.0","manifest_url":"x","manifest_digest":"sha256:x"}`))
	}))
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	preLogin(t, strings.TrimPrefix(srv.URL, "http://"), "tok")

	if _, _, err := runRoot(t, "publish", manifest, "--publisher", "acme", "--node", "widget", "--insecure"); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if !strings.Contains(gotPath, "/api/v1/nodes/acme/widget/versions") {
		t.Errorf("expected override to change the URL, got %q", gotPath)
	}
}

// A registry publishes node manifests, sub-chains and airchains. A
// document of any other kind fails local validation, and nothing is
// sent.
func TestPublish_RefusesUnknownKind(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit for a document of an unknown kind")
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "x.airchain")
	doc := "apiVersion: airchain.io/v1\nkind: Chain\nmetadata:\n  name: x\n  manifestVersion: \"0.1\"\n"
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, stderr, err := runRootWithEnv(t, srv, "publish", path, "--dry-run", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(stderr, `unknown kind "Chain"; expected Node, Airchain or Subchain`) {
		t.Errorf("expected the unknown kind on stderr, got: %s", stderr)
	}
	if !strings.Contains(ee.Error(), "failed local validation; refusing to publish") {
		t.Errorf("unexpected message %q", ee.Error())
	}
}
