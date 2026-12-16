# airchain CLI

The `airchain` command-line client for airchain registries and the
documents they hold. It works against any registry that implements
[`docs/spec/registry-api.md`](../docs/spec/registry-api.md).

This is the CLI for the unreleased Draft 0.1 spec. It has two offline
commands (`validate`, `inspect`), four registry commands (`search`,
`pull`, `login`, `publish`) and `preview`, which shows a live MXL flow
in a window. The wire contract
of the registry commands is
[`docs/spec/registry-api.md`](../docs/spec/registry-api.md).

## Document kinds

An airchain document declares its `kind`. The commands that read a
document take these kinds:

| Command | `Node` (node manifest) | `Subchain` (sub-chain document) | `Airchain` (airchain file) |
|---|---|---|---|
| `validate` | yes | yes | yes |
| `validate --quality` | node gates | sub-chain gates | airchain gates |
| `inspect` | yes | refused | yes |
| `publish` | yes | yes | yes |
| `pull` | yes | yes | yes |

A registry publishes node manifests, sub-chains and airchains under one
`<publisher>/<name>` namespace and through the same endpoints
(registry-api.md §5.7, "Graph documents: sub-chains and airchains"). A
name keeps the kind of its first version: it is a node, a sub-chain or
an airchain, and only one of them. `validate` fails a document of any
other kind, and `publish` and `inspect` refuse it. `search` reads no
document: it sends a query to the registry and prints the hits.

## Install

From a checkout of this repo:

```sh
cd cli
make install     # go install with -X main.version ldflags baked in
```

Or directly via `go install`:

```sh
go install github.com/AirChainLive/airchain/cli/cmd/airchain@latest
```

To build a local binary (drops it at `cli/bin/airchain`):

```sh
cd cli
make build
```

## Commands

A command that fails prints the reason on stderr and exits non-zero:
`1` for a failure, `2` for something this CLI does not implement or
cannot run (`login --device-flow`, `preview` without its tools).

### `airchain validate <file>`

Parses an airchain document and validates it against the JSON Schema
for its `kind`:

| `kind` | File | Schema |
|---|---|---|
| `Node` | `.manifest.airchain.yaml` | `docs/spec/node-manifest.schema.json` |
| `Airchain` | `.airchain` | `docs/spec/airchain-spec.schema.json` |
| `Subchain` | `.subchain.airchain.yaml` | `docs/spec/subchain.schema.json` |

The draft spec has one version: a document declares
`metadata.manifestVersion: "0.1"` (quoted; an unquoted `0.1` is a YAML
float and gets its own message), and any other value is refused with
`unsupported metadata.manifestVersion "..."`. Prints a clean pass/fail
line and, on failure, every issue with a YAML line/column pointer.

```sh
$ airchain validate catalog/example/test-pattern.manifest.airchain.yaml
✓ valid: catalog/example/test-pattern.manifest.airchain.yaml

$ airchain validate docs/spec/examples/studio-b.airchain
✓ valid: docs/spec/examples/studio-b.airchain

$ airchain validate docs/spec/examples/source-conditioning.subchain.airchain.yaml
✓ valid: docs/spec/examples/source-conditioning.subchain.airchain.yaml

$ airchain validate cli/testdata/invalid/missing-name.yaml
✗ invalid: cli/testdata/invalid/missing-name.yaml
  line 5, col 3: /metadata — missing properties: 'name', 'manifestVersion', 'ref'
  line 8, col 3: /spec — missing properties: 'integrations'
  line 8, col 3: /spec — missing properties: 'outputs'
error: manifest failed validation
```

For an airchain file or sub-chain this is the schema check only: the
referenced node manifests are not resolved, so the validation rules
that need them (`docs/spec/airchain-spec.md` Part 5) are not checked.

The three schemas are built into the CLI, as copies of the files in
`docs/spec` (kept in `cli/internal/validate/schemas/`; a test fails
when a copy differs), so `airchain validate` works in any directory,
from an installed binary. Override with `--schema-path` to validate
against one specific schema file, whatever the document's kind.

**Quality gates.** `--quality` also runs the publish-time quality gates
(registry-api.md §10) on the three kinds a registry publishes. An error
fails the command. A warning is advisory, unless `--strict` is passed
with `--quality`.

