# Licensing Profile

**Status:** Draft 0.1, unreleased and provisional. One prototype implements this profile: a licence server, a runtime licence agent and a node SDK. It has had less review than the other Draft 0.1 documents. There is one version until the first release; this document has no history, changelog or migration notes.
**Companion documents:** [`node-manifest.md`](./node-manifest.md) (section 9, the `spec.license` block this profile makes work at run time); [`registry-api.md`](./registry-api.md) (the acquisition gate, which is not part of this profile). Prototype implementation: [`airchain-license`](https://github.com/AirChainLive/airchain-license) (licence server, runtime licence agent, C/C++ node SDK).

A node whose manifest declares `spec.license.entitlement.model: dsl` processes media only on a lease, or in its degraded mode when its manifest says `onMissingLicense: DEGRADE`. The manifest names a default licence server (`dsl.controlPlane`; facility policy decides which server is used, section 8.3), the application (`dsl.app`), the modalities and dimensions on offer and a default policy. It does not say what a lease looks like, who may sign one, how a node checks it without a network or a trusted clock, how a facility runs its own licence server, or how the vendor learns what was used. This profile does. It defines the keys and token formats, the entitlement a vendor sells, the delegation that lets any party run a licence server, the lease a node runs on, the HTTP API that issues leases, the signed usage reports that make delegated servers accountable, the runtime licence agent that connects node and server, and what a node does when a lease lapses.

The vocabulary (lease, entitlement, modality, `onGraceExhausted`, `onMissingLicense`) is IAMT Dynamic Software Licensing v1.0.0. This profile uses that vocabulary; it is airchain's own profile and does not claim conformance to IAMT DSL.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be interpreted as described in RFC 2119 when they appear in capitals.

## 1. Scope and roles

### 1.1 Roles

| Role | Who | Does |
|---|---|---|
| Vendor | The publisher (`metadata.publisher`). | Holds the root keys. Signs entitlements, delegations, revocation lists and key-set updates. Builds its root key set into its nodes. Verifies usage reports and renews delegations. |
| Licence server | Any party: the vendor, a hosted licensing service, or a facility on its own premises. | Holds entitlements, issues and renews leases over the lease API (section 6), keeps pools, meters credit and outcomes, and signs usage reports (section 7). Signs leases with a vendor `lease` key or a delegated key (section 4). |
| Runtime licence agent | Part of the runtime: a sidecar or a runtime component. | Carries the node's nonce to the server and the lease back, renews it, forwards the node's outcome reports, delivers revocation lists and key-set updates (section 8). |
| Node SDK | A library inside the node. | Publishes the nonce, verifies the lease offline, runs the state machine on the monotonic clock, spools outcomes (section 9). |
| Relay | Anything that moves files across an air gap: a management-network host, a data diode, managed file transfer. | Carries signed usage reports out and signed delegations, revocation lists and key-set updates in. It is untrusted: every artefact it carries is signed, and tampering is detected (section 7.5). |

A runtime, in this document, is whatever starts the node container (an orchestrator, a Kubernetes operator). It runs the agent and gives the node and the agent shared directories.

### 1.2 The registry is not involved at run time

`node-manifest.md` section 9.3 holds: the registry issues no leases, verifies no workload identity, signs nothing and meters nothing. Nothing in this profile requires a registry at run time. A node verifies a lease with the root key set compiled into it (as updated by key-set updates); a licence server works from entitlements it was given; an air-gapped facility needs neither the registry nor a network path to the vendor.

### 1.3 What this profile does not cover

Payment, invoicing and pricing (a vendor invoices from usage reports; how is its business); how a vendor and a customer agree an entitlement; the acquisition gate on image pulls and the licence tokens that open it (`node-manifest.md` section 9.3, `registry-api.md` §11.6); `byol` (the chain file names a vendor licence secret in `spec.secrets[]`, the operator supplies its value to the platform, and the runtime injects it before start, `node-manifest.md` section 9.2).

## 2. Keys and signing

### 2.1 Algorithms

- Every signature in this profile is Ed25519 (RFC 8032), carried as a JWS (RFC 7515) in compact serialization with `alg: "EdDSA"` (RFC 8037). A verifier MUST reject any other `alg`, including `none`.
- The protected header MUST carry `kid` and `typ`. `typ` names the token type (section 2.3); a verifier MUST check it.
- Base64url is unpadded (RFC 7515 section 2). A verifier MUST reject padding and non-canonical trailing bits.
- Times in tokens are integer seconds since the Unix epoch (NumericDate, RFC 7519). A node never compares them with a clock (section 9.3).

### 2.2 Key sets

Keys are published as a JWK Set (RFC 7517) of OKP Ed25519 keys (RFC 8037):

- `kty` MUST be `OKP`, `crv` MUST be `Ed25519`, `use` MUST be `sig` and `alg`, when present, MUST be `EdDSA`. `kid` is required and SHOULD be the RFC 7638 thumbprint. A key set MUST NOT contain `d`.
- `airchain_purpose` is required. A key has exactly one purpose. The licensing purposes are:

  | `airchain_purpose` | Signs | Held by |
  |---|---|---|
  | `entitlement` | Entitlements (section 3). | Vendor. |
  | `delegation` | Delegations (section 4). | Vendor. |
  | `lease` | Leases (section 5). | Vendor, or a licence server (bound by a delegation). |
  | `revocation` | Revocation lists (section 2.6). | Vendor. |
  | `usage` | Usage reports (section 7). | A licence server (bound by a delegation), or the vendor's own server. |
  | `keyset` | Key-set updates (section 2.7). | Vendor. |

  There is one key set per issuer. A licensing verifier ignores keys of purposes outside this table. A verifier MUST resolve `kid` only among keys of the purpose the token needs. A lease whose `kid` names an `entitlement` key is invalid even if the signature checks.
- An issuer publishes its key set at `<issuer>/.well-known/airchain-keys.json`, where `<issuer>` is a base URL, which may have a path. The response type is `application/jwk-set+json`. A vendor's issuer is the `iss` of its entitlements. A licence server's issuer is its base URL, and the set it publishes holds its `lease` and `usage` keys.

The vendor root key set is the vendor's `entitlement`, `delegation`, `lease`, `revocation`, `usage` and `keyset` keys. Nodes trust exactly this set, as updated by key-set updates (section 2.7). A node MUST NOT fetch it at run time: the vendor builds it into the node, together with its sequence number (0 for the vendor's first set). A licence server obtains it out of band and pins it (section 6.9). The published copy is for tooling, servers and auditors.

### 2.3 Token types

| Token | `typ` | Signed by | Verified by |
|---|---|---|---|
| Entitlement | `airchain-entitlement+jwt` | Vendor `entitlement` key | Licence server on import; node, when carried in a lease. |
| Delegation | `airchain-delegation+jwt` | Vendor `delegation` key | Licence server on import; node, when carried in a lease; vendor on renewal. |
| Lease | `airchain-lease+jwt` | A vendor `lease` key, or the `lease` key a delegation binds | Node. |
| Revocation list | `airchain-revocations+jwt` | Vendor `revocation` key | Licence server; node. |
| Key-set update | `airchain-keyset+jwt` | A vendor `keyset` key of the set in force | Licence server; node; agent. |
| Usage report | `airchain-usage-report+jwt` | The `usage` key a delegation binds, or a vendor `usage` key | Vendor. |

### 2.4 Header parameters `dlg` and `ent`

A lease carries its chain in two protected header parameters:

| Parameter | Value | When |
|---|---|---|
| `dlg` | The delegation, as a compact JWS string. | REQUIRED when the lease is signed by a delegated key. |
| `ent` | The entitlement the lease draws on, as a compact JWS string. | REQUIRED when `dlg` is present; SHOULD be present otherwise. |

