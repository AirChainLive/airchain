package cli

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/dockerauth"
	"github.com/AirChainLive/airchain/cli/internal/licenses"
)

// licenseEnv sets up isolated XDG/HOME-equivalents so license tests
// don't smash the user's real licenses.toml or ~/.docker/config.json.
//
// Returns (licensesPath, dockerConfigPath).
func licenseEnv(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	lic := filepath.Join(dir, "licenses.toml")
	dockerCfg := filepath.Join(dir, "docker", "config.json")
	t.Setenv("AIRCHAIN_LICENSES", lic)
	t.Setenv("AIRCHAIN_CREDENTIALS", filepath.Join(dir, "credentials.toml"))
	t.Setenv("DOCKER_CONFIG", filepath.Dir(dockerCfg))
	return lic, dockerCfg
}

// licenseHandler stubs POST /api/v1/license/verify.
type licenseHandler struct {
	verify func(req map[string]any) (status int, body string)
	mine   func() (status int, body string)
}

func (h *licenseHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v1/license/verify" && r.Method == http.MethodPost:
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		st, resp := h.verify(body)
		w.WriteHeader(st)
		_, _ = w.Write([]byte(resp))
	case r.URL.Path == "/api/v1/me/licenses" && r.Method == http.MethodGet:
		if h.mine == nil {
			w.WriteHeader(404)
			return
		}
		st, resp := h.mine()
		w.WriteHeader(st)
		_, _ = w.Write([]byte(resp))
	default:
		w.WriteHeader(404)
	}
}

// ----- accept ------------------------------------------------------

func TestLicenseAccept_HappyPath(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			if req["token"] != "airchain_lic_TESTTOKEN" {
				t.Errorf("token = %v", req["token"])
			}
			return 200, `{
				"valid":true,
				"scope":{"kind":"publisher","publisher":"acme"},
				"license":{"id":"lic_1","prefix":"airchain_lic_TESTTOKEN_pfx",
				 "publisher":"acme","status":"active",
				 "expires_at":"2027-04-26T00:00:00Z"}
			}`
		},
	})
	defer srv.Close()

	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)
	stdout, _, err := runRoot(t, "license", "accept", "airchain_lic_TESTTOKEN", "--insecure")
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if !strings.Contains(stdout, "scope=publisher publisher=acme") {
		t.Errorf("expected scope summary, got: %s", stdout)
	}
	if !strings.Contains(stdout, "expires=2027-04-26") {
		t.Errorf("expected expires line, got: %s", stdout)
	}
	if !strings.Contains(stdout, "airchain pull acme/<name>") {
		t.Errorf("expected follow-up tip, got: %s", stdout)
	}

	// Persisted on disk?
	stored, err := licenses.Load(licPath)
	if err != nil || len(stored) != 1 {
		t.Fatalf("expected 1 stored license, got %d (err=%v)", len(stored), err)
	}
	if stored[0].Token != "airchain_lic_TESTTOKEN" || stored[0].ScopeKind != "publisher" {
		t.Errorf("stored entry wrong: %+v", stored[0])
	}
}

func TestLicenseAccept_InvalidToken(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":false,"reason":"NOT_FOUND","scope":{},"license":{}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	_, _, err := runRoot(t, "license", "accept", "airchain_lic_BAD", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "NOT_FOUND") {
		t.Errorf("expected reason in error, got %q", ee.Error())
	}
	stored, _ := licenses.Load(licPath)
	if len(stored) != 0 {
		t.Errorf("expected no stored license after invalid, got %d", len(stored))
	}
}

func TestLicenseAccept_ExpiredToken(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":false,"reason":"EXPIRED","scope":{},"license":{}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	_, _, err := runRoot(t, "license", "accept", "airchain_lic_OLD", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "EXPIRED") {
		t.Errorf("expected EXPIRED in error, got %q", ee.Error())
	}
}

func TestLicenseAccept_5xxErrorSurfaced(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL","message":"oops"}}`))
	}))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	_, _, err := runRoot(t, "license", "accept", "x", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
}

