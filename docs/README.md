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
   Authoritative spec for the airchain file format. Start at principle 9
   (every crossing is a node) and Part 2 (the file, open inputs, and
   sharing an airchain through a registry).

## Directory layout

### `getting-started/`

Onboarding material for node authors.

| File | Description |
|---|---|
| [`node-authoring-guide.md`](./getting-started/node-authoring-guide.md) | The canonical "how to author a Node Manifest" guide. |
| [`tutorial-build-your-first-node.md`](./getting-started/tutorial-build-your-first-node.md) | 15-minute hands-on tutorial: build a `loudness-monitor` sink node. |

### `spec/`

The authoritative specifications, Draft 0.1 (unreleased). There is one
version of each until the first release.

| File | Description |
|---|---|
| [`node-manifest.md`](./spec/node-manifest.md) | Node Manifest prose: identity, roles and deprecation, the normative MXL section, AMWA-registered media types and declared vendor flows, NMOS (required on every node: where it serves IS-04 and IS-05, and the sequence by which a platform takes it live), provisioning (every container declared) and run-time packages, the external services a node calls, the ports it listens on and the storage it needs, the three control layers (settings and the settings endpoint, going live, the operator surface), health, DSL-aligned `spec.license.entitlement`, and the extension policy (every object closed except `x-<vendor>-*`). |
| [`node-manifest.schema.json`](./spec/node-manifest.schema.json) | JSON Schema for node manifests (`metadata.manifestVersion: "0.1"`). |
| [`airchain-spec.md`](./spec/airchain-spec.md) | Airchain file format prose: node instances by registry ref (including the ingest and egress nodes where media crosses between MXL and the outside world), connections, inputs that need a source linked to them, sharing an airchain through a registry, sub-chains, the principle that a file is complete for the flow it describes, validation rules 1–21 (rule 12 refuses a ref whose manifest carries `metadata.deprecated`), and conformance. Every ref carries a version specifier. |
| [`airchain-spec.schema.json`](./spec/airchain-spec.schema.json) | JSON Schema for airchain files (`kind: Airchain`, `metadata.manifestVersion: "0.1"`), published or not. |
| [`subchain.schema.json`](./spec/subchain.schema.json) | JSON Schema for sub-chain documents (`kind: Subchain`). References `node-manifest.schema.json` for port media and parameter shapes; `airchain-spec.schema.json` references it for local definitions, so a chain-file validator loads all three. |
| [`reference.md`](./spec/reference.md) | Field-by-field reference for node manifests, sub-chain documents, the chain file's `metadata` and the chain-file instance entries, plus a registry's quality-gate codes and tier/visibility vocabulary. The fast lookup. |
| [`media-types.md`](./spec/media-types.md) | The media-type vocabulary in short form (non-normative). |
| [`registry-api.md`](./spec/registry-api.md) | The HTTP API contract any registry implements, for the three documents it holds (node manifests, sub-chains and airchains): discovery, publish, yank and delete, visibility and downloads, publisher verification, OCI v2 proxy, audit logs, and the manifest digest. One operator's choices are in its informative Appendix B. |
| [`registry-api.openapi.yaml`](./spec/registry-api.openapi.yaml) | An OpenAPI 3.1 description of every endpoint in `registry-api.md`. The prose is the definition: where the two differ, the prose wins. |
| [`licensing-profile.md`](./spec/licensing-profile.md) | The licensing profile, provisional: entitlement, delegation and lease tokens, the lease API a licence server implements, and how a facility policy picks the licence server (§8.3). |
| [`examples/`](./spec/examples/) | Worked examples: three published `.airchain` graphs (`studio-b.airchain` shows sub-chain instances and a local definition), the published sub-chain `source-conditioning.subchain.airchain.yaml`, and the canonical node manifest `test-pattern.node.airchain.yaml`. Two airchains that run on the open reference nodes are in [`catalog/example/`](../catalog/example/). |

## Versioning

The spec is an unreleased draft with one flat version, 0.1, for every
format: no version history, changelogs, migration notes
or compatibility rules. Revisions start after the first release.

The registry features (visibility and downloads, OCI v2 proxy, publisher
tiers and verification, publish-time quality gates) live on the
**registry**, not the manifest. The specification names no registry: the
registries a CLI or runtime uses are its own configuration. They are documented in
[`spec/registry-api.md`](./spec/registry-api.md) and summarized in
[`spec/reference.md`](./spec/reference.md).

## Contributing

Edits to spec documents go through issues and pull requests, with a
Developer Certificate of Origin sign-off on every commit; see
[`CONTRIBUTING.md`](../CONTRIBUTING.md). Everything in the repository is
licensed under the Apache License 2.0 ([`LICENSE`](../LICENSE)). A
governance charter is planned as part of the standardization track.

To add a node to the public catalog, see
[`getting-started/node-authoring-guide.md` §7](./getting-started/node-authoring-guide.md#7-authoring-workflow).