| `kind` | Errors | Warnings |
|---|---|---|
| `Node` | `description_too_short`, `displayName_trivial`, `license_not_set`, `commercial_license_no_contact`, `image_ref_mutable_tag`, `health_no_endpoints` | `no_examples`, `no_homepage_url`, `no_tags`, `no_long_description`, `displayName_matches_name`, `no_health_block`, `license_string_form` |
| `Subchain` | `description_too_short`, `displayName_trivial` | `no_homepage_url`, `no_tags`, `no_long_description`, `displayName_matches_name`, `subchain_unpinned_ref` |
| `Airchain` | `description_too_short` | `no_homepage_url`, `no_tags`, `airchain_unpinned_ref` |

A sub-chain is not a container and has no licence posture, health or
examples of its own, so the gates on the licence, images, health and
`examples` do not apply to it. `displayName_trivial`,
`displayName_matches_name` and `no_long_description` read its `spec.ui`.
An airchain has none of those
and no `spec.ui` either: its gates read `metadata` and its refs. A
licence belongs to a media function, so the three licence gates read a
node manifest only.

`subchain_unpinned_ref` warns once for each inner node ref and each
nested sub-chain ref whose version specifier is wider than a patch
range. An exact version (`2.0.1`), a tilde range (`~1.2.0`, `~1.2`) and
a patch wildcard (`0.3.x`) pass. A caret range (`^1.2.0`), `latest`, a
tilde range on a major version alone (`~1`) and a wider wildcard
(`1.x`, `*`) get the warning. A `localhost://<name>` ref has no
specifier and is not checked.

`airchain_unpinned_ref` warns once for each node ref and each sub-chain
ref of an airchain that is not an exact version: in `spec.nodes`, in
`spec.subchains` and inside every local definition
(`spec.definitions.subchains`). A shared airchain is meant to reproduce,
so the gate is stricter than the sub-chain's. Only an exact version
(`2.0.1`, `2.0.1-rc.1`) passes. A caret or tilde range, a wildcard and
`latest` get the warning, and so does a `localhost://<name>` ref, which
no registry resolves. A `local:<name>` ref names a definition in the
same file and is not checked.

```sh
$ airchain validate --quality ./camera-conditioning.subchain.airchain.yaml
✓ valid: ./camera-conditioning.subchain.airchain.yaml
⚠ subchain_unpinned_ref — spec.nodes[1].ref "acme/reframer@^2.0.0" has a version specifier wider than a patch range, so the sub-chain can expand differently over time; pin an exact version or a patch range (for example ~1.2.0)

$ airchain validate --quality catalog/example/quickstart.airchain
✓ valid: catalog/example/quickstart.airchain

$ airchain validate --quality ./studio-d.airchain
✓ valid: ./studio-d.airchain
⚠ airchain_unpinned_ref — spec.nodes[2].ref "acme/vision-switcher@^3.0.0" is not an exact version, so the airchain can run different nodes at another site or at another time; pin an exact version (for example 1.2.0)
```

**Airchain metadata.** A registry requires `metadata.publisher`,
`metadata.version` and `metadata.description` on a published airchain
(registry-api.md §5.7). The chain schema leaves them optional, because
a file that is never published needs none of them, so plain `validate`
accepts a file without them. With `--quality`, the command checks them
before the gates. A file that lacks one fails the command, and the
gates are not run:

```sh
$ airchain validate --quality ./rehearsal.airchain
✓ valid: ./rehearsal.airchain
✗ missing publish metadata: ./rehearsal.airchain
  /metadata/publisher — a registry requires metadata.publisher on a published airchain
  /metadata/description — a registry requires metadata.description on a published airchain
error: airchain file lacks metadata a registry requires on a published airchain
```

**Exit codes:** `0` valid, and no quality error when `--quality` is
set. `1` invalid (parse, schema or unsupported-version error), with
`--quality` an airchain that lacks metadata a registry requires, a
quality error, or a quality warning with `--strict`.

### `airchain inspect <file-or-ref>`

Renders a human-readable summary of a node manifest or of an airchain
file. Accepts either a file path or a `publisher/name` ref resolved
against a local catalog directory.

