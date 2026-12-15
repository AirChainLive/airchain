package registry_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/AirChainLive/airchain/cli/internal/registry"
)

// newTestClient spins up an httptest.Server and a Client pointed at it.
// The Client allows http:// because httptest is loopback.
func newTestClient(t *testing.T, h http.Handler) (*registry.Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := registry.New(registry.Options{BaseURL: srv.URL, AllowHTTP: true})
	if err != nil {
		t.Fatalf("registry.New: %v", err)
	}
	return c, srv
}

func TestNew_RejectsBadURL(t *testing.T) {
	if _, err := registry.New(registry.Options{BaseURL: "::not a url"}); err == nil {
		t.Fatal("expected error for malformed URL")
	}
}

func TestNew_DefaultsToThePublicRegistryWhenEmpty(t *testing.T) {
	c, err := registry.New(registry.Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got, want := c.BaseURL(), "https://airchain.live"; got != want {
		t.Errorf("default registry = %s, want %s", got, want)
	}
}

func TestNew_RejectsPlainHTTPNonLoopbackWithoutInsecure(t *testing.T) {
	_, err := registry.New(registry.Options{BaseURL: "http://example.com"})
	if err == nil {
		t.Fatal("expected error for plain http on non-loopback host")
	}
}

func TestNew_AllowsLoopbackHTTP(t *testing.T) {
	for _, u := range []string{"http://localhost:3000", "http://127.0.0.1:8080"} {
		if _, err := registry.New(registry.Options{BaseURL: u}); err != nil {
			t.Errorf("expected loopback %s to be allowed, got %v", u, err)
		}
	}
}

func TestNew_AllowsHTTPSAlways(t *testing.T) {
	if _, err := registry.New(registry.Options{BaseURL: "https://airchain.live"}); err != nil {
		t.Fatalf("https should always work: %v", err)
	}
}

func TestNew_AllowsInsecureHTTPWithFlag(t *testing.T) {
	c, err := registry.New(registry.Options{BaseURL: "http://example.com", AllowHTTP: true})
	if err != nil {
		t.Fatalf("AllowHTTP did not lift restriction: %v", err)
	}
	if c.Host() != "example.com" {
		t.Errorf("Host() = %s, want example.com", c.Host())
	}
}

func TestClient_Search_HappyPath(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/search" {
			t.Errorf("expected /api/v1/search, got %s", r.URL.Path)
		}
		if r.URL.Query().Get("q") != "compositor" {
			t.Errorf("expected q=compositor, got %s", r.URL.RawQuery)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept header = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items":[
				{"ref":"acme/compositor","publisher":"acme","name":"compositor",
				 "display_name":"Acme Compositor","description":"GPU compositor.",
				 "latest_version":"0.1.1","tags":["video"],"role":"transform"}
			],
			"pagination":{"next_cursor":"abc","total_count":1}
		}`))
	}))
	got, err := c.Search(registry.SearchOptions{Query: "compositor", PerPage: 20})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got.Items) != 1 || got.Items[0].Ref != "acme/compositor" {
		t.Errorf("unexpected items: %+v", got.Items)
	}
	if got.Pagination.NextCursor != "abc" {
		t.Errorf("expected next_cursor=abc, got %q", got.Pagination.NextCursor)
	}
}

func TestClient_List_PassesPublisherAndCursor(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/nodes" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("publisher") != "acme" {
			t.Errorf("publisher = %s", q.Get("publisher"))
		}
		if q.Get("cursor") != "tok123" {
			t.Errorf("cursor = %s", q.Get("cursor"))
		}
		_, _ = w.Write([]byte(`{"items":[],"pagination":{"next_cursor":""}}`))
	}))
	if _, err := c.List(registry.SearchOptions{Publisher: "acme", Cursor: "tok123"}); err != nil {
		t.Fatalf("List: %v", err)
	}
}

func TestClient_Resolve_HappyPath(t *testing.T) {
	c, srv := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/resolve" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("ref") != "acme/compositor" {
			t.Errorf("ref = %s", r.URL.Query().Get("ref"))
		}
		_, _ = w.Write([]byte(`{
			"ref":"acme/compositor@0.1.1",
			"publisher":"acme","name":"compositor","version":"0.1.1",
			"manifest_url":"` + "" + `","manifest_digest":"sha256:abc"}`))
	}))
	_ = srv
	got, err := c.Resolve("acme/compositor")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Version != "0.1.1" {
		t.Errorf("version = %q", got.Version)
	}
	if got.ManifestDigest != "sha256:abc" {
		t.Errorf("manifest_digest = %q", got.ManifestDigest)
	}
}

func TestClient_FetchManifestYAML_HappyPath(t *testing.T) {
	body := []byte("apiVersion: airchain.io/v1\nkind: Node\n")
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/api/v1/nodes/acme/compositor@0.1.1/manifest.yaml") {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/yaml")
		w.Header().Set("X-Airchain-Schema-Version", "0.1")
		_, _ = w.Write(body)
	}))
	got, sv, err := c.FetchManifestYAML("acme", "compositor", "0.1.1")
	if err != nil {
		t.Fatalf("FetchManifestYAML: %v", err)
	}
	if string(got) != string(body) {
		t.Errorf("body mismatch: %q vs %q", got, body)
	}
	if sv != "0.1" {
		t.Errorf("schema version = %q", sv)
	}
}

func TestClient_FetchManifestYAML_404(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"missing","request_id":"req_1"}}`))
	}))
	_, _, err := c.FetchManifestYAML("acme", "nope", "9.9.9")
	if !registry.IsNotFound(err) {
		t.Fatalf("expected IsNotFound, got %v", err)
	}
	var ae *registry.APIError
	if !errors.As(err, &ae) || ae.Code != "NOT_FOUND" || ae.RequestID != "req_1" {
		t.Errorf("APIError fields wrong: %+v", ae)
	}
}

