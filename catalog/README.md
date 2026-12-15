# Airchain catalog: the open reference set

This directory holds the **open reference set**: small, freely licensed
MXL nodes that show the manifest format end to end and back the
quickstart in `examples/quickstart/`, and airchains that connect those
nodes into complete flows. They are the only documents this repository
curates.

Vendor nodes and vendor airchains are not kept here. A vendor decides
which of its modules go into a registry, how they are licensed and when
they are deprecated, and publishes its documents to the registry itself
through the registry API (`airchain publish`, or
`POST /api/v1/nodes/<publisher>/<name>/versions`; see
`docs/spec/registry-api.md`). The registry, not this tree, is where
`<vendor>/*` refs resolve.

## Layout

```
catalog/
  example/
    <name>.manifest.airchain.yaml
    <name>.airchain
```

- **`example/`**: the registry namespace of the open reference set,
  matching `metadata.publisher` in each document.
- **`<name>.manifest.airchain.yaml`**: one Node Manifest. The file stem
  matches `metadata.name`; the full ref is `example/<name>` (also
  declared as `metadata.ref`).
- **`<name>.airchain`**: one airchain file. The file stem matches
  `metadata.name`; the full ref is `example/<name>` (also declared as
  `metadata.ref`).

## Conventions

- Exactly one file per ref. A name is a node or an airchain, never
  both. The version is carried inside the document at
  `metadata.version` (semver); historical versions live in the registry,
  not in this tree.
- Manifests declare `metadata.manifestVersion: "0.1"` and MUST validate
  against `docs/spec/node-manifest.schema.json`. `airchain validate <file>`
  checks it with the copy of that schema built into the CLI.
- Surprises (places where the binary deviates from what the manifest
  implies) are captured as comments at the top of each manifest, so
  reviewers can see them without cross-referencing code.
- Airchain files declare `metadata.manifestVersion: "0.1"` and MUST
  validate against `docs/spec/airchain-spec.schema.json`. Each is
  written to be shared (`docs/spec/airchain-spec.md` Part 2, "Sharing an
  airchain"): it carries the publisher, version and description a
  registry requires on a published airchain, names only nodes of this
  catalog, and pins every ref to the exact version this tree holds.
  Comments at the top of each file say what it does.

## Current entries

Every node is `metadata.license.kind: free`.

### Nodes

Roles are from `spec.role`.

| Ref | Role | Notes |
|---|---|---|
| `example/test-pattern` | generator | Quickstart test signal: one video flow (a test pattern, SMPTE bars by default) and one audio flow (a 1 kHz tone at -18 dBFS). The spec's worked example (`docs/spec/examples/test-pattern.node.airchain.yaml`) is the same manifest. |
| `example/file-loop` | source | Quickstart file playout: loops the video of one file into one video flow. Declares the storage it plays from (`spec.storage[]`). |
| `example/file-playlist` | source | Quickstart playlist playout: plays the video of a list of files into one video flow. Declares the storage it plays from. |
| `example/file-record` | sink | Quickstart recorder: one video flow and an optional audio flow into one MP4 or MKV file. Declares the storage it records into, and the format of the video it reads as placeholder settings. |

The set has a generator, two sources and a sink. It has no transform.

Every setting a manifest declares reaches the tool in its image
(`docker/README.md`, "How each setting reaches the tool"). None of the four
declares `spec.health`: the images serve no probe and no metric, and emit
no event, so `airchain validate --quality` gives each the warning
`no_health_block`. Each declares its NMOS APIs on port 8080, the port
of its settings endpoint (`integrations.nmos.endpoint`).

### Airchains

| Ref | Nodes | Notes |
|---|---|---|
| `example/quickstart` | `example/test-pattern`, `example/file-record` | The quickstart of `examples/quickstart/` as a file: the test pattern's video flow and audio flow into the recorder, with the settings the quickstart sends to each node. |
| `example/file-playout` | `example/file-loop`, `example/file-record` | A looped file into the recorder: one video flow, no audio. The file to play differs per site, so it is a chain parameter, `input_file`. |

Each is a complete flow: it has no open input and names no secret, so it
runs wherever it is imported. `airchain validate --quality` passes on
both with no finding, and `airchain inspect example/quickstart` prints a
summary. `airchain publish <file>` publishes an airchain the way it
publishes a node manifest.

## Guidance for vendors: deprecating a node

These steps apply to any publisher's manifests, wherever they are
published. Deprecating is **not** deleting:

1. Publish a new manifest version that adds `metadata.deprecated` with
   `since`, `reason` and `replacement` (`docs/spec/node-manifest.md`
   section 2). The replacement may be another ref, or a ref plus
   configuration.
2. From then on, airchain-file validation rule 12 refuses the ref in new
   or edited graphs; it reads the block from the resolved manifest, so no
   list in the spec is involved (`docs/spec/airchain-spec.md` Part 4).
3. Set `spec.ui.badge: deprecated` so editors render it as such, and add a
   `# DEPRECATED <date> — <one line>` banner at the top of the file.
4. Keep the manifest published. Chains already deployed against it
   resolve their manifest from the registry, and an operator who opens one
   needs to be told what to use instead, which a 404 cannot do.

Un-deprecating reverses the same steps in a new manifest version. The
manifest keeps no record of the reversal, so say so in its release notes.
