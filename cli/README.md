# airchain CLI

The `airchain` command-line client for the airchain node registry
and manifest format.

This is the CLI for the unreleased Draft 0.1 spec. It ships —
two offline commands (`validate`, `inspect`) plus four registry-aware
commands (`search`, `pull`, `login`, `publish`), and a
`license` family (`accept`, `list`, `revoke`, `verify`) that gates
commercial-node pulls. The wire contract is documented in
[`docs/spec/registry-api.md`](../docs/spec/registry-api.md).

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

### `airchain validate <file>`

Parses a `.manifest.airchain.yaml` (or `.airchain`) file and validates
it against the Node Manifest JSON Schema,
`docs/spec/node-manifest.schema.json`. The draft spec has one version:
a manifest declares `metadata.manifestVersion: "0.1"` (quoted; an
unquoted `0.1` is a YAML float and gets its own message), and any other
value is refused with `unsupported metadata.manifestVersion "..."`.
Prints a clean pass/fail line and, on failure, every issue with a YAML
line/column pointer.

```sh
$ airchain validate catalog/mxl-examples/test-pattern.manifest.airchain.yaml
✓ valid: catalog/mxl-examples/test-pattern.manifest.airchain.yaml

$ airchain validate cli/testdata/invalid/missing-name.yaml
✗ invalid: cli/testdata/invalid/missing-name.yaml
  line 5, col 3: /metadata — missing properties: 'name'
```

The schema is auto-discovered by walking up from the working directory,
then from the manifest's directory, looking for
`docs/spec/node-manifest.schema.json`, so `airchain validate` works from
anywhere inside the repo. Override with `--schema-path` to validate
against a specific schema file.

**Exit codes:** `0` valid, `1` invalid (parse, schema or
unsupported-version error).

### `airchain inspect <file-or-ref>`

Renders a human-readable summary of a manifest: display name, role,
inputs/outputs, config params, integrations, entitlement
(`entitlement.model` with `onMissingLicense`), `requires` and
`runtimePackages` when declared, and health metric counts. A port that
needs an MXL SDK extension shows it beside its media type. Accepts either a file path or a
`publisher/node` ref resolved against a local catalog directory.

```sh
$ airchain inspect catalog/mxl-examples/test-pattern.manifest.airchain.yaml
$ airchain inspect mxl-examples/file-record            # uses ./catalog
$ airchain inspect acme/compositor --catalog-dir ~/manifests
```

Refs resolve under `./catalog` (as `<publisher>/<node>.manifest.airchain.yaml`)
when it exists; otherwise pass `--catalog-dir <path>`. In the airchain
repo that is the open reference set; vendor manifests come from a
registry (`airchain pull`).

### `airchain search <query>`

Calls `/api/v1/search?q=<query>` per spec §4.6 and prints a fixed-width
table (publisher/name, latest version, description trimmed to 60
columns). Pass `--json` for raw output.

```sh
$ airchain search compositor
REF                  VERSION  DESCRIPTION
acme/compositor      0.1.1    GPU-accelerated multi-source video compositor with motion…
```

If the registry hasn't deployed `/v1/search` yet, the CLI auto-falls
back to `GET /v1/nodes` with client-side substring filtering on
name/description/tags. Pass `--no-fallback` to disable.

### `airchain pull <publisher>/<node>[@<version>]`

Resolves a ref via `/api/v1/resolve` (when the version is omitted or a
range), then fetches the manifest via
`/api/v1/nodes/{publisher}/{name}@{version}/manifest.yaml` per spec §4.4.

```sh
$ airchain pull acme/compositor                 # latest stable
$ airchain pull acme/compositor@0.1.1           # exact version
$ airchain pull acme/compositor@^0.1            # semver range
$ airchain pull acme/compositor@0.1.1 -o ./compositor.yaml
```

The fetched manifest is validated against the local schema
(`docs/spec/node-manifest.schema.json`) before write (override with `--schema-path`, skip with `--no-validate`).

**License enforcement** (`metadata.license.kind`):

| Kind | Behavior |
|---|---|
| `free` | pulled without prompts; prints "License: Free" |
| `commercial` | requires `--license-token <token>` (one-shot, not stored) **or** a stored license that covers `(publisher, name)` via `airchain license accept`. Hard error otherwise — the publisher contact is surfaced from `metadata.license.contact`. |
| `unspecified` | **locked**: treated exactly like `commercial`, so a token is required. An undeclared posture never leaks a commercial node. |
| absent | **locked** as well: the registry reads a missing `metadata.license` as `unspecified` and gates the pull, so the CLI matches it rather than passing locally and failing with a registry 401. `--strict-license` has no effect here (it only escalates an unknown `kind` to a hard error). |
| SPDX string | treated as free — open-source identifiers don't gate. |

