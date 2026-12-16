# Airchain

An open specification for MXL media functions and the flow of media between them. It does three jobs: discovering media functions and airchains (the registry), stating each function's capabilities and system requirements (the node manifest), and defining a flow end to end (the airchain file). An airchain is how a media flow in a dynamic media facility is declared, and it is published to a registry, found there and pulled from it, so that users share flows as they share media functions. A runtime is the platform that imports and runs airchain files: it imports a file, deploys it and goes live with the flow the file describes, so a file can be shared. Airchain is being aligned with the EBU Dynamic Media Facility (DMF) ecosystem so that a node manifest and an airchain file mean the same thing on every runtime. The goal is an industry standard, not a vendor format.

## What is here

| Artifact | What it is | Current version |
| --- | --- | --- |
| **Node manifest** | The descriptor of one media function: identity, version, OCI image, MXL ports and media types, settings and the endpoint a platform pushes them to, the function's own control API, the ports it listens on, the storage it needs, resources, licensing posture and entitlement, and a publisher's deprecation declaration. A node is one media function, shipped as one or more containers. Inside a graph it moves media only as MXL flows; a crossing to ST 2110, SRT, NDI or a file is a node too. | [Draft 0.1](docs/spec/node-manifest.md) ([schema](docs/spec/node-manifest.schema.json)) |
| **Airchain file** | A reference format for a media workload: nodes by registry ref (every crossing between MXL and the outside included), sub-chains, connections by port, the value of each setting, and the inputs that need a source linked to them. The file is complete for the flow it describes. It is published to a registry under `<publisher>/<name>@<version>`, like a node manifest and a sub-chain, and pulled from it to be imported. | [Draft 0.1](docs/spec/airchain-spec.md) ([schema](docs/spec/airchain-spec.schema.json)) |
| **Sub-chain** | A reusable group of nodes with a declared boundary, published to a registry or defined inside one airchain file, and placed in a chain like a node. | [Draft 0.1](docs/spec/airchain-spec.md) Part 9 ([schema](docs/spec/subchain.schema.json)) |
| **Registry API** | The HTTP and OCI surface a registry serves: browse, search, publish and pull for node manifests, sub-chains and airchains, with the publisher deciding who can see a node and who can download its image. The reference registry is the hosted service at airchain.live. | [Draft 0.1](docs/spec/registry-api.md) ([OpenAPI](docs/spec/registry-api.openapi.yaml)) |
| **Licensing profile** | Run-time entitlements for licensed nodes: leases from a licence server, in the vocabulary of IAMT Dynamic Software Licensing. Provisional: one prototype implements it. | [Draft 0.1, provisional](docs/spec/licensing-profile.md) |
| **Catalog** | The open reference set: `catalog/example/` (four free quickstart nodes, and two airchains that connect them: `quickstart` and `file-playout`). The spec curates only the open MXL flows, these reference nodes and these airchains; vendors publish their own documents to a registry through the registry API and own their licensing and deprecation. | — |
| **CLI** | `airchain validate`, `inspect`, `search`, `pull`, `login`, `publish`, `preview`. Go, in `cli/`. | — |
| **Quickstart** | Three containers: two nodes built on MXL v1.1.0, which play a test pattern through an MXL domain and record it, and a Python script that takes them live. `examples/quickstart`, node images in `docker/`. The same graph is in the catalog as an airchain, `catalog/example/quickstart.airchain`. | — |

## Where it stands (2026-12-03)

The spec is an unreleased draft. Until it is finalized there is one flat version, 0.1, with no version history, changelogs, migration notes or compatibility rules. It is aligned with upstream MXL 1.1 and AMWA BCP-007-03, the IAMT Dynamic Software Licensing best practices and the EBU DMF ecosystem. The public registry at airchain.live is built but not yet live.

The node manifest has a normative MXL section (the Domain is runtime-provided, flow ids are never authored) and a normative NMOS section (every node serves IS-04 and IS-05 with the MXL transport of BCP-007-03, and a platform takes it live there), the AMWA-registered media types, declared vendor flows with their additional requirements, a DSL-aligned entitlement block, and resources expressed as the JT-DMF CRM manifest. It declares the function's control at three layers: its settings, which a platform pushes to the function over a settings endpoint, NMOS for going live and activation, and the operator surface (an API, a GUI or both) used while the function runs. The airchain file defines the flow end to end. Every crossing between MXL and the outside is a node. An input fed from outside the file needs a source linked to it; the file marks the input open and names no source. Reusable groups of nodes are sub-chains. All three documents (node manifest, sub-chain, airchain) are published to a registry, found there and pulled from it. What a platform runs for its own purposes (monitoring, its pools of sources, automation, operator screens) is outside the specification.

## Principles

1. A node is an MXL media function. Inside a graph, media moves only as MXL flows. A node receives its Domain from the runtime, and each flow id over NMOS IS-05: the runtime stages it on the node's Sender or Receiver and activates it. That is the one way a node goes live, and every node serves it.
2. Every crossing between MXL and the outside (ST 2110, AES67, NDI, SRT, RIST, OMT, RIFT, MoQ, a file) is a node, with a manifest, health and a licence posture like any other.
3. An airchain file is complete for the flow it describes: every media function on the path, crossings included, is a node in the file or in a sub-chain it places. What a platform runs for its own purposes is outside the specification.
4. Adopt the ecosystem's contracts verbatim (DMF RA v2 vocabulary, AMWA media types, BCP-007-03, the CRM manifest, IAMT DSL); add only what nobody defines.
5. Everything stays on MXL, and any divergence is declared so a validator can refuse an incompatible connection.
6. The registry distributes; it never controls.

## Repository structure

```
airchain/
├── catalog/            # example/: the open reference nodes and airchains
├── cli/                # Go CLI (validate, inspect, search, pull, login, publish, preview)
├── docker/             # Quickstart node images (test-pattern, file-loop, file-playlist, file-record)
├── examples/quickstart # docker-compose quickstart
└── docs/
    ├── spec/           # node-manifest, airchain-spec (Draft 0.1), registry-api, licensing-profile, reference.md, media-types.md, examples/
    └── getting-started # node authoring guide, tutorial
```

## Reading order

1. [`docs/spec/reference.md`](docs/spec/reference.md), the field-by-field lookup
2. [`docs/getting-started/node-authoring-guide.md`](docs/getting-started/node-authoring-guide.md)
3. [`docs/spec/node-manifest.md`](docs/spec/node-manifest.md) and [`docs/spec/airchain-spec.md`](docs/spec/airchain-spec.md), the two formats, with worked graphs in `docs/spec/examples/`
4. [`docs/spec/registry-api.md`](docs/spec/registry-api.md), the registry HTTP and OCI surface
5. [`docs/spec/licensing-profile.md`](docs/spec/licensing-profile.md), the licensing profile (provisional)

## Licence

This repository (the specification, the schemas, the CLI, and the reference nodes and airchains) is licensed under the Apache License 2.0; see [LICENSE](LICENSE). The licence does not grant rights to the airchain name or logo.

## Contributing and governance

Changes go through issues and pull requests. Every commit carries a Developer Certificate of Origin sign-off (`git commit -s`); see [CONTRIBUTING.md](CONTRIBUTING.md) for how, and the [Code of Conduct](CODE_OF_CONDUCT.md) that applies to everyone taking part. Report security issues privately, as described in [SECURITY.md](SECURITY.md). A governance charter (multi-vendor merge authority, semver with a deprecation window) is planned as part of the standardization track. Runtimes and registries are listed by their conformance statements, not by this repository.