func TestClient_GetMe_RequiresToken(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit when token missing")
	}))
	if _, err := c.GetMe(); err == nil {
		t.Fatal("expected error when calling GetMe without token")
	}
}

// meBody is the response body of GET /v1/me in registry-api.md §6.
const meBody = `{
  "id": "0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d",
  "github_login": "octocat",
  "name": "The Octocat",
  "email": "octocat@example.com",
  "image": "https://avatars.example/u/1",
  "created_at": "2026-03-01T09:00:00.000Z",
  "auth": {
    "source": "pat",
    "scopes": ["publish:write"]
  }
}`

func TestClient_GetMe_PassesBearer(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(meBody))
	}))
	c.SetToken("s3cret")
	if !c.Authenticated() {
		t.Error("expected Authenticated true after SetToken")
	}
	me, err := c.GetMe()
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	want := registry.Me{
		ID:          "0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d",
		GitHubLogin: "octocat",
		Name:        "The Octocat",
		Email:       "octocat@example.com",
		Image:       "https://avatars.example/u/1",
		CreatedAt:   "2026-03-01T09:00:00.000Z",
		Auth:        registry.MeAuth{Source: "pat", Scopes: []string{"publish:write"}},
	}
	if !reflect.DeepEqual(*me, want) {
		t.Errorf("GetMe = %+v, want %+v", *me, want)
	}
}

func TestClient_GetMe_401Unauthorized(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":{"code":"UNAUTHORIZED","message":"bad token"}}`))
	}))
	c.SetToken("badtok")
	_, err := c.GetMe()
	if !registry.IsUnauthorized(err) {
		t.Fatalf("expected IsUnauthorized, got %v", err)
	}
}

