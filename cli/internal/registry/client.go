// Package registry provides a thin HTTP client for the airchain
// registry API (see docs/spec/registry-api.md).
//
// The client is intentionally small: each method maps 1:1 to a spec
// endpoint, returns a typed *APIError on non-2xx, and never hides the
// raw response body when callers need it (e.g. manifest downloads).
//
// Manifests are passed around as []byte (raw YAML/JSON) — we don't try
// to mirror the manifest schema in Go types here. The validate package
// already handles schema enforcement; the client's job is wire I/O.
package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultRegistryURL is the public registry, the registry a command
// uses when neither --registry nor $AIRCHAIN_REGISTRY_URL names one.
const DefaultRegistryURL = "https://airchain.live"

// SchemaVersion is the X-Airchain-Schema-Version header value sent on
// publish. The draft spec has one version, 0.1.
const SchemaVersion = "0.1"

// UserAgent is sent on every request so server logs can attribute
// traffic.
var UserAgent = "airchain-cli/0.1.1"

// Client talks to a single airchain registry. Construct with New;
// the zero value is not useful.
type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
	token      string // bearer token, may be empty for anonymous
	userAgent  string
	allowHTTP  bool
}

// Options configures a Client.
type Options struct {
	// BaseURL is the registry root (e.g. https://airchain.live or
	// http://localhost:3000). The trailing /api/v1 prefix is added
	// automatically by per-method path builders.
	BaseURL string
	// Token is the PAT or session JWT. Empty means anonymous.
	Token string
	// HTTPClient lets callers inject a test transport. nil → default.
	HTTPClient *http.Client
	// UserAgent overrides the default UA string.
	UserAgent string
	// AllowHTTP must be true to permit a plain http:// BaseURL. Default
	// is https-only per spec §1. A loopback address (a registry run
	// locally) is allowed over http without it.
	AllowHTTP bool
}

// New constructs a Client. Returns an error if BaseURL is malformed or
// uses http:// without AllowHTTP set (loopback addresses are exempt).
func New(opts Options) (*Client, error) {
	raw := strings.TrimSpace(opts.BaseURL)
	if raw == "" {
		raw = DefaultRegistryURL
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse registry URL %q: %w", raw, err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("registry URL %q must be http or https", raw)
	}
	if u.Scheme == "http" && !opts.AllowHTTP && !isLoopback(u.Host) {
		return nil, fmt.Errorf("registry URL %q is plain http; pass --insecure to allow non-loopback http", raw)
	}
	// Strip trailing slash so path joins are predictable.
	u.Path = strings.TrimRight(u.Path, "/")

	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	ua := opts.UserAgent
	if ua == "" {
		ua = UserAgent
	}
	return &Client{
		baseURL:    u,
		httpClient: hc,
		token:      strings.TrimSpace(opts.Token),
		userAgent:  ua,
		allowHTTP:  opts.AllowHTTP,
	}, nil
}

// BaseURL returns the configured base URL string (without /api/v1).
func (c *Client) BaseURL() string { return c.baseURL.String() }

// Host returns just the host:port portion of the base URL — used as
// the credentials.toml key.
func (c *Client) Host() string { return c.baseURL.Host }

// SetToken swaps in a new bearer token (e.g. after `airchain login`).
func (c *Client) SetToken(t string) { c.token = strings.TrimSpace(t) }

// Authenticated reports whether a token is configured.
func (c *Client) Authenticated() bool { return c.token != "" }

// APIError is the typed shape of a non-2xx registry response per spec §7.
type APIError struct {
	HTTPStatus int           `json:"-"`
	Code       string        `json:"code"`
	Message    string        `json:"message"`
	Details    []ErrorDetail `json:"details,omitempty"`
	RequestID  string        `json:"request_id,omitempty"`
	// RawBody is the response body when we couldn't parse the canonical
	// envelope — useful for diagnosing servers that do not conform.
	RawBody string `json:"-"`
}