func TestLicenseAccept_WritesDockerConfig(t *testing.T) {
	_, dockerCfg := licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":true,
				"scope":{"kind":"publisher","publisher":"acme"},
				"license":{"prefix":"airchain_lic_TOKEN","status":"active"}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if _, _, err := runRoot(t, "license", "accept", "airchain_lic_TOKEN", "--insecure"); err != nil {
		t.Fatalf("accept: %v", err)
	}
	body, err := os.ReadFile(dockerCfg)
	if err != nil {
		t.Fatalf("read docker config: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(body, &cfg); err != nil {
		t.Fatalf("parse docker config: %v", err)
	}
	auths, _ := cfg["auths"].(map[string]any)
	host, _ := dockerauth.HostFromRegistryURL(srv.URL)
	if _, ok := auths[host]; !ok {
		t.Errorf("expected auths[%s], got: %v", host, auths)
	}
}

func TestLicenseAccept_NodeScope(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":true,
				"scope":{"kind":"node","publisher":"acme","node_ref":"acme/transcription"},
				"license":{"prefix":"pfx_NODE","status":"active"}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, _, err := runRoot(t, "license", "accept", "airchain_lic_X", "--insecure")
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if !strings.Contains(stdout, "node=acme/transcription") {
		t.Errorf("expected node= in output, got: %s", stdout)
	}
	stored, _ := licenses.Load(licPath)
	if len(stored) != 1 || stored[0].NodeRef != "acme/transcription" {
		t.Errorf("unexpected stored: %+v", stored)
	}
}

func TestLicenseAccept_RejectsEmptyToken(t *testing.T) {
	_, _ = licenseEnv(t)
	_, _, err := runRoot(t, "license", "accept", "   ", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
}

func TestLicenseAccept_MissingScopeKindRefuses(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":true,"scope":{},"license":{}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	_, _, err := runRoot(t, "license", "accept", "tok", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError when scope.kind missing, got %v", err)
	}
	if !strings.Contains(ee.Error(), "scope.kind") {
		t.Errorf("expected scope.kind message, got %q", ee.Error())
	}
}

// ----- list --------------------------------------------------------

func TestLicenseList_LocalEmpty(t *testing.T) {
	_, _ = licenseEnv(t)
	stdout, _, err := runRoot(t, "license", "list")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(stdout, "no stored licenses") {
		t.Errorf("expected empty banner, got: %s", stdout)
	}
}

func TestLicenseList_LocalTable(t *testing.T) {
	licPath, _ := licenseEnv(t)
	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: "http://localhost:3000",
			Token:       "airchain_lic_AAA",
			Prefix:      "airchain_lic_AAA",
			ScopeKind:   licenses.ScopePublisher,
			Publisher:   "acme",
		},
		{
			RegistryURL: "http://localhost:3000",
			Token:       "airchain_lic_BBB",
			Prefix:      "airchain_lic_BBB",
			ScopeKind:   licenses.ScopeNode,
			Publisher:   "acme",
			NodeRef:     "acme/transcription",
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	stdout, _, err := runRoot(t, "license", "list")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, want := range []string{"PUBLISHER", "SCOPE", "PREFIX", "acme", "publisher", "node", "acme/transcription"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("list output missing %q\n%s", want, stdout)
		}
	}
}

func TestLicenseList_JSON(t *testing.T) {
	licPath, _ := licenseEnv(t)
	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "t", Prefix: "p", ScopeKind: licenses.ScopePublisher, Publisher: "acme"},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	stdout, _, err := runRoot(t, "license", "list", "--json")
	if err != nil {
		t.Fatalf("list --json: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("parse JSON: %v\n%s", err, stdout)
	}
	if _, ok := out["local"]; !ok {
		t.Errorf("expected local key, got: %v", out)
	}
}