func TestClient_Publish_HappyPath(t *testing.T) {
	manifest := []byte("apiVersion: airchain.io/v1\nkind: Node\n")
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/api/v1/nodes/acme/compositor/versions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer pat" {
			t.Errorf("auth missing")
		}
		if r.Header.Get("Content-Type") != "application/yaml" {
			t.Errorf("content-type = %s", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("X-Airchain-Schema-Version") != registry.SchemaVersion {
			t.Errorf("schema version header = %s", r.Header.Get("X-Airchain-Schema-Version"))
		}
		got, _ := io.ReadAll(r.Body)
		if string(got) != string(manifest) {
			t.Errorf("body mismatch")
		}
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"ref":"acme/compositor@0.1.1","version":"0.1.1","name":"compositor","publisher":"acme","manifest_url":"u","manifest_digest":"sha256:abc"}`))
	}))
	c.SetToken("pat")
	res, err := c.Publish(registry.PublishOptions{
		Publisher:    "acme",
		Name:         "compositor",
		ManifestYAML: manifest,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if res.Version != "0.1.1" {
		t.Errorf("version = %q", res.Version)
	}
	if res.ManifestDigest != "sha256:abc" {
		t.Errorf("manifest_digest = %q", res.ManifestDigest)
	}
}

func TestClient_Publish_RequiresAuth(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server hit despite missing token")
	}))
	_, err := c.Publish(registry.PublishOptions{
		Publisher:    "acme",
		Name:         "compositor",
		ManifestYAML: []byte("x"),
	})
	if err == nil || !strings.Contains(err.Error(), "not authenticated") {
		t.Fatalf("expected auth error, got %v", err)
	}
}

func TestClient_Publish_409ConflictTyped(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"error":{"code":"CONFLICT","message":"version exists"}}`))
	}))
	c.SetToken("pat")
	_, err := c.Publish(registry.PublishOptions{
		Publisher:    "acme",
		Name:         "compositor",
		ManifestYAML: []byte("body"),
	})
	if !registry.IsConflict(err) {
		t.Fatalf("expected IsConflict, got %v", err)
	}
}

func TestClient_Publish_422ManifestInvalidWithDetails(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{
			"error":{
				"code":"MANIFEST_INVALID",
				"message":"schema validation failed",
				"details":[
					{"path":"/spec/role","message":"must be one of [...]"},
					{"path":"/metadata/version","message":"must be valid semver"}
				],
				"request_id":"req_42"
			}
		}`))
	}))
	c.SetToken("pat")
	_, err := c.Publish(registry.PublishOptions{
		Publisher:    "acme",
		Name:         "x",
		ManifestYAML: []byte("body"),
	})
	var ae *registry.APIError
	if !errors.As(err, &ae) {
		t.Fatalf("expected APIError, got %v", err)
	}
	if ae.HTTPStatus != 422 || ae.Code != "MANIFEST_INVALID" || len(ae.Details) != 2 {
		t.Errorf("unexpected APIError: %+v", ae)
	}
	if ae.Details[0].Path != "/spec/role" {
		t.Errorf("detail[0].path = %q", ae.Details[0].Path)
	}
	if !strings.Contains(ae.Error(), "req_42") {
		t.Errorf("Error() should include request_id: %s", ae.Error())
	}
}

func TestClient_Publish_403Forbidden(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"error":{"code":"FORBIDDEN","message":"no publish scope"}}`))
	}))
	c.SetToken("pat")
	_, err := c.Publish(registry.PublishOptions{
		Publisher:    "acme",
		Name:         "x",
		ManifestYAML: []byte("body"),
	})
	if !registry.IsForbidden(err) {
		t.Fatalf("expected IsForbidden, got %v", err)
	}
}

func TestClient_Publish_400MalformedRequest(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":{"code":"MALFORMED_REQUEST","message":"bad yaml"}}`))
	}))
	c.SetToken("pat")
	_, err := c.Publish(registry.PublishOptions{
		Publisher:    "acme",
		Name:         "x",
		ManifestYAML: []byte("body"),
	})
	var ae *registry.APIError
	if !errors.As(err, &ae) || ae.Code != "MALFORMED_REQUEST" {
		t.Fatalf("expected MALFORMED_REQUEST APIError, got %v", err)
	}
}

func TestClient_Publish_500InternalErrorPlainText(t *testing.T) {
	// Server returns plain text — exercise the RawBody fallback.
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte("crash"))
	}))
	c.SetToken("pat")
	_, err := c.Publish(registry.PublishOptions{
		Publisher:    "acme",
		Name:         "x",
		ManifestYAML: []byte("body"),
	})
	var ae *registry.APIError
	if !errors.As(err, &ae) {
		t.Fatalf("expected APIError, got %v", err)
	}
	if ae.HTTPStatus != 500 || ae.RawBody != "crash" {
		t.Errorf("unexpected APIError: %+v", ae)
	}
}