For a node manifest: display name, role,
inputs/outputs, config params, integrations, entitlement
(`entitlement.model` with `onMissingLicense`), `requires`,
`runtimePackages`, sidecar containers and `externalServices` when
declared, and health metric counts. A port that
needs an MXL SDK extension shows it beside its media type.

For an airchain file: its name, version and publisher, the nodes and
the sub-chain instances with their refs, the local definitions, the
connections, the open inputs, the parameters with their defaults, and
the secrets it names, with what uses each and what each is for.
Inspect resolves no ref: it prints what the file says.

```sh
$ airchain inspect catalog/example/test-pattern.manifest.airchain.yaml
$ airchain inspect example/file-record            # uses ./catalog
$ airchain inspect acme/compositor --catalog-dir ~/manifests

$ airchain inspect catalog/example/quickstart.airchain
quickstart
  ref:        example/quickstart@0.1.0
  source:     catalog/example/quickstart.airchain
  kind:       Airchain
  publisher:  example
  apiVersion: airchain.io/v1
  manifest:   v0.1
  homepage:   https://github.com/AirChainLive/airchain/tree/main/examples/quickstart

The airchain quickstart as a file: a test pattern with a tone, written to
MXL as one video flow and one audio flow, and recorded to one MP4 file. It
needs no outside signal, no secret and no licence, so it runs wherever it is
imported.

Nodes: 2
  - Test Pattern (test-pattern) — example/test-pattern@0.1.0
  - Recorder (file-record) — example/file-record@0.1.0
Sub-chain instances: 0
Connections: 2
  - test-pattern.video_out → file-record.video_in
  - test-pattern.audio_out → file-record.audio_in
Open inputs: 0
Parameters: 0
Secrets: 0

Tags: quickstart, demo, test-pattern, record, mxl

$ airchain inspect example/quickstart             # the same file, by ref
```

Refs resolve under `./catalog` when it exists, as
`<publisher>/<name>.manifest.airchain.yaml` for a node manifest and
`<publisher>/<name>.airchain` for an airchain file; otherwise pass
`--catalog-dir <path>`. In the airchain repo that is the open reference
set; vendor documents come from a registry (`airchain pull`).

Given a sub-chain, inspect prints no summary and exits `1`:

```sh
$ airchain inspect docs/spec/examples/source-conditioning.subchain.airchain.yaml
error: inspect renders node manifests (kind: Node) and airchain files (kind: Airchain), and docs/spec/examples/source-conditioning.subchain.airchain.yaml is kind Subchain; run `airchain validate` to check a document of that kind
```

### `airchain search <query>`

Sends the query to `/api/v1/search` (registry-api.md §4.6) and prints
one row per hit: ref, kind, latest version and description, trimmed to
60 columns. It searches nodes, sub-chains and airchains, and `KIND` says
which one a hit is.

```sh
$ airchain search pattern
REF                   KIND      VERSION  DESCRIPTION
example/test-pattern  Node      0.1.0    Synthetic test signal generator → MXL. Where the quickstart…
example/quickstart    Airchain  0.1.0    The airchain quickstart as a file: a test pattern with a to…

$ airchain search pattern --kind Airchain       # one kind only: Node, Subchain or Airchain
REF                 KIND      VERSION  DESCRIPTION
example/quickstart  Airchain  0.1.0    The airchain quickstart as a file: a test pattern with a to…

$ airchain search pattern --limit 1             # page size, 1 to 50, default 20
REF                   KIND  VERSION  DESCRIPTION
example/test-pattern  Node  0.1.0    Synthetic test signal generator → MXL. Where the quickstart…

More results: run the same command with --offset 1
```

`--offset` is the number of hits to skip, 0 to 10000. When a further
page exists, the line after the table gives the `--offset` to ask for
next. `VERSION` is the highest version that is not yanked, or `-` when
the registry gives none. `--json` prints the registry's answer
unchanged.

If the registry answers `404` for `/v1/search`, the CLI asks its node
list, `GET /v1/nodes` (§4.1), with the same query, `--kind` and
`--limit`, and says so on stderr. The node list matches the query as one
substring, reads no inline filters, puts the newest first and takes no
offset, so `--offset` fails there. Pass `--no-fallback` to fail on the
`404` instead.