func TestLicenseList_Remote(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: nil,
		mine: func() (int, string) {
			return 200, `{"items":[
				{"id":"lic_1","prefix":"r_pfx","status":"active",
				 "scope":{"kind":"publisher","publisher":"acme"},
				 "publisher":"acme","issued_at":"2026-04-25T00:00:00Z"}
			]}`
		},
	})
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	preLogin(t, host, "the-pat")
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, _, err := runRoot(t, "license", "list", "--remote", "--insecure")
	if err != nil {
		t.Fatalf("list --remote: %v", err)
	}
	if !strings.Contains(stdout, "remote (server-side recipient-of licenses)") {
		t.Errorf("expected remote header, got: %s", stdout)
	}
	if !strings.Contains(stdout, "r_pfx") {
		t.Errorf("expected remote prefix in output, got: %s", stdout)
	}
}

func TestLicenseList_RemoteWithoutPATWarns(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: nil,
		mine: func() (int, string) {
			t.Error("server should not be hit without auth")
			return 500, "{}"
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	_, stderr, err := runRoot(t, "license", "list", "--remote", "--insecure")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(stderr, "no PAT") && !strings.Contains(stderr, "skipping") {
		t.Errorf("expected warning about missing PAT, got: %s", stderr)
	}
}

// ----- revoke ------------------------------------------------------

func TestLicenseRevoke_LocalRemovesEntry(t *testing.T) {
	licPath, dockerCfg := licenseEnv(t)
	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: "http://localhost:3000",
			Token:       "airchain_lic_AAA",
			Prefix:      "airchain_lic_AAA",
			ScopeKind:   licenses.ScopePublisher,
			Publisher:   "acme",
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := dockerauth.WriteAirchainAuth(dockerCfg, "localhost:3000", "airchain_lic_AAA"); err != nil {
		t.Fatalf("seed docker: %v", err)
	}

	stdout, _, err := runRoot(t, "license", "revoke", "airchain_lic_AAA")
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if !strings.Contains(stdout, "Removed local license") {
		t.Errorf("expected Removed line, got: %s", stdout)
	}
	if !strings.Contains(stdout, "remains valid on the server") {
		t.Errorf("expected server-side note, got: %s", stdout)
	}
	left, _ := licenses.Load(licPath)
	if len(left) != 0 {
		t.Errorf("expected store cleared, got %v", left)
	}

	// Docker auth should also be gone (no other licenses for that registry).
	body, err := os.ReadFile(dockerCfg)
	if err != nil {
		t.Fatalf("read docker cfg: %v", err)
	}
	if strings.Contains(string(body), "localhost:3000") {
		t.Errorf("expected docker auth for localhost:3000 to be cleaned up, got: %s", body)
	}
}

func TestLicenseRevoke_PrefixUnknown(t *testing.T) {
	licPath, _ := licenseEnv(t)
	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "t", Prefix: "AAA", ScopeKind: "publisher", Publisher: "j"},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	_, _, err := runRoot(t, "license", "revoke", "ZZZ")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "No stored license matches prefix") {
		t.Errorf("expected helpful error, got %q", ee.Error())
	}
}

func TestLicenseRevoke_PreservesOtherEntriesForSameRegistry(t *testing.T) {
	licPath, dockerCfg := licenseEnv(t)
	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{RegistryURL: "http://localhost:3000", Token: "tA", Prefix: "PFXA", ScopeKind: "publisher", Publisher: "acme"},
		{RegistryURL: "http://localhost:3000", Token: "tB", Prefix: "PFXB", ScopeKind: "publisher", Publisher: "globex"},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := dockerauth.WriteAirchainAuth(dockerCfg, "localhost:3000", "tA"); err != nil {
		t.Fatalf("seed docker: %v", err)
	}

	if _, _, err := runRoot(t, "license", "revoke", "PFXA"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	left, _ := licenses.Load(licPath)
	if len(left) != 1 || left[0].Prefix != "PFXB" {
		t.Errorf("expected only PFXB to remain, got %+v", left)
	}
	// docker auth should NOT be cleared because tB still exists.
	body, _ := os.ReadFile(dockerCfg)
	if !strings.Contains(string(body), "localhost:3000") {
		t.Errorf("expected docker auth to remain because another license exists for the registry, got: %s", body)
	}
}

func TestLicenseRevoke_RejectsEmptyPrefix(t *testing.T) {
	_, _ = licenseEnv(t)
	_, _, err := runRoot(t, "license", "revoke", "")
	if err == nil {
		t.Fatal("expected error for empty prefix")
	}
}

// ----- verify ------------------------------------------------------

func TestLicenseVerify_HappyPath(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":true,"scope":{"kind":"publisher","publisher":"acme"},"license":{}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, _, err := runRoot(t, "license", "verify", "airchain_lic_X", "--insecure")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !strings.Contains(stdout, "✓ valid") {
		t.Errorf("expected ✓ valid, got: %s", stdout)
	}
}

