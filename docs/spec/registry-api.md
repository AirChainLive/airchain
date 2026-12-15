# Airchain Registry API

**Status:** Draft 0.1, unreleased. Draft for review. There is one version until the first release; this document has no history, changelog or migration notes.
**Spec scope:** this draft covers the read and publishing surface, publishers and their members, licence tokens, the OCI proxy, publisher tiers, verification and visibility, and the audit logs. It describes any registry; the choices one operator, `airchain.live`, makes are in Appendix B. Sub-chain documents and airchains are published, found and resolved through the same endpoints as node manifests (§5.7). What this draft does not define is in §18.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be interpreted as described in RFC 2119 when they appear in capitals.

---

## 0. Why this document

A registry holds the three kinds of document that publishers publish to it: node manifests, sub-chain documents and airchains. It is where a media function is found, and where an airchain is found, pulled and shared. Any party can run one: a public registry anyone can read, a facility registry, a vendor's own. Which registries a client uses is the client's or the runtime's configuration, not this document's, and an airchain file never names a registry. A registry validates every document against the schema for its kind (§5.7); §1.1 "Schema version header" says how the header relates to the registry API path version. Three independent consumers need to agree on the wire shape:

| Consumer | Operations |
|---|---|
| **`airchain` CLI** | `search`, `pull`, `login`, `publish`, `license` |
| **The registry website itself** | browse, search, detail pages, sign-in, publisher management |
| **Runtimes (orchestrators)** | resolve refs, fetch manifest YAML, pull an airchain to import |

Without an API contract, the CLI and runtimes would have to reverse-engineer whatever API the website happens to ship. This doc is the contract.

[`registry-api.openapi.yaml`](./registry-api.openapi.yaml) is an OpenAPI 3.1 description of every endpoint in this document, for tools that generate clients and check servers. The prose is the definition: where the two differ, the prose wins.

## 1. Base URL

```
https://<registry-host>/api/v1
```

Examples in this document use `https://registry.example`. A path written `/v1/...` in this document stands for `https://<registry-host>/api/v1/...`. The OCI proxy (`/v2/...`, §12) and the service description (`/.well-known/airchain.json`, §17.4) are served from the registry origin.

- **HTTPS only.** A registry MUST refuse plain HTTP, except on `localhost` and loopback addresses.
- **Path segment.** `v1` names this API.

### 1.1 Schema version header

The `X-Airchain-Schema-Version` header names the **manifest schema** version.
It is independent of the **registry API** path segment (`/v1`).

- There is one manifest format version, `0.1`.
- A publish request carries `X-Airchain-Schema-Version: 0.1`. The
  server validates the manifest against `node-manifest.schema.json` (a
  sub-chain document against `subchain.schema.json` and an airchain
  against `airchain-spec.schema.json`, §5.7), whose
  `metadata.manifestVersion` is `"0.1"`. A registry MUST reject a publish
  that sends any other header value or declares any other
  `metadata.manifestVersion` (`422 MANIFEST_INVALID`). A publish that
  sends no header is validated the same way.
- A response that carries a manifest (§4.3, §4.4) and the response to a
  publish (§5.1) are served with `X-Airchain-Schema-Version: 0.1`.
- The `/v1/resolve` and listing responses do not carry it.

A node manifest's `metadata.license` (object form with `kind: free |
commercial | unspecified`) and `metadata.image` are what a registry
surfaces about licensing. A registry MAY gate image pulls with licence
tokens (§11.6, §12); this is the acquisition gate of node-manifest.md
section 9.3, and run-time entitlements are not the registry's
([`licensing-profile.md`](./licensing-profile.md) section 1.2).

### 1.2 Response headers

Every response under `/v1` carries:

| Header | Value |
|---|---|
| `X-Request-ID` | An identifier for the request. A client MAY send its own in the request (1 to 128 characters of `A-Z`, `a-z`, `0-9`, `_` and `-`), and the registry echoes it. Otherwise the registry makes one, `req_` and twelve characters. An error body repeats it as `request_id` (§7). |
| `X-Airchain-API-Version` | `v1`. |
| `Access-Control-Allow-Origin` | `*`. A page on any origin can call the API. |

An `OPTIONS` request under `/v1` answers `204` with the CORS headers and reaches no endpoint.

## 2. Resources

| Resource | Identifier | Notes |
|---|---|---|
| **Node** | `<publisher>/<name>` (e.g., `acme/compositor`) | Immutable identity. A yank or a delete never frees a name. Whether a registry ever frees one is its own policy (Appendix B gives one operator's). |
| **Version** | `<node>@<semver>` (e.g., `acme/compositor@0.1.1`) | Immutable content. A yank takes it out of range resolution and does not delete it. A publisher MAY delete a version it has yanked (§5.3). |
| **Manifest** | The YAML/JSON content of a version | Validated against `node-manifest.schema.json` at publish time (§1.1 "Schema version header"). |
| **Sub-chain** | `<publisher>/<name>`, same namespace as nodes | A published graph fragment, `kind: Subchain`, validated against `subchain.schema.json` (§5.7). |
| **Airchain** | `<publisher>/<name>`, same namespace as nodes | A published airchain file, `kind: Airchain`: a complete graph that a person or a platform pulls and imports. Validated against `airchain-spec.schema.json` (§5.7). A name is a node, a sub-chain or an airchain, and only one of them. |
| **Publisher** | `<publisher>` (e.g., `acme`) | Namespace owner. How a registry checks that a requester controls a namespace is its own (§5.4). |
| **User** | An authenticated person | Belongs to ≥ 0 publishers via membership (§5.5). |
| **Token** | Personal Access Token (PAT) | For CLI / CI publishing. Carries scopes; acts within its user's memberships (§3.2). |

A version is a Semantic Versioning 2.0.0 version, strictly: `MAJOR.MINOR.PATCH`, an optional pre-release and optional build metadata, with no leading zero in a numeric part. A registry MUST reject a publish whose `metadata.version` is anything else (§5.1). Versions are ordered by SemVer precedence.

### 2.1 Visibility

A publisher is `public` or `private`. A new publisher is `private`, and stays so until its `visibility` is set to `public` (§5.6).

A node, a sub-chain and an airchain have a visibility of their own, `public` or `private`. A new one is `public`, unless its first publish asks for `private` (§5.1). Its publisher changes it at any time (§5.2). Below, "node" covers all three.

- Anyone can read a public publisher and its public nodes.
- A private publisher and its nodes answer as unknown (`404`) to a caller who is neither a member of the publisher nor the holder of a licence token the publisher minted. Lists, search and counts leave them out for that caller.
- A private node of a public publisher answers as unknown (`404`) to a caller who is neither a member of the publisher nor the holder of a licence token the publisher minted that covers the node (§11.6). Lists, search, counts, tags, statistics, activity and feeds leave it out for that caller, and the OCI proxy answers for its image as for an unknown name (§12.1).
- A private node of a private publisher is open to a caller whom both rules admit.
- A member is identified by a session or a PAT (§3). A licence token is sent as `Authorization: Bearer <licence token>` (§11.6); any token of the publisher that is neither revoked nor expired opens the publisher, whatever its scope.
- A member's credentials open a private publisher and a private node on every read endpoint of §4 and on the comparison of two versions (§17.2).
- A licence token opens a private publisher, and the private nodes it covers, on the node list (§4.1), node detail (§4.2), the version manifest (§4.3), the manifest download (§4.4), resolve (§4.5), publisher detail (§4.7), the list of versions (§4.9) and the comparison of two versions (§17.2).
- A public sub-chain or airchain can name a private node. The reference stays readable in the document, and the node answers as unknown to a caller who cannot see it.
- A response that credentials opened or widened is not for a shared cache (§14).

Visibility is independent of a node's licence posture: the OCI proxy gates the image of a `commercial` or `unspecified` node of a public publisher as well (§12.1).

## 3. Authentication

Anonymous reads are free. Writes need auth. Two mechanisms:

### 3.1 Interactive sign-in

A registry signs people in by a method of its choosing, for example OAuth 2.0 with an identity provider, and issues a session. The session is a cookie. Lifetime and refresh are the registry's. The sign-in endpoints are not part of this API; Appendix B gives one operator's.

A session acts for its user with every scope of §3.2.

### 3.2 Personal Access Token (programmatic)

A user creates a token from a session. A PAT cannot create, list or revoke tokens.

```
POST /v1/me/tokens
Content-Type: application/json

{
  "name": "ci-publisher",
  "scopes": ["publish:write"],
  "expires_at": "2027-01-01T00:00:00Z"
}
```

| Field | Required | Notes |
|---|---|---|
| `name` | yes | 1 to 200 characters. |
| `scopes` | yes | At least one scope from the table below. An unknown scope is `400 MALFORMED_REQUEST`. |
| `expires_at` | no | An ISO 8601 time in the future. Without it the token is valid until it is revoked. |

Returns `201 Created`. The plaintext `token` is shown once:

```json
{
  "token": "airchain_pat_NNNNN...",
  "id": "8f1c6c0e-5a57-4d0e-9d55-0d1f6a3b2c11",
  "name": "ci-publisher",
  "scopes": ["publish:write"],
  "created_at": "2026-04-25T12:00:00Z",
  "expires_at": "2027-01-01T00:00:00Z",
  "last_used_at": null,
  "revoked_at": null
}
```

A token is `airchain_pat_` followed by 32 random bytes in base64url. A registry stores a hash of it, never the token.

PAT scopes:

| Scope | Allows |
|---|---|
| `publish:read` | Read the member list of a publisher the user belongs to (§5.5). |
| `publish:write` | Publish a version (§5.1), update node metadata (§5.2), yank a version (§5.3), push and delete images through the OCI proxy (§12.3). |
| `org:admin` | Update a publisher (§5.6), add, change and remove members (§5.5), delete a yanked version (§5.3), submit, read and withdraw a verification request (§11.3, §11.4), mint, list and revoke licence tokens (§11.6). |

A scope names a kind of action, not a publisher. A token acts for its user, and only within the user's membership: a scope grants nothing the user's role on the publisher (§5.5) does not. `publish:write` needs the `publisher`, `admin` or `owner` role there; `org:admin` needs `admin` or `owner`.

A token with any scope reads the user's own record and memberships (§6). A token also identifies its user on the read endpoints of §4 and on the comparison of two versions (§17.2), so a member's token opens the private publishers the user belongs to (§2.1).

These requests take a session and refuse a PAT with `403 FORBIDDEN`: creating a publisher (§5.4), creating, listing and revoking tokens (this section, §6), and listing the licence tokens issued to the user (§11.6).

The registry operator is not a scope. A registry names its operator accounts in its own configuration (Appendix B gives one operator's). The tier change (§11.2) and a `catalog` licence token (§11.6) need an operator account on top of what the request otherwise needs. The verification queue (§11.5) and the audit logs (§13.5) take a session or any PAT of an operator account.

### 3.3 Bearer header

A request authenticated by a token:
```
Authorization: Bearer <pat>
```

A read request MAY carry a licence token in the same header instead (§2.1, §11.6).

### 3.4 Anonymous

No credentials → server treats as anonymous read-only. Anonymous requests count against IP-based rate limits (§9).

## 4. Discovery (anonymous)

Every endpoint in this section answers an anonymous caller. Credentials widen what it shows (§2.1).

### 4.1 List nodes

```
GET /v1/nodes?{q,publisher,tag,role,kind,cursor,per_page,format}
```

Query params (all optional):
| Param | Type | Notes |
|---|---|---|
| `q` | string | Case-insensitive substring match on name, display name, description and tags. |
| `publisher` | string | Filter to a publisher. |
| `tag` | string (repeatable, or comma-separated) | AND-match (all tags must be present). |
| `role` | enum: `source`, `generator`, `transform`, `sink` (repeatable, or comma-separated) | Match `spec.role`. Several values match any of them. An unknown value is `400 MALFORMED_REQUEST`. |
| `kind` | enum: `Node`, `Subchain`, `Airchain` | Only documents of that kind (§5.7). `kind=Node` lists media functions and `kind=Airchain` lists airchains. Without it, every kind is listed. An unknown value is `400 MALFORMED_REQUEST`. |
| `cursor` | string | Pagination cursor (§8). |
| `per_page` | int (1–100, default 20) | A value outside the range is `400 MALFORMED_REQUEST`. |
| `format` | `csv` | Return the page as `text/csv` (below). |

Nodes are ordered by the publication time of their latest version, newest first.

Response:
```json
{
  "items": [
    {
      "ref": "acme/compositor",
      "kind": "Node",
      "publisher": "acme",
      "publisher_tier": "community",
      "name": "compositor",
      "display_name": "Acme Compositor",
      "description": "GPU-accelerated multi-source video compositor with motion graphics overlay support.",
      "role": "transform",
      "tags": ["compositor", "video", "gpu", "graphics"],
      "license_tier": 0,
      "visibility": "public",
      "latest_version": "0.1.1",
      "versions_count": 1,
      "published_at": "2026-04-22T18:00:00Z",
      "url": "https://registry.example/nodes/acme/compositor"
    }
  ],
  "next_cursor": "eyJhZnRlcl9pZCI6Im4xMjMifQ",
  "pagination": {
    "next_cursor": "eyJhZnRlcl9pZCI6Im4xMjMifQ",
    "prev_cursor": null,
    "total_count": 15
  }
}
```

| Field | Notes |
|---|---|
| `display_name` | `spec.ui.displayName` of the latest published version. |
| `description` | `spec.ui.shortDescription` of the latest published version, or its `metadata.description`. A publisher can edit it (§5.2). |
| `tags` | `metadata.tags` and `spec.ui.tags` together. A publisher can edit them (§5.2). |
| `license_tier` | The run-time entitlement model of `spec.license.entitlement.model`, as a number: `0` for `none` or no entitlement block, `1` for `byol`, `2` for `dsl`. |
| `visibility` | The node's own visibility (§2.1). A private publisher hides its nodes whatever their own visibility. |
| `latest_version` | The highest version that is not yanked. `null` when every version is yanked. |
| `versions_count` | The node's versions, yanked ones included. A deleted version is not counted (§5.3). |
| `published_at` | When `latest_version` was published. |
| `url` | The node's page on the registry's website. |
| `publisher_tier` | The publisher's tier (§11). |

The list holds sub-chains and airchains as well as nodes, and `kind` says which an item is. §5.7 says what `display_name`, `description`, `role`, `tags` and `license_tier` hold for a sub-chain and for an airchain.

When another page exists, the response also carries `Link: <url>; rel="next"` (§8).

With `format=csv` the body is the same page as CSV with a header row. The columns are `ref`, `publisher`, `publisher_tier`, `name`, `display_name`, `description`, `role`, `tags`, `license_tier`, `visibility`, `latest_version`, `versions_count`, `published_at`, `url`. Tags are joined with `;`.

### 4.2 Node detail

```
GET /v1/nodes/{publisher}/{name}
```

Response:
```json
{
  "ref": "acme/compositor",
  "kind": "Node",
  "publisher": {
    "name": "acme",
    "display_name": "Acme",
    "url": "https://registry.example/publishers/acme",
    "tier": "community"
  },
  "name": "compositor",
  "display_name": "Acme Compositor",
  "description": "...",
  "long_description": "...",
  "homepage_url": "https://acme.example",
  "tags": ["compositor", "video"],
  "role": "transform",
  "license_tier": 0,
  "visibility": "public",
  "latest_version": "0.1.1",
  "versions": [
    {
      "version": "0.1.1",
      "published_at": "2026-04-22T18:00:00Z",
      "yanked": false,
      "deprecated": false,
      "manifest_digest": "sha256:9f2c...",
      "url": "https://registry.example/api/v1/nodes/acme/compositor@0.1.1"
    }
  ],
  "stats": {
    "first_published_at": "2026-04-22T18:00:00Z"
  }
}
```

`long_description` is Markdown, from `spec.ui.longDescription`. `homepage_url` is the publisher's homepage. `visibility` is the node's own (§2.1). `versions` lists every version, highest first, yanked ones included with `yanked: true`; a deleted version is not listed (§5.3). Each entry's `url` is the version manifest (§4.3) and its `manifest_digest` is defined in §16.

An unknown node, and one the caller cannot see, answer `404 NOT_FOUND`.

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
  "apiVersion": "airchain.io/v1",
  "kind": "Node",
  "metadata": {
    "ref": "acme/compositor",
    "version": "0.1.1",
    "name": "compositor",
    ...
  },
  "spec": { ... }
}
```