### `airchain pull <publisher>/<name>[@<version>]`

Fetches a node manifest, a sub-chain document or an airchain file.
Resolves the ref via `/api/v1/resolve` (for `@latest` or a range), then
fetches the document via
`/api/v1/nodes/{publisher}/{name}@{version}/manifest.yaml` per spec
§4.4. A sub-chain and an airchain come from the same two endpoints as a
node manifest. The document goes to stdout, or to a file with `-o`. A
line on stderr names what was fetched and its kind.

```sh
$ airchain pull acme/compositor                 # shorthand for @latest
$ airchain pull acme/compositor@0.1.1           # exact version
$ airchain pull acme/compositor@^0.1            # semver range
$ airchain pull acme/compositor@0.1.1 -o ./compositor.yaml

$ airchain pull acme/camera-conditioning@^0.1.0 -o ./camera-conditioning.subchain.airchain.yaml
fetched acme/camera-conditioning@0.1.0 (kind=Subchain, schema=0.1, 1233 bytes)
wrote ./camera-conditioning.subchain.airchain.yaml

$ airchain pull example/quickstart@0.1.0 -o ./quickstart.airchain
fetched example/quickstart@0.1.0 (kind=Airchain, schema=0.1, 2798 bytes)
wrote ./quickstart.airchain
```

A pulled airchain is the file its publisher wrote, ready to import. No
file refers to an airchain by ref: `pull` is how a person gets one.

A range or `@latest` never resolves to a yanked version; an exact pin
still fetches one (registry-api.md §5.3). An exact pin to a version its
publisher deleted fails with `410 VERSION_DELETED`. A deprecated node is
a newer version whose manifest carries `metadata.deprecated`, which
`inspect` shows.

The fetched document is validated against the built-in schema for its
own kind before write (see `validate`): `node-manifest.schema.json` for
`Node`, `subchain.schema.json` for `Subchain` and
`airchain-spec.schema.json` for `Airchain`. A document of any
other kind is refused. Override the schema with `--schema-path`, or skip
the check with `--no-validate`.

When the ref was resolved, two fields of the resolve response are
checked against the fetched document, with or without `--no-validate`:
`manifest_digest` must be the manifest digest of the fetched document,
and `kind` must be the document's kind. An exact version is fetched
without a resolve, so neither check runs for it.

Pull sends the token that `airchain login` stored for the registry, when
there is one. A private document answers `404` to everyone but the
publisher's members and the people the publisher gave access
(registry-api.md §2.1).

**Licence label.** Pull prints a node manifest's `metadata.license.kind`
on stderr. It is a label, and never stops a pull:

| Kind | What pull prints |
|---|---|
| `free` | `License: Free`, with the summary and the terms. |
| `commercial` | `License: Commercial`, with the summary and the terms, that use needs an agreement with the publisher, and the publisher's contact from `metadata.license.contact`. |
| `unspecified`, or no `metadata.license` | `License: Unspecified`, that the node is to be treated as commercial, and the contact. |
| SPDX string | As `unspecified`, with the source licence named: an SPDX identifier says nothing about who may use the node. |

```sh
$ airchain pull acme/transcription@1.0.0 -o ./transcription.yaml
fetched acme/transcription@1.0.0 (kind=Node, schema=0.1, 4210 bytes)
License: Commercial — Per-channel licence for live transcription. (terms https://acme.example/terms)
  use needs an agreement with the publisher
  contact: sales@acme.example
wrote ./transcription.yaml
```

A licence belongs to a media function. A sub-chain document and an
airchain file carry none, and pull prints no label for one. Each node the
document names carries its own licence.

Pull fetches the manifest and not the image. A container engine pulls the
image, with the same token:

```sh
$ docker login registry.example
Username: alice
Password: <a token with the read scope>
$ docker pull registry.example/acme/transcription:1.0.0
```

The registry ignores the username. An image whose `downloads` is
`public`, of a node anyone can see, needs no login (registry-api.md
§12.1). A server, for example a Kubernetes cluster with an image-pull
secret, uses a `read` token that its owner created in their own account
(registry-api.md §12.2).

