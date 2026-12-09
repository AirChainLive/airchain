# Airchain Documentation

This directory contains the airchain specification, supporting docs,
and onboarding material for node authors.

## For new readers

Start here:

1. [**Tutorial: Build Your First Node**](./getting-started/tutorial-build-your-first-node.md) —
   ~15-minute hands-on walkthrough. Take a fictional `loudness-monitor`
   service from "I have a binary" to "I have a published manifest."
2. [**Node Authoring Guide**](./getting-started/node-authoring-guide.md) —
   The canonical guide. Section-by-section walkthrough of every part of
   a Node Manifest, with worked examples and common-mistakes lists.
3. [**Field Reference**](./spec/reference.md) — Field-by-field lookup
   table.
4. [**Node Manifest**](./spec/node-manifest.md) — Authoritative prose
   for the node manifest.
5. [**Airchain Specification**](./spec/airchain-spec.md) —
   Authoritative spec for the airchain file format. Start at Part 2 for
   source and sink bindings.

## Directory layout

### `getting-started/`

Onboarding material for node authors.

| File | Description |
|---|---|
| [`node-authoring-guide.md`](./getting-started/node-authoring-guide.md) | The canonical "how to author a Node Manifest" guide. |
| [`tutorial-build-your-first-node.md`](./getting-started/tutorial-build-your-first-node.md) | 15-minute hands-on tutorial: build a `loudness-monitor` analyzer node. |

### `spec/`

The authoritative specifications, Draft 0.1 (unreleased). There is one
version of each until the first release.

| File | Description |
|---|---|
| [`node-manifest.md`](./spec/node-manifest.md) | Node Manifest prose: identity and deprecation, the normative MXL section, AMWA-registered media types and declared vendor flows, NMOS, provisioning and run-time packages, health, DSL-aligned `spec.license.entitlement`, and the extension policy (every object closed except `x-<vendor>-*`). |
| [`node-manifest.schema.json`](./spec/node-manifest.schema.json) | JSON Schema for node manifests (`metadata.manifestVersion: "0.1"`). |
| [`airchain-spec.md`](./spec/airchain-spec.md) | Airchain file format prose: node instances by registry ref, external endpoints as `spec.sources[]` / `spec.sinks[]` bindings, connections, validation rules (rule 14 refuses a ref whose manifest carries `metadata.deprecated`), and conformance. |
| [`airchain-spec.schema.json`](./spec/airchain-spec.schema.json) | JSON Schema for airchain files (`metadata.manifestVersion: "0.1"`). |
| [`reference.md`](./spec/reference.md) | Field-by-field reference for node manifests, plus the registry's quality-gate codes and tier/visibility vocabulary. The fast lookup. |
| [`media-types.md`](./spec/media-types.md) | The media-type vocabulary in short form (non-normative). |
| [`registry-api.md`](./spec/registry-api.md) | The HTTP API contract for `airchain.live`: discovery, publish, license tokens, OCI v2 proxy, audit logs. |
| [`examples/`](./spec/examples/) | Worked examples: two `.airchain` graphs on the source/sink binding model and the canonical node manifest `test-pattern.node.airchain.yaml`. |

## Versioning

The spec is an unreleased draft with one flat version, 0.1, for both
formats: no version history, changelogs, migration notes
or compatibility rules. Revisions start after the first release.

The registry features (license-token endpoints, OCI v2 proxy, publisher
tiers and verification, publish-time quality gates) live on the
**registry**, not the manifest. They are documented in
[`spec/registry-api.md`](./spec/registry-api.md) and summarized in
[`spec/reference.md`](./spec/reference.md).

## Contributing

Edits to spec documents go through issues and pull requests. A
governance charter is planned as part of the standardization track.

To add a node to the public catalog, see
[`getting-started/node-authoring-guide.md` §7](./getting-started/node-authoring-guide.md#7-authoring-workflow).
