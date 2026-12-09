package cli

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AirChainLive/airchain/cli/internal/licenses"
)

// pullManifest builds a minimal valid manifest with a license block of
// the requested shape.
//
//	licenseBlock can be:
//	  ""                  -> license absent (unspecified)
//	  "free"              -> kind: free
//	  "commercial"        -> kind: commercial + contact
//	  "unspecified"       -> kind: unspecified
//	  "spdx"              -> SPDX-string form
func pullManifest(licenseBlock string) string {
	const head = `apiVersion: airchain.io/v1
kind: Node
metadata:
  name: test-node
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/test-node
`
	const tail = `spec:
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
	switch licenseBlock {
	case "":
		return head + tail
	case "free":
		return head + "  license:\n    kind: free\n    summary: \"MIT-style.\"\n" + tail
	case "commercial":
		return head + "  license:\n    kind: commercial\n    contact: \"licensing@acme.example\"\n    summary: \"Per-instance commercial license.\"\n" + tail
	case "unspecified":
		return head + "  license:\n    kind: unspecified\n" + tail
	case "spdx":
		return head + "  license: Apache-2.0\n" + tail
	}
	panic("unknown licenseBlock: " + licenseBlock)
}

// pullStub serves /resolve and manifest.yaml for the given manifest body.
func pullStub(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/resolve"):
			_, _ = w.Write([]byte(`{"ref":"acme/test-node@1.0.0","publisher":"acme","name":"test-node","version":"1.0.0"}`))
		case strings.Contains(r.URL.Path, "manifest.yaml"):
			w.Header().Set("X-Airchain-Schema-Version", "0.1")
			_, _ = w.Write([]byte(body))
		default:
			w.WriteHeader(404)
		}
	})
}

// ----- free / SPDX --------------------------------------------------

func TestPullLicense_FreeNoPrompt(t *testing.T) {
	licPath, _ := licenseEnv(t)
	_ = licPath
	srv := httptest.NewServer(pullStub(pullManifest("free")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, stderr, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure")
	if err != nil {
		t.Fatalf("pull free: %v", err)
	}
	if !strings.Contains(stdout, "apiVersion: airchain.io/v1") {
		t.Errorf("expected manifest body, got: %s", stdout)
	}
	if !strings.Contains(stderr, "License: Free") {
		t.Errorf("expected free-license summary on stderr, got: %s", stderr)
	}
}

func TestPullLicense_SPDXLegacyTreatedAsFree(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("spdx")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	_, stderr, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--no-validate", "--insecure")
	if err != nil {
		t.Fatalf("pull spdx: %v", err)
	}
	if !strings.Contains(stderr, "Apache-2.0") || !strings.Contains(stderr, "no commercial gate") {
		t.Errorf("expected SPDX-string passthrough message, got: %s", stderr)
	}
}

// ----- commercial: missing license ---------------------------------

func TestPullLicense_CommercialWithoutLicenseHardErrors(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("commercial")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	_, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "commercial node") {
		t.Errorf("expected commercial-error message, got: %s", ee.Error())
	}
	if !strings.Contains(ee.Error(), "licensing@acme.example") {
		t.Errorf("expected publisher contact in error, got: %s", ee.Error())
	}
	if !strings.Contains(ee.Error(), "airchain license accept") {
		t.Errorf("expected helpful next-step in error, got: %s", ee.Error())
	}
}

// ----- commercial: --license-token one-shot ------------------------

func TestPullLicense_CommercialOneShotTokenPasses(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("commercial")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, stderr, err := runRoot(t, "pull", "acme/test-node@1.0.0",
		"--license-token", "airchain_lic_oneShotTOKEN1234567890",
		"--insecure")
	if err != nil {
		t.Fatalf("pull commercial w/ --license-token: %v", err)
	}
	if !strings.Contains(stdout, "apiVersion: airchain.io/v1") {
		t.Errorf("expected manifest body, got: %s", stdout)
	}
	if !strings.Contains(stderr, "License: Commercial") {
		t.Errorf("expected commercial summary on stderr, got: %s", stderr)
	}
	if !strings.Contains(stderr, "--license-token") {
		t.Errorf("expected --license-token attribution, got: %s", stderr)
	}
}

func TestPullLicense_CommercialOneShotTokenSetsBearer(t *testing.T) {
	_, _ = licenseEnv(t)
	gotAuth := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "manifest.yaml") {
			gotAuth = r.Header.Get("Authorization")
			w.Header().Set("X-Airchain-Schema-Version", "0.1")
			_, _ = w.Write([]byte(pullManifest("commercial")))
			return
		}
		_, _ = w.Write([]byte(`{"ref":"acme/test-node@1.0.0","publisher":"acme","name":"test-node","version":"1.0.0"}`))
	}))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if _, _, err := runRoot(t, "pull", "acme/test-node@1.0.0",
		"--license-token", "airchain_lic_xxx",
		"--insecure"); err != nil {
		t.Fatalf("pull: %v", err)
	}
	if gotAuth != "Bearer airchain_lic_xxx" {
		t.Errorf("expected Bearer to be the license token, got %q", gotAuth)
	}
}

// ----- commercial: stored license matching -------------------------

func TestPullLicense_CommercialStoredNodeMatchPasses(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("commercial")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: licenses.CanonicalRegistryURL(srv.URL),
			Token:       "airchain_lic_NODE_TOKEN_XXXXXXXX",
			Prefix:      "airchain_lic_NODE_TOKEN",
			ScopeKind:   licenses.ScopeNode,
			Publisher:   "acme",
			NodeRef:     "acme/test-node",
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	stdout, stderr, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure")
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if !strings.Contains(stdout, "apiVersion") {
		t.Errorf("expected manifest body, got: %s", stdout)
	}
	if !strings.Contains(stderr, "stored token airchain_lic_NODE_TOKEN") {
		t.Errorf("expected stored-token attribution, got: %s", stderr)
	}
}

func TestPullLicense_CommercialStoredPublisherMatchPasses(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("commercial")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: licenses.CanonicalRegistryURL(srv.URL),
			Token:       "airchain_lic_PUB_TOKEN_AAAAAAAA",
			Prefix:      "airchain_lic_PUB_TOKEN",
			ScopeKind:   licenses.ScopePublisher,
			Publisher:   "acme",
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure"); err != nil {
		t.Fatalf("pull: %v", err)
	}
}

func TestPullLicense_CommercialStoredCatalogMatchPasses(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("commercial")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: licenses.CanonicalRegistryURL(srv.URL),
			Token:       "airchain_lic_CAT",
			Prefix:      "airchain_lic_CAT",
			ScopeKind:   licenses.ScopeCatalog,
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure"); err != nil {
		t.Fatalf("pull: %v", err)
	}
}

func TestPullLicense_CommercialStoredDifferentPublisherFails(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("commercial")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	// License is for globex; manifest publisher is acme — must fail.
	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: licenses.CanonicalRegistryURL(srv.URL),
			Token:       "airchain_lic_OTHER",
			Prefix:      "airchain_lic_OTHER",
			ScopeKind:   licenses.ScopePublisher,
			Publisher:   "globex",
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	_, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "commercial node") {
		t.Errorf("expected commercial-error, got: %s", ee.Error())
	}
}

func TestPullLicense_ExpiredStoredLicenseDoesntCover(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("commercial")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	past := mustTime(t, "2020-01-01T00:00:00Z")
	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: licenses.CanonicalRegistryURL(srv.URL),
			Token:       "airchain_lic_OLD",
			Prefix:      "airchain_lic_OLD",
			ScopeKind:   licenses.ScopePublisher,
			Publisher:   "acme",
			ExpiresAt:   &past,
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	_, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure")
	if err == nil {
		t.Fatal("expected commercial-error for expired license")
	}
}

// ----- unspecified: LOCKED (decision D17) ----------------------------

// TestPullLicense_UnspecifiedKindLockedWithoutToken asserts kind:
// unspecified is treated exactly like commercial: no token, no pull,
// and the error says why and what to do next.
func TestPullLicense_UnspecifiedKindLockedWithoutToken(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("unspecified")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError for a locked (unspecified) node, got %v", err)
	}
	for _, want := range []string{"unspecified", "locked", "airchain license accept", "--license-token"} {
		if !strings.Contains(ee.Error(), want) {
			t.Errorf("expected error to mention %q, got: %s", want, ee.Error())
		}
	}
	if strings.Contains(stdout, "apiVersion") {
		t.Errorf("manifest body must not be written for a locked node, got: %s", stdout)
	}
}

func TestPullLicense_UnspecifiedKindOneShotTokenPasses(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("unspecified")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, stderr, err := runRoot(t, "pull", "acme/test-node@1.0.0",
		"--license-token", "airchain_lic_oneShotTOKEN1234567890",
		"--insecure")
	if err != nil {
		t.Fatalf("pull unspecified w/ --license-token: %v", err)
	}
	if !strings.Contains(stdout, "apiVersion: airchain.io/v1") {
		t.Errorf("expected manifest body, got: %s", stdout)
	}
	if !strings.Contains(stderr, "License: Unspecified (locked; treated as commercial)") {
		t.Errorf("expected locked summary on stderr, got: %s", stderr)
	}
	if strings.Contains(stderr, "warning") {
		t.Errorf("a token-backed pull of a locked node is not a warning, got: %s", stderr)
	}
}

func TestPullLicense_UnspecifiedKindStoredLicensePasses(t *testing.T) {
	licPath, _ := licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("unspecified")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: licenses.CanonicalRegistryURL(srv.URL),
			Token:       "airchain_lic_PUB_TOKEN_AAAAAAAA",
			Prefix:      "airchain_lic_PUB_TOKEN",
			ScopeKind:   licenses.ScopePublisher,
			Publisher:   "acme",
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, stderr, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure"); err != nil {
		t.Fatalf("pull: %v", err)
	} else if !strings.Contains(stderr, "stored token airchain_lic_PUB_TOKEN") {
		t.Errorf("expected stored-token attribution, got: %s", stderr)
	}
}

// TestEnforceLicense_UnspecifiedLocked drives the gate directly: a
// manifest declaring kind: unspecified and one with no metadata.license
// at all are both refused without a token (strict or not) and both pass
// with one. --strict-license is not a factor in the decision.
func TestEnforceLicense_UnspecifiedLocked(t *testing.T) {
	unspecified := pullManifest("unspecified")
	absent := pullManifest("")
	for name, body := range map[string]string{"unspecified": unspecified, "absent": absent} {
		t.Run(name, func(t *testing.T) {
			lic := readManifestLicense([]byte(body))
			if name == "absent" && lic.declared {
				t.Fatal("absent fixture parsed as declared")
			}
			if name != "absent" && lic.Kind != "unspecified" {
				t.Fatalf("fixture parsed as kind %q, want unspecified", lic.Kind)
			}
			for _, strict := range []bool{false, true} {
				_, err := enforceLicense(enforceArgs{publisher: "acme", name: "test-node", license: lic, strict: strict})
				var ee *ExitError
				if !errors.As(err, &ee) {
					t.Fatalf("strict=%v: expected ExitError without a token, got %v", strict, err)
				}
				if !strings.Contains(ee.Error(), "locked") {
					t.Errorf("strict=%v: expected the locked explanation, got %s", strict, ee.Error())
				}
			}
			res, err := enforceLicense(enforceArgs{publisher: "acme", name: "test-node", license: lic, oneShotToken: "airchain_lic_TOKEN"})
			if err != nil {
				t.Fatalf("with token: unexpected error %v", err)
			}
			if !strings.Contains(res.summary, "(locked; treated as commercial)") || res.warning != "" {
				t.Errorf("with token: unexpected result %+v", res)
			}
		})
	}
}

// ----- absent: LOCKED like unspecified -------------------------------

// TestPullLicense_AbsentLicenseLockedWithoutToken asserts a manifest
// with no metadata.license is gated exactly like kind: unspecified: the
// registry reads absent as unspecified, so the CLI must not pass
// locally only to be refused with a 401 upstream.
func TestPullLicense_AbsentLicenseLockedWithoutToken(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected ExitError for an absent (locked) license, got %v", err)
	}
	for _, want := range []string{"metadata.license is absent", "locked", "airchain license accept", "--license-token"} {
		if !strings.Contains(ee.Error(), want) {
			t.Errorf("expected error to mention %q, got: %s", want, ee.Error())
		}
	}
	if strings.Contains(stdout, "apiVersion") {
		t.Errorf("manifest body must not be written for a locked node, got: %s", stdout)
	}
}

func TestPullLicense_AbsentLicenseOneShotTokenPasses(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	stdout, stderr, err := runRoot(t, "pull", "acme/test-node@1.0.0",
		"--license-token", "airchain_lic_oneShotTOKEN1234567890",
		"--insecure")
	if err != nil {
		t.Fatalf("pull absent w/ --license-token: %v", err)
	}
	if !strings.Contains(stdout, "apiVersion: airchain.io/v1") {
		t.Errorf("expected manifest body, got: %s", stdout)
	}
	if !strings.Contains(stderr, "License: Not declared (locked; treated as commercial)") {
		t.Errorf("expected locked summary on stderr, got: %s", stderr)
	}
}

// TestPullLicense_StrictLicenseIsNoOpForLocked asserts --strict-license
// neither blocks a token-backed pull of a locked node nor changes the
// no-token refusal: the flag only escalates an unknown kind.
func TestPullLicense_StrictLicenseIsNoOpForLocked(t *testing.T) {
	_, _ = licenseEnv(t)
	srv := httptest.NewServer(pullStub(pullManifest("")))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if _, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--strict-license",
		"--license-token", "airchain_lic_oneShotTOKEN1234567890", "--insecure"); err != nil {
		t.Fatalf("--strict-license must not block a token-backed pull: %v", err)
	}
	_, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--strict-license", "--insecure")
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected the locked refusal regardless of --strict-license, got %v", err)
	}
	if strings.Contains(ee.Error(), "strict-license") {
		t.Errorf("refusal must come from the lock, not the strict flag, got: %s", ee.Error())
	}
}

// ----- bearer-override behavior under stored license ---------------

func TestPullLicense_StoredLicenseBecomesBearerForFetch(t *testing.T) {
	licPath, _ := licenseEnv(t)
	gotAuth := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "manifest.yaml") {
			gotAuth = r.Header.Get("Authorization")
			w.Header().Set("X-Airchain-Schema-Version", "0.1")
			_, _ = w.Write([]byte(pullManifest("commercial")))
			return
		}
		_, _ = w.Write([]byte(`{"ref":"acme/test-node@1.0.0","publisher":"acme","name":"test-node","version":"1.0.0"}`))
	}))
	defer srv.Close()
	t.Setenv("AIRCHAIN_REGISTRY_URL", srv.URL)

	if err := licenses.Save(licPath, []licenses.StoredLicense{
		{
			RegistryURL: licenses.CanonicalRegistryURL(srv.URL),
			Token:       "airchain_lic_STOREDFORBEARER",
			Prefix:      "airchain_lic_STOREDFOR",
			ScopeKind:   licenses.ScopePublisher,
			Publisher:   "acme",
		},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, _, err := runRoot(t, "pull", "acme/test-node@1.0.0", "--insecure"); err != nil {
		t.Fatalf("pull: %v", err)
	}
	if gotAuth != "Bearer airchain_lic_STOREDFORBEARER" {
		t.Errorf("expected stored license to be set as Bearer, got %q", gotAuth)
	}
}

// ----- helpers ------------------------------------------------------

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tt, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("time.Parse %q: %v", s, err)
	}
	return tt
}