// ErrorDetail is one entry in APIError.Details. Code is set when the
// entry refines the error's own code, as KIND_MISMATCH refines a 409
// CONFLICT and a quality-gate code refines QUALITY_GATE_FAILED.
type ErrorDetail struct {
	Code    string `json:"code,omitempty"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

// Error implements error.
func (e *APIError) Error() string {
	parts := []string{fmt.Sprintf("registry returned %d", e.HTTPStatus)}
	if e.Code != "" {
		parts = append(parts, e.Code)
	}
	if e.Message != "" {
		parts = append(parts, e.Message)
	}
	out := strings.Join(parts, ": ")
	if e.RequestID != "" {
		out += fmt.Sprintf(" (request_id=%s)", e.RequestID)
	}
	return out
}

// IsNotFound reports whether err is a 404.
func IsNotFound(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.HTTPStatus == http.StatusNotFound
}

// IsConflict reports whether err is a 409 (e.g. version collision on publish).
func IsConflict(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.HTTPStatus == http.StatusConflict
}

// IsKindMismatch reports whether err is a 409 that carries
// KIND_MISMATCH: a publish of a kind other than the one the name
// already has. A name keeps the kind of its first version: node,
// sub-chain or airchain (registry-api.md, "Graph documents: sub-chains
// and airchains"). A registry puts the code in a details entry of a 409
// CONFLICT; the error's own code is read too.
func IsKindMismatch(err error) bool {
	return isConflictWith(err, "KIND_MISMATCH")
}

// IsVisibilityMismatch reports whether err is a 409 that carries
// VISIBILITY_MISMATCH: a publish that asks for a visibility other than
// the node's own (registry-api.md §5.1).
func IsVisibilityMismatch(err error) bool {
	return isConflictWith(err, "VISIBILITY_MISMATCH")
}

func isConflictWith(err error, code string) bool {
	var ae *APIError
	if !errors.As(err, &ae) || ae.HTTPStatus != http.StatusConflict {
		return false
	}
	if ae.Code == code {
		return true
	}
	for _, d := range ae.Details {
		if d.Code == code {
			return true
		}
	}
	return false
}

// IsUnauthorized reports whether err is a 401.
func IsUnauthorized(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.HTTPStatus == http.StatusUnauthorized
}

// IsForbidden reports whether err is a 403.
func IsForbidden(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.HTTPStatus == http.StatusForbidden
}

// envelope is the JSON wrapper around APIError per spec §7.
type errorEnvelope struct {
	Error APIError `json:"error"`
}

// ----- Request plumbing ---------------------------------------------

func (c *Client) endpoint(p string) string {
	// /api/v1 is the documented prefix; ensure exactly one slash join.
	base := strings.TrimRight(c.baseURL.String(), "/")
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return base + "/api/v1" + p
}

func (c *Client) newRequest(method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, c.endpoint(path), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	return req, nil
}

// do executes req and decodes the response into out (when not nil).
// Non-2xx responses are translated into *APIError.
func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("registry request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return parseError(resp.StatusCode, body)
	}
	if out == nil {
		return nil
	}
	if len(body) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func parseError(status int, body []byte) error {
	ae := &APIError{HTTPStatus: status}
	if len(body) == 0 {
		return ae
	}
	// Try the canonical envelope first.
	var env errorEnvelope
	if err := json.Unmarshal(body, &env); err == nil && (env.Error.Code != "" || env.Error.Message != "") {
		ae.Code = env.Error.Code
		ae.Message = env.Error.Message
		ae.Details = env.Error.Details
		ae.RequestID = env.Error.RequestID
		return ae
	}
	// Try a flat shape: {"code":...,"message":...}
	var flat APIError
	if err := json.Unmarshal(body, &flat); err == nil && (flat.Code != "" || flat.Message != "") {
		ae.Code = flat.Code
		ae.Message = flat.Message
		ae.Details = flat.Details
		ae.RequestID = flat.RequestID
		return ae
	}
	// Last resort: stash the raw body.
	ae.RawBody = string(body)
	return ae
}

func isLoopback(host string) bool {
	h := host
	if i := strings.LastIndexByte(h, ':'); i >= 0 {
		h = h[:i]
	}
	switch strings.ToLower(h) {
	case "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	return false
}

// ----- Discovery ----------------------------------------------------

// NodeListItem mirrors the items returned by /v1/nodes and /v1/search?type=node.
// Only the fields the CLI prints are typed; the rest is ignored.
type NodeListItem struct {
	Ref           string   `json:"ref"`
	Publisher     string   `json:"publisher"`
	Name          string   `json:"name"`
	DisplayName   string   `json:"display_name"`
	Description   string   `json:"description"`
	Role          string   `json:"role"`
	Tags          []string `json:"tags"`
	LatestVersion string   `json:"latest_version"`
	VersionsCount int      `json:"versions_count"`
	PublishedAt   string   `json:"published_at"`
	URL           string   `json:"url"`
}

// Pagination is the cursor envelope per spec §8.
type Pagination struct {
	NextCursor string `json:"next_cursor"`
	PrevCursor string `json:"prev_cursor"`
	TotalCount int    `json:"total_count"`
}

// NodeListResponse wraps a paginated list of nodes.
type NodeListResponse struct {
	Items      []NodeListItem `json:"items"`
	Pagination Pagination     `json:"pagination"`
}

// SearchOptions covers the query knobs on /v1/search and /v1/nodes.
type SearchOptions struct {
	Query     string
	Publisher string
	Cursor    string
	PerPage   int
}

// Search calls /v1/search?q=... per spec §4.6. If the registry returns
// 404, callers can fall back to List with client-side filtering.
func (c *Client) Search(opts SearchOptions) (*NodeListResponse, error) {
	q := url.Values{}
	if opts.Query != "" {
		q.Set("q", opts.Query)
	}
	q.Set("type", "node")
	if opts.Cursor != "" {
		q.Set("cursor", opts.Cursor)
	}
	if opts.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(opts.PerPage))
	}
	req, err := c.newRequest(http.MethodGet, "/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var out NodeListResponse
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// List calls /v1/nodes?... per spec §4.1. Used as a fallback for
// search when a registry does not serve /v1/search.
func (c *Client) List(opts SearchOptions) (*NodeListResponse, error) {
	q := url.Values{}
	if opts.Query != "" {
		q.Set("q", opts.Query)
	}
	if opts.Publisher != "" {
		q.Set("publisher", opts.Publisher)
	}
	if opts.Cursor != "" {
		q.Set("cursor", opts.Cursor)
	}
	if opts.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(opts.PerPage))
	}
	req, err := c.newRequest(http.MethodGet, "/nodes?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var out NodeListResponse
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ResolveResponse mirrors /v1/resolve per spec §4.5. Kind is "Node",
// "Subchain" or "Airchain": a sub-chain and an airchain resolve through
// the same endpoint as a node, and the kind says which document the
// version holds (registry-api.md, "Graph documents: sub-chains and
// airchains").
type ResolveResponse struct {
	Ref            string `json:"ref"`
	Publisher      string `json:"publisher"`
	Name           string `json:"name"`
	Version        string `json:"version"`
	Kind           string `json:"kind"`
	ManifestURL    string `json:"manifest_url"`
	ManifestDigest string `json:"manifest_digest"`
	Yanked         bool   `json:"yanked"`
	Deprecated     bool   `json:"deprecated"`
}

// Resolve calls /v1/resolve?ref=... per spec §4.5. The ref is
// "<publisher>/<name>" optionally suffixed with @<version>.
func (c *Client) Resolve(ref string) (*ResolveResponse, error) {
	q := url.Values{"ref": []string{ref}}
	req, err := c.newRequest(http.MethodGet, "/resolve?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var out ResolveResponse
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FetchManifestYAML downloads the raw YAML of the document published as
// publisher/name@version: a node manifest, or a sub-chain document or
// an airchain file, which a registry serves from the same path. Returns
// the bytes plus the X-Airchain-Schema-Version header (empty when
// unset).
func (c *Client) FetchManifestYAML(publisher, name, version string) ([]byte, string, error) {
	if publisher == "" || name == "" || version == "" {
		return nil, "", errors.New("publisher, name and version are required")
	}
	path := fmt.Sprintf("/nodes/%s/%s@%s/manifest.yaml",
		url.PathEscape(publisher), url.PathEscape(name), url.PathEscape(version))
	req, err := c.newRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "application/yaml")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch manifest: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("read manifest body: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, "", parseError(resp.StatusCode, body)
	}
	return body, resp.Header.Get("X-Airchain-Schema-Version"), nil
}

// ----- Self ---------------------------------------------------------

// Me mirrors GET /v1/me per spec §6. The user's publishers are not part
// of it; /v1/me/publishers lists them.
type Me struct {
	ID string `json:"id"`
	// GitHubLogin is the user's name at one operator's identity provider
	// (registry-api.md Appendix B). A registry with another sign-in
	// leaves it out.
	GitHubLogin string `json:"github_login,omitempty"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Image       string `json:"image"`
	CreatedAt   string `json:"created_at"`
	Auth        MeAuth `json:"auth"`
}

