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
	const answer = `{
		"items":[
			{"ref":"acme/compositor","kind":"Node","publisher":"acme","name":"compositor",
			 "display_name":"Acme Compositor","description":"GPU compositor.",
			 "latest_version":"0.1.1","versions_count":3,"tags":["video"],"role":"transform"}
		],
		"total":1,"query":"compositor","offset":20,"has_more":true,"next_offset":21
	}`
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/search" {
			t.Errorf("expected /api/v1/search, got %s", r.URL.Path)
		}
		if got, want := r.URL.RawQuery, "kind=Node&limit=1&offset=20&q=compositor"; got != want {
			t.Errorf("query = %s, want %s", got, want)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept header = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(answer))
	}))
	got, err := c.Search(registry.SearchOptions{Query: "compositor", Kind: "Node", Limit: 1, Offset: 20})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("unexpected items: %+v", got.Items)
	}
	if it := got.Items[0]; it.Ref != "acme/compositor" || it.Kind != "Node" || it.LatestVersion != "0.1.1" || it.VersionsCount != 3 {
		t.Errorf("unexpected item: %+v", it)
	}
	if !got.HasMore || got.NextOffset == nil || *got.NextOffset != 21 {
		t.Errorf("has_more = %v, next_offset = %v, want true and 21", got.HasMore, got.NextOffset)
	}
	if string(got.Raw) != answer {
		t.Errorf("Raw = %s, want the answer as it came", got.Raw)
	}
}

func TestClient_List_SendsItsParameters(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/nodes" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got, want := r.URL.RawQuery, "cursor=tok123&kind=Airchain&per_page=5&publisher=acme&q=news"; got != want {
			t.Errorf("query = %s, want %s", got, want)
		}
		_, _ = w.Write([]byte(`{"items":[],"pagination":{"next_cursor":"abc"}}`))
	}))
	got, err := c.List(registry.ListOptions{Query: "news", Publisher: "acme", Kind: "Airchain", Cursor: "tok123", PerPage: 5})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got.Pagination.NextCursor != "abc" {
		t.Errorf("next_cursor = %q, want abc", got.Pagination.NextCursor)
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