A token that carries `dlg` or `ent` MUST list it in `crit` (RFC 7515 section 4.1.11), so a verifier that does not implement this profile rejects the lease instead of ignoring the chain. A verifier MUST reject a `crit` entry it does not understand. Delegation depth is one: a delegation is signed by a vendor key, never by a delegated key.

### 2.5 Key handling

- The vendor SHOULD keep its `entitlement`, `delegation`, `revocation` and `keyset` private keys offline. A vendor-run licence server SHOULD sign with a delegated key (section 4) so that no root key sits on an online machine. It MAY sign with a vendor `lease` key directly. A vendor renewal service that renews delegations online (section 7.4) holds a `delegation` key; a vendor MAY instead renew offline.
- Delegated server keys rotate without touching nodes: the vendor signs a new delegation for the new key.
- Root keys rotate by key-set update (section 2.7).

### 2.6 Revocation list

A vendor withdraws an entitlement, a delegation, a lease or a key by listing it in a signed revocation list.

| Claim | Type | Meaning |
|---|---|---|
| `iss` | string | The vendor issuer. |
| `iat` | NumericDate | When the list was signed. |
| `seq` | integer | Sequence number. Each new list MUST have a higher `seq` than the last. |
| `revoked[]` | array | Entries `{ kind, id, at, reason }`. |
| `revoked[].kind` | `entitlement`, `delegation`, `lease`, `key` | What is revoked. |
| `revoked[].id` | string | The entitlement `jti`, the delegation `jti`, the lease `lid` or `jti`, or the key `kid`. |
| `revoked[].at` | NumericDate | When the entry was added. |
| `revoked[].reason` | string | Optional, for people. |

- A list replaces the previous one; it carries every entry still in force.
- A licence server serves the latest list it holds at `GET {base}/v1/revocations` (section 6.8) and includes it in lease responses. A vendor distributes it offline in an entitlement bundle (section 3.5).
- A verifier MUST NOT replace a list with one of lower `seq` (rollback).
- A licence server MUST refuse to lease from a revoked entitlement, MUST NOT use a revoked delegation, and MUST NOT sign with a revoked key. A node's behaviour on revocation is in section 9.4.
- A list carries no expiry. A node with no list, or an old one, still runs; revocation reaches it when the agent delivers a new list.

### 2.7 Key-set update

A key-set update rotates the vendor root key set in the field. The set in force signs the next one.

| Claim | Type | Meaning |
|---|---|---|
| `iss` | string | The vendor issuer. |
| `iat` | NumericDate | When it was signed. |
| `seq` | integer | The new set's sequence number. |
| `keys` | JWKS | The complete next root key set (public keys only). |

- An update is valid only if signed by a `keyset` key of the set in force, and only if its `seq` is higher than that set's. A verifier MUST refuse any other update, MUST never apply an older or equal `seq` (rollback), and applies updates in order. Applying one replaces the set in force; a key left out of `keys` is withdrawn.
- A vendor rotates by adding the next key in one update and removing the old key in a later one, once no live token depends on it. To rotate the `keyset` key itself, the new set carries the new `keyset` key, signed by the old one.
- Distribution: the licence server stores the updates it accepts (from bundles, section 3.5), serves them at `GET {base}/v1/keysets` and includes them in every lease response. The agent writes them, one token per line in order, to the key-set file (section 8.1) before it writes the lease. A node re-applies the file from its built-in set at start and applies new entries as they arrive; a key-set file is its persistence. Servers and agents persist the chain they accepted. Air-gapped sites receive updates in bundles.
- A compromised root key is revoked with a revocation list entry of kind `key`, and replaced by an update signed with a `keyset` key that is not compromised. A vendor SHOULD hold at least two `keyset` keys, kept apart.

## 3. Entitlement

An entitlement is the vendor's signed statement that a customer may run an app within stated limits. It is the unit a licence server leases from.

### 3.1 Claims

| Claim | Type | Required | Meaning |
|---|---|---|---|
| `iss` | URL | yes | The vendor issuer (section 2.2). |
| `vendor` | string | yes | The vendor's registry slug, `metadata.publisher`. |
| `sub` | string | yes | The customer identifier, chosen by the vendor. |
| `customer` | string | no | The customer's display name. |
| `app` | string | yes | Equals the manifest's `dsl.app`. |
| `modality` | `time`, `process`, `outcome`, `credit`, `perpetual` | yes | One of the manifest's `dsl.allowedModalities`. |
| `dimensions[]` | `{ name, quantity }` | no | The pool size per dimension. `name` is one of the manifest's `dsl.dimensions[].name`. |
| `features[]` | string | no | Named features the customer may enable. |
| `credit` | `{ unit, dimension, balance }` | with `credit` | The prepaid balance (section 3.3). |
| `outcomes[]` | `{ name, quantity }` | no | Caps on outcomes counted against this entitlement, over its life. |
| `boundTo` | string | with `credit` | The `kid` of the one licence server `lease` key that may lease it. |
| `policy` | object | no | `renewBeforeSeconds`, `offlineGraceSeconds`, `onGraceExhausted`: the vendor-signed policy (section 5.3). |
| `iat` | NumericDate | yes | Issue time. |
| `nbf` | NumericDate | no | Start of term. |
| `exp` | NumericDate | yes, except `perpetual` and `credit` | End of term. |
| `jti` | string | yes | The entitlement id. Unique within the issuer. |

A dimension's `quantity` is the pool across all instances. The manifest's `maxQuantity` is the most one instance can use; a lease SHOULD NOT grant more than that to one instance.

### 3.2 Modalities

| Modality | Meaning in this profile |
|---|---|
| `time` | The customer may run within the term. Leases are short and renewed; pools float across instances. |
| `perpetual` | As `time`, with no `exp`. Leases stay short so pools still float and revocation still reaches nodes. |
| `process` | One lease per process run (one nonce, section 9.1). The agent releases it when the process ends; reports count runs. |
| `credit` | A prepaid balance consumed by elapsed time (section 3.3). |
| `outcome` | Billing follows results the node reports (section 3.4); the vendor invoices in arrears from usage reports. |

### 3.3 Credit

- `credit.balance` is in `credit.unit`, for example `channel-seconds`. The server deducts, for every live lease on the entitlement, the lease's elapsed time multiplied by its quantity of `credit.dimension`. Elapsed time is measured on the server's monotonic clock; wall-clock differences are never used. Time a lease was held while the server process was not running is not charged.
- A lease on a credit entitlement MUST request a positive quantity of `credit.dimension`. The server MUST NOT grant or renew a lease whose TTL times its quantity exceeds the balance left after what is consumed and what other live leases have been granted; it shortens the TTL to fit, and refuses (`403 credit_exhausted`) when less than one second fits. A node whose renewal is refused runs on grace and then applies `onGraceExhausted`.
- No double spend. A credit entitlement MUST carry `boundTo`, the `kid` of exactly one licence server's `lease` key (a delegated server's, or the vendor's own). Only that server leases it; a node rejects a lease on it signed by any other key. Moving a balance to another server means the vendor issues a new entitlement bound there for the remaining balance and revokes the old one.
- A top-up is a new entitlement. Several credit entitlements for one app are leased independently.
- A delegation MAY cap the credit a server consumes under it (`limits.credits`, section 4.1).

### 3.4 Outcomes

- A node reports a billable result with a name, a quantity and an idempotency key (section 9.7). The agent forwards it to the server (section 8.5), which counts each key once per entitlement.
- Caps: the entitlement's `outcomes[]` caps the total counted over its life; a delegation's `limits.outcomes[]` caps the total counted under that delegation. A server MUST refuse (`409 outcome_cap_exceeded`) a report that would pass a cap.
- Outcomes appear per lease and per entitlement in usage reports (section 7). The vendor invoices from them.
- Outcomes are counted for any modality; for `outcome` they are the billing basis.