func TestClient_Publish_FlatErrorEnvelope(t *testing.T) {
	// Some servers return {"code":...,"message":...} without the
	// "error" wrapper. Make sure we still parse it.
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"code":"NOT_FOUND","message":"publisher missing"}`))
	}))
	c.SetToken("pat")
	_, err := c.Publish(registry.PublishOptions{
		Publisher:    "acme",
		Name:         "x",
		ManifestYAML: []byte("body"),
	})
	if !registry.IsNotFound(err) {
		t.Fatalf("expected IsNotFound, got %v", err)
	}
}

func TestClient_RateLimited429(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"error":{"code":"RATE_LIMITED","message":"slow down"}}`))
	}))
	_, err := c.Search(registry.SearchOptions{Query: "x"})
	var ae *registry.APIError
	if !errors.As(err, &ae) {
		t.Fatalf("expected APIError, got %v", err)
	}
	if ae.HTTPStatus != 429 || ae.Code != "RATE_LIMITED" {
		t.Errorf("unexpected: %+v", ae)
	}
}

func TestClient_UserAgentSent(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")
		if !strings.Contains(ua, "airchain-cli") {
			t.Errorf("User-Agent = %q, want airchain-cli prefix", ua)
		}
		_, _ = w.Write([]byte(`{"items":[],"pagination":{}}`))
	}))
	if _, err := c.Search(registry.SearchOptions{Query: "x"}); err != nil {
		t.Fatalf("Search: %v", err)
	}
}

func TestClient_VerifyLicense_HappyPath(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/api/v1/license/verify" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content-type = %s", got)
		}
		got, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(got), `"token":"airchain_lic_AAA"`) {
			t.Errorf("body missing token field: %s", got)
		}
		_, _ = w.Write([]byte(`{
			"valid":true,
			"scope":{"kind":"publisher","publisher":"acme"},
			"license":{"id":"lic_1","prefix":"airchain_lic_AAA","publisher":"acme","status":"active","expires_at":"2027-04-26T00:00:00Z"}
		}`))
	}))
	resp, err := c.VerifyLicense(registry.VerifyLicenseRequest{Token: "airchain_lic_AAA"})
	if err != nil {
		t.Fatalf("VerifyLicense: %v", err)
	}
	if !resp.Valid {
		t.Errorf("expected valid=true")
	}
	if resp.Scope.Kind != "publisher" || resp.Scope.Publisher != "acme" {
		t.Errorf("scope: %+v", resp.Scope)
	}
	if resp.License.Status != "active" {
		t.Errorf("license status = %q", resp.License.Status)
	}
}

func TestClient_VerifyLicense_InvalidNot4xx(t *testing.T) {
	// Registry returns 200 with valid=false; that's a successful
	// HTTP call, not an error.
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"valid":false,"reason":"REVOKED","scope":{},"license":{}}`))
	}))
	resp, err := c.VerifyLicense(registry.VerifyLicenseRequest{Token: "x"})
	if err != nil {
		t.Fatalf("expected success on 200, got %v", err)
	}
	if resp.Valid || resp.Reason != "REVOKED" {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestClient_VerifyLicense_PassesNodeRef(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(got), `"node_ref":"acme/transcription"`) {
			t.Errorf("body missing node_ref: %s", got)
		}
		_, _ = w.Write([]byte(`{"valid":true,"scope":{"kind":"node","publisher":"acme","node_ref":"acme/transcription"},"license":{}}`))
	}))
	if _, err := c.VerifyLicense(registry.VerifyLicenseRequest{Token: "t", NodeRef: "acme/transcription"}); err != nil {
		t.Fatalf("VerifyLicense: %v", err)
	}
}

func TestClient_VerifyLicense_5xxError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL","message":"boom"}}`))
	}))
	_, err := c.VerifyLicense(registry.VerifyLicenseRequest{Token: "t"})
	var ae *registry.APIError
	if !errors.As(err, &ae) || ae.HTTPStatus != 500 {
		t.Fatalf("expected 500 APIError, got %v", err)
	}
}

func TestClient_GetMyLicenses_RequiresToken(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be hit when token missing")
	}))
	if _, err := c.GetMyLicenses(); err == nil {
		t.Fatal("expected error without token")
	}
}

func TestClient_GetMyLicenses_HappyPath(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/me/licenses" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer pat" {
			t.Errorf("missing bearer")
		}
		_, _ = w.Write([]byte(`{
			"items":[
				{"id":"lic_1","prefix":"airchain_lic_AA","status":"active",
				 "scope":{"kind":"publisher","publisher":"acme"},
				 "publisher":"acme","issued_at":"2026-01-01"}
			]
		}`))
	}))
	c.SetToken("pat")
	resp, err := c.GetMyLicenses()
	if err != nil {
		t.Fatalf("GetMyLicenses: %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0].ID != "lic_1" {
		t.Errorf("unexpected items: %+v", resp.Items)
	}
}