`@` is a valid character in a path segment. A client or proxy that writes it as `%40` reaches the same resource.

**Headers:** as for the manifest download (§4.4).

An unknown node, and one the caller cannot see, answer `404 NODE_NOT_FOUND`. A known node that never had this version answers `404 VERSION_NOT_FOUND`. A version its publisher deleted answers `410 VERSION_DELETED` (§5.3).

### 4.4 Manifest direct download (CLI / runtimes)

For consumers that just want the YAML bytes (no envelope):

```
GET /v1/nodes/{publisher}/{name}@{version}/manifest.yaml
GET /v1/nodes/{publisher}/{name}@{version}/manifest.json
GET /v1/nodes/{publisher}/{name}/versions/{version}/manifest.yaml
```

The first and the third are the same resource under two paths: the `@{version}` form, and a path-only form for clients and proxies that avoid `@` in a path. They answer identically. A `manifest_url` in a response of this API (§4.5, §4.9, §5.1) names the `@{version}` form.

Content-Type: `application/yaml` or `application/json`. The YAML is the document as the publisher sent it; a manifest published as JSON is served as YAML written from it.
**Headers:**
- `Cache-Control: public, max-age=86400, immutable` (manifest content is immutable per version; the one-day lifetime bounds how long a cache serves a version after its delete, §5.3). A response that only the caller's credentials opened is `private, no-store` (§14)
- `ETag: "<manifest_digest>"`, for example `"sha256:<hex>"`, the same for the YAML and the JSON
- `X-Airchain-Schema-Version: 0.1` (the manifest schema version the server
  validated the manifest against; independent of the `/v1` API path)

A request whose `If-None-Match` equals the `ETag` answers `304 Not Modified`.

Errors are those of the version manifest (§4.3): `404 NODE_NOT_FOUND`, `404 VERSION_NOT_FOUND`, `410 VERSION_DELETED`.

### 4.5 Ref resolution

The single endpoint a runtime's ref resolver hits:

```
GET /v1/resolve?ref={ref}
```

Where `ref` is:
- `acme/compositor@latest` → latest version that is not yanked
- `acme/compositor@0.1.1` → exact version
- `acme/compositor@^0.1` → semver range, returns latest matching
- `acme/compositor@0.1.x` → partial-wildcard semver

The version specifier is required (airchain-spec.md Part 4). A `ref`
without one (`acme/compositor`) is malformed, and the server answers
`400 MALFORMED_REQUEST`; it does not fall back to `@latest`. A tool that
lets a person type a name alone adds `@latest` itself.

Response:
```json
{
  "ref": "acme/compositor@0.1.1",
  "kind": "Node",
  "publisher": "acme",
  "name": "compositor",
  "version": "0.1.1",
  "manifest_url": "https://registry.example/api/v1/nodes/acme/compositor@0.1.1/manifest.yaml",
  "manifest_digest": "sha256:abc123...",
  "yanked": false,
  "deprecated": false
}
```

A runtime uses this endpoint to materialize `.airchain` files that reference remote manifests. A person or a platform that wants to import a published airchain resolves the airchain's own ref here too, and gets `"kind": "Airchain"` (§5.7).

`manifest_digest` is the manifest digest of §16. It is the same whether the manifest is served as YAML or JSON. The same field, with the same meaning, appears in every response that identifies a manifest (§4.2, §4.9, §5.1).

`yanked` is `true` when an exact ref names a yanked version (§5.3). `deprecated` is `true` when the resolved version's manifest carries `metadata.deprecated` (node-manifest.md section 2).

An unknown node, and one the caller cannot see, answer `404 NODE_NOT_FOUND`; a known node with no matching version returns `404 VERSION_NOT_FOUND`; an exact ref to a version its publisher deleted returns `410 VERSION_DELETED` (§5.3).

### 4.6 Search

```
GET /v1/search?{q,limit,offset,sort,role,license_tier,publisher_tier,kind}
```

| Param | Type | Notes |
|---|---|---|
| `q` | string | Free text, matched against name, display name, description and tags. A query of several words matches a node that matches every word. Inline filters are described below. |
| `limit` | int (1–50, default 20) | Page size. |
| `offset` | int (0–10000, default 0) | Hits to skip. |
| `sort` | `score` (default) or `name` | `score` is best match first. `name` is alphabetical by display name. |
| `role` | comma-separated `source`, `generator`, `transform`, `sink` | Any of them. |
| `license_tier` | comma-separated `0`, `1`, `2` | Any of them (§4.1 `license_tier`). |
| `publisher_tier` | comma-separated `community`, `verified`, `enterprise` | Any of them. A filter only: tier never changes the order of results (§11). |
| `kind` | `Node`, `Subchain` or `Airchain` | Only documents of that kind (§5.7). Without it, every kind is searched. |

An out-of-range number or an unknown value is `400 MALFORMED_REQUEST`.

`q` MAY carry inline filters, which are taken out of the text before it is matched: `tag:<value>` (repeatable; all must be present), `role:<value>` (repeatable; any of them), `tier:<0|1|2>` (a licence tier) and `publisher:<slug>`. A value with a space is quoted: `tag:"live sports"`. A `role` or `license_tier` parameter overrides the inline filter of the same kind.

A request with no text and no filter returns `{ "items": [], "total": 0 }`. The node list (§4.1) is the endpoint for browsing everything.

Response:
```json
{
  "items": [
    {
      "ref": "acme/compositor",
      "kind": "Node",
      "publisher": "acme",
      "name": "compositor",
      "display_name": "Acme Compositor",
      "description": "...",
      "role": "transform",
      "tags": ["compositor", "video"],
      "license_tier": 0,
      "publisher_display_name": "Acme",
      "publisher_tier": "community",
      "publisher_verified": false,
      "score": 0.9,
      "url": "https://registry.example/nodes/acme/compositor"
    }
  ],
  "total": 1,
  "query": "compositor",
  "offset": 0,
  "has_more": false,
  "next_offset": null
}
```

`total` is the number of items in this response, not the number of matches. `has_more` says whether a further page exists, and `next_offset` is the `offset` to ask for next, or `null`. `publisher_verified` is `true` when `publisher_tier` is `verified`. `score` is between 0 and 1 and reflects the text match alone.

### 4.7 Publishers

```
GET /v1/publishers
GET /v1/publishers/{publisher}
```

The list returns every publisher the caller can see, by name, up to 200. It is not paginated. `format=csv` returns it as `text/csv` with the same fields as columns.

```json
{
  "items": [
    {
      "name": "acme",
      "display_name": "Acme",
      "description": "...",
      "homepage_url": "https://acme.example",
      "github_org": "acme",
      "tier": "verified",
      "visibility": "public",
      "node_count": 15
    }
  ],
  "total": 1
}
```

Publisher detail:

```json
{
  "name": "acme",
  "display_name": "Acme",
  "description": "...",
  "github_org": "acme",
  "verified": true,
  "url": "https://registry.example/publishers/acme",
  "nodes_count": 15,
  "url_homepage": "https://acme.example",
  "visibility": "public",
  "tier": "verified",
  "created_at": "2026-03-01T09:00:00Z"
}
```

`github_org` is one operator's field (Appendix B); it is `null` for a publisher that names no organisation. `verified` and `tier` are defined in §11, `visibility` in §2.1. An unknown publisher, and one the caller cannot see, answer `404 NOT_FOUND`.

### 4.8 Tags

```
GET /v1/tags?{prefix,limit,format}
```

The tags in use on the nodes the caller can see, most used first.

| Param | Type | Notes |
|---|---|---|
| `prefix` | string | Only tags that start with this string. |
| `limit` | int (1–50, default 20) | How many tags to return. |
| `format` | `csv` | Return the list as `text/csv` with columns `tag`, `count`. |

```json
{
  "items": [
    { "tag": "video", "count": 8 },
    { "tag": "audio", "count": 6 }
  ],
  "total": 2
}
```

`total` is the number of items in this response.

### 4.9 Versions of a node

```
GET /v1/nodes/{publisher}/{name}/versions?limit={limit}
```

The node's versions alone, highest first, for a client that follows a node without reading its detail. `limit` is 1 to 200, default 50.

```json
{
  "ref": "acme/compositor",
  "items": [
    {
      "version": "0.1.1",
      "published_at": "2026-04-22T18:00:00Z",
      "yanked": false,
      "yanked_at": null,
      "deprecated": false,
      "manifest_url": "https://registry.example/api/v1/nodes/acme/compositor@0.1.1/manifest.yaml",
      "manifest_digest": "sha256:9f2c..."
    }
  ],
  "total": 1
}
```

A yanked version is listed with `yanked: true` and the time of the yank. A deleted version is not listed (§5.3). `total` is the number of items in this response. A member of the publisher, and the holder of a licence token that opens it (§2.1), can list the versions of a private node and of a private publisher's nodes. An unknown node, and one the caller cannot see, answer `404 NOT_FOUND`.

### 4.10 Activity

```
GET /v1/activity?{limit,kinds,since}
GET /v1/publishers/{publisher}/activity?{limit,kinds,since}
GET /v1/nodes/{publisher}/{name}/activity?{limit,kinds,since}
```

Recent events, newest first: across the registry, for one publisher, or for one node.

| Param | Type | Notes |
|---|---|---|
| `limit` | int (1–100; default 50 for the registry, 30 for a publisher or a node) | The most events to return. |
| `kinds` | comma-separated | A subset of `publish`, `yank` and, for the registry feed only, `new-publisher`. Default all. An unknown kind is `400 MALFORMED_REQUEST`. |
| `since` | ISO 8601 time | Only events after this time, for a client that polls. |

```json
{
  "items": [
    {
      "kind": "publish",
      "at": "2026-04-22T18:00:00.000Z",
      "data": {
        "version": "0.1.1",
        "versionId": "5f0d0c3e-8f1a-4d0c-b1a2-6c1d2e3f4a5b",
        "publisherName": "acme",
        "nodeName": "compositor",
        "nodeDisplayName": "Acme Compositor",
        "publisherDisplayName": "Acme",
        "publisherTier": "community",
        "publishedAt": "2026-04-22T18:00:00.000Z"
      }
    }
  ],
  "total": 1
}
```

The publisher feed also carries `"publisher": "<publisher>"` and the node feed `"ref": "<publisher>/<name>"`. `total` is the number of items in this response.