### 3.5 Rules and the entitlement bundle

- A licence server MUST verify an entitlement against the vendor root key set it pinned for that `iss` (with accepted key-set updates applied) before it stores it.
- A licence server MUST NOT grant a lease outside the entitlement's `nbf`/`exp`, for a dimension the entitlement does not name, beyond the dimension's pool, beyond a delegation's caps, or for a feature it does not list.

An entitlement bundle carries key-set updates, entitlements, delegations and a revocation list as one JSON file, for facilities that are offline or air-gapped. A licence server imports it from a file or over its admin API.

| Member | Type | Meaning |
|---|---|---|
| `type` | `"airchain-entitlement-bundle"` | Required. |
| `version` | `"0.1"` | Required. |
| `issuer` | URL | The vendor issuer. Every token in the bundle has this `iss`. |
| `keys` | JWKS | The vendor root key set, for convenience. |
| `keysets[]` | compact JWS | Key-set updates, in order. Applied first. |
| `entitlements[]` | compact JWS | Optional. |
| `delegations[]` | compact JWS | Optional. |
| `revocations` | compact JWS | Optional. |

A licence server MUST verify every token in a bundle against the key set it pinned for `issuer`, as updated by key-set updates it accepted. It MUST NOT trust `keys` from the bundle itself: a bundle that brings its own keys proves nothing. It reports, and does not apply, any key-set update or revocation list that is not newer than the one it holds.

## 4. Delegation

A delegation lets a licence server that does not hold a vendor key sign leases the vendor's nodes accept. The vendor signs a token that binds the server's public keys to named entitlements, within stated caps, for a stated time. A facility uses it to run its own server, air-gapped if it must. A hosted service and a vendor's own online server use the same mechanism.

### 4.1 Claims

| Claim | Type | Required | Meaning |
|---|---|---|---|
| `iss` | URL | yes | The vendor issuer. |
| `sub` | URL | yes | The delegated licence server's issuer (base URL). |
| `cnf.jwk` | JWK | yes | The server's `lease` key (RFC 7800). OKP Ed25519, `kid` set, `airchain_purpose: lease`. |
| `usage.jwk` | JWK | yes | The server's `usage` key, which signs its usage reports. `airchain_purpose: usage`. |
| `app` | string | yes | The app the server may lease. |
| `ent[]` | string | yes | The entitlement ids (`jti`) the server may lease from. |
| `limits` | object | yes | The caps below. |
| `limits.maxLeaseTtlSeconds` | number | yes | The longest lease TTL a node accepts from this server. Positive. |
| `limits.maxOfflineGraceSeconds` | number | yes | The longest offline grace a node grants on a lease from this server. Zero or more. |
| `limits.dimensions[]` | `{ name, quantity }` | no | Maximum concurrent quantity per dimension, summed over live leases on every entitlement in `ent`. |
| `limits.credits` | number | no | Maximum credit the server may consume under this delegation. |
| `limits.outcomes[]` | `{ name, quantity }` | no | Maximum outcomes the server may count under this delegation. |
| `reportIntervalSeconds` | number | no | How often the vendor expects a usage report. Default 86400. |
| `prev` | string | no | On a renewal: the `jti` of the delegation it replaces. |
| `iat` | NumericDate | yes | Issue time. |
| `nbf` | NumericDate | no | Start. |
| `exp` | NumericDate | yes | End. |
| `jti` | string | yes | The delegation id. |

### 4.2 Rules

- The delegation is signed by a vendor `delegation` key.
- Every delegation MUST carry `limits.maxLeaseTtlSeconds` and `limits.maxOfflineGraceSeconds`. A licence server MUST NOT import, and a node MUST reject, a delegation that lacks either.
- The server's private keys never leave the server. The facility sends the vendor only the public keys. The vendor returns the delegation in a bundle.
- A server signs a lease under a delegation only for an entitlement in `ent`, only for `app`, and only within the delegation's `nbf`/`exp`, by its own wall clock (section 7.6). A lease's `exp` MUST NOT be later than the delegation's `exp`, its TTL MUST NOT exceed `limits.maxLeaseTtlSeconds`, and its `policy.offlineGraceSeconds` MUST NOT exceed `limits.maxOfflineGraceSeconds`.
- The server MUST enforce `limits` (`409 delegation_cap_exceeded`, `403 credit_exhausted`, `409 outcome_cap_exceeded`). Usage reports make enforcement auditable: they carry the period's peak concurrent use per dimension, credit consumed and outcomes counted (section 7.1).
- Nodes still bound every lease against the entitlement (section 9.2), check a lease's dimensions against `limits.dimensions`, and cap its TTL at `limits.maxLeaseTtlSeconds` and its offline grace at `limits.maxOfflineGraceSeconds` (sections 9.2 and 9.6), so a server that breaks the rule above gains nothing. A node cannot see use across instances; the cap across instances is the server's to enforce and the vendor's to audit.
- Delegations default to a 30-day lifetime. The vendor MAY choose another. One server may hold several delegations (several vendors, several apps); it uses the one whose `cnf.jwk` is its own key and whose `ent` covers the entitlement.

### 4.3 Renewal

Enforcement of reporting is through renewal. The vendor renews a delegation only when the server's usage reports are current and their chain verifies (section 7.4). A renewed delegation has a new `jti`, `prev` set to the old one, the same server keys, entitlements and limits unless the vendor changes them, and a new `exp`. It supersedes its predecessor: a server MUST NOT use a delegation that another delegation it holds names as `prev`.

Without renewal the delegation lapses. The server can then no longer lease, nodes run out their leases and their grace, and then apply `onGraceExhausted`.

### 4.4 How the node verifies the chain

Vendor root key (compiled in, updated by key-set updates) → delegation (`dlg`, signed by a root `delegation` key) → lease (signed by `cnf.jwk`). The entitlement (`ent`, signed by a root `entitlement` key) bounds the lease. Section 9.2 is the algorithm.

## 5. Lease

A lease is a short-lived token that lets one process of one workload run one app.

### 5.1 Claims

| Claim | Type | Meaning |
|---|---|---|
| `iss` | URL | The licence server's issuer (base URL). |
| `sub` | string | The workload identity the lease was issued to (section 6.2). |
| `aud` | string | The app. Equals the manifest's `dsl.app`. |
| `nonce` | string | The node process's nonce (section 9.1), echoed. |
| `ttl` | integer | Validity in whole seconds, from the moment the node accepts the lease. |
| `iat`, `nbf`, `exp` | NumericDate | Server wall-clock issue time, start and expiry. For servers and audit; a node never compares them with a clock. A server MUST set `exp − iat` equal to `ttl`; a node rejects a lease where they differ (section 9.2). |
| `jti` | string | Unique per token. A renewal produces a new `jti`. |
| `lid` | string | The lease id. Stable across renewals. |
| `eid` | string | The entitlement id the lease draws on. |
| `modality` | string | The entitlement's modality. |
| `dimensions[]` | `{ name, quantity }` | What this lease grants. |
| `features[]` | string | Features this lease grants. |
| `policy` | object | `renewBeforeSeconds`, `offlineGraceSeconds`, `onGraceExhausted`. |
| `idm` | `jwt`, `dev` | How the workload proved its identity (section 6.2). |
| `instance` | string | Optional. The instance name the agent reported, for people and reports. |

`dimensions` and `features` may be absent when empty, and `instance` is optional; every other claim is required. The header carries `dlg` and `ent` (section 2.4).

### 5.2 Lifetime

A lease SHOULD live seconds to an hour. Short leases make floating pools float, bound how long a stolen lease is useful, make revocation effective and bound credit commitments. Offline tolerance comes from `offlineGraceSeconds`, not from long leases. A renewal carries the same `nonce` and `lid`.

### 5.3 Policy