### `airchain login [--registry <url>]`

Saves a Personal Access Token (PAT) for the configured registry into
`~/.config/airchain/credentials.toml` (mode 0600), keyed by registry
host. Validates the token via `/api/v1/me` per spec §6 unless
`--no-validate` is passed. The token is read from stdin, or from
`--token`. Create the token on the registry first; how
you sign in to a registry's pages is that registry's choice. A token with
the `read` scope is enough to search and pull; publishing needs
`publish:write` (registry-api.md §3.2).

```sh
$ airchain login --registry https://registry.example
Personal access token for registry.example: <pasted>
✓ authenticated as alice on registry.example
saved credentials to /Users/alice/.config/airchain/credentials.toml (mode 0600)
```

The name is `github_login` in the response. For a registry whose
response has none, the line is `✓ token validated on <host>`.

Path resolution: `$AIRCHAIN_CREDENTIALS` → `$XDG_CONFIG_HOME/airchain/`
→ `~/.config/airchain/credentials.toml`.

`--device-flow` is reserved: the registry API (§3) defines PATs for
programmatic clients and leaves interactive sign-in to each registry,
so device flow is not implemented. Run with `--device-flow` to get a
clear "not implemented" message and exit code `2`.

### `airchain publish <file>`

Publishes a node manifest (`kind: Node`), a sub-chain document
(`kind: Subchain`) or an airchain file (`kind: Airchain`). Validates the
document locally against the schema for its kind (see `validate`), runs
the publish-time quality gates for that kind, then POSTs the file's
bytes to `/api/v1/nodes/{publisher}/{name}/versions` per spec §5.1. A
sub-chain and an airchain go to the same endpoint as a node manifest,
with the same headers: the `kind` in the document tells the registry
which one it is. A document of any other kind is refused.
Publisher and name default to `metadata.publisher` /
`metadata.name` in the document; override with `--publisher` / `--node`.
The `X-Airchain-Schema-Version` header is `0.1`, the only version the
draft spec defines.

`--private` creates it private with its first version, in a publisher
that is public: outsiders get a `404` for its page, manifest and image
(registry-api.md §2.1). On a later version of a public one the registry
refuses the flag, and nothing is published.

```sh
$ airchain publish ./r128-meter.manifest.airchain.yaml
publishing acme/r128-meter@0.1.1 to https://registry.example ...
✓ published acme/r128-meter@0.1.1
  manifest: https://registry.example/api/v1/nodes/acme/r128-meter@0.1.1/manifest.yaml
  digest:   sha256:abc123…

$ airchain publish ./camera-conditioning.subchain.airchain.yaml
publishing acme/camera-conditioning@0.1.0 to https://registry.example ...
✓ published acme/camera-conditioning@0.1.0
  manifest: https://registry.example/api/v1/nodes/acme/camera-conditioning@0.1.0/manifest.yaml
  digest:   sha256:1de2b8…

$ airchain publish ./camera-conditioning.subchain.airchain.yaml --dry-run
DRY RUN — would POST to https://registry.example/api/v1/nodes/acme/camera-conditioning/versions
  metadata.version: 0.1.0
  X-Airchain-Schema-Version: 0.1
  Content-Type: application/yaml
  body bytes: 1233

$ airchain publish ./studio-c.airchain
publishing acme/studio-c@1.2.0 to https://registry.example ...
✓ published acme/studio-c@1.2.0
  manifest: https://registry.example/api/v1/nodes/acme/studio-c@1.2.0/manifest.yaml
  digest:   sha256:7c41e9…

$ airchain publish catalog/example/quickstart.airchain --dry-run
DRY RUN — would POST to https://registry.example/api/v1/nodes/example/quickstart/versions
  metadata.version: 0.1.0
  X-Airchain-Schema-Version: 0.1
  Content-Type: application/yaml
  body bytes: 2798
```

`--dry-run` validates, runs the quality gates and prints what would be
sent, without contacting the registry. It works the same way for every
kind.

The quality gates are the ones `validate --quality` runs. An error
stops the command before any request. A warning is printed and the
publish goes on; `--strict` turns a warning into a refusal.
`--no-quality` skips the local gates (a registry still applies its own).

