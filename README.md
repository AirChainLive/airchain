# Airchain

An open specification for MXL media-function nodes and the chains that connect them, plus a registry that distributes them. Airchain is being aligned with the EBU Dynamic Media Facility (DMF) ecosystem so that a node manifest and an airchain file mean the same thing on every runtime. The goal is an industry standard, not a vendor format.

## What is here

| Artifact | What it is | Current version |
| --- | --- | --- |
| **Node manifest** | The descriptor of one media function: identity, version, OCI image, MXL ports and media types, configuration, resources, licensing posture and entitlement, and a publisher's deprecation declaration. A node is a container that reads or writes MXL flows and nothing more. | [Draft 0.1](docs/spec/node-manifest.md) ([schema](docs/spec/node-manifest.schema.json)) |
| **Airchain file** | A reference format for a media workload: node instances by registry ref, platform sources and sinks as bindings the runtime resolves (`spec.sources[]`, `spec.sinks[]`), and connections by port. A media function is a node; a transport bridge is not. | [Draft 0.1](docs/spec/airchain-spec.md) ([schema](docs/spec/airchain-spec.schema.json)) |
| **Registry API** | The HTTP and OCI surface a registry serves: search, publish, pull, license tokens as entitlements. The reference registry is the hosted service at airchain.live. | [Draft 0.1](docs/spec/registry-api.md) |
| **Catalog** | The open reference set: `catalog/mxl-examples/` (six free quickstart nodes). The spec curates only the open MXL flows and these reference nodes; vendors publish their own manifests to a registry through the registry API and own their licensing and deprecation. | — |
| **CLI** | `airchain validate`, `inspect`, `search`, `pull`, `login`, `publish`, `license`, `preview`. Go, in `cli/`. | — |
| **Quickstart** | Four containers built on MXL v1.1.0 that play a test pattern through an MXL domain and record it. `examples/quickstart`, images in `docker/`. | — |

## Where it stands (2026-10-03)

The spec is an unreleased draft. Until it is finalized there is one flat version, 0.1, with no version history, changelogs, migration notes or compatibility rules. It is aligned with upstream MXL 1.1 and AMWA BCP-007-03, the IAMT Dynamic Software Licensing best practices and the EBU DMF ecosystem. The public registry at airchain.live is built but not yet live.

The node manifest has a normative MXL section (the Domain is runtime-provided, flow ids are never authored, BCP-007-03 is declared), the AMWA-registered media types, declared vendor flows with their additional requirements, a DSL-aligned entitlement block, and resources expressed as the JT-DMF CRM manifest. The airchain file binds external endpoints (`nmos-sender`, `external-source`, `participant`, `nmos-receiver`, `aes67-output`), with NDI and OMT as external-source protocols.

## Principles

1. A node is an MXL node, nothing more. It receives its Domain and the flows it reads from the runtime and derives the ids of the flows it writes.
2. Every transport boundary (ST 2110, AES67, NDI, SRT, RIST, OMT, RIFT, MoQ) is a platform binding, not a node.
3. Adopt the ecosystem's contracts verbatim (DMF RA v2 vocabulary, AMWA media types, BCP-007-03, the CRM manifest, IAMT DSL); add only what nobody defines.
4. Everything stays on MXL, and any divergence is declared so a validator can refuse an incompatible connection.
5. The registry distributes; it never controls.

## Repository structure

```
airchain/
├── catalog/            # mxl-examples/: the open reference nodes
├── cli/                # Go CLI (validate, inspect, search, pull, publish, license, preview)
├── docker/             # Quickstart node images (test-pattern, file-loop, file-playlist, file-record)
├── examples/quickstart # docker-compose quickstart
└── docs/
    ├── spec/           # node-manifest, airchain-spec (Draft 0.1), registry-api, reference.md, media-types.md, examples/
    └── getting-started # node authoring guide, tutorial
```

## Reading order

1. [`docs/spec/reference.md`](docs/spec/reference.md), the field-by-field lookup for the node manifest
2. [`docs/getting-started/node-authoring-guide.md`](docs/getting-started/node-authoring-guide.md)
3. [`docs/spec/node-manifest.md`](docs/spec/node-manifest.md) and [`docs/spec/airchain-spec.md`](docs/spec/airchain-spec.md), the two formats, with worked graphs in `docs/spec/examples/`
4. [`docs/spec/registry-api.md`](docs/spec/registry-api.md), the registry HTTP and OCI surface

## Contributing and governance

This repository is licensed under the Apache License 2.0; see [LICENSE](LICENSE). Changes go through issues and pull requests: see [CONTRIBUTING.md](CONTRIBUTING.md) for how, and the [Code of Conduct](CODE_OF_CONDUCT.md) that applies to everyone taking part. Report security issues privately, as described in [SECURITY.md](SECURITY.md). A governance charter (multi-vendor merge authority, semver with a deprecation window) is planned as part of the standardization track. Runtimes and registries are listed by their conformance statements, not by this repository.