The server fills `policy` field by field: from the entitlement's `policy`, then from its own default for the app (which SHOULD be the manifest's `dsl.defaultPolicy`), then from these defaults: `renewBeforeSeconds` one third of the lease lifetime, `offlineGraceSeconds` 86400, `onGraceExhausted` `STOP`.

A delegated server is trusted less than the vendor, so the node bounds it (section 9.6). When the lease carries `ent` and the entitlement has a `policy`, the entitlement's `renewBeforeSeconds` and `onGraceExhausted` apply, and the effective `offlineGraceSeconds` is the smaller of the lease's and the entitlement's. When the lease carries `dlg`, the effective `offlineGraceSeconds` is also at most the delegation's `limits.maxOfflineGraceSeconds`.

## 6. Lease API

### 6.1 Base URL

The base URL `{base}` is the licence server the agent chose by the precedence of section 8.3; the manifest's `dsl.controlPlane` is the default. It is the server's issuer. Every path below is relative to it. The API is HTTP with JSON bodies (`application/json`) and MUST be served over HTTPS outside a single host. The path segment `v1` is the API version.

### 6.2 Workload identity

Every lease call carries the workload's identity as a bearer token:

```
Authorization: Bearer <identity token>
```

- The identity token is a JWT that attests the workload's identity, issued to the workload by its platform. Kubernetes projected service-account tokens and SPIFFE JWT-SVIDs are examples. Its audience MUST include the licence server's issuer, so a token minted for one server cannot be replayed at another.
- The server verifies the token against the key set of a platform issuer it trusts (for example a cluster's service-account issuer, or a SPIFFE trust bundle), checks `iss`, `aud`, `exp` and `nbf` with a clock-skew tolerance (default 60 seconds), and takes `sub` as the workload identity. It MUST support EdDSA and SHOULD support RS256 and ES256, the algorithms those platforms use.
- The lease's `sub` is that identity and its `idm` is `jwt`. Renew, release, status and outcome calls MUST be refused (`403 forbidden`) for any identity but the lease's `sub`.
- Development mode. A server MAY accept a shared secret as `Authorization: Bearer airchain-dev.<secret>` with the instance named in the request. It MUST be off by default, MUST log a warning when enabled, and MUST mark such leases `idm: dev` with `sub: dev:<instance>`. A node SDK MUST reject `idm: dev` leases unless the node is built or configured to accept them, and a node SHOULD NOT ship with that enabled.

### 6.3 Endpoints

| Method and path | Auth | Purpose |
|---|---|---|
| `POST {base}/v1/leases` | identity | Acquire. |
| `POST {base}/v1/leases/{lid}/renew` | identity (the lease's `sub`) | Renew. |
| `DELETE {base}/v1/leases/{lid}` | identity (the lease's `sub`) | Release. |
| `GET {base}/v1/leases/{lid}` | identity (the lease's `sub`) | Status. |
| `POST {base}/v1/leases/{lid}/outcomes` | identity (the lease's `sub`) | Report outcomes (section 6.6). |
| `GET {base}/v1/revocations?app=` or `?iss=` | none | The latest revocation list, as `application/jose`. |
| `GET {base}/v1/keysets?app=` or `?iss=` | none | `{ keysets: [...] }`, the accepted key-set updates in order. |
| `GET {base}/.well-known/airchain-keys.json` | none | The server's key set (section 2.2). |
| `GET {base}/v1/health` | none | `{ status, issuer, profile }`. |

A vendor's renewal service, which a vendor runs at its issuer or at a URL it gives its licence servers, also serves (section 7.4):

| Method and path | Auth | Purpose |
|---|---|---|
| `POST {base}/v1/usage-reports` | none (reports are signed) | Upload a usage-report bundle. `{ accepted, seq }`. |
| `POST {base}/v1/delegations/renew` | none (reports are signed) | Renew the bundle's delegation. `{ delegation, exp }`. |

Administrative endpoints are server-specific. A server SHOULD provide pool use, usage export (CSV and JSON), bundle import, report signing and report export to its operator, authenticated separately from workloads. The prototype uses `GET {base}/v1/admin/pools`, `GET {base}/v1/admin/usage?format=csv|json`, `POST {base}/v1/admin/bundles`, `POST {base}/v1/admin/usage-reports` and `GET {base}/v1/admin/usage-reports?iss=&since=`.

### 6.4 Acquire

Request:

| Member | Type | Required | Meaning |
|---|---|---|---|
| `app` | string | yes | The app (`dsl.app`). |
| `nonce` | string | yes | The node process's nonce, at most 200 characters. |
| `entitlementId` | string | no | Lease from this entitlement only. Default: any that fits. |
| `modality` | string | no | Lease only from an entitlement of this modality. |
| `dimensions[]` | `{ name, quantity }` | no | What the instance needs. |
| `features[]` | string | no | Features the instance needs. |
| `instance` | string | no | The instance name, for reports. |
| `node` | `{ ref, version }` | no | The node, for reports. |
| `nodeTime` | `{ tai, source }` | no | The node's latest observed TAI, as evidence (section 7.7). |

The server picks an entitlement for `app` that is in term, not revoked, that it may sign for (directly or under a live, unsuperseded delegation), whose features cover the request, whose pools and whose delegation's caps have room for every requested dimension, and, for credit, whose balance covers at least one second. A pool's use is the sum over live leases on that entitlement; a cap's use is the sum over live leases on every entitlement the delegation covers. It then signs a lease. The TTL is the server's lease lifetime, shortened to fit the entitlement's `exp`, the delegation's `exp` and `limits.maxLeaseTtlSeconds`, and the credit left.

Response `201 Created` (or `200 OK` on an idempotent replay, section 6.8):

| Member | Meaning |
|---|---|
| `leaseId` | The `lid`. |
| `state` | `active`. |
| `lease` | The lease, compact JWS. |
| `entitlementId` | The `eid`. |
| `dimensions[]` | The grant. |
| `ttl` | The lease's TTL in seconds. |
| `renewAfterSeconds` | When the agent should renew, in seconds from receipt: `ttl − renewBeforeSeconds`. |
| `expiresAt`, `renewAt` | RFC 3339 wall-clock equivalents, for people. |
| `revocations` | The current revocation list, if the server holds one. |
| `keysets[]` | The accepted key-set updates, if any. |

### 6.5 Renew, release, status

- Renew re-signs a live lease with a fresh TTL, a new `jti`, and the same `lid`, `nonce`, `eid` and grant. It re-checks term, revocation, delegation, caps and credit. It is idempotent. Its body MAY carry `{ nodeTime: { tai, source } }` (section 7.7). A lease that expired at the server cannot be renewed (`410 lease_expired`); the agent acquires a new one.
- Release ends the lease and frees its pool share; the server stops charging credit. Releasing a released lease returns `204` again.
- Status returns the acquire response members with `state` one of `active`, `released`, `expired`; `lease` is present only when active.

### 6.6 Outcomes

`POST {base}/v1/leases/{lid}/outcomes` with `{ outcomes: [ { name, quantity, key } ] }`. `quantity` is positive; `key` is at most 200 characters; a request carries at most 1000 outcomes (`400 invalid_request` above that), so an agent posts a large spool in batches. The server counts each `key` once per entitlement and answers `{ accepted, duplicates }`. A request that would pass a cap (section 3.4) is refused whole. Outcomes may be reported against a released or expired lease, so a spool that drains late is still counted.

### 6.7 Errors

An error is a JSON body `{ "error": { "code", "message", "retryable" } }`. A `401` response carries `WWW-Authenticate: Bearer`.

| Status | `code` | Retryable | Meaning |
|---|---|---|---|
| 400 | `invalid_request` | no | Malformed body or parameters, including a missing nonce. |
| 401 | `unauthenticated` | no | Missing or invalid identity token. |
| 403 | `forbidden` | no | The lease belongs to another workload. |
| 403 | `not_delegated` | no | The server holds no live delegation for the entitlement. |
| 403 | `bound_elsewhere` | no | A credit entitlement bound to another server. |
| 403 | `entitlement_expired`, `entitlement_not_yet_valid`, `entitlement_revoked`, `key_revoked` | no | Outside term, or revoked. |
| 403 | `lease_revoked` | no | Renewal of a lease whose `lid` or current `jti` is revoked. |
| 403 | `delegation_revoked` | no | Vendor renewal service: the delegation, its signing key, its `cnf` key or its usage key is revoked. |
| 403 | `credit_exhausted` | no | Not enough credit for one second. |
| 403 | `dimension_not_entitled`, `feature_not_entitled` | no | The entitlement does not name it. |
| 404 | `no_entitlement` | no | No entitlement for the app on this server. |
| 404 | `lease_not_found`, `not_found` | no | Unknown lease, or no revocation list. |
| 409 | `pool_exhausted`, `delegation_cap_exceeded` | yes | No room now; retry later. |
| 409 | `outcome_cap_exceeded` | no | An outcome cap would be passed. |
| 409 | `reports_not_current` | no | Vendor renewal service: the bundle adds no newly accepted report, or the newest report is too old to renew on. |
| 409 | `delegation_superseded` | no | Vendor renewal service: the delegation is not the one in force for its usage key. |
| 409 | `clock_evidence_mismatch` | no | Vendor renewal service: renewal withheld because the reports' clock evidence disagrees (section 7.7). |
| 410 | `lease_expired`, `lease_released` | no | Acquire a new lease. |
| 422 | `idempotency_mismatch` | no | An `Idempotency-Key` reused with a different body. |
| 422 | `report_chain_invalid` | no | Vendor renewal service: a gap, fork, broken link, bad signature or clock anomaly. |
| 429 | `rate_limited` | yes | Slow down; honour `Retry-After`. |
| 503 | `clock_untrusted` | yes | The server's wall clock is behind vendor-signed time (section 7.6). |
| 5xx | `server_error` | yes | Retry with backoff. |

A server MUST record a refused grant (a 403, 404 or 409 on acquire) in its usage log and count it in its next report.

### 6.8 Idempotency, retries, revocation list and key set

- An acquire MAY carry `Idempotency-Key: <opaque, at most 200 characters>`. The server scopes it to the workload identity and keeps it at least 24 hours. A repeat with the same key and the same body returns the same lease (`200`) while it is live and takes no more pool. The same key with a different body is `422 idempotency_mismatch`. An agent MUST send the same key on every retry of one logical acquire.
- Renew and release are idempotent by `lid`; outcomes by `key`.
- Clients retry only `retryable` errors and network failures, with exponential backoff and jitter.
- `GET {base}/v1/revocations` returns the latest vendor-signed list the server holds for the app's issuer, or `404 not_found`. `GET {base}/.well-known/airchain-keys.json` returns the server's `lease` and `usage` keys.

### 6.9 Server trust configuration

A licence server is configured with, per vendor issuer, the vendor root key set, obtained out of band: from the vendor's well-known URL over HTTPS at setup time, from the vendor's node image, or on media for an air-gapped site. It is pinned. It changes only by key-set updates the pinned set authorizes (section 2.7), never by keys in a bundle.

## 7. Usage reports

Every licence server MUST produce signed usage reports. They are how a vendor learns what its delegated servers leased, how caps are audited, how credit and outcomes are billed, and the condition for renewing a delegation.

### 7.1 The report

A usage report covers one period on one server, for one vendor issuer. It is a JWS signed by the server's `usage` key (the one its delegation binds; a vendor's own server uses a vendor `usage` key).

| Claim | Type | Meaning |
|---|---|---|
| `iss` | URL | The licence server. |
| `aud` | URL | The vendor issuer. |
| `dlg` | string | The `jti` of the server's current delegation for this vendor; absent for the vendor's own server. |
| `seq` | integer | 1 for the first report of this chain, then +1 each report. |
| `prev` | string | Base64url SHA-256 of the previous report's compact JWS (its ASCII bytes); absent on `seq` 1. |
| `periodStart`, `periodEnd` | NumericDate | The period, by the server's wall clock. A period starts where the previous one ended. |
| `iat` | NumericDate | The server's wall clock at signing. |
| `bootId` | string | Random, new each time the server process starts. |
| `monoMs` | integer | Monotonic milliseconds since this process started. |
| `uptimeMs` | integer | Monotonic milliseconds accumulated across all of this server's processes. Never decreases. |
| `entries[]` | object | One per lease live or ended in the period: `lid`, `sub`, `instance`, `eid`, `modality`, `dimensions`, `elapsedMs` (monotonic time held in the period), `credits` (consumed in the period), `outcomes[]` (counted in the period), `state` (`active`, `released`, `expired`), `nodeTime` (section 7.7). |
| `totals[]` | object | One per entitlement: `eid`, `credits` (period), `creditsTotal`, `balance` (credit entitlements), `outcomes[]` (period), `peak[]` (peak concurrent quantity per dimension in the period), `denials` (refused grants). |

### 7.2 Production

- A server signs a report at least every `reportIntervalSeconds` of its delegation (default daily), and SHOULD sign one when asked by its operator. Signing closes the period.
- Elapsed time and credit are measured on the server's monotonic clock (section 3.3). The server persists every signed report and the chain head.
- A server keeps one chain per vendor issuer. A chain never restarts: a server that loses its chain head needs a new `usage` key and a new delegation from the vendor.

### 7.3 Moving reports: the report bundle

Reports travel as a report bundle, which is also the renewal request:

| Member | Type | Meaning |
|---|---|---|
| `type` | `"airchain-usage-reports"` | Required. |
| `version` | `"0.1"` | Required. |
| `delegation` | compact JWS | The server's current delegation for the vendor. |
| `reports[]` | compact JWS | Consecutive reports, oldest first. |

Online, the server (or a relay) posts it to `POST {base}/v1/usage-reports` or `POST {base}/v1/delegations/renew` of the vendor's renewal service. Offline, it is a file.

### 7.4 Vendor verification and renewal

The vendor keeps, per server `usage` key, the last report it accepted (its `seq`, hash, `iat`, `bootId`, `monoMs` and `uptimeMs`). For a bundle it:

1. Verifies the delegation with a root `delegation` key. A lapsed delegation may still be renewed.
2. Verifies each report with the delegation's `usage.jwk` (or a vendor `usage` key). A bad signature is tampering.
3. Skips reports it already holds (same `seq`, same hash; a different hash for a held `seq` is a fork), then requires consecutive `seq` (a jump is a gap) and `prev` equal to the hash of the report before.
4. Checks the clocks: `iat` not in the future beyond skew; `iat` not before the previous report's `iat` (wall clock rolled back); `uptimeMs` not decreasing; within one `bootId`, `monoMs` increasing and the change in `iat` matching the change in `monoMs` within skew plus one percent (the wall clock was changed).
5. Cross-checks the clock evidence (section 7.7).
6. Records the new chain head.

It renews only the delegation it holds as in force for that `usage` key (a retry that carries the delegation just replaced gets the same renewal back; any other is `409 delegation_superseded`), never a revoked one (`403 delegation_revoked`), and only when the bundle adds at least one newly accepted report. It renews only if every check passes and the newest report's `iat` is within the vendor's maximum age (default twice `reportIntervalSeconds`) of the vendor's own clock. Otherwise it refuses (`409 reports_not_current`, `409 clock_evidence_mismatch` or `422 report_chain_invalid`), and the delegation runs out (section 4.3). The renewed delegation goes back to the server in a bundle.

### 7.5 Air-gapped facilities

Production stays air-gapped. An untrusted relay outside the gap (a management network or DMZ host, a data diode, managed file transfer) carries report bundles out and bundles (renewed delegations, revocation lists, key-set updates, new entitlements as credit top-ups) in. The relay holds no keys and needs none: every artefact is signed by the party that made it, the report chain exposes dropped or altered reports, and bundles verify against pinned keys. A facility sizes `reportIntervalSeconds` and the delegation lifetime to its exchange cadence; with the 30-day default and daily reports, a missed exchange costs nothing until the delegation nears its end.

### 7.6 Server clock trust

A licence server may use its wall clock (for term checks and report times) but MUST NOT trust it blindly. It keeps the newest `iat` of every vendor-signed token it holds (entitlements, delegations, revocation lists, key-set updates) and refuses to lease (`503 clock_untrusted`) while its wall clock is earlier than that by more than the skew. Its reports carry wall time and monotonic counters, so the vendor detects rollback and skew (section 7.4) and can refuse renewal.

### 7.7 Node time evidence

An MXL media function usually knows the time well: MXL grain indices derive from TAI, typically disciplined by PTP. This profile uses that time as evidence, never as the basis of validity. The facility controls the host clocks and the PTP grandmaster, PTP is usually unauthenticated, not every node has PTP, and a grandmaster failover moves time legitimately. Lease validity stays nonce plus monotonic TTL (section 9.3).

- The node MAY supply its observed TAI, in seconds since the PTP epoch (1970-01-01 TAI), with its source: `ptp` (the MXL time or grain index from a PTP-locked clock), `system` (derived from the host clock) or `unknown` (section 9.8). The agent passes the latest value with each acquire and renewal as `nodeTime: { tai, source }`.
- The server records it per lease with its own wall clock (`receivedAt`), monotonic counter (`receivedMonoMs`) and `receivedBootId` at receipt, and puts the latest in each report entry as `nodeTime`. A server MUST NOT act on it.
- The vendor cross-checks three clocks it does not control against each other and against its own:
  1. Node against server: the node's TAI converted to UTC (TAI − UTC, 37 seconds since 2017) against `receivedAt`. A disagreement beyond a small tolerance (the prototype uses 5 seconds; PTP-locked nodes agree to well under a second) means the node's time or the server's wall clock is wrong.
  2. Server against itself: within one `bootId`, the change in wall clock between `receivedAt` and the report's `iat` against the change in monotonic counter between `receivedMonoMs` and `monoMs`, as section 7.4 does between reports.
  3. Server against the relay and the vendor: a report's `iat` is never after the vendor's receipt, and the gap between them is the relay's latency. A relay that delivers the same reports at implausible times, or reports whose `iat` jumps relative to the vendor's own receipt times across exchanges, points at a clock or a relay problem.
- Several nodes of one facility with `ptp` sources agree with each other; one that disagrees with its peers is a node problem, all of them disagreeing with the server is a server problem. A `system` source carries less weight than `ptp`; `unknown` is informational.
- A mismatch is grounds to withhold delegation renewal (`409 clock_evidence_mismatch`) until the facility explains or fixes it. It is never grounds to stop a node directly: nothing reaches a node except through its lease, and the delegation runs out only on the vendor's decision. A vendor MAY renew despite a flag.

## 8. Runtime licence agent

### 8.1 Delivery

The agent and the node share two directories.

| Path (environment variable) | Default | Written by | Holds |
|---|---|---|---|
| `AIRCHAIN_LEASE_FILE` | `/var/run/airchain/lease.jws` | agent | The lease, a compact JWS and a newline. |
| `AIRCHAIN_REVOCATION_FILE` | `revocations.jws` beside the lease | agent | The revocation list. |
| `AIRCHAIN_KEYSET_FILE` | `keysets.jws` beside the lease | agent | Key-set updates, one per line, in order. |
| `AIRCHAIN_NODE_DIR` | `/var/run/airchain/node` | node | `nonce` (the process's nonce), `outcomes/` (the outcome spool) and `tai.json` (the latest observed TAI, `{ tai, source }`). |

- Writes MUST be atomic (write a temporary file in the same directory, then rename), so no reader sees a partial file. The agent writes key-set updates and the revocation list before the lease that may depend on them.
- The runtime mounts the lease directory read-only in the node and the node directory read-write; on Kubernetes, two `emptyDir` volumes. When paths differ from the defaults the runtime MUST set the variables in the node's environment.

### 8.2 Lifecycle

Start, then lease. At deploy, before it starts a `dsl` node, the runtime checks that an entitlement for the node's app is resolvable and that a licence server is reachable or configured for it (section 8.3). It does not wait for a lease before starting the node, because there is no nonce to lease against until the node runs. The node then starts, publishes its nonce and waits for the lease (section 9.1). It processes no media until it is licensed, or runs degraded when its manifest says `onMissingLicense: DEGRADE`.

- The agent runs beside the node for the node's whole life. It cannot run as an init container, because the lease depends on the nonce the node makes when it starts.
- When a nonce appears or changes (the node started or restarted), the agent releases the lease it held for the previous nonce, acquires one for the new nonce, and writes it. It retries retryable failures.
- It renews at `renewAfterSeconds`, measured on its own monotonic clock, and MUST attempt renewal no later than `ttl − renewBeforeSeconds` after receipt. On a retryable failure it retries with backoff until the lease runs out and beyond; the node rides its grace meanwhile. On `410` or `404` for the lease it acquires a new one.
- When the node stops, the agent releases the lease. One agent may serve several nodes; each node has its own directories and lease.

### 8.3 Choosing the licence server: facility policy

Facility policy decides which licence server issues a node's leases; the manifest's `dsl.controlPlane` is the default. The agent sends lease calls to, in order of precedence:

1. an explicit list the runtime gives it (`AIRCHAIN_CONTROL_PLANE`, comma-separated);
2. the first matching rule in the facility policy;
3. the manifest's `dsl.controlPlane`, unless the facility policy forbids it.

The facility policy is a JSON document (path in `AIRCHAIN_FACILITY_POLICY`):

| Member | Type | Meaning |
|---|---|---|
| `controlPlanes[]` | `{ app?, publisher?, url, fallback?[] }` | Rules, matched in order. A rule matches when its `app` and `publisher`, where set, equal the node's `dsl.app` and `metadata.publisher`. A rule with neither matches everything. `fallback` lists further servers. |
| `allowPublisherControlPlane` | boolean, default `true` | `false`: never contact the server a manifest names in `dsl.controlPlane`. With no matching rule, the agent fails instead. Air-gapped facilities set this. |

The agent fails over to the next server in the list on a network failure only, never on an API error: separate servers do not share pools. A facility override changes where the lease comes from, not who the node trusts: a lease from a facility server verifies only if the vendor delegated to that server.

### 8.4 Identity token

The agent reads the workload identity token from a file (`AIRCHAIN_IDENTITY_TOKEN_FILE`; on Kubernetes, a projected service-account token with the licence server's issuer as audience) and re-reads it before every call, because the platform rotates it. The agent MUST NOT log identity tokens or leases in full.

### 8.5 Outcome forwarding

The node has no network path to the server and needs none. It spools outcomes as files in `outcomes/` (section 9.7). The agent posts them to `{base}/v1/leases/{lid}/outcomes`, grouped by the lease they name (or the current lease), removes each file once the server accepts it, and moves refused ones to `outcomes/rejected/`. Retryable failures leave the spool for the next round. The server's per-key counting makes a repeated post harmless.

### 8.6 Status: which server issued the lease

The runtime MUST show, in its status for each node instance (and each node inside a sub-chain instance) that runs on a lease, which licence server issued its current lease: the lease's `iss` and the URL the agent obtained it from, with the lease id (`lid`), the entitlement id (`eid`), and whether the lease is signed under a delegation. The agent reports these to the runtime after every acquire, renewal and release, and after a failed acquire. When no lease is held, the status says so and names the servers the agent tried and the last error. The prototype writes this as a JSON file beside the lease file; how a runtime collects it is the runtime's choice.

## 9. Node behaviour

### 9.1 Inputs and start

The node gives its SDK:

- the vendor root key set and its sequence number, compiled into the node;
- its app, equal to the manifest's `dsl.app`;
- its manifest's `onMissingLicense` and `dsl.defaultPolicy`, used where the lease is silent;
- the file and directory paths (default: the environment, then the defaults in section 8.1).

At start the SDK makes a nonce of at least 128 random bits for this process and publishes it at `AIRCHAIN_NODE_DIR/nonce`. The node then waits for a lease that echoes it (the prototype waits up to 30 seconds by default) and processes no media and writes no flow while it waits. With a valid lease it runs licensed; without one it applies `onMissingLicense`: `DEGRADE` runs its reduced mode, `STOP` stops.

Restart trade-off. A lease is good only for the process that published its nonce, so a stored or replayed lease is useless, and a restarted node needs a fresh lease from a reachable licence server. If none is reachable it applies `onMissingLicense` immediately; grace protects a running node, not a restarting one. Facilities SHOULD therefore declare `onMissingLicense: DEGRADE` where a degraded node is better than none, and SHOULD run two licence servers (an HA pair sharing state, or two servers with separate entitlements) listed as `fallback` in the facility policy.

### 9.2 Verification

A node verifies a lease without a network and without a clock. Steps, in order; any failure rejects the lease:

1. Parse the JWS. `alg` is `EdDSA`, `typ` is `airchain-lease+jwt`, every `crit` entry is understood.
2. If `dlg` is present: verify it with a root `delegation` key (`typ` `airchain-delegation+jwt`); its `app` equals the node's app; it carries `limits.maxLeaseTtlSeconds` (positive) and `limits.maxOfflineGraceSeconds` (zero or more); the lease `kid` equals `cnf.jwk.kid`. The lease's signing key is `cnf.jwk`. Otherwise the signing key is the root `lease` key the lease `kid` names.
3. Verify the lease signature with that key.
4. `aud` equals the node's app. `sub`, `lid`, `eid`, `jti` are present. `nonce` equals this process's nonce. `ttl` is positive and equals `exp − iat`. `idm` is not `dev` unless allowed.
5. If `dlg` is present: `eid` is in the delegation's `ent`; the lease's `exp` is not after the delegation's `exp`; `ent` is present; no lease dimension exceeds `limits.dimensions`. The effective TTL is the smaller of `ttl` and `limits.maxLeaseTtlSeconds`; the effective offline grace is at most `limits.maxOfflineGraceSeconds` (section 9.6).
6. If `ent` is present: verify it with a root `entitlement` key; its `jti` equals `eid` and its `app` the node's app; the lease's `exp` is not after its `exp`; if it has `boundTo`, that equals the lease `kid`; every lease dimension is named in it with `quantity` at most the entitlement's; every lease feature is listed in it.
7. Against the newest revocation list held: neither `lid`, `jti`, `eid`, the delegation's `jti` nor the signing `kid` is revoked.

Steps 4, 5 and 6 compare wall-clock claims only with one another. A newly read lease that fails verification does not replace a valid one already held. The node logs the failure.

### 9.3 Clocks

A node MUST NOT depend on the wall clock at all.

- Validity: when the node accepts a lease it notes the monotonic time. The lease is valid until the effective TTL has passed on the monotonic clock. A renewal restarts the count.
- Grace is measured on the monotonic clock from the moment the lease lapsed.
- The monotonic clock SHOULD keep counting while the host is suspended (`CLOCK_BOOTTIME` on Linux), so a suspend does not extend validity or grace.
- Setting the wall clock, in either direction, changes nothing for a node. Freshness comes from the nonce, not from timestamps.
- A node that knows TAI (from MXL, typically PTP-disciplined) SHOULD report it as evidence (section 9.8). It never feeds validity.

### 9.4 States

| State | Entered when | The node |
|---|---|---|
| `licensed` | It holds a valid lease with validity left. | Runs fully, within the lease's dimensions and features. |
| `grace` | The lease's validity ran out without a valid replacement, and less than `offlineGraceSeconds` of monotonic time has passed since. | Runs as licensed, with the last lease's grant. Logs a warning. |
| `degraded` | Grace is exhausted and `onGraceExhausted` is `DEGRADE`; or there was never a valid lease and `onMissingLicense` is `DEGRADE`. | Runs in its node-defined reduced mode. |
| `draining` | Grace is exhausted and `onGraceExhausted` is `DRAIN`. | Finishes in-flight work, accepts no new work, then exits. |
| `stopped` | Grace is exhausted and `onGraceExhausted` is `STOP`; or there was never a valid lease and `onMissingLicense` is `STOP`. | Stops the media function. It SHOULD exit, so the runtime sees it. |

- A valid lease arriving in any state returns the node to `licensed`.
- When the current lease, its entitlement, its delegation or its signing key is revoked, the node applies `onGraceExhausted` at once, without grace.
- A node SHOULD re-read its files at least every few seconds (the prototype SDK polls; once a second is enough).

### 9.5 What the node logs and exposes

- The node MUST log every state change, with the reason, and every rejected lease, revocation list or key-set update, with the reason. It MUST NOT log a lease in full.
- The node SHOULD expose its state as a metric (`0` licensed, `1` grace, `2` degraded, `3` draining, `4` stopped; the manifest declares it under `spec.health.metrics`) and SHOULD raise a health event on each change.
- The node MAY expose the lease id, entitlement id, issuer, effective TTL and validity left, the key-set sequence number, the effective policy and, in grace, the seconds remaining. It MUST NOT expose the workload identity token.

### 9.6 Effective policy

For each field: the lease's value, overridden as section 5.3 says when the lease carries an entitlement with a `policy`, then the node's manifest `dsl.defaultPolicy`, then `renewBeforeSeconds: 0`, `offlineGraceSeconds: 0`, `onGraceExhausted: STOP`. When the lease carries `dlg`, the resulting `offlineGraceSeconds` is then capped at the delegation's `limits.maxOfflineGraceSeconds`.

### 9.7 Reporting outcomes

A node reports a billable result with a name, a positive quantity and an idempotency key unique to that result (the prototype SDK: `acl_report_outcome`). The SDK writes it atomically as one JSON file `{ name, quantity, key, lid }` in `AIRCHAIN_NODE_DIR/outcomes/`, named after the key so that reporting the same key twice leaves one file. The node never waits for the server; the agent forwards (section 8.5).

### 9.8 Reporting observed time

A node MAY report its observed TAI every few seconds (the prototype SDK: `acl_observe_tai`, with source `ptp`, `system` or `unknown`). The SDK writes `{ tai, source }` atomically to `AIRCHAIN_NODE_DIR/tai.json`; the agent reads it before each acquire and renewal. The value is evidence for the vendor (section 7.7). The SDK MUST NOT use it for validity or grace.

## 10. Conformance

### 10.1 Licence servers

A conforming licence server MUST: implement the section 6.3 lease, outcome, revocation and key-set endpoints with the section 6.7 errors and section 6.8 idempotency; require and echo the nonce; verify workload identity tokens as section 6.2 says and keep dev mode off by default; verify every imported token against a pinned vendor key set as updated by key-set updates it accepted, and refuse older updates and lists (sections 2.7, 3.5, 6.9); import no delegation without `limits.maxLeaseTtlSeconds` and `limits.maxOfflineGraceSeconds`, and sign only within an entitlement's term, pool, dimensions and features and a delegation's terms and caps, with `exp − iat` equal to `ttl`, and include `dlg` and `ent` (sections 3.5, 4.2, 5.1); not use a superseded delegation (section 4.3); meter credit by monotonic elapsed time and honour `boundTo` (section 3.3); count outcomes once per key within caps (section 3.4); record node time evidence without acting on it (section 7.7); produce signed, hash-chained usage reports at the delegation's interval (section 7); and refuse to lease while its clock is behind vendor-signed time (section 7.6).

A conforming vendor renewal service MUST verify report chains and renew only as section 7.4 says, and SHOULD cross-check clock evidence as section 7.7 says. A vendor MUST NOT sign a delegation without `limits.maxLeaseTtlSeconds` and `limits.maxOfflineGraceSeconds` (section 4.2).

### 10.2 Runtime licence agents

A conforming agent MUST: run beside the node and follow its nonce (section 8.2); deliver files as section 8.1 says, atomically and in order; renew no later than `ttl − renewBeforeSeconds` after receipt; resolve servers by the precedence in section 8.3 and fail over only on network failure; report the issuing server of each lease to the runtime (section 8.6); send one `Idempotency-Key` per logical acquire; re-read the identity token before each call; forward outcomes as section 8.5 says; pass the node's latest observed TAI with acquire and renewal; and release on node stop or restart.

### 10.3 Node SDKs and nodes

A conforming SDK MUST: publish a fresh nonce per process (section 9.1); verify leases as section 9.2 says, offline, with the purpose rule of section 2.2, including rejecting a lease whose `ttl` differs from `exp − iat` and a delegation without both caps; read no wall clock and measure validity and grace on the monotonic clock (section 9.3); apply key-set updates as section 2.7 says; implement the section 9.4 states and transitions, including revocation and rollback protection; reload files when they change; spool outcomes as section 9.7 says; and reject `idm: dev` leases unless allowed. A conforming node MUST process no media and write no flow until it holds a valid lease, except in its degraded mode under `onMissingLicense: DEGRADE`; MUST apply its state as section 9.4 says; and MUST log as section 9.5 says.

### 10.4 Conformance table

Each implementation publishes one row, in its own documentation, from this template:

| Implementation | Role | Profile version | Identity methods | Modalities metered | Notes |
|---|---|---|---|---|---|
| `<name>` `<version>` | server, agent or SDK | `0.1` | for example `k8s-sa (RS256), spiffe-jwt, dev` | for example `time, perpetual, process, credit, outcome` | deviations |

## 11. Security considerations

- **Root key compromise.** A stolen `entitlement` or `delegation` key mints licences for every node that trusts it. Keep those keys offline; delegate to online servers; revoke a stolen key (`kind: key`) and rotate it out with a key-set update signed by a `keyset` key that was not stolen. A stolen `keyset` key is the worst case: it can replace the root set. Keep two `keyset` keys apart, offline, and treat their compromise as requiring a node release.
- **Delegated server misuse.** A delegated server can sign as many leases as its delegation allows. The node bounds each lease (the entitlement's dimensions and features, the delegation's per-lease caps and maximum TTL, the vendor's grace policy). The cap across instances is enforced by the server and audited from its reports (peak concurrency, credit, outcomes), and a vendor refuses renewal to a server whose reports are missing, broken or implausible. Because nodes read no clock, a node cannot tell that a delegation has expired: a modified server could keep issuing leases after its delegation lapsed. Short delegations, the required `maxLeaseTtlSeconds` and `maxOfflineGraceSeconds` caps, renewal on reports and the contract with the facility are the controls; nodes alone cannot close this.
- **Report integrity.** Reports are signed by a key the vendor bound, and hash-chained with sequence numbers, so a relay or a facility cannot drop, reorder or alter a report without detection. A server can under-report while it writes them; reports make that a signed statement the facility is accountable for, and peak and denial counters make inconsistencies visible.
- **Replay and lease theft.** A lease names one process's nonce, so it is useless to any other process, including the same node after a restart. The nonce is random and made at process start, so no lease can be obtained for it in advance. Within one process, a lease is valid for its TTL. The identity token's audience binds it to one server.
- **Clock tampering.** Nodes read no wall clock, so changing it does nothing to them. Node TAI is evidence the facility could forge (it controls PTP), so it only ever informs the vendor's renewal decision; agreement between independent clocks (node TAI, server wall, server monotonic, vendor receipt) is what makes rollback visible. Servers refuse to lease with a clock behind vendor-signed time and report wall time beside monotonic counters, so rollback and skew show up at the vendor. Credit is charged by monotonic elapsed time, so a wall-clock jump neither charges nor spares credit; time a server was not running is not charged.
- **Credit double spend.** A credit entitlement is bound to one server key, and the server commits credit to live leases before it grants them. Two servers cannot spend one balance.
- **Revocation.** Revocation is only as fast as delivery. Online facilities get it with every lease response; air-gapped ones with every bundle. A revoked delegation or entitlement stops nodes at once, without grace, when the list arrives. Rollback to an older list or key set is refused.
- **Algorithm and type confusion.** Only `EdDSA`; `typ` and `airchain_purpose` are checked, so a token of one kind cannot pass as another; unknown `crit` is rejected.
- **Development identity.** A shared secret identifies nothing. Dev leases are marked and rejected by default.
- **Privacy of usage data.** Usage reports and logs name workloads, instances and times. A facility running its own server decides with the vendor what reports contain beyond this profile's minimum; a hosted service MUST state what it keeps and for how long. Reports SHOULD carry pseudonymous workload identities when the vendor does not need real ones. Leases carry no personal data beyond the workload identity.
- **Availability.** A running node that cannot reach any server runs for its lease's TTL plus `offlineGraceSeconds`. A restarting node needs a reachable server (section 9.1). Vendors set grace with outages in mind; facilities run two servers.

## 12. Deployments (non-normative)

### 12.1 Vendor-hosted or hosted service

The vendor (or a licensing service on its behalf) runs a licence server at the URL its manifests name in `dsl.controlPlane`, the default when no facility policy names another (section 8.3). The server signs with a delegated key; the vendor's root keys stay offline. Customers' entitlements are imported as they are sold. Agents in customers' clusters reach the server over the internet; each cluster's service-account issuer is registered with the server so its identity tokens verify. Pools float across all of a customer's sites. The server's usage reports go straight to the vendor.

### 12.2 Facility licence server

A large facility runs its own licence server inside its network, for every vendor that supports delegation. It generates a `lease` key and a `usage` key, sends the vendor the public keys, and receives a bundle: its entitlements, a delegation with caps for its keys, key-set updates and the current revocation list. It pins each vendor's root key set and imports the bundle. Its facility policy routes each vendor's apps to its server, with a second server as fallback. Nodes still trust only their vendor. The server signs a usage report daily; the facility's relay uploads them, and the vendor renews the delegation.

### 12.3 Air-gapped facility

As 12.2, with `allowPublisherControlPlane: false`. A relay host outside the gap exchanges files: report bundles go out, bundles with renewed delegations, revocation lists, key-set updates and credit top-ups come in. The relay is untrusted (section 7.5). With 30-day delegations and daily reports, a weekly or monthly exchange is enough. Nothing in production reaches the internet; nothing at run time needs the registry or the vendor.

## 13. Limits of this draft

1. **Reports are signed and not encrypted.** A relay that carries a report can read it.
2. **No scheme for pseudonymous workload identities.** Section 11 recommends them in reports; this profile does not define how one is derived.
3. **A node cannot check a delegation's expiry without a clock**, and a node reads none (section 9.3). There is no signed time attestation.
4. **Time a lease was held while its server was down is not charged** (section 3.3).
5. **The TAI to UTC cross-check uses a fixed 37 seconds** (section 7.7). A node does not report the offset it uses.
6. **An online renewal service holds a `delegation` key** (section 2.5). There is no narrower key purpose for renewal alone.