A registry requires `metadata.publisher`, `metadata.version` and
`metadata.description` on a published airchain, and the chain schema
leaves them optional. Publish checks them after the schema and refuses
a file that lacks one before any request. The check is validation, not
a quality gate: `--no-quality` does not skip it.

```sh
$ airchain publish ./rehearsal.airchain --dry-run
✗ missing publish metadata: ./rehearsal.airchain
  /metadata/publisher — a registry requires metadata.publisher on a published airchain
  /metadata/description — a registry requires metadata.description on a published airchain
error: airchain file lacks metadata a registry requires on a published airchain; refusing to publish
```

The CLI computes the manifest digest of the file it sent and warns when
the registry's `manifest_digest` differs.

A new publisher is `private`: a document published under it is visible to
the publisher's members and to the people it gave access, and
answers `404` to everyone else. The CLI has no command for this setting.
An admin of the publisher makes it public through the registry API
(registry-api.md §5.6), with a token that has the `org:admin` scope:

```sh
$ curl -X PATCH https://registry.example/api/v1/publishers/acme \
    -H "Authorization: Bearer $PAT" \
    -H "Content-Type: application/json" \
    -d '{"visibility": "public"}'
```

A registry refuses a `commercial` node from a publisher that is not
verified (registry-api.md §11). On `409 Conflict` (version collision)
the CLI surfaces a "bump your manifest version" hint. On a `409` that
carries `KIND_MISMATCH` the name is already published as another kind,
and the CLI says to publish under another name. On
`422 Unprocessable Entity` (server-side schema failure) the per-field
details are printed verbatim.

### `airchain preview [flow-id]`

Opens a native GStreamer window that shows a live MXL flow, or plays an
audio flow with `--audio` (`--audio-out` is an alias). `--list` lists
the flows in the MXL domain instead.

```sh
$ airchain preview --list
$ airchain preview 5fbec3b1-1b0f-417d-9059-8b94a47197ed
$ airchain preview --audio b3bb5be7-9fe9-4324-a5bb-4c70e1084449
$ airchain preview --domain /tmp/my-domain <flow-id>
```

Close the window or press Ctrl-C to end the preview. Both exit `0`.

The command shells out to `gst-launch-1.0` with the `gst-mxl-rs` plugin
of the dmf-mxl/mxl project, and to `mxl-info` for `--list`. Both are
found on `PATH`. When one is missing, the CLI prints where to get it
and exits `2`.

MXL domain resolution: `--domain` → `$MXL_DOMAIN` →
`~/.airchain/mxl-domain` (a file holding a path) → `/dev/shm/mxl` when
`/dev/shm` exists → `/tmp/mxl`.

### Configuration

The registry a command talks to is the first of these that is set:

| Source | Purpose | Default |
|---|---|---|
| `--registry <url>` flag | per-invocation override | none |
| `$AIRCHAIN_REGISTRY_URL` env | shell-session default | none |
| (built-in) | the public registry | `https://airchain.live` |

No configuration file sets the registry. `credentials.toml` holds a
token per registry host, and a command uses the token saved for the
host it talks to.

Plain `http://` to non-loopback hosts is rejected by default (spec §1
mandates HTTPS in production). Pass `--insecure` to opt in.

## Development

```sh
cd cli
make test            # full suite
make cover           # writes coverage.out, prints total
make build           # bin/airchain
make fmt vet         # housekeeping
```

Run `go test ./internal/inspect/... -update` after intentional
rendering changes to refresh the golden fixtures.

## Layout

```text
cli/
  cmd/airchain/main.go          # binary entry point
  internal/cli/                 # cobra command wiring + exit codes
  internal/validate/            # schema-aware validator, one schema per kind
  internal/quality/             # publish-time quality gates, per kind
  internal/inspect/             # human-readable node manifest and airchain file renderer
  internal/catalog/             # local ref resolver (node manifests and airchain files)
  internal/manifest/            # permissive typed manifest model
  internal/manifestdigest/      # canonical form and manifest digest
  internal/registry/            # HTTP client for the registry API
  internal/credentials/         # ~/.config/airchain/credentials.toml store
  testdata/                     # valid, invalid and conformance fixtures
  Makefile
  README.md
```