// MeAuth says how the request was authenticated. Source is "cookie" for
// a session and "pat" for a token; Scopes are the scopes the request
// acts with.
type MeAuth struct {
	Source string   `json:"source"`
	Scopes []string `json:"scopes"`
}

// GetMe calls /v1/me — used by `airchain login` to validate a PAT.
func (c *Client) GetMe() (*Me, error) {
	if !c.Authenticated() {
		return nil, errors.New("registry: cannot call /me without a token")
	}
	req, err := c.newRequest(http.MethodGet, "/me", nil)
	if err != nil {
		return nil, err
	}
	var out Me
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ----- Publishing ---------------------------------------------------

// PublishOptions configures a publish request. ManifestYAML is the
// document as the author wrote it: a node manifest, a sub-chain
// document or an airchain file. Its kind travels in the body, not in
// the request.
type PublishOptions struct {
	Publisher    string
	Name         string
	ManifestYAML []byte
	// Visibility is the visibility of the node the first version
	// creates, "public" or "private". Empty leaves it to the registry.
	Visibility string
}

// PublishResponse mirrors POST /v1/nodes/{publisher}/{name}/versions
// per spec §5.1.
type PublishResponse struct {
	// Visibility is the node's own: "public" or "private".
	Visibility     string `json:"visibility"`
	Ref            string `json:"ref"`
	Publisher      string `json:"publisher"`
	Name           string `json:"name"`
	Version        string `json:"version"`
	ManifestURL    string `json:"manifest_url"`
	ManifestDigest string `json:"manifest_digest"`
	// URL is the document's page on the registry's website, when the
	// registry gives one (§5.1).
	URL      string           `json:"url,omitempty"`
	Warnings []PublishWarning `json:"warnings,omitempty"`
}

// PublishWarning is a single advisory warning per spec §5.1.
type PublishWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ----- Licenses -----------------------------------------------------

// LicenseScope mirrors the scope object on /v1/license/verify per the
// D2a registry spec. Free-form on the wire; we type only the bits the
// CLI inspects.
type LicenseScope struct {
	Kind      string `json:"kind"`               // "node" | "publisher" | "catalog"
	Publisher string `json:"publisher"`          // present for all scopes
	NodeRef   string `json:"node_ref,omitempty"` // present for kind="node"
}

// LicenseInfo is the metadata stub the registry returns alongside a
// verify result. Fields are best-effort; we tolerate absent values.
type LicenseInfo struct {
	ID        string  `json:"id,omitempty"`
	Prefix    string  `json:"prefix,omitempty"`
	Publisher string  `json:"publisher,omitempty"`
	Recipient string  `json:"recipient,omitempty"`
	Status    string  `json:"status,omitempty"`
	IssuedAt  *string `json:"issued_at,omitempty"`
	ExpiresAt *string `json:"expires_at,omitempty"`
	RevokedAt *string `json:"revoked_at,omitempty"`
	TermsURL  string  `json:"terms_url,omitempty"`
	Notes     string  `json:"notes,omitempty"`
}

// VerifyLicenseRequest is the body of POST /v1/license/verify.
type VerifyLicenseRequest struct {
	Token   string `json:"token,omitempty"`
	NodeRef string `json:"node_ref,omitempty"`
}

// VerifyLicenseResponse is the typed response shape for
// POST /v1/license/verify.
type VerifyLicenseResponse struct {
	Valid   bool         `json:"valid"`
	Reason  string       `json:"reason,omitempty"`
	Scope   LicenseScope `json:"scope"`
	License LicenseInfo  `json:"license"`
}

// VerifyLicense calls POST /v1/license/verify. The endpoint is
// anonymous-OK: callers supply the token in the body. When they pass
// node_ref, the registry also performs a scope check and returns
// Valid=false with Reason="OUT_OF_SCOPE" (or similar) when the token
// doesn't cover the ref.
//
// HTTP-level failures (5xx, malformed envelopes) come back as errors.
// A 200 with Valid=false is NOT an error — the caller decides how to
// treat invalid tokens.
func (c *Client) VerifyLicense(req VerifyLicenseRequest) (*VerifyLicenseResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal verify request: %w", err)
	}
	httpReq, err := c.newRequest(http.MethodPost, "/license/verify", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	var out VerifyLicenseResponse
	if err := c.do(httpReq, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MyLicensesResponse mirrors GET /v1/me/licenses (D2a §). The endpoint
// is cookie-only on the registry side; the CLI typically can't reach
// it (we only have PATs). It's exposed here for the eventual session
// token path.
type MyLicensesResponse struct {
	Items []MyLicenseItem `json:"items"`
}

// MyLicenseItem is one entry on /me/licenses. Recipient-side licenses
// don't carry the plaintext token — only the prefix.
type MyLicenseItem struct {
	ID        string       `json:"id"`
	Prefix    string       `json:"prefix"`
	Status    string       `json:"status"`
	Scope     LicenseScope `json:"scope"`
	Publisher string       `json:"publisher"`
	IssuedAt  string       `json:"issued_at,omitempty"`
	ExpiresAt string       `json:"expires_at,omitempty"`
	RevokedAt string       `json:"revoked_at,omitempty"`
	Notes     string       `json:"notes,omitempty"`
}

// GetMyLicenses calls GET /v1/me/licenses. Requires authentication.
func (c *Client) GetMyLicenses() (*MyLicensesResponse, error) {
	if !c.Authenticated() {
		return nil, errors.New("registry: cannot call /me/licenses without a token")
	}
	req, err := c.newRequest(http.MethodGet, "/me/licenses", nil)
	if err != nil {
		return nil, err
	}
	var out MyLicensesResponse
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Publish POSTs a node manifest, a sub-chain document or an airchain
// file to /v1/nodes/{publisher}/{name}/versions. Every kind takes the
// same endpoint, headers and body form.
func (c *Client) Publish(opts PublishOptions) (*PublishResponse, error) {
	if opts.Publisher == "" || opts.Name == "" {
		return nil, errors.New("publish: publisher and name are required")
	}
	if len(opts.ManifestYAML) == 0 {
		return nil, errors.New("publish: empty manifest body")
	}
	if !c.Authenticated() {
		return nil, errors.New("publish: not authenticated; run `airchain login` first")
	}
	path := fmt.Sprintf("/nodes/%s/%s/versions",
		url.PathEscape(opts.Publisher), url.PathEscape(opts.Name))
	if opts.Visibility != "" {
		path += "?visibility=" + url.QueryEscape(opts.Visibility)
	}
	req, err := c.newRequest(http.MethodPost, path, bytes.NewReader(opts.ManifestYAML))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/yaml")
	req.Header.Set("X-Airchain-Schema-Version", SchemaVersion)
	var out PublishResponse
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
