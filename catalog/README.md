# Airchain catalog: the open reference set

This directory holds the **open reference nodes**: small, freely licensed
MXL nodes that show the manifest format end to end and back the
quickstart in `examples/quickstart/`. They are the only manifests this
repository curates.

Vendor nodes are not kept here. A vendor decides which
of its modules go into a registry, how they are licensed and when they
are deprecated, and publishes their manifests to the registry itself
through the registry API (`airchain publish`, or
`POST /api/v1/nodes/<publisher>/<name>/versions`; see
`docs/spec/registry-api.md`). The registry, not this tree, is where
`<vendor>/*` refs resolve.

## Layout

```
catalog/
  mxl-examples/
    <name>.manifest.airchain.yaml
```

- **`mxl-examples/`**: the registry namespace of the open reference set,
  matching `metadata.publisher` in each manifest.
- **`<name>.manifest.airchain.yaml`**: one Node Manifest. The file stem
  matches `metadata.name`; the full ref is `mxl-examples/<name>` (also
  declared as `metadata.ref`).

## Conventions

- Exactly one manifest per ref. The version is carried inside the
  manifest at `metadata.version` (semver); historical versions live in
  the registry, not in this tree.
- Manifests declare `metadata.manifestVersion: "0.1"` and MUST validate
  against `docs/spec/node-manifest.schema.json`. `airchain validate <file>`
  discovers the schema by walking up from the manifest.
- Surprises (places where the binary deviates from what the manifest
  implies) are captured as comments at the top of each manifest, so
  reviewers can see them without cross-referencing code.

## Current entries

Roles are from `spec.role`; every entry is `metadata.license.kind: free`.

| Ref | Role | Notes |
|---|---|---|
| `mxl-examples/test-pattern` | source | Quickstart source; the spec's worked example (`docs/spec/examples/test-pattern.node.airchain.yaml`) describes the same node. |
| `mxl-examples/file-loop` | source | Quickstart file playout. |
| `mxl-examples/file-playlist` | source | Quickstart playlist playout. |
| `mxl-examples/file-record` | sink | Quickstart recorder. |
| `mxl-examples/hello-broadcast` | utility | Tutorial reference; placeholder image. |
| `mxl-examples/manifest-linter` | utility | Validates manifests. |

## Guidance for vendors: deprecating a node

These steps apply to any publisher's manifests, wherever they are
published. Deprecating is **not** deleting:

1. Publish a new manifest version that adds `metadata.deprecated` with
   `since`, `reason` and `replacement` (`docs/spec/node-manifest.md`
   section 2). The replacement may be another ref, a ref plus
   configuration, or an airchain-file binding.
2. From then on, airchain-file validation rule 14 refuses the ref in new
   or edited graphs; it reads the block from the resolved manifest, so no
   list in the spec is involved (`docs/spec/airchain-spec.md` Part 4).
3. Set `spec.ui.badge: deprecated` so editors render it as such, and add a
   `# DEPRECATED <date> — <one line>` banner at the top of the file.
4. Keep the manifest published. Chains already deployed against it
   resolve their manifest from the registry, and an operator who opens one
   needs to be told what to use instead, which a 404 cannot do.

Un-deprecating reverses the same steps in a new manifest version. The
manifest keeps no record of the reversal, so say so in its release notes.