func TestLicenseVerify_InvalidExitsNonzero(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":false,"reason":"REVOKED","scope":{},"license":{}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	_, _, err := runRoot(t, "license", "verify", "x", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "REVOKED") {
		t.Errorf("expected REVOKED, got %q", ee.Error())
	}
}

func TestLicenseVerify_DoesNotStore(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":true,"scope":{"kind":"publisher","publisher":"acme"},"license":{}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if _, _, err := runRoot(t, "license", "verify", "x", "--insecure"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	stored, _ := licenses.Load(licPath)
	if len(stored) != 0 {
		t.Errorf("verify should not store; got %+v", stored)
	}
}

func TestLicenseVerify_NodeFlagPassedToServer(t *testing.T) {
	_, _ = licenseEnv(t)
	gotNode := ""
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			gotNode, _ = req["node_ref"].(string)
			return 200, `{"valid":true,"scope":{"kind":"node","publisher":"acme","node_ref":"acme/transcription"},"license":{}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if _, _, err := runRoot(t, "license", "verify", "x", "--node", "acme/transcription", "--insecure"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if gotNode != "acme/transcription" {
		t.Errorf("expected node_ref forwarded to server, got %q", gotNode)
	}
}

func TestLicenseVerify_JSONFlag(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(&licenseHandler{
		verify: func(req map[string]any) (int, string) {
			return 200, `{"valid":true,"scope":{"kind":"publisher","publisher":"acme"},"license":{}}`
		},
	})
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, _, err := runRoot(t, "license", "verify", "x", "--json", "--insecure")
	if err != nil {
		t.Fatalf("verify --json: %v", err)
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\n%s", err, stdout)
	}
	if resp["valid"] != true {
		t.Errorf("expected valid=true in json, got: %v", resp)
	}
}

// ----- help wiring -------------------------------------------------

func TestLicense_HelpListsSubcommands(t *testing.T) {
	stdout, _, err := runRoot(t, "license", "--help")
	if err != nil {
		t.Fatalf("license --help: %v", err)
	}
	for _, want := range []string{"accept", "list", "revoke", "verify"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("license --help missing %q\n%s", want, stdout)
		}
	}
}

func TestRoot_HelpListsLicense(t *testing.T) {
	stdout, _, err := runRoot(t, "--help")
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	if !strings.Contains(stdout, "license") {
		t.Errorf("root --help missing license, got: %s", stdout)
	}
}

func TestLicenseAccept_RequiresArg(t *testing.T) {
	_, _ = licenseEnv(t)
	_, _, err := runRoot(t, "license", "accept")
	if err == nil {
		t.Fatal("expected error when accept called without token")
	}
}

func TestLicenseRevoke_RequiresArg(t *testing.T) {
	_, _ = licenseEnv(t)
	_, _, err := runRoot(t, "license", "revoke")
	if err == nil {
		t.Fatal("expected error when revoke called without prefix")
	}
}

func TestLicenseVerify_RequiresArg(t *testing.T) {
	_, _ = licenseEnv(t)
	_, _, err := runRoot(t, "license", "verify")
	if err == nil {
		t.Fatal("expected error when verify called without token")
	}
}