| `kind` | `at` | `data` |
|---|---|---|
| `publish` | When the version was published. | `version`, `versionId`, `publisherName`, `nodeName`, `nodeDisplayName`, `publisherDisplayName`, `publisherTier`, `publishedAt`. |
| `yank` | When the version was yanked. | `version`, `publisherName`, `nodeName`, `nodeDisplayName`, `publisherDisplayName`, `publisherTier`, `yankedAt`. |
| `new-publisher` | When the publisher was created. | `name`, `displayName`, `tier`, `visibility`, `description`, `createdAt`. |

A feed holds recent events only: the registry feed draws on the 30 most recent events of each kind, the publisher and node feeds on the 50 most recent. A `publish` event is not listed for a version that has since been yanked. The feeds are for people, dashboards and watchers of a node; they are not a complete record of changes (§18).

An unknown publisher or node, and one the caller cannot see, answer `404 NOT_FOUND`.

### 4.11 Statistics

```
GET /v1/stats
```

Counts over what the caller can see.

```json
{
  "publishers": {
    "total": 4,
    "by_tier": { "community": 3, "verified": 1, "enterprise": 0 }
  },
  "nodes": {
    "total": 19,
    "by_license_tier": { "tier0": 15, "tier1": 1, "tier2": 3 },
    "by_role": { "source": 5, "generator": 2, "transform": 8, "sink": 4, "unknown": 0 }
  },
  "versions": { "total": 27, "yanked": 1 }
}
```

`versions.total` counts yanked versions; `versions.yanked` is how many of them are yanked. Deleted versions are in neither.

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

Every publish is authenticated and attributed to the user it acts for. There is no anonymous publish: a registry MUST refuse a publish that carries no credentials (`401 UNAUTHORIZED`). A publish needs the `publish:write` scope and a role on the publisher that may publish (§3.2, §5.5).

A registry MUST accept a manifest of up to 256 KiB (262144 bytes), measured on the request body. It MAY refuse a larger one with `413 MANIFEST_TOO_LARGE`.

**Server-side validation**, in this order:
1. Check the `X-Airchain-Schema-Version` header, when one is sent (§1.1).
2. Read the body within the size limit and parse YAML/JSON.
3. Check that the publisher exists and that the caller may publish under it.
4. Validate against the schema for the document's `kind` (§1.1, §5.7). For an airchain, check the metadata a registry requires on one (§5.7).
5. Compute the manifest digest (§16). A manifest that has no canonical form is refused.
6. Verify that `metadata.publisher` and `metadata.name`, and `metadata.ref` when the manifest carries one, match the URL `{publisher}/{name}`.
7. Verify `metadata.version` is a Semantic Versioning 2.0.0 version (§2).
8. For a node manifest whose `metadata.license.kind` is `commercial`, verify the publisher is verified (§11).
9. Verify the version is **strictly greater**, by SemVer precedence, than every version published under the name, yanked and deleted versions included (no overwriting; no out-of-order publishes; a deleted version number is never published again).
10. Apply the registry's quality gates, if any (§10).
11. For a node, probe the image named by `spec.provisioning.image`: an unauthenticated `HEAD` for its manifest at the image's own registry, with a 5 second limit. When the image names this registry's own host, the registry looks for it in its own store instead (§12.3), and finds an image pushed under that name and reference on the first publish of the name as on any later one. The probe is advisory. A failed probe adds a warning and never blocks the publish.

The first version published under a name creates the node. The query parameter `visibility`, `public` or `private`, gives the new node its visibility (§2.1); without it the node is `public`. On a later version the parameter changes nothing: when it differs from the node's visibility, the registry refuses the publish with `409 CONFLICT` and the detail code `VISIBILITY_MISMATCH`. The node's visibility changes through §5.2 alone.

Each publish sets the node's display name, description, long description, role, licence tier and tags from the new manifest (§4.1).

**Success (201 Created):**
```json
{
  "ref": "acme/compositor@0.1.2",
  "kind": "Node",
  "publisher": "acme",
  "name": "compositor",
  "version": "0.1.2",
  "visibility": "public",
  "manifest_url": "https://registry.example/api/v1/nodes/acme/compositor@0.1.2/manifest.yaml",
  "manifest_digest": "sha256:...",
  "published_at": "2026-04-25T12:00:00.000Z",
  "url": "https://registry.example/nodes/acme/compositor",
  "warnings": [
    { "code": "OCI_IMAGE_UNREACHABLE", "message": "Could not verify image ghcr.io/acme/compositor:0.1.2: timeout" }
  ],
  "image_digest": null
}
```

`visibility` is the node's own (§2.1). `url` is optional. When present, it is the document's page on the registry's website, and its path is the registry's own. `warnings` is always present. It holds an `OCI_IMAGE_UNREACHABLE` entry (`code`, `message`) for an image the probe could not reach, then the quality-gate warnings (§10.3).

`image_digest` is in the response to the publish of a media function. It is the OCI digest (`sha256:<hex>`) of the image the registry held as `<publisher>/<name>:<version>` in its own store (§12.3) when the version was published, and `null` when it held no such image or could not read it. The registry records it with the version. A sub-chain or an airchain has no image, and the response to its publish has no `image_digest`.

**Failure modes:**
- `400 MALFORMED_REQUEST`: malformed YAML/JSON, a body that is not a manifest object, or a `visibility` other than `public` and `private`
- `401 UNAUTHORIZED`: no auth
- `403 FORBIDDEN`: a token without `publish:write`, a user who is not a member of `<publisher>` with a role that may publish, or a `commercial` node from a publisher that is not verified
- `404 NOT_FOUND`: publisher doesn't exist (must create publisher first)
- `409 CONFLICT`: version already exists or was deleted, or proposed version ≤ the highest published; with `VISIBILITY_MISMATCH`, the `visibility` sent is not the node's
- `413 MANIFEST_TOO_LARGE`: the manifest is larger than the registry accepts
- `422 MANIFEST_INVALID`: an unsupported schema version, schema validation failed, an airchain lacks metadata a registry requires (§5.7), the manifest has no canonical form, or its identity does not match the URL; details in error body (§7)
- `422 QUALITY_GATE_FAILED`: a quality gate failed (§10.3)

### 5.2 Update node metadata

```
PATCH /v1/nodes/{publisher}/{name}
Authorization: Bearer <pat>
```

Body, a partial JSON merge:
```json
{
  "long_description": "Updated rendered description...",
  "tags": ["new-tag", "...existing..."]
}
```

Allowed fields: `description` (string), `long_description` (string or `null`), `tags` (array of strings), `visibility` (`public` or `private`, §2.1), `homepage_url` (string or `null`). At least one is required. Manifest content stays immutable per version.

`homepage_url` is kept on the publisher: a registry holds one homepage per publisher, and setting it here sets it for every node of that publisher. The next publish sets `description`, `long_description` and `tags` again from the new manifest (§5.1). It leaves `visibility` as it is.

A change of `visibility` takes effect on the next request and is written to the publisher's audit log (§13.1). Setting a node `private` does not recall what others have already pulled.

Requires `publish:write` and a role that may publish. Returns `200`:

```json
{
  "ref": "acme/compositor",
  "publisher": "acme",
  "name": "compositor",
  "description": "...",
  "long_description": "Updated rendered description...",
  "tags": ["new-tag", "...existing..."],
  "visibility": "public",
  "homepage_url": "https://acme.example"
}
```

**Failure modes:** `400 MALFORMED_REQUEST` (no allowed field, a field of the wrong type, or a ref with a version), `401 UNAUTHORIZED`, `403 FORBIDDEN`, `404 NOT_FOUND` (unknown publisher or node).

### 5.3 Yank a version

```
DELETE /v1/nodes/{publisher}/{name}@{version}
Authorization: Bearer <pat>
```

Marks the version `yanked: true`. Requires `publish:write` and a role that may publish. Returns `204 No Content`. The request MAY carry a JSON body `{ "reason": "<text>" }`, which the registry keeps with the version.

- A yank removes the version from range resolution. `/v1/resolve` (§4.5) MUST NOT return a yanked version for a range, a partial wildcard or `@latest`.
- An exact pin still resolves to it and fetches it: `/v1/resolve?ref=acme/compositor@0.1.1` returns it with `yanked: true`, and its manifest stays downloadable, so chains deployed against it keep working. A client SHOULD warn when it resolves a yanked version.
- A yanked version is never a node's `latest_version` (§4.1, §4.2). Lists of versions show it with `yanked: true` (§4.2, §4.9).
- The response field `yanked` reports it. A yank deletes nothing.
- Yanking a version that is already yanked changes nothing and answers `204`.

**Failure modes:** `400 MALFORMED_REQUEST` (a ref with no version), `401 UNAUTHORIZED`, `403 FORBIDDEN`, `404 NOT_FOUND` (unknown publisher, node or version), `410 VERSION_DELETED` (the version was deleted).

#### Delete a yanked version

```
POST /v1/nodes/{publisher}/{name}@{version}/delete
Authorization: Bearer <pat>
```

A publisher MAY delete a version it has yanked. Requires `org:admin` and the `admin` or `owner` role on the publisher. Returns `204 No Content`.

- Only a yanked version can be deleted. A delete is a request of its own: yanking a version twice never deletes it.
- A delete removes the version's manifest from the registry. The registry keeps the version number and the fact that it was deleted.
- After a delete, every request that names that exact version answers `410 VERSION_DELETED`: `/v1/resolve` with an exact ref (§4.5), the version manifest (§4.3), the manifest download (§4.4) and a yank (above). A platform that holds a file pinning the version learns from the code why the ref stopped resolving. A range, a partial wildcard or `@latest` resolves as if the version had never been published.
- The version number is never published again. A publish of it is refused with `409 CONFLICT` (§5.1).
- Lists of versions (§4.2, §4.9) do not show a deleted version, and `versions_count` (§4.1) does not count it.
- The delete is written to the audit log (§13.3).
- A delete does not recall a copy. Manifests are served as immutable (§4.4, §14), so a manifest fetched earlier may live on in a client's cache, a CDN or a runtime's own manifest cache for as long as that cache keeps it.

**Failure modes:**
- `400 MALFORMED_REQUEST`: a ref with no version.
- `401 UNAUTHORIZED`: no auth.
- `403 FORBIDDEN`: a token without `org:admin`, or a user who is not an admin of `<publisher>`.
- `404 NODE_NOT_FOUND`: the node is unknown. `404 VERSION_NOT_FOUND`: the node never had this version.
- `409 CONFLICT`: the version is not yanked.
- `410 VERSION_DELETED`: the version is already deleted.

A yank is not a deprecation. A publisher deprecates a node by publishing a newer version whose manifest carries `metadata.deprecated` (node-manifest.md section 2). That version is an ordinary publish; the `deprecated` field of the resolve response reports it.

### 5.4 Create publisher

```
POST /v1/publishers
Content-Type: application/json

{
  "name": "broadcast-r-us",
  "display_name": "Broadcast 'R' Us"
}
```

The request takes a session; a PAT is refused with `403 FORBIDDEN` (§3.2). `name` is the publisher slug: 2 to 39 characters, lower-case letters, digits and hyphens, starting with a letter. `display_name` is required.

The creating user becomes the publisher's `owner`. The publisher is created `private` (§2.1) and not verified (§11). A registry decides which slugs a user may claim and how a requester proves control of the namespace behind one (an identity-provider organisation, a domain), and MAY take further fields in the body for it. Appendix B gives one operator's rules.

Returns `201 Created`:

```json
{
  "name": "broadcast-r-us",
  "display_name": "Broadcast 'R' Us",
  "github_org": null,
  "verified": false,
  "description": null,
  "homepage_url": null,
  "created_at": "2026-04-25T12:00:00.000Z",
  "warnings": []
}
```

`warnings` holds advisories about the creation as `{ code, message }` entries.