When a license token is in play, pull also sets it as the `Authorization: Bearer`
for the manifest fetch — that triggers the registry's visibility-filter
expansion so private commercial manifests come back to the holder.

### `airchain license accept <token>`

Verifies the plaintext token via `POST /api/v1/license/verify` and persists it
to `~/.config/airchain/licenses.toml` (mode 0600). Also mirrors the token into
`~/.docker/config.json` for the registry hostname so subsequent `docker pull`
and `docker compose` image pulls work against a registry that serves the
OCI proxy.

```sh
$ airchain license accept airchain_lic_xxxxxxxxxxxxxxxxxxxx
Stored license: scope=publisher publisher=acme expires=2027-04-26
You can now `airchain pull acme/<name>` for nodes covered by this license.
```

### `airchain license list`

Pretty-prints stored licenses. Pass `--remote` to also fetch
`/api/v1/me/licenses` (requires `airchain login`); `--json` emits
`{local: [...], remote: [...]}` for scripting.

### `airchain license revoke <prefix>`

Removes the matching license from the local store and clears the matching
`~/.docker/config.json` entry when no other licenses remain for that
registry. **Local only** — the token remains valid on the server until the
publisher revokes it via the website.

### `airchain license verify <token>`

One-shot verification. Doesn't store anything. Pass `--node <publisher>/<name>`
to scope-check the token against a specific ref.

### `airchain login [--registry <url>]`

Saves a Personal Access Token (PAT) for the configured registry into
`~/.config/airchain/credentials.toml` (mode 0600), keyed by registry
host. Validates the token via `/api/v1/me` per spec §6 unless
`--no-validate` is passed.

```sh
$ airchain login --registry https://airchain.live
Personal access token for airchain.live: <pasted>
✓ authenticated as alice on airchain.live
saved credentials to /Users/alice/.config/airchain/credentials.toml (mode 0600)
```

Path resolution: `$AIRCHAIN_CREDENTIALS` → `$XDG_CONFIG_HOME/airchain/`
→ `~/.config/airchain/` → `~/.airchain/` (macOS fallback).

`--device-flow` is reserved per spec §3.2 — the spec covers OAuth
(interactive, browser-based) and PAT only, so device flow is not
implemented yet. Run with `--device-flow` to get a clear "not
implemented" message.

### `airchain publish <manifest-file>`

Validates the manifest locally against the Node Manifest schema (see
`validate`), runs the publish-time quality gates,
then POSTs it to `/api/v1/nodes/{publisher}/{name}/versions` per spec
§5.1. Publisher and node default to `metadata.publisher` /
`metadata.name` in the manifest; override with `--publisher` / `--node`.
The `X-Airchain-Schema-Version` header is `0.1`, the only version the
draft spec defines.

```sh
$ airchain publish ./r128-meter.manifest.airchain.yaml
publishing acme/r128-meter@0.1.1 to https://airchain.live ...
✓ published acme/r128-meter@0.1.1
  manifest: https://airchain.live/api/v1/nodes/acme/r128-meter@0.1.1/manifest.yaml
  sha256:   abc123…

$ airchain publish ./broken.yaml --dry-run     # validate locally + show what would be sent
```

On `409 Conflict` (version collision) the CLI surfaces a "bump your
manifest version" hint. On `422 Unprocessable Entity` (server-side
schema failure) the per-field details are printed verbatim.

### Configuration

| Source | Purpose | Default |
|---|---|---|
| `--registry <url>` flag | per-invocation override | — |
| `$AIRCHAIN_REGISTRY_URL` env | shell-session default | — |
| (built-in) | local docker-compose review surface | `http://localhost:3000` |

Plain `http://` to non-loopback hosts is rejected by default (spec §1
mandates HTTPS in production). Pass `--insecure` to opt in.

## Development

```sh
cd cli
make test            # full suite (~80 tests)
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
  internal/validate/            # schema-aware validator
  internal/inspect/             # human-readable manifest renderer
  internal/catalog/             # local ref resolver
  internal/manifest/            # permissive typed manifest model
  internal/registry/            # HTTP client for the v0.1 registry API
  internal/credentials/         # ~/.config/airchain/credentials.toml store
  internal/licenses/            # ~/.config/airchain/licenses.toml store
  internal/dockerauth/          # ~/.docker/config.json writeback
  testdata/                     # invalid fixtures + minimal valid fixture
  Makefile
  README.md
```
