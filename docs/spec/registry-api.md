# Airchain Registry API

**Status:** Draft 0.1, unreleased. Draft for review.
**Spec scope:** this draft covers the read and publishing surface, license tokens, the OCI proxy, and publisher tiers and visibility. Federated registries, sub-chain refs, and per-tenant private orgs are out of scope and called out at the bottom.

---

## 0. Why this document

`airchain.live` is the public registry that holds Node Manifests (the open reference set in `catalog/` of this repo, and every vendor's own published nodes). It validates every manifest against `node-manifest.schema.json`; see §11.1 "Schema version header" for how the header relates to the registry API path version. Three independent consumers need to agree on the wire shape:

| Consumer | Operations |
|---|---|
| **`airchain` CLI** | `search`, `inspect`, `pull`, `validate`, `publish`, `login` |
| **The registry website itself** | browse, search, detail pages, OAuth |
| **Runtimes (orchestrators)** | resolve refs, fetch manifest YAML |

Without an API contract, the CLI and runtimes would have to reverse-engineer whatever API the website happens to ship. This doc is the contract.

## 1. Versioning + base

```
https://airchain.live/api/v1
```

- **HTTPS only.** Plain HTTP rejected at the edge.
- **Path-versioned.** v1 is the only stable version; breaking changes ship as v2.
- **Backwards-compatible additions** within v1 are unrestricted (new endpoints, new optional response fields, new optional query params).
- **Deprecated endpoints** stay live for ≥ 6 months after deprecation, signaled via `Deprecation` and `Sunset` response headers.

> **The manifest schema is independent of the API path version.** A
> registry validates every manifest against `node-manifest.schema.json`,
> whose `metadata.manifestVersion` is `"0.1"`, and rejects any other
> declared version. `metadata.license` (object form with `kind: free |
> commercial | unspecified`) and `metadata.image` (canonical
> `<publisher>/<node>:<version>` ref) are what a registry surfaces about
> licensing; enforcement (license tokens, OCI proxy gating) is
> registry-implementation-specific. License-endpoint stubs and the OCI proxy contract for
> airchain.live's implementation are drafted in subsequent revisions of §3
> and a forthcoming proxy-spec document.

## 2. Resources

| Resource | Identifier | Notes |
|---|---|---|
| **Node** | `<publisher>/<name>` (e.g., `acme/compositor`) | Immutable identity. Once published, name is reserved forever (yanking a version doesn't free the name). |
| **Version** | `<node>@<semver>` (e.g., `acme/compositor@0.1.1`) | Immutable content. Yanking marks deprecated, doesn't delete. |
| **Manifest** | The YAML/JSON content of a version | Validated against `node-manifest.schema.json` at publish time (see §11.1 "Schema version header"). |
| **Publisher** | `<publisher>` (e.g., `acme`) | Namespace owner. Backed by a GitHub org or user via OAuth. |
| **User** | OAuth-authenticated person | Belongs to ≥ 0 publishers via membership. |
| **Token** | Personal Access Token (PAT) | For CLI / CI publishing. Scoped to publisher(s). |

## 3. Authentication

Anonymous reads are free. Writes need auth. Two mechanisms:

### 3.1 OAuth 2.0 via GitHub (interactive)

```
GET /v1/auth/github/authorize?redirect_uri=<uri>&state=<csrf>
GET /v1/auth/github/callback?code=<code>&state=<csrf>
```

Server-issued session cookie (`HttpOnly`, `Secure`, `SameSite=Strict`). Cookie carries `airchain_session=<jwt>`, expires 30d, refreshed on activity.

### 3.2 Personal Access Token (programmatic)

Created interactively, scoped to publisher(s) + permissions:

```
POST /v1/me/tokens
Authorization: Bearer <session-jwt>

{
  "name": "ci-publisher",
  "scopes": ["publish:acme"],
  "expires_at": "2027-01-01T00:00:00Z"     // optional; default never
}
```

Returns:
```json
{
  "id": "tok_01HX...",
  "token": "airchain_pat_NNNNN...",        // shown ONCE
  "name": "ci-publisher",
  "scopes": ["publish:acme"],
  "created_at": "2026-04-25T12:00:00Z",
  "expires_at": "2027-01-01T00:00:00Z"
}
```

PAT scopes:
- `read` (default for any token; reading public registry data is anonymous-equivalent)
- `publish:<publisher>` — create new versions under `<publisher>`
- `manage:<publisher>` — edit publisher metadata, manage members
- `admin` — server-wide; rare

### 3.3 Bearer header

Every authenticated request:
```
Authorization: Bearer <pat-or-session-jwt>
```

### 3.4 Anonymous

No header → server treats as anonymous read-only. Anonymous requests count against IP-based rate limits (§9).

## 4. Discovery (anonymous)

### 4.1 List nodes

```
GET /v1/nodes?{q,publisher,tag,media_type,tier,page,per_page}
```

Query params (all optional):
| Param | Type | Notes |
|---|---|---|
| `q` | string | Full-text search across name + description + tags |
| `publisher` | string | Filter to a publisher |
| `tag` | string (repeatable) | AND-match (all tags must be present) |
| `media_type` | enum: `video`, `audio`, `data` | Match nodes with at least one input/output of this type |
| `role` | enum: `source`, `transform`, `sink`, `analyzer` | Match `spec.role` |
| `tier` | int 0/1/2 | License tier |
| `cursor` | string | Pagination cursor (§8) |
| `per_page` | int (1–100, default 20) | |
| `sort` | enum: `name`, `published_at`, `popularity` | Default `published_at` desc |

Response:
```json
{
  "items": [
    {
      "ref": "acme/compositor",
      "publisher": "acme",
      "name": "compositor",
      "display_name": "Acme Compositor",
      "description": "GPU-accelerated multi-source video compositor with motion graphics overlay support.",
      "role": "transform",
      "tags": ["compositor", "video", "gpu", "graphics"],
      "license_tier": 0,
      "latest_version": "0.1.1",
      "versions_count": 1,
      "published_at": "2026-04-22T18:00:00Z",
      "url": "https://airchain.live/nodes/acme/compositor"
    }
  ],
  "pagination": {
    "next_cursor": "eyJpZCI6Im4xMjMifQ",
    "prev_cursor": null,
    "total_count": 15
  }
}
```

### 4.2 Node detail

```
GET /v1/nodes/{publisher}/{name}
```

Response:
```json
{
  "ref": "acme/compositor",
  "publisher": {
    "name": "acme",
    "display_name": "Acme",
    "url": "https://airchain.live/publishers/acme"
  },
  "name": "compositor",
  "display_name": "Acme Compositor",
  "description": "...",
  "long_description": "...",        // markdown, rendered server-side for HTML responses
  "tags": [...],
  "role": "transform",
  "license_tier": 0,
  "latest_version": "0.1.1",
  "versions": [
    {
      "version": "0.1.1",
      "published_at": "...",
      "yanked": false,
      "url": "https://airchain.live/api/v1/nodes/acme/compositor@0.1.1"
    }
  ],
  "stats": {                        // best-effort, opt-in
    "pulls_30d": 142,
    "first_published_at": "..."
  }
}
```

### 4.3 Version manifest

```
GET /v1/nodes/{publisher}/{name}@{version}
```

OR equivalently (for clients that prefer path-only):

```
GET /v1/nodes/{publisher}/{name}/versions/{version}
```

Returns the **full** manifest as JSON (the canonical machine form):
```json
{
  "metadata": {
    "ref": "acme/compositor",
    "version": "0.1.1",
    "name": "compositor",
    ...
  },
  "spec": { ... }
}
```

### 4.4 Manifest direct download (CLI / runtimes)

For consumers that just want the YAML bytes (no envelope):

```
GET /v1/nodes/{publisher}/{name}@{version}/manifest.yaml
GET /v1/nodes/{publisher}/{name}@{version}/manifest.json
```

Content-Type: `application/yaml` or `application/json`.
**Headers:**
- `Cache-Control: public, max-age=31536000, immutable` (manifest content is immutable per version)
- `ETag: "<sha256>"`
- `X-Airchain-Schema-Version: 0.1` (the manifest schema version the server
  validated the manifest against; independent of the `/v1` API path)

### 4.5 Ref resolution

The single endpoint a runtime's ref resolver hits:

```
GET /v1/resolve?ref={ref}
```

Where `ref` is:
- `acme/compositor` → latest stable version
- `acme/compositor@0.1.1` → exact version
- `acme/compositor@^0.1` → semver range, returns latest matching
- `acme/compositor@0.1.x` → partial-wildcard semver

Response:
```json
{
  "ref": "acme/compositor@0.1.1",
  "publisher": "acme",
  "name": "compositor",
  "version": "0.1.1",
  "manifest_url": "https://airchain.live/api/v1/nodes/acme/compositor@0.1.1/manifest.yaml",
  "manifest_sha256": "abc123...",
  "yanked": false,
  "deprecated": false
}
```

A runtime uses this endpoint to materialize `.airchain` files that reference remote manifests.

### 4.6 Search

```
GET /v1/search?q={query}&type={node|publisher|tag}
```

Same shape as list-nodes for `type=node`. Reserved for full-text / fuzzy search; the website may layer richer features (suggestions, faceting) on top.

### 4.7 Publisher detail

```
GET /v1/publishers/{publisher}
```

```json
{
  "name": "acme",
  "display_name": "Acme",
  "description": "...",
  "github_org": "acme",
  "verified": true,
  "url": "https://airchain.live/publishers/acme",
  "nodes_count": 15,
  "url_homepage": "https://acme.example",
  "created_at": "..."
}
```

### 4.8 Tags

```
GET /v1/tags?prefix={prefix}
```

```json
{
  "items": [
    { "tag": "video", "count": 8 },
    { "tag": "audio", "count": 6 },
    ...
  ]
}
```

## 5. Publishing (authenticated)

### 5.1 Publish a new version

```
POST /v1/nodes/{publisher}/{name}/versions
Authorization: Bearer <pat>
Content-Type: application/yaml
X-Airchain-Schema-Version: 0.1

<raw manifest YAML>
```

Or `Content-Type: application/json` with the parsed manifest object.

**Server-side validation:**
1. Parse YAML/JSON.
2. Validate against the manifest schema for the declared version.
3. Verify `metadata.ref` matches the URL `{publisher}/{name}`.
4. Verify `metadata.version` is a valid semver.
5. Verify the version is **strictly greater** than the latest existing (no overwriting; no out-of-order publishes).
6. Verify the authenticated principal has `publish:<publisher>` scope.
7. Verify (best-effort) that referenced container images / OCI artifacts exist (HEAD probe with 5s timeout; advisory only — published anyway with a warning if probe fails).

**Success (201 Created):**
```json
{
  "ref": "acme/compositor@0.1.2",
  "publisher": "acme",
  "name": "compositor",
  "version": "0.1.2",
  "manifest_url": "https://airchain.live/api/v1/nodes/acme/compositor@0.1.2/manifest.yaml",
  "manifest_sha256": "...",
  "warnings": [
    { "code": "OCI_PROBE_TIMEOUT", "message": "image probe timed out — verify ghcr.io/acme/compositor:0.1.2 is reachable" }
  ]
}
```

**Failure modes:**
- `400 Bad Request` — malformed YAML/JSON
- `401 Unauthorized` — no auth
- `403 Forbidden` — auth fine, not a member of `<publisher>` with `publish` scope
- `404 Not Found` — publisher doesn't exist (must create publisher first)
- `409 Conflict` — version already exists, or proposed version ≤ latest existing
- `422 Unprocessable Entity` — schema validation failed; details in error body (§7)

### 5.2 Update node metadata

```
PATCH /v1/nodes/{publisher}/{name}
Authorization: Bearer <pat>
```

Body — partial JSON merge:
```json
{
  "long_description": "Updated rendered description...",
  "tags": ["new-tag", "...existing..."]
}
```

Allowed fields: `description`, `long_description`, `tags`, `homepage_url`. Manifest content stays immutable per version.

### 5.3 Yank a version

```
DELETE /v1/nodes/{publisher}/{name}@{version}
Authorization: Bearer <pat>
```

Marks the version as `yanked: true`. The manifest stays downloadable (registry rule: never break existing pulls), but:
- Returns deprecation warning on `pull` / `resolve`
- Excluded from default search results
- New ref resolutions for `<node>` (no version pinned) skip yanked versions

### 5.4 Create publisher

```
POST /v1/publishers
Authorization: Bearer <session-jwt>

{
  "name": "broadcast-r-us",
  "display_name": "Broadcast 'R' Us",
  "github_org": "broadcast-r-us"
}
```

Verification: server requires the user to be a member of the named GitHub org (verified via OAuth scope at session-creation time).

### 5.5 Manage members

```
GET /v1/publishers/{publisher}/members
POST /v1/publishers/{publisher}/members      // body: { username, role: "publisher"|"admin" }
DELETE /v1/publishers/{publisher}/members/{username}
```

## 6. User / Self

```
GET /v1/me                    // current user info
GET /v1/me/publishers         // publishers I belong to (with my role)
GET /v1/me/tokens             // PATs I've created
DELETE /v1/me/tokens/{id}     // revoke
GET /v1/auth/logout           // ends session
```

## 7. Errors

All non-2xx responses use a uniform shape:

```json
{
  "error": {
    "code": "MANIFEST_INVALID",
    "message": "Schema validation failed for manifest",
    "details": [
      {
        "path": "/spec/inputs/0/media_type",
        "message": "must be one of [video, audio, data]"
      },
      {
        "path": "/metadata/version",
        "message": "must be valid semver"
      }
    ],
    "request_id": "req_01HX..."
  }
}
```

Error codes (extensible):

| Code | HTTP | Meaning |
|---|---|---|
| `MALFORMED_REQUEST` | 400 | Body parse failure |
| `UNAUTHORIZED` | 401 | No auth |
| `FORBIDDEN` | 403 | Auth OK, not allowed |
| `NOT_FOUND` | 404 | Resource missing |
| `CONFLICT` | 409 | Already exists / out of order |
| `MANIFEST_INVALID` | 422 | Schema validation failure |
| `RATE_LIMITED` | 429 | Rate limit (see §9) |
| `INTERNAL_ERROR` | 500 | Server-side fault |

## 8. Pagination

Cursor-based. List endpoints return `pagination.next_cursor` (or `null`). To fetch next page, pass `?cursor=<value>`. `total_count` is best-effort (may be approximate for cheap counts).

```json
"pagination": {
  "next_cursor": "eyJpZCI6Im4xMjMifQ",
  "prev_cursor": null,
  "total_count": 142
}
```

## 9. Rate limits

| Class | Limit | Window |
|---|---|---|
| Anonymous | 60 req | per IP, per hour |
| Authenticated read | 5,000 req | per token, per hour |
| Authenticated write (publish) | 60 req | per token, per hour |
| Manifest content (`/manifest.{yaml,json}`) | 600 req | per IP, per hour |

Headers on every response:
```
X-RateLimit-Limit: 5000
X-RateLimit-Remaining: 4999
X-RateLimit-Reset: 1705100000
```

`429 Too Many Requests` includes `Retry-After: <seconds>`.

## 10. Publish-time quality gates (airchain.live)

The reference registry at `airchain.live` applies the following quality gates
to manifests submitted via `POST /v1/nodes/{publisher}/{name}/versions`. These
are **airchain.live-implementation-specific** rules; other registry
implementations MAY apply different gates (or none). The CLI's `airchain
publish --dry-run` flag — and the standalone `airchain validate --quality`
lint — run the same checks locally so authors get fast feedback before a
network round-trip.

Quality gates are layered ON TOP of the manifest schema.
A manifest that validates clean against the schema MAY still fail one or
more quality gates; the schema describes structural validity, the gates
describe publication-readiness.

### 10.1 Errors (publish rejected with HTTP 422)

Errors block the publish. The CLI exits non-zero before contacting the
registry; the server, when reached directly, returns HTTP 422 with the
envelope shown in §10.3.

| Code | Rule | Rationale |
|---|---|---|
| `description_too_short` | `metadata.description` ≥ 80 characters | Search and detail pages need real prose to surface a node usefully; one-liner descriptions starve discovery. |
| `displayName_trivial` | `metadata.displayName` (or `spec.ui.displayName`) is set, distinct from `metadata.name` (case- and punctuation-insensitive), distinct from `metadata.publisher`, and ≥ 3 Levenshtein edits away from `metadata.name` | A title-cased copy of `name` adds no UI value; require an actual human-readable label. |
| `license_not_set` | `metadata.license` is present and (object form) `metadata.license.kind` ∈ `{free, commercial, unspecified}` | Downstream consumers (runtime UIs, registries) need a deterministic licensing posture per node. The SPDX-string form counts as "set" but emits a `license_legacy_form` warning (§10.2). |
| `commercial_license_no_contact` | When `metadata.license.kind == "commercial"`, `metadata.license.contact` is non-empty | Commercial nodes require a route for licensing inquiries; an empty contact field is a publishing oversight. |
| `image_ref_mutable_tag` | When `metadata.image.ref` is set, the tag portion (after `:`) matches `^\d+\.\d+\.\d+(-[A-Za-z0-9.-]+)?$` (semver shape; pre-release allowed) | Mutable tags (`:latest`, `:main`, `:edge`) make a published version's content non-immutable, breaking caches and reproducibility. Pin a concrete version. |
| `health_no_endpoints` | When `spec.health` is present it MUST declare at least one of `probes`, `endpoints`, or `metrics` | An empty health block is worse than no block — declares an observability surface and then fails to define it. (If `spec.health` is absent entirely, that's a `no_health_block` warning instead.) |

### 10.2 Warnings (publish accepted, surfaced in response body)

Warnings are advisory: the CLI prints them but exits zero (unless
`--strict`); the server accepts the publish and includes them in the
`warnings` array of the 201 response.

| Code | Rule |
|---|---|
| `no_examples` | `examples` block missing or empty — recommended for new manifests so consumers see realistic configurations. |
| `no_homepage_url` | `metadata.homepage` missing — recommended so consumers can find docs / source. |
| `no_tags` | `metadata.tags` missing or empty — recommended so the node surfaces in registry search. |
| `no_long_description` | `spec.ui.longDescription` missing — recommended for richer node detail pages. |
| `no_health_block` | `spec.health` absent entirely — recommended so the orchestrator has a liveness/readiness contract. |
| `license_legacy_form` | `metadata.license` is the SPDX-string form (e.g. `"Apache-2.0"`), which names only the source licence — use the object form `{kind: free \| commercial \| unspecified, ...}` to declare the posture. |

### 10.3 Response shape

**On error (HTTP 422):** the standard error envelope from §7 is used with
`code: "QUALITY_GATE_FAILED"` and one entry per failing gate in `details`:

```json
{
  "error": {
    "code": "QUALITY_GATE_FAILED",
    "message": "Manifest fails 2 publish-time quality gate(s)",
    "details": [
      {
        "code": "description_too_short",
        "path": "/metadata/description",
        "message": "metadata.description is 42 chars (required ≥ 80)",
        "actual": 42,
        "required": 80
      },
      {
        "code": "image_ref_mutable_tag",
        "path": "/metadata/image/ref",
        "message": "metadata.image.ref tag \"latest\" is not a semver shape …",
        "actual": "latest",
        "required": "<major>.<minor>.<patch>[-prerelease]"
      }
    ],
    "request_id": "req_01HX..."
  }
}
```

**On accept-with-warnings (HTTP 201):** the standard publish-success body
(see §5.1) carries a top-level `warnings: [...]` array with the same
`{code, path, message}` shape — server implementations MAY include
`actual` / `required` when meaningful:

```json
{
  "ref": "acme/widget@1.0.0",
  "version": "1.0.0",
  "manifest_url": "...",
  "manifest_sha256": "...",
  "warnings": [
    {
      "code": "no_examples",
      "path": "/examples",
      "message": "examples block is missing or empty — recommended for new manifests"
    }
  ]
}
```

### 10.4 CLI dry-run

`airchain publish <file> --dry-run` runs schema validation followed by the
quality gates, then prints what would be sent without contacting the
registry:

```
✓ valid: ./widget.manifest.airchain.yaml
✗ description_too_short — metadata.description is 42 chars (required ≥ 80)
⚠ no_examples — examples block is missing or empty — recommended for new manifests
DRY RUN — would POST to https://airchain.live/api/v1/nodes/acme/widget/versions
  metadata.version: 1.0.0
  X-Airchain-Schema-Version: 0.1
```

Exit codes:

- `0` — clean (no errors; warnings allowed)
- `1` — at least one error; or any warning when `--strict` is passed

`airchain validate --quality <file>` is the standalone lint surface (no
registry interaction). It accepts the same `--strict` flag.

The `--no-quality` flag on `airchain publish` skips the local pre-flight
(the server still applies its gates on a real publish). This is intended
for testing back-compat against older registry implementations that don't
enforce the gates.

## 11. Publisher tiers + verification

Every publisher carries a `tier` field (orthogonal to the
existing `verified: boolean` from §4.7) and a self-serve verification
request queue. The tier vocabulary is:

| Value | Meaning |
|---|---|
| `community` | Default for any publisher. Standard rate limits + quality gates apply. No badge. |
| `verified` | Publisher vetted by the registry operator. Visible "Verified" badge in API responses + on the website. Slight relax of publish rate limits (declarative; per-tier numbers are registry policy). |
| `enterprise` | Paying / contractual relationship. Reserved for private orgs + per-tenant isolation where the registry offers them. Today this is a label only. |

Tier promotion is a manual operator action gated by the
`SITE_ADMIN_EMAILS` env on the registry. Publishers self-serve a
verification *request*; site admins approve / reject.

### 11.1 Publisher tier in API responses

Every publisher response carries `tier` alongside `verified`:

```json
{
  "name": "acme",
  "display_name": "Acme",
  "verified": true,
  "tier": "verified",
  "url": "https://airchain.live/publishers/acme",
  ...
}
```

`tier` is also surfaced on every node detail and node list response
under `publisher.tier`, so consumers can render the badge without an
extra round-trip.

### 11.2 Promote tier (site-admin only)

```
PATCH /v1/publishers/{publisher}
Authorization: Bearer <session-jwt-or-pat>

{
  "tier": "verified"
}
```

The server checks the authenticated user's `email` against
`SITE_ADMIN_EMAILS`; non-admins receive `403 FORBIDDEN`. A successful
flip writes a `publisher_audit_log` row with `event: tier_change`,
plus before/after states (see §13).

### 11.3 Verification request — submit (publisher-side)

A community-tier publisher submits a request from the manage
dashboard:

```
POST /v1/publishers/{publisher}/verification-request
Authorization: Bearer <session-jwt-or-pat>

{
  "justification": "We're a working broadcast engineering team — see linked work.",
  "supporting_links": ["https://github.com/our-org", "https://our-org.com/clients"],
  "contact_email": "ops@our-org.com"
}
```

Returns `201 Created` with the request row. Constraints:

- The authenticated user MUST be a member of `<publisher>` with
  `manage:<publisher>` scope (or be a publisher admin).
- The publisher's `tier` MUST be `community` (already-verified
  publishers can't re-request).
- At most ONE `pending` request per publisher at a time. A second
  POST while a pending request exists returns `409 CONFLICT`.

### 11.4 Verification request — withdraw

```
POST /v1/publishers/{publisher}/verification-request/withdraw
Authorization: Bearer <session-jwt-or-pat>
```

Marks the open `pending` request as `withdrawn`. The publisher can
submit a fresh request after a withdrawal.

### 11.5 Verification request — admin queue

Site admins (per `SITE_ADMIN_EMAILS`) read the queue:

```
GET /v1/admin/verification-requests?status=pending
Authorization: Bearer <session-jwt>
```

Status filter values: `pending` / `approved` / `rejected` /
`withdrawn` / `all`. Default is `pending`. The response includes
publisher name, requester email, justification, supporting links,
created_at; pagination is cursor-based (§8).

Approve:

```
POST /v1/admin/verification-requests/{id}/approve
```

Reject:

```
POST /v1/admin/verification-requests/{id}/reject

{
  "reason": "Need more clarity on the supporting links."
}
```

Approval flips the publisher's `tier` to `verified` and writes both a
`verification_requests` status update and a `publisher_audit_log`
`tier_change` row. Rejection leaves the tier alone but stores the
reason on the request row.

### 11.6 License tokens

License tokens are publisher-minted credentials a customer presents to
the OCI proxy (§12) or to the verification endpoint to authorize
pulling a `commercial` or `unspecified` node. Format:

```
airchain_lic_<base32(32 random bytes)>
```

Plaintext is shown ONCE on mint; the registry stores SHA-256 of the
full plaintext plus a short prefix for UI display.

Three scope kinds:

| `scope_kind` | Unlocks |
|---|---|
| `node` | One specific `<publisher>/<name>` node. |
| `publisher` | Every node under one publisher. |
| `catalog` | Every node minted by anyone. Reserved for federation + runtime bootstrap cases. |

#### Mint a license token

```
POST /v1/publishers/{publisher}/licenses
Authorization: Bearer <session-jwt-or-pat>
Content-Type: application/json

{
  "scope_kind": "node",
  "scope_node": "transcription",         // required when scope_kind=node
  "issued_to_email": "buyer@example.com",
  "issued_to_name": "Acme Broadcasting",
  "expires_at": "2027-01-01T00:00:00Z"   // optional
}
```

Returns `201 Created` with the plaintext token (shown ONCE):

```json
{
  "id": "lic_01HX...",
  "token": "airchain_lic_NNNNN...",
  "prefix": "airchain_lic_NNNN",
  "scope_kind": "node",
  "scope_node": "acme/transcription",
  "issued_to_email": "buyer@example.com",
  "issued_to_name": "Acme Broadcasting",
  "expires_at": "2027-01-01T00:00:00Z",
  "created_at": "2026-04-28T12:00:00Z"
}
```

Auth: cookie session with `admin` / `owner` role on the publisher, or
PAT with `org:admin` scope. Writes a `license_audit_log` row
(`event: mint`, `outcome: ok`).

#### List license tokens (publisher admin)

```
GET /v1/publishers/{publisher}/licenses?status=active&cursor=...
```

Status filter: `active` (default), `revoked`, `expired`, `all`.
Plaintext is never returned — only metadata + the short prefix.

#### Revoke a license token

```
DELETE /v1/publishers/{publisher}/licenses/{id}
Content-Type: application/json

{
  "reason": "Subscription cancelled"
}
```

Marks the token as revoked. Subsequent `verify` / `use` against the
token return `LICENSE_REVOKED`. Writes a `license_audit_log` row
(`event: revoke`, `outcome: ok`).

#### Verify a license token

```
POST /v1/license/verify
Content-Type: application/json

{
  "token": "airchain_lic_NNNNN...",      // optional if Authorization header set
  "node_ref": "acme/transcription"      // optional scope check
}
```

Or:

```
POST /v1/license/verify
Authorization: Bearer airchain_lic_NNNNN...
Content-Type: application/json

{
  "node_ref": "acme/transcription"
}
```

Anonymous-friendly — holding the token IS the credential; the response
reveals only what the caller already knows. Success:

```json
{
  "valid": true,
  "scope_kind": "node",
  "publisher": "acme",
  "node_ref": "acme/transcription",
  "expires_at": "2027-01-01T00:00:00Z",
  "license": {
    "kind": "commercial",
    "publisher_display_name": "Acme"
  }
}
```

Failure modes (HTTP 401 with the standard error envelope from §7):

| Code | Meaning |
|---|---|
| `LICENSE_INVALID` | Token shape doesn't match `airchain_lic_…` or no row hashes to it. |
| `LICENSE_REVOKED` | Token row exists but has `revoked_at` set. |
| `LICENSE_EXPIRED` | Token row exists, `expires_at` < now. |
| `LICENSE_SCOPE_MISMATCH` | Token doesn't authorize the requested `node_ref`. |

Writes a `license_audit_log` row (`event: verify`, outcome from the
table above).

#### List my license tokens (customer-side)

```
GET /v1/me/licenses?cursor=...
```

The authenticated user's email is matched against `issued_to_email`
on every license row. Returns metadata only (no plaintext) so a
customer's UI can show "you have access to X publishers".

## 12. OCI Distribution Spec v2 proxy

`airchain.live` exposes an OCI Distribution Spec v2 read+push surface
at `/v2/...` so customer Docker daemons / BuildKit / `oras` / Kubernetes
image-pull secrets can pull licensed container images directly from
the registry, without a separate Harbor / zot deployment in front. The
proxy verifies the license token at the door and streams bytes from a
Cloudflare R2 bucket bound directly into the Worker.

### 12.1 Pull

```
GET  /v2/                                              — API ping
HEAD /v2/<publisher>/<node>/manifests/<reference>      — manifest existence
GET  /v2/<publisher>/<node>/manifests/<reference>      — fetch manifest
HEAD /v2/<publisher>/<node>/blobs/<digest>             — blob existence
GET  /v2/<publisher>/<node>/blobs/<digest>             — fetch blob (streamed)
```

`<reference>` is either a tag (e.g. `0.1.4`) or a digest
(`sha256:<hex>`). `<digest>` for blobs is always the `sha256:<hex>`
content-address.

Free-licensed nodes (`metadata.license.kind: free`) allow anonymous
pulls; commercial / unspecified nodes require a valid in-scope license
token at the `Authorization` header.

### 12.2 License token as Docker credential

The CLI's `airchain license accept <publisher>` writes the license
token plaintext into `~/.docker/config.json` as a Basic-auth
credential. Docker daemons / BuildKit / oras then send it as
`Authorization: Basic <base64(license:<plaintext>)>` on every `/v2/`
request — no separate token-exchange dance.

The proxy accepts both:

- `Authorization: Basic <base64(username:password)>` — username
  ignored (the CLI writes `"license"`); password is the license token
  plaintext.
- `Authorization: Bearer <plaintext>` — works with `oras --header`
  style clients and custom Docker credential helpers.

On 401 the proxy emits a `WWW-Authenticate: Basic realm="airchain.live"`
challenge — Bearer triggers Docker into a token-exchange flow we
deliberately don't run.

### 12.3 Push

Standard OCI push protocol:

```
POST   /v2/<pub>/<name>/blobs/uploads/                 — start
POST   /v2/<pub>/<name>/blobs/uploads/?mount=<digest>  — cross-repo mount
GET    /v2/<pub>/<name>/blobs/uploads/<uuid>           — progress
PATCH  /v2/<pub>/<name>/blobs/uploads/<uuid>           — append chunk
PUT    /v2/<pub>/<name>/blobs/uploads/<uuid>?digest=…  — finalize blob
DELETE /v2/<pub>/<name>/blobs/uploads/<uuid>           — cancel
PUT    /v2/<pub>/<name>/manifests/<reference>          — write manifest
DELETE /v2/<pub>/<name>/manifests/<reference>          — delete manifest
DELETE /v2/<pub>/<name>/blobs/<digest>                 — delete blob (admin)
```

Push requires a PAT with `publish:<publisher>` scope. License tokens
are read-only credentials; pushing with a license token returns 401.
An upload session's R2 multipart-upload state lives at a sidecar
`uploads/<uuid>.json`; the bytes accumulate at `uploads/<uuid>` via
R2 `uploadPart`; finalize hashes the assembled object, verifies the
digest, and re-puts it under the canonical `blobs/<digest>` key.

### 12.4 Storage layout

```
manifests/<publisher>/<node>/<reference>     JSON or YAML; reference is
                                             a tag (e.g. "0.1.4") or
                                             sha256:<hex>. One tag → one
                                             stored object; bytes change
                                             on republish.
blobs/<sha256:hex>                           raw blob bytes; content-
                                             addressed, shared by every
                                             image referencing the digest.
uploads/<uuid>                               in-flight push payload
                                             (multipart staging).
uploads/<uuid>.json                          push session sidecar
                                             (multipart upload id +
                                             part list).
```

Storage backend in the production deploy is a Cloudflare R2 bucket
bound into the Worker as `AIRCHAIN_BLOBS`; the abstraction in
`lib/oci/storage.ts` accepts any object with a matching `.get()` /
`.head()` / `.put()` shape, so tests substitute an in-memory mock.

## 13. Audit logs

Three append-only audit tables ride alongside the operational data.
Every row is best-effort (a failed insert logs to stderr but does NOT
fail the calling request — auditing is a side channel, never a gate
on the operational path).

### 13.1 `publisher_audit_log`

Records publisher-level state changes. Event vocabulary:

| Event | When written |
|---|---|
| `visibility_change` | Publisher `visibility` flipped between `public` and `private`. |
| `tier_change` | Publisher `tier` flipped (`community` → `verified`, etc.). |
| `metadata_change` | Display name / description / homepage edited via PATCH. |
| `member_add` | New member added with `POST /v1/publishers/{p}/members`. |
| `member_remove` | Member removed with `DELETE /v1/publishers/{p}/members/{u}`. |
| `member_role_change` | Member role toggled between `admin` / `publisher`. |
| `verification_requested` | Publisher submitted a verification request. |
| `verification_withdrawn` | Publisher withdrew an open request. |
| `verification_approved` | Site-admin approved a request. |
| `verification_rejected` | Site-admin rejected a request. |

Each row stores `before_state` and `after_state` JSONB blobs scoped to
the field that changed, plus the `actor_user_id` and `request_id`.

### 13.2 `license_audit_log`

Records license-token lifecycle. Event × outcome combinations:

| Event | Possible outcomes |
|---|---|
| `mint` | `ok` |
| `verify` | `ok`, `denied_revoked`, `denied_expired`, `denied_scope_mismatch`, `denied_invalid` |
| `revoke` | `ok` |
| `use` | `ok`, `denied_revoked`, `denied_expired`, `denied_scope_mismatch`, `denied_invalid` |

`use` rows are written by the OCI proxy on every `/v2/` pull that
presents a license token. `verify` rows are written by `POST
/v1/license/verify` (programmatic verification). `denied_invalid` is
recorded with `token_id: NULL` because the lookup didn't resolve a
token.

### 13.3 `publish_audit_log`

Records every `POST /v1/nodes/{publisher}/{name}/versions` outcome:

| Event | Meaning |
|---|---|
| `publish_accepted` | Publish landed clean (no warnings or warnings-only with `findingCodes: []`). |
| `publish_with_warnings` | Publish landed; `findingCodes` lists the warning codes (§10.2). |
| `publish_quality_gate_failed` | Publish rejected at §10.1 gates; `findingCodes` lists the failing error codes. |
| `publish_schema_invalid` | Publish rejected at JSON-Schema validation. `findingCodes: []` (the schema error path is in the response body, not duplicated here). |
| `publish_version_conflict` | Publish rejected — version already exists or is ≤ latest. |

Rows store the `actor_user_id`, the PAT prefix (`actor_token_prefix`,
not the secret) for PAT-driven publishes, the resolved `node_ref`,
and the requested `version_text` even on rejection.

### 13.4 Retention

The retention policy is "keep forever, append-only." Rows are
inserted but never updated or deleted from application code. The
tables ARE backed up with the rest of the registry's primary
Postgres, but no automated TTL / archival sweep is defined; one can be
added if disk pressure becomes a concern.

There is currently no public read endpoint for these tables. They
back the publisher manage page's history tab (`publisher_audit_log`),
the per-license history (`license_audit_log`), and the publisher's
"Publish history" tab (`publish_audit_log`). Operators read directly
in the database.

## 14. Caching + CDN

- **Manifest content is immutable per version.** `Cache-Control: public, max-age=31536000, immutable` on `manifest.yaml/json`.
- **Listing endpoints** (`/nodes`, `/search`, `/tags`): `Cache-Control: public, max-age=300, stale-while-revalidate=60`.
- **Detail pages** (`/nodes/{ref}`): `Cache-Control: public, max-age=60`.
- **Authenticated requests** never cached.
- All responses include `ETag`. Conditional GETs (`If-None-Match`) supported on cacheable endpoints.

### 11.1 Schema version header

The `X-Airchain-Schema-Version` header names the **manifest schema** version.
It is independent of the **registry API** path version (`/v1`).

- Clients send `X-Airchain-Schema-Version: 0.1` on publish requests. The
  server validates the manifest against `node-manifest.schema.json` and
  rejects any other header value or declared `metadata.manifestVersion`.
- Manifest blobs (`GET /api/v1/nodes/{ref}/manifest.yaml`) are served with
  `X-Airchain-Schema-Version: 0.1`.
- The `/v1/resolve` and listing responses do not carry it.

## 15. Container image hosting

Manifests reference images via a URL (`spec.provisioning.image`, e.g. `ghcr.io/...`). The image can live in any OCI registry. A registry MAY also host images itself through the `/v2/...` proxy (§12), and a publisher MAY use it as the OCI registry behind that URL for license-gated distribution.

When a manifest declares `metadata.image.ref`, the publish-time probe (§5.1.7) does a HEAD request to verify reachability — advisory, not blocking.

## 16. Webhooks (deferred)

```
POST /v1/publishers/{publisher}/webhooks
```

Events: `version.published`, `version.yanked`, `node.created`, `member.added`. HMAC-signed payloads.

## 17. Out of scope for this draft

| Feature | Status |
|---|---|
| Federated registries | Later. |
| Sub-chain composition refs (`.airchain` files referencing other `.airchain` files) | A later spec revision (airchain-spec.md Part 7). |
| Compatibility testing service | Later. |
| Search by author / contributor (vs publisher) | Later. |
| Manifest validation against custom JSON Schemas (publisher-defined) | Later. |

## 18. Implementation guidance

### Registry website + API server

Stack-agnostic. Recommendations from this spec:
- **Storage:** Postgres for metadata + ref index, S3-compat for manifest blobs (or Postgres if small enough — manifests are typically <100KB).
- **Schema validation:** `ajv` (Node) or `jsonschema` (Python) loading `node-manifest.schema.json` from this repo.
- **Auth:** existing GitHub OAuth library + JWT for sessions; PAT storage hashed (bcrypt or scrypt); never log raw token values.
- **CDN front:** Cloudflare or similar in front of the API. Cache headers per §14.

### CLI (this repo's `cli/`)

The CLI ships `validate` + `inspect` and layers:
- `airchain login` → opens browser to OAuth flow, prompts user to copy a PAT into a config file at `~/.airchain/credentials`.
- `airchain search <query>` → calls `/v1/search`.
- `airchain pull <ref> [-o <dir>]` → resolves via `/v1/resolve`, downloads `manifest.yaml` to `<dir>/<name>.manifest.airchain.yaml`.
- `airchain publish <file>` → POSTs to `/v1/nodes/{publisher}/{name}/versions`.

### Runtimes reading from the registry

Three integration points:
1. **At materialization time** — when a `.airchain` file references `acme/compositor`, the runtime resolves via `/v1/resolve`, fetches the manifest, and materializes its own node objects.
2. **At UI render time** — when a manifest-driven form renders, fetch via `/v1/nodes/{ref}`. Cache aggressively (manifest content is immutable per version).
3. **At publish time** — a runtime need not publish manifests; publishers publish via the CLI or the website.

Suggested caching strategy:
- Cache manifest content keyed by `<ref>@<version>` (immutable, so long TTLs are fine; trade RAM for fewer registry hits).
- Invalidate on an explicit signal (none yet — webhooks are deferred, §16).
- Fall back to a bundled manifest cache if the registry is unreachable, and mark the result stale in the UI.

---

## Appendix A — Worked examples

### A.1 CLI publish flow

```bash
$ airchain login
Opening https://airchain.live/auth/github/authorize?...
Created PAT: airchain_pat_NNNNN... (saved to ~/.airchain/credentials)

$ airchain validate ./r128-meter.manifest.airchain.yaml
✓ valid

$ airchain publish ./r128-meter.manifest.airchain.yaml
Publishing acme/r128-meter@0.1.1 ...
✓ published — https://airchain.live/nodes/acme/r128-meter@0.1.1
```

Equivalent over HTTP:

```http
POST /api/v1/nodes/acme/r128-meter/versions HTTP/1.1
Host: airchain.live
Authorization: Bearer airchain_pat_NNNNN...
Content-Type: application/yaml
X-Airchain-Schema-Version: 0.1

apiVersion: airchain.io/v1
kind: Node
metadata:
  ref: acme/r128-meter
  version: 0.1.1
  ...
spec:
  ...
```

### A.2 A runtime resolves + fetches a remote manifest

```http
# Step 1: resolve ref to a concrete version
GET /api/v1/resolve?ref=acme/compositor HTTP/1.1
Host: airchain.live
Accept: application/json

HTTP/1.1 200 OK
Content-Type: application/json

{
  "ref": "acme/compositor@0.1.1",
  "version": "0.1.1",
  "manifest_url": "https://airchain.live/api/v1/nodes/acme/compositor@0.1.1/manifest.yaml",
  "manifest_sha256": "abc..."
}

# Step 2: fetch manifest body
GET /api/v1/nodes/acme/compositor@0.1.1/manifest.yaml HTTP/1.1
Host: airchain.live
If-None-Match: "abc..."

HTTP/1.1 304 Not Modified                # cached
```

### A.3 Anonymous browse via website

The registry website typically serves SPA HTML at `/` and proxies/uses the same `/api/v1/*` endpoints from the SPA. Treating the website as just-another-API-consumer keeps the architecture clean.

---

## Appendix B — Open questions for review

1. **Versioning policy.** Should the registry enforce SemVer 2.0 strict, or accept any free-form version string? (Strict makes resolution rules clean; free-form lets publishers pick their own scheme. Recommendation: strict semver.)
2. **Yank vs delete.** Should we ever physically delete a yanked version's bytes? (Recommendation: never, for cache stability. Yank is a metadata flag.)
3. **Anonymous publish?** No, by design — every publish is authenticated and attributed.
4. **Manifest size limit.** Suggest 1 MB hard cap. Real manifests are <100KB; 1MB lets future expansion (richer descriptions, embedded examples) without abuse.
5. **Schema version header.** Settled for the draft: one manifest schema version, `0.1`; the server rejects anything else. Revisions start after the first release.
6. **OpenAPI / generated client?** Worth shipping an OpenAPI 3.1 spec alongside this doc so clients can codegen. Out of scope for this draft.

---

*This is a living draft. Comment via PR review or open Issues against [AirChainLive/airchain](https://github.com/AirChainLive/airchain).*