**Failure modes:** `400 MALFORMED_REQUEST`, `401 UNAUTHORIZED`, `403 FORBIDDEN` (a PAT, or the registry's namespace rules refuse the claim), `409 CONFLICT` (the name is taken).

### 5.5 Manage members

```
GET /v1/publishers/{publisher}/members
POST /v1/publishers/{publisher}/members
PATCH /v1/publishers/{publisher}/members/{username}
DELETE /v1/publishers/{publisher}/members/{username}
```

A member has one role:

| Role | May |
|---|---|
| `publisher` | Publish, update node metadata and yank; read the member list. |
| `admin` | Everything a `publisher` may, and: update the publisher, manage members, delete a yanked version, request verification, manage licence tokens. |
| `owner` | The role of the user who created the publisher. It carries the rights of `admin`. |

`username` is the user's name at the registry's identity provider (Appendix B).

**List.** Any member reads the list; a PAT needs `publish:read`. A user who is not a member gets `403 FORBIDDEN`. The list is cursor-paginated (§8), `per_page` 1 to 100, default 50, oldest membership first.

```json
{
  "items": [
    {
      "username": "octocat",
      "user_id": "0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d",
      "name": "The Octocat",
      "role": "owner",
      "added_at": "2026-03-01T09:00:00.000Z"
    }
  ],
  "next_cursor": null,
  "pagination": { "next_cursor": null, "prev_cursor": null }
}
```

**Add.** `POST` with `{ "username": "<name>", "role": "publisher" | "admin" }`. Requires `org:admin` and the `admin` or `owner` role. Returns `201` with the member, in the shape of a list item. Adding a user who is already a member sets their role. A user must have signed in to the registry once before they can be added; an unknown `username` is `404 NOT_FOUND`.

**Change a role.** `PATCH` with `{ "role": "publisher" | "admin" }`. Same requirements. Returns `200` with `{ username, user_id, role }`. `404 NOT_FOUND` when the user is unknown or is not a member.

**Remove.** `DELETE`. Same requirements. Returns `204`, also when the user is not a member. An unknown user is `404 NOT_FOUND`.

A publisher always has an admin: a change or a removal that would leave it with no `admin` or `owner` is refused with `409 CONFLICT`.

### 5.6 Update a publisher

```
PATCH /v1/publishers/{publisher}
Authorization: Bearer <pat>
```

Body, a partial JSON merge:
```json
{
  "display_name": "Acme Broadcast",
  "visibility": "public"
}
```

| Field | Type | Notes |
|---|---|---|
| `display_name` | string | Not empty. |
| `description` | string or `null` | |
| `homepage_url` | string or `null` | |
| `visibility` | `public` or `private` | §2.1. A change is written to the audit log (§13.1). |
| `tier` | `community`, `verified` or `enterprise` | Registry operator only (§11.2). |

At least one field is required. Requires `org:admin` and the `admin` or `owner` role. Returns `200` with the publisher in the shape of publisher detail (§4.7), without `nodes_count`.

**Failure modes:** `400 MALFORMED_REQUEST`, `401 UNAUTHORIZED`, `403 FORBIDDEN`, `404 NOT_FOUND`.

### 5.7 Graph documents: sub-chains and airchains

A registry publishes three kinds of document: a node manifest
(`kind: Node`), a sub-chain (`kind: Subchain`, airchain-spec.md Part 9)
and an airchain (`kind: Airchain`, airchain-spec.md Part 2). A sub-chain
and an airchain are published, resolved, fetched, listed, searched,
yanked and deleted through the node endpoints above, under the same
`<publisher>/<name>` namespace. The document's `kind` is the
discriminator:

- **Publish (§5.1).** The registry reads `kind` from the body and validates
  a `Node` against `node-manifest.schema.json`, a `Subchain` against
  `subchain.schema.json` and an `Airchain` against
  `airchain-spec.schema.json`. Any other `kind` is `422 MANIFEST_INVALID`.
  A name keeps the kind of its first published version; a publish with
  another kind is `409 CONFLICT`, with a `details` entry whose `code` is
  `KIND_MISMATCH` and whose `path` is `/kind`. The verified-publisher
  check and the image probe (§5.1 steps 8 and 11) read a node manifest's
  licence posture and its image, and apply to a node only.
- **Airchain metadata.** `airchain-spec.schema.json` leaves
  `metadata.publisher`, `metadata.version` and `metadata.description`
  optional, because a file that is never published needs none of them.
  A registry MUST refuse to publish an airchain that lacks one of the
  three: `422 MANIFEST_INVALID`, with one `details` entry for each
  missing field, whose `path` names the field
  (`/metadata/description`). A field that is `null`, or a string that is
  empty or only white space, is missing. The check follows schema
  validation (§5.1 step 4) and is not a quality gate: a registry that
  applies no gate makes it too. `metadata.ref`, `metadata.homepage` and
  `metadata.deprecated` stay optional on a published airchain. Its
  identity matches the URL and its version is greater than every version
  published under the name, as for a node (§5.1 steps 6, 7 and 9).
- **Responses.** Every response that identifies a document carries
  `"kind": "Node"`, `"kind": "Subchain"` or `"kind": "Airchain"`: a node
  list item (§4.1), node detail (§4.2), resolve (§4.5), a search hit
  (§4.6) and the publish response (§5.1). `role` and `license_tier` are
  `null` for a sub-chain and for an airchain. An airchain has no
  `spec.ui`: its `display_name` is its `metadata.name`, its `description`
  is its `metadata.description`, its `tags` are its `metadata.tags` and
  its `long_description` is `null`.
- **Resolve (§4.5).** A client checks `kind` against the field the ref came
  from: `spec.nodes[]` expects `Node`, `spec.subchains[]` expects
  `Subchain`. A mismatch is an error. Nothing in a file refers to an
  airchain by ref: a person or a platform that wants to import one
  resolves its ref and expects `Airchain`.
- **Fetch (§4.3, §4.4).** The manifest download of an airchain version is
  the airchain file as its publisher sent it, ready to import.
- **Digest.** `manifest_digest` covers a sub-chain document and an
  airchain exactly as it covers a node manifest (§16).
- **Quality gates (§10).** The table below says which gates apply to
  each kind and what each reads. One gate is specific to sub-chains,
  `subchain_unpinned_ref`, and one to airchains, `airchain_unpinned_ref`
  (§10.2).
- **List and search (§4.1, §4.6).** A `kind` query parameter, `Node`,
  `Subchain` or `Airchain`, restricts the results to documents of that
  kind. Without it, all three are returned. `kind=Node` is the browse for
  media functions and `kind=Airchain` the browse for airchains.
- **Required entitlements.** A response that identifies a sub-chain
  version or an airchain version carries `required_entitlements`: one
  entry per product in its expansion, at any depth, whose manifest needs
  an entitlement (airchain-spec.md Part 9 §"Licensing and health"), as
  `{ "ref": "<publisher>/<name>",
  "model": "byol" | "dsl" | "commercial" | "unspecified" }`. The
  expansion of an airchain is its own nodes and, through its sub-chain
  instances, the nodes each instance expands to, for a published
  sub-chain and for a local definition alike. The list is empty when no
  product needs an entitlement. The registry computes it at publish time
  from the versions the refs resolve to on that registry; it is
  informative, since a consuming runtime resolves the refs again (Part 9
  §"Resolution").

Quality gates by kind:

| Gate | `Node` | `Subchain` | `Airchain` |
|---|---|---|---|
| `description_too_short` | `metadata.description` | `metadata.description` | `metadata.description` |
| `license_not_set`, `commercial_license_no_contact`, `license_string_form` | `metadata.license` | not applied | not applied |
| `no_tags` | `metadata.tags` | `metadata.tags` | `metadata.tags` |
| `no_homepage_url` | `metadata.homepage` | `metadata.homepage` | `metadata.homepage` |
| `displayName_trivial`, `displayName_matches_name`, `no_long_description` | `spec.ui` | `spec.ui` | not applied: an airchain has no `spec.ui` |
| `image_ref_mutable_tag`, `health_no_endpoints`, `no_health_block`, `no_examples` | applied | not applied | not applied |
| `subchain_unpinned_ref` | not applied | `spec.nodes[].ref`, `spec.subchains[].ref` | not applied |
| `airchain_unpinned_ref` | not applied | not applied | `spec.nodes[].ref`, `spec.subchains[].ref`, and the same two lists in each `spec.definitions.subchains` entry |

The publish request for an airchain is the request of §5.1: the same
path, with the airchain's `metadata.publisher` and `metadata.name`, the
same headers, and the airchain file as the body. The registry answers
`201 Created`:

```json
{
  "ref": "example/quickstart@0.1.0",
  "kind": "Airchain",
  "publisher": "example",
  "name": "quickstart",
  "version": "0.1.0",
  "manifest_url": "https://registry.example/api/v1/nodes/example/quickstart@0.1.0/manifest.yaml",
  "manifest_digest": "sha256:...",
  "published_at": "2026-04-25T12:00:00.000Z",
  "warnings": [],
  "required_entitlements": []
}
```

Its node list item (§4.1):

```json
{
  "ref": "example/quickstart",
  "kind": "Airchain",
  "publisher": "example",
  "publisher_tier": "community",
  "name": "quickstart",
  "display_name": "quickstart",
  "description": "The airchain quickstart as a file: a test pattern with a tone, written to MXL as one video flow and one audio flow, and recorded to one MP4 file. ...",
  "role": null,
  "tags": ["quickstart", "demo", "test-pattern", "record", "mxl"],
  "license_tier": null,
  "visibility": "public",
  "latest_version": "0.1.0",
  "versions_count": 1,
  "published_at": "2026-04-25T12:00:00.000Z",
  "url": "https://registry.example/airchains/example/quickstart"
}
```

`url` is the airchain's page on the registry's website. Its path is the
registry's own.

## 6. User / Self

```
GET /v1/me
GET /v1/me/publishers
GET /v1/me/tokens
DELETE /v1/me/tokens/{id}
```

Creating a token is in §3.2 and `/v1/me/licenses` in §11.6.

**`/v1/me`** takes a session or a PAT with any scope:

```json
{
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
}
```

`github_login` is the user's name at one operator's identity provider (Appendix B), the `username` of §5.5. `auth.source` is `cookie` for a session and `pat` for a token; `auth.scopes` are the scopes the request acts with.

**`/v1/me/publishers`** takes a session or a PAT with any scope, and lists the publishers the user belongs to:

```json
{
  "items": [
    {
      "publisher": {
        "name": "acme",
        "display_name": "Acme",
        "github_org": "acme",
        "verified": true,
        "description": "...",
        "homepage_url": "https://acme.example"
      },
      "role": "admin",
      "added_at": "2026-03-01T09:00:00.000Z"
    }
  ]
}
```

**`/v1/me/tokens`** takes a session. It lists the user's tokens, newest first, revoked ones included, cursor-paginated (§8) with `per_page` 1 to 100, default 50. An item has the fields of the create response (§3.2) without `token`.

**`DELETE /v1/me/tokens/{id}`** takes a session and revokes the token. Returns `204`. `404 NOT_FOUND` when the token is unknown or belongs to another user.

Every response in this section is `Cache-Control: private, no-store`.

## 7. Errors

All non-2xx responses under `/v1` use a uniform shape, with the exceptions named at the end of this section:

```json
{
  "error": {
    "code": "MANIFEST_INVALID",
    "message": "Schema validation failed for manifest",
    "details": [
      {
        "path": "/spec/inputs/0/media/type",
        "message": "must match pattern ..."
      },
      {
        "path": "/metadata/version",
        "message": "must match pattern ..."
      }
    ],
    "request_id": "req_k3v5m2x7q4zt"
  }
}
```

`details` is always present and may be empty. An entry has a `path` (a JSON pointer, or empty) and a `message`, and may carry a `code`, `actual` and `required` (§10.3). `request_id` is the `X-Request-ID` of the response (§1.2).

Error codes:

| Code | HTTP | Meaning |
|---|---|---|
| `MALFORMED_REQUEST` | 400 | Body parse failure, or a malformed parameter (a `ref` without a version specifier, §4.5) |
| `UNAUTHORIZED` | 401 | No auth |
| `FORBIDDEN` | 403 | Auth OK, not allowed |
| `NOT_FOUND` | 404 | Resource missing, or not visible to the caller |
| `CONFLICT` | 409 | Already exists / out of order |
| `MANIFEST_INVALID` | 422 | Schema validation failure |
| `QUALITY_GATE_FAILED` | 422 | A publish-time quality gate failed (§10.3) |
| `NODE_NOT_FOUND` | 404 | Node unknown to this registry, or not visible to the caller |
| `VERSION_NOT_FOUND` | 404 | Node known, no version matches |
| `VERSION_DELETED` | 410 | An exact version that its publisher deleted (§5.3) |
| `MANIFEST_TOO_LARGE` | 413 | Manifest larger than the registry accepts (§5.1) |
| `RATE_LIMITED` | 429 | Rate limit (see §9) |
| `INTERNAL_ERROR` | 500 | Server-side fault |
| `LICENSE_INVALID`, `LICENSE_REVOKED`, `LICENSE_EXPIRED`, `LICENSE_SCOPE_MISMATCH` | 401 | A licence token failed verification (§11.6) |

`NODE_NOT_FOUND` and `VERSION_NOT_FOUND` are the answers of the requests that name one version: resolve (§4.5), the version manifest (§4.3), the manifest download (§4.4) and the delete of a yanked version (§5.3). Every other request answers a missing publisher, node or version with `NOT_FOUND`.

Some errors refine their code with a `code` in a `details` entry:

| `details[].code` | With | Meaning |
|---|---|---|
| A quality-gate code | `422 QUALITY_GATE_FAILED` | The gate that failed (§10.1). |
| `ALREADY_VERIFIED` | `403 FORBIDDEN` | A verification request for a publisher that is verified (§11.3). |
| `REQUEST_PENDING` | `409 CONFLICT` | A verification request while another is pending (§11.3). |
| `KIND_MISMATCH` | `409 CONFLICT` | A publish of a `kind` other than the name's kind (§5.7). |
| `VISIBILITY_MISMATCH` | `409 CONFLICT` | A publish whose `visibility` is not the node's (§5.1). |

Three responses do not use this shape. A failed licence verification adds `"valid": false` beside `code` (§11.6). The health check answers `503` with its own body (§17.3). The OCI proxy uses the error shape of the OCI Distribution Specification (§12).

## 8. Pagination

Cursor-based, for the node list (§4.1), members (§5.5), a user's tokens (§6), licence tokens (§11.6), the verification queue (§11.5) and the audit logs (§13.5). A response returns `next_cursor` (or `null`). To fetch the next page, pass `?cursor=<value>`. A cursor is opaque. A cursor the registry cannot read is ignored, and the list starts from its beginning.

```json
"next_cursor": "eyJhZnRlcl9pZCI6Im4xMjMifQ",
"pagination": {
  "next_cursor": "eyJhZnRlcl9pZCI6Im4xMjMifQ",
  "prev_cursor": null,
  "total_count": 142
}
```

- `next_cursor` appears at the top level of every cursor-paginated response.
- The node list, members, tokens and licence tokens also carry `pagination`, with the same `next_cursor`. `prev_cursor` is always `null`: lists are read forwards.
- `total_count` is on the node list only. It is the number of nodes that match the filters, whatever the page, and is best-effort.
- When another page exists, the response carries `Link: <url>; rel="next"` (RFC 8288), the request URL with the next cursor. The header is absent on the last page.
- `per_page` is 1 to 100; the audit logs take up to 200 (§13.5). The default is 20 on the node list and 50 elsewhere.

Search (§4.6) pages by `limit` and `offset`. The lists of versions (§4.9), tags (§4.8) and activity (§4.10) take a `limit` and return one page. The publisher list (§4.7) is not paginated.

## 9. Rate limits

A registry limits requests by class. The classes:

| Class | Counted per | Requests |
|---|---|---|
| Anonymous read | client IP address | Every endpoint of §4, and the validate and compare tools (§17.1, §17.2), whether or not the request carries credentials. |
| Token | personal access token | Every request a PAT authenticates on an endpoint that needs authentication. |
| Session | user | Every request a session authenticates on an endpoint that needs authentication. |
| Licence verification | client IP address | `POST /v1/license/verify` (§11.6). |

The health check (§17.3), the service description (§17.4) and pulls through the OCI proxy (§12.1) are not counted.

A registry sets its own figures (Appendix B gives one operator's). The limits depend only on the class of request. They are the same for every publisher tier (§11), sponsor and paying customer.

A successful response of a counted request carries:
```
X-RateLimit-Limit: 60
X-RateLimit-Remaining: 59
X-RateLimit-Reset: 1705100000
```

`X-RateLimit-Reset` is a Unix time in seconds. `429 RATE_LIMITED` carries the same headers and `Retry-After: <seconds>`.

## 10. Publish-time quality gates

A registry MAY apply quality gates to documents submitted via
`POST /v1/nodes/{publisher}/{name}/versions`. This section defines a
standard set, by code. A registry that applies a gate with one of these
codes MUST apply it as written here; it MAY apply a subset, or further gates
under codes of its own, and SHOULD publish which it applies (Appendix B
gives one operator's). The CLI's `airchain publish --dry-run` flag and the
standalone `airchain validate --quality` lint run the standard set locally,
so authors get feedback before a network round-trip. The validate tool
(§17.1) runs the registry's own set without publishing.

Quality gates are layered ON TOP of the manifest schema.
A manifest that validates clean against the schema MAY still fail one or
more quality gates; the schema describes structural validity, the gates
describe publication-readiness.

The tables below give each gate as it reads a node manifest. Which gates
apply to a sub-chain document and to an airchain, and what each reads
there, is in §5.7.

### 10.1 Errors (publish rejected with HTTP 422)

Errors block the publish. The CLI exits non-zero before contacting the
registry; the server, when reached directly, returns HTTP 422 with the
envelope shown in §10.3.

| Code | Rule | Rationale |
|---|---|---|
| `description_too_short` | `metadata.description` ≥ 80 characters | Search and detail pages need real prose to surface a node usefully; one-liner descriptions starve discovery. |
| `displayName_trivial` | `spec.ui.displayName` is set, is not the same string as `metadata.name`, and is distinct from `metadata.publisher` (case- and punctuation-insensitive) | People read this label; a slug is written for machines. |
| `license_not_set` | `metadata.license` is present and (object form) `metadata.license.kind` ∈ `{free, commercial, unspecified}` | Downstream consumers (runtime UIs, registries) need a deterministic licensing posture per node. The SPDX-string form counts as "set" but emits a `license_string_form` warning (§10.2). |
| `commercial_license_no_contact` | When `metadata.license.kind == "commercial"`, `metadata.license.contact` is non-empty | Commercial nodes require a route for licensing inquiries; an empty contact field is a publishing oversight. |
| `image_ref_mutable_tag` | When `metadata.image.ref` is set, it carries a tag and the tag portion (after `:`) matches `^\d+\.\d+\.\d+(-[A-Za-z0-9.-]+)?$` (semver shape; pre-release allowed) | Mutable tags (`:latest`, `:main`, `:edge`) make a published version's content non-immutable, breaking caches and reproducibility. Pin a concrete version. |
| `health_no_endpoints` | When `spec.health` is present it declares at least one entry in `probes`, `metrics` or `events`. The gate fails when all three are absent or empty. | An empty health block is worse than no block: it declares an observability surface and then fails to define it. (If `spec.health` is absent entirely, that's a `no_health_block` warning instead.) |

### 10.2 Warnings (publish accepted, surfaced in response body)

Warnings are advisory: the CLI prints them but exits zero (unless
`--strict`); the server accepts the publish and includes them in the
`warnings` array of the 201 response.

| Code | Rule |
|---|---|
| `no_examples` | `examples` block missing or empty. Recommended for new manifests so consumers see realistic configurations. |
| `no_homepage_url` | `metadata.homepage` missing. Recommended so consumers can find docs / source. |
| `no_tags` | `metadata.tags` missing or empty. Recommended so the node surfaces in registry search. |
| `no_long_description` | `spec.ui.longDescription` missing. Recommended for richer node detail pages. |
| `displayName_matches_name` | `spec.ui.displayName` is `metadata.name` written out, such as `Test Pattern` for `test-pattern`: the same apart from case, spaces and punctuation, or fewer than 3 Levenshtein edits away. Recommended to say more, such as `Test Pattern (SMPTE bars and tone)`. |
| `no_health_block` | `spec.health` absent entirely. Recommended so the orchestrator has a liveness/readiness contract. |
| `license_string_form` | `metadata.license` is the SPDX-string form (e.g. `"Apache-2.0"`), which names only the source licence. Use the object form `{kind: free \| commercial \| unspecified, ...}` to declare the posture. |
| `subchain_unpinned_ref` | Sub-chains only: an inner node or nested sub-chain ref whose specifier is wider than a patch range (`^` or `@latest`). The sub-chain would expand differently over time. |
| `airchain_unpinned_ref` | Airchains only: a node ref or a sub-chain ref that is not an exact version (`MAJOR.MINOR.PATCH`, with an optional pre-release and build metadata), in `spec.nodes[]`, in `spec.subchains[]` or in a local definition. A range (`^`, `~`), a wildcard and `@latest` get the warning, and so does a `localhost://<name>` ref, which has no version and resolves through no registry. A `local:<name>` ref names a definition in the same file and is not checked. A shared airchain is meant to reproduce: one warning for each such ref, with the ref's JSON pointer as `path`. |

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
    "request_id": "req_k3v5m2x7q4zt"
  }
}
```

**On accept-with-warnings (HTTP 201):** the standard publish-success body
(see §5.1) carries a top-level `warnings: [...]` array with the same
`{code, path, message}` shape, and `actual` / `required` when a gate
reports them:

```json
{
  "ref": "acme/widget@1.0.0",
  "kind": "Node",
  "publisher": "acme",
  "name": "widget",
  "version": "1.0.0",
  "manifest_url": "...",
  "manifest_digest": "sha256:...",
  "published_at": "2026-04-25T12:00:00.000Z",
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
⚠ no_examples — examples block is missing or empty — recommended for new manifests
DRY RUN — would POST to https://registry.example/api/v1/nodes/acme/widget/versions
  metadata.version: 1.0.0
  X-Airchain-Schema-Version: 0.1
  Content-Type: application/yaml
  body bytes: 2841
```

A quality error is printed as `✗ <code> — <message>` and stops the command before the `DRY RUN` lines.

Exit codes:

- `0`: clean (no errors; warnings allowed)
- `1`: at least one error; or any warning when `--strict` is passed

`airchain validate --quality <file>` is the standalone lint surface (no
registry interaction). It accepts the same `--strict` flag.

The `--no-quality` flag on `airchain publish` skips the local pre-flight
(the server still applies its gates on a real publish), for publishing to a
registry that applies a different set.

## 11. Publisher tiers + verification

Every publisher carries a `verified: boolean` (§4.7), a `tier` field
and a self-serve verification request queue.

**Verification.** A publisher is verified when the registry has checked
it against the published verification criteria (§11.7), which are open to
every publisher. A new publisher is not verified. `verified` becomes
`true` when the registry operator approves a verification request
(§11.5), and in no other way.

**Publishing a commercial node requires a verified publisher.** A registry
MUST refuse to publish a node manifest whose `metadata.license.kind` is
`commercial` from a publisher that is not verified (`403 FORBIDDEN`). The
rule is the same for every publisher, and any publisher can apply (§11.3).

**Tier.** The tier vocabulary is:

| Value | Meaning |
|---|---|
| `community` | Default for any publisher. No badge. |
| `verified` | Shows the "Verified" badge in API responses and on the registry's pages. Set when verification is approved. |
| `enterprise` | A badge for a contractual relationship with the registry operator. |

A tier is a badge and nothing else. Tier, sponsorship and payment never
change what a publisher may publish, rate limits (§9), quality gates
(§10), search ranking, sort order or placement in listings (§4.1, §4.6).
What a publisher may publish follows from verification alone.

Tier changes and verification decisions are actions of the registry
operator (§3.2). Publishers self-serve a verification
*request*; the operator approves or rejects it.

### 11.1 Publisher tier in API responses

Every publisher response carries `tier` alongside `verified`:

```json
{
  "name": "acme",
  "display_name": "Acme",
  "verified": true,
  "tier": "verified",
  "url": "https://registry.example/publishers/acme",
  ...
}
```

`tier` is also surfaced on node detail under `publisher.tier` (§4.2), on
every node list item as `publisher_tier` (§4.1) and on every search hit
as `publisher_tier` (§4.6), so consumers can render the badge without an
extra round-trip.

### 11.2 Change tier (registry operator only)

```
PATCH /v1/publishers/{publisher}
Authorization: Bearer <pat>

{
  "tier": "verified"
}
```

The request is the publisher update of §5.6 with the `tier` field, and it
has the requirements of §5.6. In addition the caller MUST be a registry
operator (§3.2); anyone else receives
`403 FORBIDDEN`. A successful change writes a `publisher_audit_log` row with `event: tier_change`,
plus before/after states (see §13). A tier change does not change `verified`.

### 11.3 Verification request — submit (publisher-side)

A publisher that is not verified submits a request (a registry's
pages typically offer this on the publisher manage page,
`/publishers/<publisher>/manage`):

```
POST /v1/publishers/{publisher}/verification-request
Authorization: Bearer <pat>

{
  "justification": "We're a working broadcast engineering team — see linked work. ...",
  "supporting_links": ["https://github.com/our-org", "https://our-org.com/clients"],
  "contact_email": "ops@our-org.com"
}
```

| Field | Required | Notes |
|---|---|---|
| `justification` | yes | 100 to 5000 characters. |
| `supporting_links` | no | Up to 10 `http` or `https` URLs, each up to 500 characters. |
| `contact_email` | yes | An email address. |

Returns `201 Created` with the request:

```json
{
  "id": "3c1f0f0e-6a0b-4a7e-8a40-1f2e3d4c5b6a",
  "publisher_id": "7d5a1b2c-3e4f-4a5b-8c6d-7e8f9a0b1c2d",
  "requested_by_user_id": "0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d",
  "status": "pending",
  "justification": "...",
  "supporting_links": ["https://github.com/our-org"],
  "contact_email": "ops@our-org.com",
  "reviewer_user_id": null,
  "review_decision_reason": null,
  "created_at": "2026-04-25T12:00:00.000Z",
  "reviewed_at": null
}
```

`status` is `pending`, `approved`, `rejected` or `withdrawn`. Constraints:

- The caller MUST be a member of `<publisher>` with the `admin` or
  `owner` role, through a session or a PAT with `org:admin` scope.
- The publisher MUST NOT be verified already. A request for a verified
  publisher is `403 FORBIDDEN` with the detail code `ALREADY_VERIFIED`.
- At most ONE `pending` request per publisher at a time. A second
  POST while a pending request exists returns `409 CONFLICT` with the
  detail code `REQUEST_PENDING`.

The same people read the publisher's most recent request, whatever its
status:

```
GET /v1/publishers/{publisher}/verification-request
```

It returns the request in the shape above, or `404 NOT_FOUND` when the
publisher has never submitted one.

### 11.4 Verification request — withdraw

```
POST /v1/publishers/{publisher}/verification-request/withdraw
Authorization: Bearer <pat>
```

Marks the open `pending` request as `withdrawn`, and returns `200` with
`{ id, publisher_id, status, reviewed_at }`. `404 NOT_FOUND` when no
request is pending. The publisher can
submit a fresh request after a withdrawal.

### 11.5 Verification request — admin queue

The registry operator (§3.2) reads the queue:

```
GET /v1/admin/verification-requests?{status,cursor,per_page}
```

Status filter values: `pending` / `approved` / `rejected` /
`withdrawn` / `all`. Default is `pending`. Requests are listed newest
first; pagination is cursor-based (§8).

```json
{
  "counts": { "pending": 1, "approved": 4, "rejected": 2, "withdrawn": 0, "total": 7 },
  "items": [
    {
      "id": "3c1f0f0e-6a0b-4a7e-8a40-1f2e3d4c5b6a",
      "status": "pending",
      "justification_preview": "We're a working broadcast engineering team ...",
      "contact_email": "ops@our-org.com",
      "created_at": "2026-04-25T12:00:00.000Z",
      "reviewed_at": null,
      "review_decision_reason": null,
      "publisher": {
        "id": "7d5a1b2c-3e4f-4a5b-8c6d-7e8f9a0b1c2d",
        "name": "our-org",
        "display_name": "Our Org",
        "tier": "community",
        "visibility": "public"
      },
      "requester": {
        "id": "0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d",
        "github_login": "octocat",
        "email": "octocat@example.com"
      }
    }
  ],
  "next_cursor": null
}
```

`counts` covers every request, whatever the `status` filter.
`justification_preview` is the first 200 characters of the justification.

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

`reason` is required, 20 to 2000 characters.

Approval sets `verified: true` and the publisher's `tier` to `verified` (unless it is already `enterprise`), and writes both a
`verification_requests` status update and `publisher_audit_log`
rows (`verification_approved`, and `tier_change` when the tier changed). It returns `200` with `{ id, publisher_id, status, reviewer_user_id, reviewed_at, tier_after }`. Rejection leaves the publisher unchanged and stores the
reason on the request row. It returns `200` with `{ id, publisher_id, status, reviewer_user_id, review_decision_reason, reviewed_at }`.

A request that is not `pending` cannot be approved or rejected (`409 CONFLICT`). An unknown `id` is `404 NOT_FOUND`.

The three requests of this section, and the audit log requests of §13.5, answer `404 NOT_FOUND` to a caller who is not a registry operator, signed in or not.

### 11.6 Licence tokens

Licence tokens are publisher-minted credentials a customer presents to
the OCI proxy (§12) or to the verification endpoint to authorize
pulling a `commercial` or `unspecified` node. They are the acquisition
gate only; a run-time lease is a different thing
([`licensing-profile.md`](./licensing-profile.md)). Format:

```
airchain_lic_<base32(32 random bytes)>
```

The base32 is lower case and unpadded. Plaintext is shown ONCE on mint; the registry stores SHA-256 of the
full plaintext plus a short prefix, the first 24 characters, for UI display.

Three scope kinds:

| `scope_kind` | Unlocks |
|---|---|
| `node` | One specific `<publisher>/<name>` node. |
| `publisher` | Every node under one publisher. |
| `catalog` | Every node on the registry. Minted only by the registry operator (§3.2), for runtime bootstrap cases. |

A licence token sent as `Authorization: Bearer` on a read request also opens a private publisher that minted it, and that publisher's private nodes it covers (§2.1).

#### Mint a licence token

```
POST /v1/publishers/{publisher}/licenses
Authorization: Bearer <pat>
Content-Type: application/json

{
  "scope_kind": "node",
  "node_ref": "acme/transcription",
  "issued_to_email": "buyer@example.com",
  "issued_to_name": "Acme Broadcasting",
  "expires_at": "2027-01-01T00:00:00Z"
}
```

| Field | Required | Notes |
|---|---|---|
| `scope_kind` | yes | `node`, `publisher` or `catalog`. |
| `node_ref` | when `scope_kind` is `node` | `<publisher>/<name>`, a node of this publisher. Not allowed with another scope kind. |
| `issued_to_email` | yes | The customer's email address. |
| `issued_to_name` | no | |
| `expires_at` | no | An ISO 8601 time in the future. Without it the token does not expire. |

Returns `201 Created` with the plaintext token (shown ONCE):

```json
{
  "id": "5e2d9a40-0c1b-4f7e-9d3a-2b1c0d9e8f7a",
  "prefix": "airchain_lic_abcdefghijk",
  "scope_kind": "node",
  "node_ref": "acme/transcription",
  "issued_to_email": "buyer@example.com",
  "issued_to_name": "Acme Broadcasting",
  "issued_to_user_id": null,
  "issued_by_user_id": "0b0f7c1e-3d0a-4c58-9b1e-2f5d6a7b8c9d",
  "expires_at": "2027-01-01T00:00:00.000Z",
  "revoked_at": null,
  "revoked_by_user_id": null,
  "revocation_reason": null,
  "status": "active",
  "created_at": "2026-04-28T12:00:00.000Z",
  "token": "airchain_lic_NNNNN...",
  "publisher": "acme"
}
```

`status` is `active`, `revoked` or `expired`. `issued_to_user_id` is set when a user of the registry has the email address the token was issued to.

Auth: a member with the `admin` or `owner` role on the publisher (§5.5), through a
session or a PAT with `org:admin` scope (§3.2). A `catalog` token also needs a registry operator (`403 FORBIDDEN` otherwise). Writes a
`license_audit_log` row (`event: mint`, `outcome: ok`).

**Failure modes:** `400 MALFORMED_REQUEST`, `401 UNAUTHORIZED`, `403 FORBIDDEN`, `404 NOT_FOUND` (unknown publisher, or `node_ref` names no node of it).

#### List licence tokens (publisher admin)

```
GET /v1/publishers/{publisher}/licenses?{status,cursor,per_page}
```

Auth as for mint.

Status filter: `active` (default), `revoked`, `expired`, `all`. Tokens are listed newest first, cursor-paginated (§8).
Plaintext is never returned, only metadata + the short prefix: an item has the fields of the mint response without `token` and `publisher`.

An `active` token that expires soon also carries `expires_warning` (see "Verify a licence token").

#### Revoke a licence token

```
DELETE /v1/publishers/{publisher}/licenses/{id}
Authorization: Bearer <pat>
Content-Type: application/json

{
  "reason": "Subscription cancelled"
}
```

Auth as for mint. The body is optional. Marks the token as revoked and returns `204 No Content`; revoking a revoked token answers the same. Subsequent `verify` / `use` against the
token return `LICENSE_REVOKED`. Writes a `license_audit_log` row
(`event: revoke`, `outcome: ok`). `404 NOT_FOUND` when the publisher has no token with this `id`.

#### Verify a licence token

```
POST /v1/license/verify
Content-Type: application/json

{
  "token": "airchain_lic_NNNNN...",
  "node_ref": "acme/transcription"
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

The token comes from the `Authorization` header or from `token` in the body; the header wins when both are present. `node_ref` is optional and asks whether the token covers that node. A request with no token is `400 MALFORMED_REQUEST`.

Anonymous-friendly: holding the token IS the credential; the response
reveals only what the caller already knows. Success:

```json
{
  "valid": true,
  "scope_kind": "node",
  "publisher": "acme",
  "node_ref": "acme/transcription",
  "expires_at": "2027-01-01T00:00:00.000Z",
  "license": {
    "kind": "commercial",
    "summary": "Per-channel licence for live transcription.",
    "terms_url": "https://acme.example/terms",
    "contact": "sales@acme.example"
  }
}
```

`publisher` is the publisher that minted the token. `node_ref` is the node asked about, or `null`. With a `node_ref`, `license` is the `metadata.license` of the node's latest version that is not yanked: its `kind`, `summary`, `terms_url` and `contact`. Without one, `kind` is `commercial`, `summary` names the publisher, `terms_url` is the publisher's homepage and `contact` is the address the token was issued to.

A token that expires within the registry's warning period (Appendix B gives one operator's) also carries:

```json
"expires_warning": {
  "code": "EXPIRES_SOON",
  "message": "Token expires in 9 days — re-issue before the deadline",
  "days_remaining": 9
}
```

Failure modes (HTTP 401 with the standard error envelope from §7, and `"valid": false` beside `code`):

| Code | Meaning |
|---|---|
| `LICENSE_INVALID` | No token hashes to it. |
| `LICENSE_REVOKED` | Token row exists but has `revoked_at` set. |
| `LICENSE_EXPIRED` | Token row exists, `expires_at` < now. |
| `LICENSE_SCOPE_MISMATCH` | Token doesn't authorize the requested `node_ref`, or `node_ref` names no node. |

Writes a `license_audit_log` row (`event: verify`, outcome from the
table above).

#### List my licence tokens (customer-side)

```
GET /v1/me/licenses?{status,cursor,per_page}
```

Takes a session (§3.2). The tokens issued to the user: those whose `issued_to_user_id` is the user, and those whose `issued_to_email` is the user's email address. Status filter as for the publisher's list; the default is `all`. Returns metadata only (no plaintext) so a
customer's UI can show "you have access to X publishers": `id`, `prefix`, `publisher`, `scope_kind`, `node_ref`, `issued_to_email`, `issued_to_name`, `expires_at`, `revoked_at`, `revocation_reason`, `status`, `created_at`, and `expires_warning` when it applies.

### 11.7 Verification criteria

A publisher is verified when it meets every criterion below. The criteria are objective checks, the same for every publisher. Payment and sponsorship play no part, and nothing outside this list is considered.

1. **Control of the namespace is proven.** The requester controls the identity-provider organisation backing the publisher (§5.4), or a domain named on the publisher record, proven by a DNS TXT record or a file served over HTTPS from that domain.
2. **A working licensing contact.** The publisher record carries a contact address that answers. Required for publishers of `commercial` nodes; for others, any working contact.
3. **The registry terms are accepted** by a publisher admin.
4. **No unresolved takedowns.** No takedown or abuse report against the publisher's nodes is open and unanswered.

The operator decides requests (§11.3) in the order received. A refusal states which criterion is not met, and the reason is given to the applicant on the request row (§11.5). A refused publisher can apply again once it meets the criteria. A registry operator MAY add criteria only by publishing them here, or in its own published equivalent, before applying them.

## 12. OCI Distribution Spec v2 proxy

A registry MAY expose an OCI Distribution Spec v2 read+push surface
at `/v2/...` so container engines and tools (Docker, BuildKit, `oras`,
Kubernetes image-pull secrets) can pull licensed container images directly from
the registry, without a separate OCI registry in front. The
proxy verifies the licence token at the door and streams the bytes from
its blob store.

A repository is `<publisher>/<node>`, exactly two segments. Every `/v2` response carries `Docker-Distribution-API-Version: registry/2.0` and `X-Request-ID`. An error has the shape of the OCI Distribution Specification, not the envelope of §7:

```json
{ "errors": [ { "code": "UNAUTHORIZED", "message": "Authentication required", "detail": null } ] }
```

### 12.1 Pull

```
GET  /v2/                                              API ping
HEAD /v2/<publisher>/<node>/manifests/<reference>      manifest existence
GET  /v2/<publisher>/<node>/manifests/<reference>      fetch manifest
HEAD /v2/<publisher>/<node>/blobs/<digest>             blob existence
GET  /v2/<publisher>/<node>/blobs/<digest>             fetch blob (streamed)
```

`<reference>` is either a tag (e.g. `0.1.4`) or a digest
(`sha256:<hex>`). `<digest>` for blobs is always the `sha256:<hex>`
content-address.

Free-licensed public nodes (`metadata.license.kind: free`) allow anonymous
pulls; commercial / unspecified nodes require a valid in-scope licence
token at the `Authorization` header. The posture is read from the node's latest version. A node whose latest manifest declares no posture is treated as `unspecified`.

A member of the publisher reads that publisher's images with a personal access token, whatever the image's licence. The token may have any scope, and it travels in either form of §12.3. A pull without valid credentials is answered `401` with the challenge of §12.2 for every name but a free public node, whether the name is private, unknown or not published, so a client offers its credentials and learns nothing about the name. With valid credentials that do not let the caller see the node (§2.1), the answer is `404 NAME_UNKNOWN`, exactly as for an unknown name. A licence token that opens a private node opens its image, whatever the image's licence.

| Answer | When |
|---|---|
| `401 UNAUTHORIZED`, with the challenge of §12.2 | The token is missing, malformed, unknown, revoked or expired, and the name is not a free public node. The answer is the same for a private, an unknown and an unpublished name. |
| `403 DENIED` | The token is valid and does not cover the node, which is public. |
| `404 NAME_UNKNOWN` | The credentials are valid, and no media function is published under the name. This holds for a name whose image was pushed before its first publish (§12.3), and for a sub-chain or an airchain. A private publisher's image, and a private node's, answers the same to a caller who cannot see the node. |
| `404 MANIFEST_UNKNOWN`, `404 BLOB_UNKNOWN` | The node is known; the image manifest or blob is not stored. |
| `400 NAME_INVALID` | The path is not a repository of two segments, or a reference or digest is malformed. |
| `405 UNSUPPORTED` | An operation of the OCI specification that the proxy does not serve, such as a tag list. |
| `503 DENIED` | The proxy is switched off or has no blob store. |

The ping answers `200` to a request that carries a valid licence token or a valid personal access token, and `401` with the challenge to any other, so a container engine offers its credentials. A `docker login` with a personal access token as the password succeeds on it, and the engine then pushes with that token (§12.3).

### 12.2 Licence token as Docker credential

The CLI's `airchain license accept <token>` writes the licence
token plaintext into `~/.docker/config.json` as a Basic-auth
credential. Docker daemons / BuildKit / oras then send it as
`Authorization: Basic <base64(license:<plaintext>)>` on every `/v2/`
request, with no separate token exchange.

The proxy accepts both:

- `Authorization: Basic <base64(username:password)>`: username
  ignored (the CLI writes `"license"`); password is the licence token
  plaintext.
- `Authorization: Bearer <plaintext>`: works with `oras --header`
  style clients and custom Docker credential helpers.

On 401 the proxy emits a `WWW-Authenticate: Basic realm="<registry-host>"`
challenge. A Bearer challenge would send Docker into a token-exchange
flow this API does not define.

A runtime that pulls the image of a `commercial` or `unspecified` node
through the proxy presents the licence token the same way. It keeps the
token in its own configuration (on Kubernetes, an image-pull secret); an
airchain file never carries it (airchain-spec.md Part 5 rule 10).

### 12.3 Push

Standard OCI push protocol:

```
POST   /v2/<pub>/<name>/blobs/uploads/                 start
POST   /v2/<pub>/<name>/blobs/uploads/?mount=<digest>  cross-repo mount
POST   /v2/<pub>/<name>/blobs/uploads/?digest=<digest> whole blob in one request
GET    /v2/<pub>/<name>/blobs/uploads/<uuid>           progress
PATCH  /v2/<pub>/<name>/blobs/uploads/<uuid>           append chunk
PUT    /v2/<pub>/<name>/blobs/uploads/<uuid>?digest=…  finalize blob
DELETE /v2/<pub>/<name>/blobs/uploads/<uuid>           cancel
PUT    /v2/<pub>/<name>/manifests/<reference>          write manifest
DELETE /v2/<pub>/<name>/manifests/<reference>          delete manifest
DELETE /v2/<pub>/<name>/blobs/<digest>                 delete blob
```

Every request in this list needs a personal access token with the
`publish:write` scope (§3.2), or a session, from a user whose role on
`<pub>` may publish (§5.5). A personal access token travels in the
`Authorization` header in either form:

- `Authorization: Basic <base64(username:password)>`: the password is
  the token, and the username is ignored. This is what an OCI client
  sends after the Basic challenge of §12.2, for example after
  `docker login <registry-host>` with the token as the password.
- `Authorization: Bearer <token>`.

A licence token is a read-only credential. A push that presents one,
in either form, answers `401`.

An image MAY be pushed before its media function is published, so that
the image is in place when the manifest that names it is published. A
user who may publish under `<pub>` may push to `<pub>/<name>` when no
document is published under `<name>`, or when `<name>` is a media
function. A sub-chain or an airchain takes no image: a push to its name
answers `403 DENIED`.

A pull of `<pub>/<name>` with valid credentials answers `404 NAME_UNKNOWN`
while no media function is published under `<name>`, even when an image
was pushed there; without them it answers `401` (§12.1). Once the
media function is published, the image is served under the rules of §12.1. The probe of §5.1 step 11 finds an
image this registry holds for that name and reference, on the first
publish of the name too.

Finalize hashes the assembled blob, verifies the digest, and stores it
under its content address. A registry MUST NOT expose a blob under a
digest it has not verified.

### 12.4 Storage layout (informative)

One layout that fits this surface:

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

Any object store with get, head and put operations serves.

## 13. Audit logs

A registry keeps three append-only audit logs beside its operational data.
They are described here as tables; the storage is the registry's. Every row is best-effort (a failed insert logs to stderr but does NOT
fail the calling request: auditing is a side channel, never a gate
on the operational path).

### 13.1 `publisher_audit_log`

Records publisher-level state changes. Event vocabulary:

| Event | When written |
|---|---|
| `visibility_change` | Publisher `visibility` flipped between `public` and `private`. |
| `node_visibility_change` | A node's `visibility` flipped between `public` and `private` (§5.2). The states carry `node_ref` and `visibility`. |
| `tier_change` | Publisher `tier` flipped (`community` → `verified`, etc.). |
| `verification_requested` | Publisher submitted a verification request. |
| `verification_withdrawn` | Publisher withdrew an open request. |
| `verification_approved` | The operator approved a request. |
| `verification_rejected` | The operator rejected a request. |

Each row stores `before_state` and `after_state` JSON objects scoped to
the field that changed, plus the `actor_user_id` and `request_id`.

### 13.2 `license_audit_log`

Records the licence-token lifecycle. Event × outcome combinations:

| Event | Possible outcomes |
|---|---|
| `mint` | `ok` |
| `verify` | `ok`, `denied_revoked`, `denied_expired`, `denied_scope_mismatch`, `denied_invalid` |
| `revoke` | `ok` |
| `use` | `ok`, `denied_invalid` |

`use` rows are written by the OCI proxy on every `/v2/` pull of a manifest or a blob, and by a read of a node, a version or a publisher that a licence token opened (§2.1). A pull of a free node is a `use` row with no token. `verify` rows are written by `POST
/v1/license/verify` (programmatic verification). A row for a denied request
MAY carry no token (`token_id: NULL`).

### 13.3 `publish_audit_log`

Records these outcomes of `POST /v1/nodes/{publisher}/{name}/versions`, and
every delete of a version (§5.3):

| Event | Meaning |
|---|---|
| `publish_accepted` | Publish landed clean (no quality warnings). |
| `publish_with_warnings` | Publish landed; `findingCodes` lists the warning codes (§10.2). |
| `publish_quality_gate_failed` | Publish rejected at §10.1 gates; `findingCodes` lists the failing error codes. |
| `publish_schema_invalid` | Publish rejected at JSON-Schema validation, or because the manifest has no canonical form (§16). The schema error path is in the response body, not duplicated here. |
| `publish_version_conflict` | Publish rejected: version already exists, was deleted, or is ≤ the highest published. |
| `version_deleted` | A yanked version was deleted (§5.3). |

Rows store the `actor_user_id`, the `node_ref`, the `request_id` and,
once the manifest has been read, the requested `version_text`.

### 13.4 Retention

Rows are appended and never updated or deleted. Retention is the
registry's policy, and a registry SHOULD publish it (Appendix B gives one
operator's).

### 13.5 Reading the logs

The registry operator (§3.2) reads the logs, newest first:

```
GET /v1/admin/audit/publisher?{publisher,event,since,until,cursor,per_page}
GET /v1/admin/audit/license?{token_id,publisher,event,outcome,since,until,cursor,per_page}
GET /v1/admin/audit/publish?{publisher,node,event,since,until,cursor,per_page}
```

| Param | Notes |
|---|---|
| `publisher` | A publisher slug. |
| `event` | One event of the log's vocabulary. |
| `outcome` | Licence log only: one outcome of §13.2. |
| `token_id` | Licence log only: one licence token's rows. |
| `node` | Publish log only: `<publisher>/<name>`, or a node name alone, which matches that name under any publisher. |
| `since`, `until` | ISO 8601 times, both inclusive. A value that is not a time is `400 MALFORMED_REQUEST`. |
| `cursor`, `per_page` | §8. `per_page` defaults to 50; a value over 200 is read as 200. |

Each response is `{ "items": [...], "next_cursor": ... }`. An item carries `id`, `event`, `request_id` and `created_at`, and:

| Log | Further fields |
|---|---|
| Publisher | `before_state`, `after_state`, `publisher` (`id`, `name`, `display_name`), `actor` (`id`, `github_login`) or `null`. |
| Licence | `outcome`, `node_ref`, `verifier_principal`, `token` (`id`, `prefix`, `scope_kind`, `publisher`) or `null`. The token's hash is never returned. |
| Publish | `node_ref`, `version_text`, `finding_codes`, `actor_token_prefix`, `publisher`, `node` (`id`, `name`, `display_name`) or `null`, `actor` or `null`. |

A caller who is not a registry operator gets `404 NOT_FOUND` (§11.5).

## 14. Caching + CDN

| Response | `Cache-Control` | Conditional GET |
|---|---|---|
| Version manifest, manifest download (§4.3, §4.4) | `public, max-age=86400, immutable` | `ETag` is the manifest digest. The download answers `304`. |
| Node list (§4.1) | `public, max-age=30, stale-while-revalidate=120` | |
| Node detail (§4.2) | `public, max-age=60, stale-while-revalidate=300` | |
| Resolve (§4.5) | `public, max-age=15` | |
| Search (§4.6) | `public, max-age=30, stale-while-revalidate=60` | |
| Publisher list (§4.7) | `public, max-age=60, stale-while-revalidate=300` | `ETag`, `304` |
| Publisher detail (§4.7) | `public, max-age=30, stale-while-revalidate=120` | |
| Tags (§4.8) | `public, max-age=300, stale-while-revalidate=600` | `ETag`, `304` |
| Versions of a node (§4.9) | `public, max-age=60, stale-while-revalidate=300` | `ETag`, `304` |
| Activity (§4.10) | `public, max-age=60, stale-while-revalidate=300`; with `since`, `private, max-age=30` | `ETag`, `304` on the registry feed |
| Statistics (§4.11) | `public, max-age=60, stale-while-revalidate=300` | `ETag`, `304` |
| Comparison of two versions (§17.2) | `public, max-age=3600, stale-while-revalidate=86400` | `ETag`, `304` |
| Service description (§17.4) | `public, max-age=3600, stale-while-revalidate=86400` | |
| Validate, comparison of two manifests, health (§17) | `no-store` | |
| Every response to an authenticated request of §3.2, §5, §6, §11 and §13.5, and licence verification | `private, no-store` | |

- **Responses that credentials opened.** The lifetimes in the table are for a response that an anonymous caller would also receive. A response that an anonymous caller would not have received MUST be `Cache-Control: private, no-store`, so that a shared cache never gives it to another caller. This holds for a read that the caller's credentials opened (§2.1), a `304` or an error included, and for a list, a search or a count that they widened. A registry MAY send `private, no-store` on every list, search and count to a caller whose credentials can widen one.
- **Manifest content is immutable per version.** A delete (§5.3) does not reach a copy a cache already holds; the one-day lifetime bounds how long a shared cache keeps serving it.
- A conditional GET sends `If-None-Match` with an `ETag` from an earlier response.

## 15. Container image hosting

Manifests reference images via a URL (`spec.provisioning.image`, e.g. `ghcr.io/...`). The image can live in any OCI registry. A registry MAY also host images itself through the `/v2/...` proxy (§12), and a publisher MAY use it as the OCI registry behind that URL for distribution gated by licence tokens.

When a manifest declares `spec.provisioning.image`, the publish-time probe (§5.1 step 11) does a HEAD request to verify reachability. It is advisory, not blocking.

## 16. Manifest digest

A manifest digest identifies the content of a published document, whatever its serialization. It is computed from the document's **canonical form**: the document as JSON, canonicalized with the JSON Canonicalization Scheme (JCS, RFC 8785). In this section "manifest" means any published document: a node manifest, a sub-chain document or an airchain (§5.7).

1. Parse the manifest. A YAML manifest is a single document, parsed under the YAML 1.2 core schema; it MUST use only the core tags and string keys. Anchors and aliases are expanded. The core schema has no merge key, so `<<` is an ordinary key; `on`, `yes`, dates and the like are strings.
2. The result MUST be I-JSON (RFC 7493): every number representable as an IEEE 754 double, no duplicate keys. An integer MUST be within ±(2^53 − 1); any other number is rounded to the nearest double and MUST be finite (so `.inf` and `.nan` are not allowed). A manifest that is not I-JSON has no canonical form, and a registry MUST refuse to publish it (`422 MANIFEST_INVALID`, §5.1).
3. Serialize with JCS. The UTF-8 bytes are the canonical form.
4. The manifest digest is `sha256:` followed by the lowercase hex SHA-256 of the canonical form.

The canonical form is the same whichever of `manifest.yaml` and `manifest.json` (§4.4) a client fetched. The digest is not a hash of the YAML bytes: two serializations of one document have one digest.

A registry computes the digest at publish time and returns it as `manifest_digest` in the publish response (§5.1), the resolve response (§4.5), node detail (§4.2) and the list of versions (§4.9), and as the `ETag` of the manifest itself (§4.3, §4.4). A client that fetched a manifest can compute the digest and compare it with the `manifest_digest` it was given.

Test vectors, including manifests that MUST be rejected, are in [`examples/manifest-digest/`](./examples/manifest-digest/expected.json).

References: RFC 7493 (I-JSON), RFC 8785 (JCS), YAML 1.2.2 (core schema).

## 17. Tools and service endpoints

### 17.1 Validate a manifest

```
POST /v1/validate
Content-Type: application/json

{
  "manifest": "apiVersion: airchain.io/v1\nkind: Node\n...",
  "format": "yaml"
}
```

Checks a node manifest against the schema and the registry's quality gates (§10) without publishing it. Anonymous. `manifest` is the manifest text, up to 262144 characters. `format` is `yaml` or `json`; without it the registry reads text that starts with `{` or `[` as JSON and anything else as YAML.

A request the registry can read answers `200`, whatever the manifest's faults:

```json
{
  "format": "yaml",
  "parseError": null,
  "schemaVersion": "0.1",
  "schema": {
    "valid": true,
    "errors": []
  },
  "quality": {
    "findings": [
      {
        "code": "no_examples",
        "severity": "warning",
        "path": "/examples",
        "message": "examples block is missing or empty — recommended for new manifests"
      }
    ],
    "errorCount": 0,
    "warningCount": 1,
    "hasErrors": false,
    "hasWarnings": true
  },
  "summary": { ... },
  "ok": true
}
```

| Field | Notes |
|---|---|
| `parseError` | `null`, or `{ "message": ... }` when the text does not parse. The checks are then not run. |
| `schema.errors` | `{ path, message }` entries, as in the `details` of `MANIFEST_INVALID` (§7). |
| `quality.findings` | Every finding of §10.1 and §10.2 with its `severity`, `error` or `warning`. |
| `summary` | What the registry reads from a manifest that passes the schema, or `null`: `publisher`, `nodeName`, `version`, `displayName`, `description`, `longDescription`, `role`, `licenseTier`, `licenseModel`, `tags`, `licenseKind`, `licenseSummary`, `licenseTermsUrl`, `licenseContact`, `imageRef`. |
| `ok` | `true` when the text parses, passes the schema and has no quality error. |

A body that is not JSON, a `manifest` that is not a string or is too long, and an unknown `format` are `400 MALFORMED_REQUEST`.

### 17.2 Compare manifests

Two versions of one node:

```
GET /v1/nodes/{publisher}/{name}/diff?left={version}&right={version}
```

Two manifests the caller supplies:

```
POST /v1/diff
Content-Type: application/json

{ "left": "<yaml or json>", "right": "<yaml or json>" }
```

Both answer an anonymous caller. Each manifest is written as JSON with sorted keys and two-space indentation, and the two texts are compared line by line. This rendering is for reading; it is not the canonical form of §16.

```json
{
  "ref": "acme/compositor",
  "left": "0.1.0",
  "right": "0.1.1",
  "identical": false,
  "stats": { "added": 1, "removed": 1, "context": 41 },
  "lines": [
    { "kind": "context", "text": "  \"metadata\": {" },
    { "kind": "remove", "text": "    \"version\": \"0.1.0\"" },
    { "kind": "add", "text": "    \"version\": \"0.1.1\"" }
  ]
}
```

A line's `kind` is `context`, `add` or `remove`. The response to `POST /v1/diff` has `identical`, `stats` and `lines` only.

For two versions, `left` and `right` are both required (`400 MALFORMED_REQUEST`). A member of the publisher, and the holder of a licence token that opens it (§2.1), can compare the versions of a private node and of a private publisher's nodes. An unknown node or version, and a node the caller cannot see, answer `404 NOT_FOUND`. For a node the caller cannot see, the answer is that of an unknown node, whether or not the versions exist.

For two supplied manifests, each side is a string of up to 262144 characters (`400 MALFORMED_REQUEST` otherwise). A side that does not parse answers `200` with `"parseError": { "side": "left" | "right", "message": ... }`, `identical: false` and no lines.

### 17.3 Health

```
GET /v1/health
```

```json
{
  "status": "ok",
  "database": "ok",
  "version": "0.1.0",
  "time": "2026-04-25T12:00:00.000Z"
}
```

`200` when the registry can reach its data store. Otherwise `503` with `status: "down"` and the reason in `database`. `version` is the version of the registry software. `time` is the server's clock. The response is never cached and the request is not rate-limited.

### 17.4 Service description

```
GET /.well-known/airchain.json
```

Served from the registry origin, so a client can confirm that a host is an airchain registry and read what it supports.

```json
{
  "$schema": "https://airchain.live/schemas/well-known-v1.json",
  "name": "registry.example",
  "url": "https://registry.example",
  "apiVersion": "v1",
  "manifestVersions": ["0.1"],
  "spec": {
    "manifest": "https://github.com/AirChainLive/airchain/blob/main/docs/spec/node-manifest.md",
    "api": "https://github.com/AirChainLive/airchain/blob/main/docs/spec/registry-api.md",
    "overview": "https://registry.example/spec"
  },
  "cli": {
    "repo": "https://github.com/AirChainLive/airchain",
    "docs": "https://registry.example/docs/cli",
    "install": "go install github.com/AirChainLive/airchain/cli/cmd/airchain@latest"
  },
  "contact": {
    "issues": "https://github.com/AirChainLive/airchain/issues"
  },
  "features": {
    "publish": true,
    "licenses": true,
    "privatePublishers": true,
    "activityFeed": true,
    "badges": true,
    "diff": true,
    "validate": true
  }
}
```

| Field | Notes |
|---|---|
| `apiVersion` | The API path segment (§1). |
| `manifestVersions` | The manifest format versions the registry accepts on publish (§1.1). |
| `spec`, `cli`, `contact` | Where to read the specification, get the CLI and report a problem. |
| `features` | What the registry offers: publishing (§5), licence tokens (§11.6), private publishers (§2.1), activity feeds (§4.10), badge images on its website, the comparison tools (§17.2) and the validate tool (§17.1). |

The response carries `Access-Control-Allow-Origin: *`.

## 18. Limits of this draft

1. **One registry at a time.** This API is the surface of one registry. Which registries a client or a runtime uses, and in what order, is its own configuration. This draft defines no resolution across several registries and no copying of nodes from one registry to another.
2. **Manifests are not signed.** A manifest digest (§16) identifies content. It does not say who published it.
3. **No complete feed of changes.** The activity feeds (§4.10) hold recent publishes, yanks and new publishers. They do not record deletes or deprecations, and they are not an ordered log a client can replay.
4. **A yank and a verification stand.** No request reverses a yank or withdraws a publisher's verification.
5. **A publisher does not read its own audit rows.** The audit logs (§13) are read by the registry operator.
6. **No notifications.** A registry does not call a client when something changes. A client polls (§4.9, §4.10).
7. **Per-tenant private organisations** are not defined. Private publishers (§2.1) are the form of restricted visibility this draft defines.

## 19. Implementation guidance

### Registry website + API server

Stack-agnostic. Recommendations from this spec:
- **Storage:** a relational database for metadata and the ref index. Manifests are small (§5.1 caps them at 256 KiB) and can live beside it or in an object store.
- **Schema validation:** a JSON Schema validator loading the three schemas from this repo: `node-manifest.schema.json`, `subchain.schema.json` and `airchain-spec.schema.json`. The sub-chain schema refers to the node manifest schema, and the airchain schema to both, so the three load together.
- **Auth:** a library for sign-in and sessions; token storage hashed; never log raw token values.
- **CDN front:** a CDN in front of the API, with the cache headers of §14.

### CLI (this repo's `cli/`)

The CLI ships `validate` + `inspect` and layers:
- `airchain login` → asks for a PAT the user created on the registry, checks it with `/v1/me`, and stores it in `~/.config/airchain/credentials.toml`, keyed by registry host.
- `airchain search <query>` → calls `/v1/search`.
- `airchain pull <ref> [-o <file>]` → resolves via `/v1/resolve`, downloads `manifest.yaml`, and checks it against `manifest_digest` (§16). The ref names a node, a sub-chain or an airchain.
- `airchain publish <file>` → POSTs a node manifest, a sub-chain document or an airchain file to `/v1/nodes/{publisher}/{name}/versions`.
- `airchain license accept <token>` → verifies a licence token with `/v1/license/verify` and stores it (§12.2).

### Runtimes reading from the registry

Four integration points:
1. **At materialization time**: when a `.airchain` file references `acme/compositor@^0.1.0`, the runtime resolves via `/v1/resolve`, fetches the manifest, and materializes its own node objects.
2. **At UI render time**: when a manifest-driven form renders, fetch via `/v1/nodes/{ref}`. Cache aggressively (manifest content is immutable per version).
3. **At publish time**: a runtime need not publish manifests; publishers publish via the CLI or the website.
4. **At import time**: when an operator picks a published airchain, the runtime resolves its ref via `/v1/resolve`, checks that the answer is `"kind": "Airchain"`, fetches the file, checks it against `manifest_digest` (§16) and imports it.

Suggested caching strategy:
- Cache manifest content keyed by `<ref>@<version>` (immutable, so long TTLs are fine; trade RAM for fewer registry hits).
- Check for a yank or a delete by resolving the exact ref again (§4.5): a yanked version answers `yanked: true`, a deleted one `410 VERSION_DELETED`.
- Fall back to a bundled manifest cache if the registry is unreachable, and mark the result stale in the UI.

---

## Appendix A — Worked examples

### A.1 CLI publish flow

```bash
$ airchain login --registry https://registry.example
Personal access token for registry.example: <pasted>
✓ authenticated as alice on registry.example
saved credentials to /home/alice/.config/airchain/credentials.toml (mode 0600)

$ airchain validate ./r128-meter.manifest.airchain.yaml
✓ valid: ./r128-meter.manifest.airchain.yaml

$ airchain publish ./r128-meter.manifest.airchain.yaml
publishing acme/r128-meter@0.1.1 to https://registry.example ...
✓ published acme/r128-meter@0.1.1
  manifest: https://registry.example/api/v1/nodes/acme/r128-meter@0.1.1/manifest.yaml
  digest:   sha256:abc123…
  page:     https://registry.example/nodes/acme/r128-meter
```

A new publisher is `private` (§2.1), so only its members, and the holders of licence tokens it minted, see the node. To open the publisher and its nodes to everyone, a user with the `admin` or `owner` role sets its `visibility` (§5.6), here with a PAT that has the `org:admin` scope:

```bash
$ curl -X PATCH https://registry.example/api/v1/publishers/acme \
    -H "Authorization: Bearer $PAT" \
    -H "Content-Type: application/json" \
    -d '{"visibility": "public"}'
```

The publish over HTTP:

```http
POST /api/v1/nodes/acme/r128-meter/versions HTTP/1.1
Host: registry.example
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
GET /api/v1/resolve?ref=acme/compositor@^0.1.0 HTTP/1.1
Host: registry.example
Accept: application/json

HTTP/1.1 200 OK
Content-Type: application/json

{
  "ref": "acme/compositor@0.1.1",
  "kind": "Node",
  "publisher": "acme",
  "name": "compositor",
  "version": "0.1.1",
  "manifest_url": "https://registry.example/api/v1/nodes/acme/compositor@0.1.1/manifest.yaml",
  "manifest_digest": "sha256:abc...",
  "yanked": false,
  "deprecated": false
}

# Step 2: fetch manifest body
GET /api/v1/nodes/acme/compositor@0.1.1/manifest.yaml HTTP/1.1
Host: registry.example
If-None-Match: "sha256:abc..."

HTTP/1.1 304 Not Modified                # cached
```

### A.3 Anonymous browse via website

The registry website typically serves SPA HTML at `/` and proxies/uses the same `/api/v1/*` endpoints from the SPA. Treating the website as just-another-API-consumer keeps the architecture clean.

---

## Appendix B — Operator profile: airchain.live (informative)

This appendix records the choices one registry operator, `airchain.live`, makes where the body leaves them to the registry. It is not part of the API. Another registry makes its own choices and MAY publish them in the same form.

**One public registry.** `https://airchain.live` is a public registry: anyone can read it without an account. It is one registry among any number. A CLI or runtime MAY be configured with it as a default entry; that default is the client's configuration, not part of this specification.

**Sign-in (§3.1).** GitHub OAuth 2.0. The registry hands these paths to its sign-in library:

```
GET /v1/auth/github/authorize
GET /v1/auth/github/callback
GET /v1/auth/logout
```

The session cookie is `__Secure-authjs.session-token` (`authjs.session-token` over plain HTTP on `localhost`). It expires after 30 days and is refreshed on activity.

**Users (§5.5, §6).** A `username` is a GitHub login, compared without regard to case. `/v1/me` and the operator responses of §11.5 and §13.5 carry it as `github_login`.

**Publishers and names (§2, §5.4).** A publisher can be backed by a GitHub organisation. `POST /v1/publishers` takes an optional `github_org`. When it is given, the server requires the user to be a member of that organisation, checked with the user's GitHub grant when the publisher is created, and refuses the request with `403 FORBIDDEN` when the user is not a member or the check cannot be made. The check proves control of the namespace, the first criterion of §11.7. It does not verify the publisher: that takes the approval of a verification request (§11.5). A publisher created without a `github_org` names no organisation. Publisher list and detail (§4.7) carry `github_org`. A name is reserved forever once a version is published under it; a yank does not free it. A publisher that hosts its own registry can publish under its slug here to hold it.

**Badges.** The `verified` and `enterprise` tiers (§11) are badges. The `certified` UI badge value ([`reference.md`](./reference.md)) is reserved for the operator.

**Quality gates (§10).** airchain.live applies every gate in §10.1 and §10.2. An operator setting, `QUALITY_GATES_ENABLED=false`, turns enforcement off; every finding is then reported as a warning.

**Operator actions (§3.2, §11.2, §11.5, §13.5).** Operator accounts are named by the registry's `SITE_ADMIN_EMAILS` setting.

**Rate limits (§9).** Anonymous read: 60 requests a minute. Token: 30 a minute. Session: 120 a minute. Licence verification: 120 a minute. Each allowance refills continuously.

**Licence tokens (§11.6).** The warning period before a token expires is 14 days, set by `LICENSE_VERIFY_EXPIRY_WARN_DAYS`.

**OCI proxy (§12).** Blobs, manifests and upload state live in a Cloudflare R2 bucket bound into the Worker as `AIRCHAIN_BLOBS`, in the §12.4 layout. An upload session's multipart-upload state lives at `uploads/<uuid>.json`; the bytes accumulate at `uploads/<uuid>` through R2 `uploadPart`; finalize hashes the assembled object, verifies the digest and re-puts it under `blobs/<digest>`. The 401 challenge is `WWW-Authenticate: Basic realm="airchain.live"`. `OCI_PROXY_ENABLED=false` switches the proxy off.

**Audit logs (§13).** Kept forever, backed up with the registry's primary Postgres database; no automated expiry. Operators read them through §13.5 or directly in the database.

**Security contact.** The registry serves its security contact in the form of RFC 9116:

```
GET /.well-known/security.txt
```

---

*This is a living draft. Comment via PR review or open Issues against [AirChainLive/airchain](https://github.com/AirChainLive/airchain).*