func TestClient_BaseURLAndHost(t *testing.T) {
	c, err := registry.New(registry.Options{BaseURL: "https://airchain.live/", AllowHTTP: false})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.Host() != "airchain.live" {
		t.Errorf("Host = %q", c.Host())
	}
	// trailing slash should be stripped
	if strings.HasSuffix(c.BaseURL(), "/") {
		t.Errorf("BaseURL has trailing slash: %q", c.BaseURL())
	}
}

// A sub-chain resolves through the same endpoint as a node. The
// response says which kind the version holds, and carries no role, no
// licence tier and no image fields for a sub-chain.
func TestClient_Resolve_CarriesKind(t *testing.T) {
	for _, kind := range []string{"Node", "Subchain"} {
		c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/resolve" {
				t.Errorf("path = %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(`{
				"ref":"acme/source-conditioning@0.1.0",
				"publisher":"acme","name":"source-conditioning","version":"0.1.0",
				"kind":"` + kind + `","manifest_digest":"sha256:abc",
				"yanked":false,"deprecated":false}`))
		}))
		got, err := c.Resolve("acme/source-conditioning@^0.1.0")
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		if got.Kind != kind {
			t.Errorf("kind = %q, want %q", got.Kind, kind)
		}
	}
}

// A sub-chain document is published to the node endpoint, with the same
// headers, and its bytes are the body.
func TestClient_Publish_SubchainUsesTheNodeEndpoint(t *testing.T) {
	doc := []byte("apiVersion: airchain.io/v1\nkind: Subchain\nmetadata:\n  name: source-conditioning\n")
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/nodes/acme/source-conditioning/versions" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/yaml" {
			t.Errorf("Content-Type = %q", got)
		}
		if got := r.Header.Get("X-Airchain-Schema-Version"); got != registry.SchemaVersion {
			t.Errorf("X-Airchain-Schema-Version = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != string(doc) {
			t.Errorf("body = %q", body)
		}
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"ref":"acme/source-conditioning@0.1.0","version":"0.1.0","kind":"Subchain","manifest_digest":"sha256:abc"}`))
	}))
	c.SetToken("pat")
	got, err := c.Publish(registry.PublishOptions{Publisher: "acme", Name: "source-conditioning", ManifestYAML: doc})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if got.Ref != "acme/source-conditioning@0.1.0" || got.ManifestDigest != "sha256:abc" {
		t.Errorf("unexpected response: %+v", got)
	}
}

// A publish of the other kind under a name is a 409 CONFLICT whose
// details carry KIND_MISMATCH. A version collision is a 409 CONFLICT
// too, and is not one.
func TestClient_Publish_409KindMismatchTyped(t *testing.T) {
	publish := func(status int, body string) error {
		c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		c.SetToken("pat")
		_, err := c.Publish(registry.PublishOptions{Publisher: "acme", Name: "compositor", ManifestYAML: []byte("body")})
		return err
	}
	const inDetails = `{"error":{"code":"CONFLICT","message":"refused","details":[{"code":"KIND_MISMATCH","path":"/kind","message":"the name holds a Node"}]}}`
	for name, body := range map[string]string{
		"in a details entry": inDetails,
		"as the error code":  `{"error":{"code":"KIND_MISMATCH","message":"refused","details":[]}}`,
	} {
		if err := publish(409, body); !registry.IsKindMismatch(err) || !registry.IsConflict(err) {
			t.Errorf("%s: expected IsKindMismatch and IsConflict, got %v", name, err)
		}
	}
	if err := publish(409, `{"error":{"code":"CONFLICT","message":"version exists","details":[]}}`); registry.IsKindMismatch(err) {
		t.Errorf("a version collision is not a kind mismatch, got %v", err)
	}
	if err := publish(422, inDetails); registry.IsKindMismatch(err) {
		t.Errorf("only a 409 is a kind mismatch, got %v", err)
	}
	if registry.IsKindMismatch(errors.New("plain")) {
		t.Errorf("a plain error is not a kind mismatch")
	}
}
