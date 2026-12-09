# Node Manifest

**Status:** Draft 0.1, unreleased. There is one version until the first release; this document has no history, changelog or migration notes.
**Authoritative schema:** [`node-manifest.schema.json`](./node-manifest.schema.json) (this directory, JSON Schema 2020-12). Where this document and the schema disagree, the schema is right and this document has a bug.
**Companion documents:** [`reference.md`](./reference.md) (field-by-field lookup); [`media-types.md`](./media-types.md) (the vocabulary, non-normative); [`airchain-spec.md`](./airchain-spec.md) (the chain file that instantiates nodes); and the canonical example [`examples/test-pattern.node.airchain.yaml`](./examples/test-pattern.node.airchain.yaml).

A node is an MXL media function: a container that reads or writes MXL flows and nothing more. The manifest describes that container: its identity, its image, the flows it reads and writes, what it needs from the runtime, how it is observed and how it is licensed. It states the MXL rules (the Domain is runtime-provided, flow ids are never authored, BCP-007-03 is declared), uses the AMWA-registered MXL media types and the IS-04 flow definition as the per-port template, defines data and event ports with declared SDK extensions, declares run-time entitlement in IAMT DSL vocabulary, declares run-time packages and feature requirements, and closes every object to unknown keys except vendor extensions.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be interpreted as described in RFC 2119 when they appear in capitals.

## 1. Document and identity

- `apiVersion` is `airchain.io/v1` and `kind` is `Node`.
- `metadata.manifestVersion` is required and its only legal value is the string `"0.1"` (`$defs/metadata`, `const`). A runtime MUST reject a document that declares anything else, or nothing.
- `metadata.name` (`^[a-z][a-z0-9-]*$`), `metadata.version` (semver) and `metadata.publisher` (the registry namespace) are required; `spec.role` is required.
- `metadata.ref`, when present, MUST equal `<publisher>/<name>`.
- `metadata.image.ref`, when present, is `<publisher>/<name>:<version>`, the canonical image reference a registry's OCI proxy resolves; `metadata.image.digest` is the OCI digest a registry records at publish time (section 7). `spec.provisioning.image` is the wire reference the runtime pulls; the two may differ.
- `metadata.license` is the licensing posture (section 9.1).
- `spec.ui`, `spec.actions`, `spec.preview` and `spec.lifecycle` describe presentation, operator actions, an inline preview stream and lifecycle hooks. Their field tables are in [`reference.md`](./reference.md); each object is closed to unknown keys except `x-<vendor>-<key>`.
- `examples[]` gives a registry rendered configurations (section 11).

## 2. Deprecation: `metadata.deprecated`

A publisher declares that a node should no longer be used in new graphs, and names what to use instead, with `metadata.deprecated` (`$defs/metadataDeprecated`, closed):

```yaml
metadata:
  deprecated:
    since: "2026-08-17"
    reason: >
      ST 2110 egress is no longer a media function. Transport bridging is
      infrastructure the runtime provisions behind a sink binding.
    replacement: "spec.sinks[] entry with kind: nmos-receiver"
```

- **`since`** (required): ISO-8601 date on which the deprecation was declared. Registries sort and age-display on it.
- **`reason`** (required): why, in operator terms. A deprecation without a reason reads as arbitrary, and an operator who cannot see it cannot judge how urgently to move.
- **`replacement`** (required): what to use instead: another ref, a ref plus configuration, or an airchain-file binding (`"spec.sources[] entry with kind: external-source, protocol: srt"`). Where nothing replaces the node, say so (`"none"`) so the reader can tell "no replacement" from "the author forgot".

| Question | Answer |
|---|---|
| Does the registry stop serving the manifest? | No. It MUST keep serving it; deployments in the field resolve against it. |
| Does a running instance stop? | No. A runtime MUST keep reconciling instances materialized before the deprecation. |
| Can a new or edited graph use it? | No. Airchain-file validation rule 14 refuses a ref whose resolved manifest carries `metadata.deprecated`, naming the replacement. |
| Does `airchain publish` reject it? | No. Publishing a deprecated manifest is how the deprecation reaches consumers. |
| Should an editor list it in a palette? | No. It SHOULD offer the replacement instead. |

Set `spec.ui.badge: deprecated` alongside: this block is what tooling reads, the badge is what a person sees.

## 3. A node is an MXL node

This section is normative for every node whose `spec.role` is not `utility`; such a node MUST declare `spec.integrations.mxl` with `supported` either `true` or absent (`$defs/spec`, `allOf`). A node that does not read or write MXL flows is not a node under this specification (`$defs/mxlIntegration`, `supported`). A `utility` node MAY omit the block, or set `supported: false`.

### 3.1 The Domain is runtime-provided

An MXL Domain has two identities, and both are legitimate. The SDK addresses it by filesystem path. NMOS addresses it by UUID, read from `domain_def.json` as AMWA BCP-007-03 defines it. The runtime owns both. A node is attached to exactly one Domain by the runtime.

- A node MUST NOT author a Domain path. It MUST NOT assume `/dev/shm`, `/dev/shm/mxl`, `/run/mxl/domain` or any other location.
- A node receives its Domain path through the environment variable named in `integrations.mxl.domain.env`. The default is `MXL_DOMAIN` (`$defs/mxlIntegration`, `domain.env`). A node that needs the Domain's UUID sets `integrations.mxl.domain.readsDomainDefinition: true` and reads `domain_def.json` from the Domain.
- A manifest MUST NOT carry a Domain path or a flow id anywhere, including `spec.config`. Configuration parameters such as `mxl_domain_path`, `mxl_video_flow_id`, `mxl_audio_flow_id` or `*_flow_label` MUST NOT be declared.

### 3.2 Flow ids are never authored

- A node receives the ids of the flows it reads from the runtime, either over IS-05 (`mxl_domain_id` and `mxl_flow_id`, section 6) or by injected configuration.
- A node derives the ids of the flows it writes from its own identity and the output port it writes them on. The derivation (the UUID namespace, the inputs to the hash) is runtime-defined and is not part of this specification. Two runtimes MAY derive differently; a node MUST NOT depend on the derivation.
- The runtime is the IS-05 controller for every MXL leg. A node MUST NOT connect itself to another node's flow; it reads what it is told to read.
- A node never knows whether a flow it reads was written on its own host or replicated into its Domain from another host. Cross-host replication is a runtime concern (section 3.3, `fabrics`).

### 3.3 `spec.integrations.mxl`

Schema: `$defs/mxlIntegration`. Every object is closed except for vendor keys (section 10).

| Field | Type | Meaning |
|---|---|---|
| `supported` | boolean, default `true` | MUST be `true` or absent for every role except `utility`; the schema enforces this. `false` is legal only on a `utility` node that touches no flow. |
| `version` | string, default `">=1.1.0 <2.0.0"` | Semver range of the MXL SDK the node is built against. This draft targets MXL 1.1.0. The Flow API is unchanged across 1.x, so a range is the right shape. |
| `role` | array of `reader`, `writer`; one or two unique items | Whether the node reads flows, writes flows or both. Required unless `supported` is `false`. |
| `flowTypes` | array of `video`, `audio`, `ancillary`, `data`, `event`; unique | Flow types the node reads or writes. Required unless `supported` is `false`. |
| `capabilities.fabrics` | boolean | Reads or writes flows replicated across hosts by mxl-fabrics (MXL 1.1). |
| `capabilities.syncGroups` | boolean | Uses Flow Synchronization Groups (MXL 1.1). |
| `capabilities.eventFlows` | boolean | Reads or writes event flows (MXL 1.2). Reserved until that release ships. |
| `domain.env` | string, default `MXL_DOMAIN` | The environment variable that carries the Domain path. |
| `domain.readsDomainDefinition` | boolean, default `false` | The node reads `domain_def.json` for the Domain UUID. |
| `fabrics.role` | `initiator`, `target`, `both` | The node's side of a cross-host replication. |
| `fabrics.providers` | array of `tcp`, `verbs`, `efa`, `shm`; unique | libfabric providers the node supports. |
| `fabrics.linuxCapabilities` | array of string; unique | Linux capabilities the container needs for the provider, for example `IPC_LOCK` and `SYS_RESOURCE`. |

Upstream distinguishes features by minor version without ABI breaks, so `version` says what the node links against and `capabilities` says what it uses. Target-information exchange for fabrics is out of band and therefore a runtime concern; the manifest declares needs, not addresses (`$defs/mxlIntegration`, `fabrics`). This document uses "fabrics" for cross-host MXL replication only. The word "fabric" alone is taken by ST 2022-7 in the airchain file (`fabric: red` or `blue`) and is not used here for anything else.

### 3.4 Format propagation

Port `media.constraints` declare what a node can accept or produce. They are capability, not configuration (`$defs/mediaConstraints`, description). A runtime MAY propagate the upstream flow definition into a reader's effective format when the node passes essence through. A configuration parameter whose value is a rate or raster that the upstream flow decides is marked `placeholder: true` (`$defs/configParam`); a runtime overrides such a value from the upstream flow definition, and the manifest default is what the node uses when nothing is connected. A transforming node (a scaler, a frame-rate converter) does not mark its output format as a placeholder, because the output is its own decision. The flag is advisory.

### 3.5 Evidence base

These are the precedents the rules above were tested against. They are cited as evidence, not incorporated by reference, and nothing in them is normative for another runtime.

- Runtime practice: one MXL Domain per host, identified by a UUID in `domain_def.json`, with the path never carried on the wire.
- Runtime practice: a flow id is derived by the writer from the media node name, lane and source port, readers derive the same id, and nothing authors one.
- Runtime practice: the runtime's orchestrator is the authoritative IS-05 controller for every MXL leg, and discovery is a boundary concern.
- AMWA BCP-007-03 v1.0.0 (2026-08-18): the NMOS transport `urn:x-nmos:transport:mxl`, the IS-05 transport parameters `mxl_domain_id` and `mxl_flow_id`, and `domain_def.json` as the Domain's NMOS identity.

## 4. Media types and flow definitions

Schema: `$defs/media`, `$defs/mediaType`, `$defs/mxlFlowDefinition`, `$defs/rational`, `$defs/mediaConstraints`. [`media-types.md`](./media-types.md) carries the same vocabulary in short form and is not normative.

### 4.1 Registered types

`media.type` is required on every port. The registered values are the four strings the AMWA media-types register lists for MXL (register updated 2026-09-25), used verbatim:

| `media.type` | `flowType` (derived) | NMOS `format` | Carries |
|---|---|---|---|
| `video/v210` | `video` | `urn:x-nmos:format:video` | 10-bit 4:2:2 video grains |
| `video/v210a` | `video` | `urn:x-nmos:format:video` | v210 fill plus key |
| `audio/float32` | `audio` | `urn:x-nmos:format:audio` | 32-bit float PCM, interleaved |
| `video/smpte291` | `ancillary` | `urn:x-nmos:format:data` | SMPTE ST 291 ancillary data packets, 4096-byte grains |

Three other forms are legal and are defined in section 5: vendor payload types (`application/x-<vendor>-<name>`, `urn:x-<vendor>:format:<name>`), event types (`event/smpte:<dit>`, `event/x-<vendor>:<name>`). Any other string fails validation (`$defs/mediaType`, `anyOf`).

The type string carries no parameters. Width, rate, colorimetry, sample rate and channel count live in `constraints` (capability) and `flowDefinition` (template), never in the type.

### 4.2 `flowType`

`media.flowType` names the MXL flow type on the port: `video`, `audio`, `ancillary`, `data` or `event`. For a registered type it is derived from `media.type` and MAY be omitted. It is required for a vendor type (`$defs/media`, `allOf`), because the type string does not determine it. An `event/*` type that states a `flowType` MUST state `event`; the schema enforces that. When present it MUST agree with `media.type`, and the node's `integrations.mxl.flowTypes` MUST include it.

### 4.3 `flowDefinition`: the IS-04 Flow template

`media.flowDefinition` is the IS-04 Flow resource the node writes (on an output) or accepts (on an input), in the shape MXL's `flow_def.json` carries it. Field names are IS-04's, not the manifest's camelCase. The object is open (`additionalProperties: true`) so that any IS-04 or MXL key round-trips; the schema types the keys it knows:

| Key | Type | Notes |
|---|---|---|
| `format` | one of `urn:x-nmos:format:video`, `:audio`, `:data`, `:event` | |
| `media_type` | string | For a registered type MUST equal `media.type` (`$defs/mxlFlowDefinition`, description). |
| `grain_rate` | rational `{ numerator, denominator }` | `denominator` defaults to 1. 59.94 is `{ numerator: 60000, denominator: 1001 }`. |
| `frame_width`, `frame_height` | integer >= 1 | |
| `interlace_mode` | `progressive`, `interlaced_tff`, `interlaced_bff`, `interlaced_psf` | |
| `colorspace` | `BT601`, `BT709`, `BT2020`, `BT2100` | |
| `transfer_characteristic` | `SDR`, `HLG`, `PQ` | |
| `components[]` | `{ name, width, height, bit_depth }`, all four required | Closed object. |
| `sample_rate` | rational | |
| `bit_depth` | integer >= 1 | |
| `channel_count` | integer >= 1 | MXL's addition: required by MXL for audio flows, not part of IS-04. |
| `tags` | object of string arrays | IS-04 tags, for example `urn:x-nmos:tag:grouphint/v1.0`. |

A `flowDefinition` is a template. It has no `id`, no `source_id` and no `device_id`; the runtime fills those from the identity rules in section 3.2. A registry SHOULD render it. A runtime MAY use it as the initial flow definition for an output and MAY check an input's upstream flow against it.

### 4.4 `constraints`

`media.constraints` is closed. Keys and units: `width[]` and `height[]` (pixels, integer >= 1); `frameRates[]` (frames per second; each item is a number >= 0 such as `59.94`, or a rational `{ numerator, denominator }` such as `30000/1001` for an exact match against `flowDefinition.grain_rate`); `interlaceModes[]` (the four `interlace_mode` values); `colorspace` (`BT601`, `BT709`, `BT2020`, `BT2100`; one value or a unique array) and `transfer` (`SDR`, `HLG`, `PQ`; one value or a unique array), the same vocabulary as `flowDefinition.colorspace` and `transfer_characteristic`; `sampleRates[]` (Hz, integer); `channels[]` (integer); `channelsMatch` (input only; the id of the port whose resolved channel count this port follows); `did` and `sdid` (`0x` plus two hex digits, for `video/smpte291`); `codecs[]` (RFC 6381 `codecs` values such as `avc1.640028`, `hvc1.1.6.L120.90`, `mp4a.40.2` or `opus`; codec identity including profile and level, for framed vendor payloads; a capability ceiling on any port: each value means that codec and profile at that level or lower; never a configured setting, since the exact value of a running flow comes from its bitstream and flow definition); `maxPayloadBytes` and `maxEventBytes` (section 5.4). There is no `format` or `bitDepths` key: the pixel format is the type string, and bit depth is `flowDefinition.bit_depth`.

## 5. Data and event ports

### 5.0 Open types and vendor flows

The open types are the four registered MXL types of section 4.1
(`video/v210`, `video/v210a`, `audio/float32`, `video/smpte291`) and, once
MXL releases them, event flows (section 5.3). These are the flows the DMF
MXL examples carry, and they are the only flows this specification curates.
Any conforming runtime can connect two ports of an open type
with the stock MXL SDK.

Vendor-specific flows are **modelled, not curated**. This specification
does not list, approve or retire them. It defines how a manifest states what
a vendor flow needs beyond stock MXL, and a vendor port MUST state all of it:

- a vendor media type, `application/x-<vendor>-<name>` or
  `urn:x-<vendor>:format:<name>` (`media.type`);
- the MXL flow type that carries it (`media.flowType`);
- the SDK extension a runtime needs to create or read the flow
  (`media.requiresSdkExtension`, section 5.2);
- any runtime feature the node needs, in `spec.requires[]` (section 7.5).

Together these state the additional requirements a runtime must meet to run
the node and connect its port. A runtime that cannot meet them refuses the
node or the connection with a condition naming the requirement. Registries
surface the requirements wherever the node is shown (section 12), so an
operator sees them before pulling. The vendor owns the flow's definition, its
licensing and its lifecycle, and publishes the nodes that use it through the
registry API like any other manifest.

### 5.1 The rule

The following text is normative.

> **Data ports over MXL.** MXL standardizes four grain formats (`video/v210`, `video/v210a`, `audio/float32`, and for `urn:x-nmos:format:data` exactly `video/smpte291`) plus, from MXL 1.2, event flows (`urn:x-nmos:format:event`). A `data` MXL flow is a *container*; its payload typing is not standardized.
> 1. A port whose `mxl.flowTypes` includes `data` or `ancillary` MUST set `media.type` to the exact payload type the node reads or writes.
> 2. Permitted forms: `video/smpte291`; a vendor type `application/x-<vendor>-<name>` or `urn:x-<vendor>:format:<name>`; or `event/<registry>:<dit>` (reserved).
> 3. A vendor type whose flow cannot be created by the stock MXL SDK MUST declare `media.requiresSdkExtension: "<vendor>-<extension>/<major>"`. A port without this field asserts stock-SDK compatibility. Registries MUST surface it; chain validators MUST refuse to connect a port that requires an extension to one that does not declare support for it.
> 4. `event/*` is reserved for MXL ≥ 1.2 event flows: `event/smpte:<hex DIT>` or `event/x-<vendor>:<name>`; optional `media.constraints.maxEventBytes`.
> 5. This specification does not define `application/x-encoded`, `mxl:grain_payload_size`, or any `mxl:`-prefixed flow-definition key. Vendor flow-definition keys MUST carry the vendor's prefix.
> 6. Two data ports are connectable iff `media.type` is equal and their `requiresSdkExtension` declarations are compatible.

The schema enforces point 3 structurally: a `media.type` that matches either vendor pattern requires `requiresSdkExtension` and `flowType` (`$defs/media`, `allOf`).

### 5.2 `requiresSdkExtension`

Shape: `<vendor>-<extension>/<major>`, for example `acme-mxl-vlg/1` (`$defs/media`, pattern `^[a-z0-9]+-[a-z0-9-]+/[0-9]+$`). It states that a flow of this type cannot be created, or cannot be correctly read, by the stock MXL SDK, and names the SDK extension that can. The major number is the extension's compatibility line.

Connection rule. Two declarations are compatible when both are absent, or when both are present and identical. A port that declares an extension MUST NOT be connected to a port that does not declare the same extension at the same major. A chain validator MUST refuse such a connection. A registry MUST show the field on the node page. An editor SHOULD show it on the port. A fork can keep the shared-memory layout, so a stock reader maps the ring and reads bytes it cannot interpret; the declaration is what makes that failure loud instead of silent.

What stays out. `application/x-encoded`, `mxl:grain_payload_size` and every `mxl:`-prefixed flow-definition key are not defined here and MUST NOT be used; `mxl:` is upstream's prefix. The vendor shape is `x-<vendor>:<key>` for a flow-definition key and `application/x-<vendor>-<name>` for a `media.type`. Encoded essence (H.264, HEVC, AAC, CMAF) over MXL is a declared, namespaced vendor extension until upstream defines a coded-essence flow type.

### 5.3 Event ports

`event/*` is reserved for MXL 1.2 event flows (`urn:x-nmos:format:event`): non-periodic, variable-size timed events with deque semantics, 4096-byte entries with fragmentation, and a data-item type label. Two label forms are accepted (`$defs/mediaType`, pattern `^event/(smpte:[0-9a-fA-F]{6}|x-[a-z0-9]+:[a-z0-9.-]+)$`): `event/smpte:<6 hex digits>` for a SMPTE ST 2110-41 Data Item Type register entry, and `event/x-<vendor>:<name>` for a vendor label. An event port's `flowType` is `event`; when the port states one, the schema requires `event` (`$defs/media`, `allOf`). The tie to the node block is prose only and the schema does not check it across fields: the node MUST include `event` in `integrations.mxl.flowTypes` and SHOULD set `integrations.mxl.capabilities.eventFlows: true`. Until MXL 1.2 ships, a registry SHOULD label an event port as reserved and a runtime MAY refuse it. Event flows have no fabrics support upstream yet (dmf-mxl #731); a cross-host event lane is a runtime concern. Sporadic data (SCTE-35, cues, tally, analysis, telemetry) belongs here, not on a data flow.

### 5.4 Sizes and schemas

- `media.constraints.maxPayloadBytes` (integer >= 1): the maximum payload per grain for a vendor data payload. A runtime sizes the ring from it.
- `media.constraints.maxEventBytes` (integer >= 1): the maximum logical event size for an event port; the wire fragments at 4096 bytes.
- `media.schema` (URI reference): the payload schema for a data or event payload: a JSON Schema, a protobuf descriptor, or a DIT register entry. A vendor data port and an event port SHOULD set it. A registry renders it.

## 6. NMOS

Schema: `$defs/nmosIntegration`. The runtime registers the node and is the IS-05 controller for every MXL leg (`$defs/nmosIntegration`, description). The node implements the Node API; the runtime drives it.

| Field | Type | Meaning |
|---|---|---|
| `supported` | boolean, default `true` | |
| `is04.version` | string, default `">=1.3"` | IS-04 range. BCP-007-03 requires 1.3 or later. |
| `is05.version` | string, default `">=1.2"` | IS-05 range. BCP-007-03 requires 1.2 or later. |
| `is12.supported` | boolean, default `false` | The node exposes an IS-12 control endpoint. |
| `is12.controlBlocks[]` | array of objects (open) | The IS-12 control model bound to configuration parameters. |
| `bcp00703` | boolean, default `true` | Implements AMWA BCP-007-03, NMOS Support for MXL. |
| `receiverCapabilities` | boolean, default `true` | Advertises BCP-004-01 Receiver Capabilities. |

BCP-007-03 in one paragraph. The transport is `urn:x-nmos:transport:mxl` with `manifest_href: null`. The IS-05 transport parameters are exactly `mxl_domain_id` and `mxl_flow_id`; each is `null`, `"auto"` or a lowercase UUID, `"auto"` asks the Node to choose, and a Receiver's `mxl_flow_id` MUST NOT accept `"auto"`. A Node containing an MXL writer exposes a Source, a Flow and a Sender per flow, so `integrations.mxl.role` maps onto NMOS directly: `writer` means Senders, `reader` means Receivers. Controllers support BCP-004-01 Receiver Capabilities; a node with `receiverCapabilities: true` advertises them so the runtime can match `media.constraints` before it connects. The register gaps (the AMWA transports register does not yet list the MXL URN; `urn:x-nmos:format:event` is not in the formats register) do not change the manifest.

IS-12 control blocks. Each entry of `is12.controlBlocks[]` is an IS-12 control-model fragment that binds live properties to `spec.config[].id` values. The shape of an entry is IS-12's and is not constrained by this schema. A parameter with `requiresRestart: true` SHOULD NOT be bound, since changing it restarts the node.

## 7. Provisioning, the container contract and run-time packages

### 7.1 `spec.provisioning`

Schema: `$defs/provisioning`. Required: `type` and `image`.

| Field | Type | Meaning |
|---|---|---|
| `type` | `container` | The only value. Transport devices are airchain-file bindings (`spec.sources[]`, `spec.sinks[]`), not nodes. A future non-container type is a spec change, not a reserved word. |
| `image` | string | The wire image reference the runtime pulls: `registry/repo:tag` or `@digest`. Independent of `metadata.image.ref`, which is the canonical registry reference the OCI proxy resolves. |
| `platforms[]` | array of `<os>/<arch>`, unique, default `[linux/amd64]` | OCI platforms the image is published for. |
| `user` | `<uid>` or `<uid>:<gid>`, numeric only | The user the image runs as. Numeric only, because a named `USER` cannot be mapped to the ownership of the MXL Domain tmpfs, which the runtime assigns to this uid (`$defs/provisioning`, `user`). Non-root is recommended. |

### 7.2 The container contract

The contract is normative (`$defs/provisioning`, description). A node image:

1. MUST be published for every platform in `provisioning.platforms`, as an OCI image or manifest list, one tag.
2. MUST link the MXL SDK through the libmxl C ABI or an official binding (C++, Rust, Python, GStreamer) at a version inside `integrations.mxl.version`.
3. MUST run one process per container. A node that needs a sidecar is two containers; the manifest describes the one that touches MXL.
4. SHOULD run as the non-root uid in `provisioning.user`. The runtime makes that uid the owner of the Domain tmpfs it mounts.
5. MUST close every MXL writer cleanly on `SIGTERM` (or the signal in `lifecycle.shutdown.signal`) within `lifecycle.shutdown.typicalSeconds`, so that readers see an orderly end and the runtime can reclaim the ring.
6. MUST log to stdout and stderr, and MUST NOT depend on a writable log path.
7. MUST take configuration from environment variables or a mounted file, keyed by `spec.config[].id`, and MUST NOT require an interactive step.
8. MUST NOT author an MXL Domain path or a flow id (section 3). It reads the variable named by `domain.env` and the flow ids it is given.
9. MUST expose the probes declared in `health.probes[]` and the metrics declared in `health.metrics[]` at the locations declared.

This is the contract mxl-k8s and the upstream examples imply, written down once.

### 7.3 OCI labels

A node image SHOULD carry the standard annotations `org.opencontainers.image.title`, `org.opencontainers.image.version`, `org.opencontainers.image.source`, `org.opencontainers.image.licenses` and `org.opencontainers.image.description`, and SHOULD carry these airchain labels, each equal to the manifest field it names:

| Label | Equals |
|---|---|
| `io.airchain.name` | `metadata.name` |
| `io.airchain.publisher` | `metadata.publisher` |
| `io.airchain.version` | `metadata.version` |
| `io.airchain.manifest-version` | `metadata.manifestVersion` |
| `io.airchain.ref` | `metadata.ref`, or `<publisher>/<name>` when `ref` is absent |

A registry MAY check them at publish time and SHOULD warn on a mismatch. They let a tool that has only the image find the manifest. Nothing in the manifest schema carries them; they live on the image.

### 7.4 `spec.runtimePackages[]`

Schema: `$defs/runtimePackage`. Run-time artifacts the runtime delivers beside the service image. Required: `id`, `kind` and `ref`, and `mountPath` when `kind` is `image-volume` (`$defs/runtimePackage`, `allOf`). Items are unique.

| Field | Meaning |
|---|---|
| `id` | Stable identifier, `^[a-z][a-z0-9-]*$`. |
| `kind` | `image-volume`: an OCI image mounted read-only as a volume (Kubernetes image volumes). `init-container`: an image whose contents are copied into a shared emptyDir before the service starts. |
| `ref` | OCI reference of the package image. |
| `mountPath` | Where the package appears inside the service container. Required for `image-volume` packages; an `init-container` package that omits it leaves the location to the runtime's shared volume. |
| `description` | Free text. |
| `optional` | Default `false`. `true` when the node runs, degraded, without the package. |

Two real-world patterns:

- Model weights as an image volume. The weights are large, immutable and versioned separately from the service. Publish them as an OCI image, declare `kind: image-volume`, and the runtime mounts them read-only at `mountPath`. The service image stays small and the weights are shared between instances on a host.
- A licensed runtime library as an init-container copy. A third-party runtime whose licence forbids redistribution inside the service image ships as its own image; `kind: init-container` copies it into a shared volume at start, and the service loads it from `mountPath`. Whether the operator may run that library is a `spec.requires[]` matter (section 7.5), not a `runtimePackages[]` one.

A runtime that cannot deliver a package that is not `optional` MUST refuse to start the node with a condition naming the package. It MUST NOT start the service and let it crash-loop.

### 7.5 `spec.requires[]`

Runtime features or licensed components the node needs before it can start (`$defs/spec`, `requires`). Each value matches `^[a-z][a-z0-9-]*$` and is unique. Well-known values: `st2110`, `ptp`, `gpu`, `npu`, `dpu`, `fpga`, `fabrics`, `ndi-runtime`. Vendor values use `x-<vendor>-<feature>`. A runtime that does not provide a listed feature MUST refuse the node with a condition naming the feature instead of starting it. A registry SHOULD label the node with its requirements. This is not licensing: `requires` says what the runtime must have, `spec.license` says what the operator must hold. The two axes are kept apart on purpose.

## 8. Health, configuration, ports and resources

### 8.1 `spec.health`

Schema: `$defs/health`, `$defs/probe`, `$defs/metric`, `$defs/event`. The block is closed, and `metrics` and `events` live only here. A manifest with `spec.metrics` or `spec.events` fails validation.

Probes (`probes[]`): `kind` (`liveness`, `readiness`, `startup`; required), `type` (`http`, `grpc`, `tcp`, `exec`; required), `path`, `port` (1 to 65535), `command[]`, `intervalSeconds`, `timeoutSeconds`, `failureThreshold` (>= 1), `description`. What each type requires is enforced (`$defs/probe`, `allOf`): `http` requires `path` and `port`; `grpc` and `tcp` require `port`; `exec` requires `command`.

Defaults when a probe kind is absent. A node with no `liveness` probe is live while its process runs: the runtime restarts it when the process exits and at no other time. A node with no `readiness` probe is ready once it is live. A node with no `startup` probe is subject to its liveness probe from the start. These are the container-platform defaults, so a node that has no health endpoint declares nothing; it does not invent a probe or a vendor key to say so.

Metrics (`metrics[]`): `id` (`^[a-z][a-z0-9_]*$`; required), `displayName`, `description`, `type` (`counter`, `gauge`, `histogram`, `summary`; required), `unit`, and `source`:

- `source.transport` (required when `source` is present): how a runtime fetches the metric. One of `prometheus`, `json-field`, `websocket`, `grpc`.
- `source.locator`: transport-specific. A Prometheus metric name; for `json-field`, `<METHOD> <path> <dotted.field>` or `<path>#<json-pointer>`.

A metric without `source` is a Prometheus metric whose metric name is its `id` (`$defs/metric`, `source` description).

Events (`events[]`): `id` (`^[a-z][a-z0-9_]*$`; required), `severity` (`info`, `warning`, `critical`; required), `description`.

### 8.2 `spec.config[]`

Schema: `$defs/configParam`. Required: `id` (`^[a-z][a-z0-9_]*$`) and `type` (`string`, `number`, `integer`, `boolean`, `enum`, `object`, `array`, `secret-ref`, `node-ref`). Other fields: `displayName`, `description`, `default`, `values[]` (for `enum`), `range` (`[min, max]`, exactly two numbers), `unit`, `required` (default `false`), and three more:

- `requiresRestart` (default `false`): changing the value restarts the node rather than applying live.
- `items`: the JSON Schema of the elements of an `array` parameter, or of the value of an `object` parameter. Open object.
- `placeholder` (default `false`): the value is a rate or raster the runtime overrides from the upstream flow definition (section 3.4). Advisory.

### 8.3 Ports and `cardinality`

Schema: `$defs/port`, `$defs/portCardinality`. A port is one MXL flow the node reads (`spec.inputs[]`) or writes (`spec.outputs[]`). Required: `id` (`^[a-z][a-z0-9_-]*$`, unique within the node) and `media`. Other fields: `displayName`, `description`, `required` (default `false`; when `true` a chain MUST connect the port), `maxConnections` (integer >= 1; fan-out for an output, fan-in for an input) and `cardinality`.

`cardinality` declares a dynamic port family: a port declared once that a chain may instantiate N times. `min` (integer >= 0, default 1), `max` (integer >= 1; omit for unbounded), `indexPattern` (a template containing `{index}`, for example `pip-video-{index}`, which gives the instantiated port ids). A port without `cardinality` is a single port.

### 8.4 `spec.resources`

Schema: `$defs/resources`, `$defs/resourceQuantities`, `$defs/accelerator`, `$defs/acceleratorApi`, `$defs/versionRange`.

- `requests` and `limits`: `cpu`, `memory`, `gpu` and `hugepages` as Kubernetes quantities, pattern-enforced (`$defs/resourceQuantities`): an integer or decimal with an optional suffix `m`, `k`, `M`, `G`, `T`, `P`, `E`, `Ki`, `Mi`, `Gi`, `Ti`, `Pi` or `Ei`, for example `500m`, `2`, `256Mi`, `4Gi`. For Kubernetes-shaped runtimes.
- `accelerators[]`: the accelerator devices the node uses, described below.
- `crm`: the JT-DMF Compute Resource Management manifest body, verbatim. The CRM manifest is `apiVersion: mxl.media.fn/v1alpha1`, `kind: MxlMediaFunctionParameters`; its `spec.requirements` and `reference_platform` objects are carried here as `crm.requirements` and `crm.reference_platform`, both open, and nothing else (`crm` is otherwise closed). A registry emits the CRM manifest from this block without translation, and an orchestrator consumes it unchanged.

#### Accelerators

An accelerator is a platform resource the runtime schedules and exposes to the container, so it is declared in the core and not under a vendor key. Each entry of `accelerators[]` is one class of device:

| Field | Required | Meaning |
|---|---|---|
| `kind` | yes | `gpu`, `npu`, `dpu` or `fpga`. |
| `use` | yes | `required`: the node cannot start without the device. `optional`: the node runs without it and uses it when present, for example hardware decode with a software fallback. |
| `vendor` | no | `nvidia`, `amd`, `intel`, `apple`, `any` (the default) or `x-<vendor>-<name>`. Name a vendor when the APIs tie the node to one. |
| `driver` | no | Host driver versions, in the vendor's own numbering (NVIDIA `>=580`). |
| `memory` | no | Minimum device memory per device, as a Kubernetes quantity (`8Gi`). |
| `apis[]` | no | The APIs the node calls: `name`, and optionally `version` and `computeCapability`. |

`apis[].name` well-known values: `cuda`, `nvenc`, `nvdec`, `nvjpeg`, `tensorrt`, `vulkan`, `opencl`, `rocm`, `hip`, `level-zero`, `oneapi`, `vaapi`, `vdpau`, `metal`. Vendor values use `x-<vendor>-<api>`.

Versions are `$defs/versionRange`: a version (`13.0`), one comparator (`>=13.0`), or a lower and an upper bound separated by a space (`>=13.0 <14.0`). Components compare numerically.

The device count is `requests.gpu` (and `limits.gpu`), which stays the Kubernetes quantity. When an accelerator is `required` and `requests.gpu` is absent, the count is 1.

CUDA. A container carries the CUDA runtime it was built with; the host supplies the driver. Three things decide whether a CUDA node can run on a host, and the manifest states each one:

- `apis[{name: cuda}].version`: the CUDA version the host driver must support, which is the CUDA runtime in the image. An image built on CUDA 13.0 declares `>=13.0`. CUDA's minor-version compatibility lets a 13.x driver run any 13.y runtime, so a lower bound is normally enough.
- `driver`: the minimum NVIDIA driver, when the node needs more than the CUDA version implies (a newer NVENC API, a driver bug fix). Optional: without it, the runtime derives the minimum from NVIDIA's CUDA-to-driver table.
- `apis[{name: cuda}].computeCapability`: the GPU architectures the image's kernels run on. It follows the architectures the code was compiled for; PTX in the image lets the driver compile for newer devices, so a lower bound is normally enough. CUDA 13 dropped devices below compute capability 7.5, so a CUDA 13 image declares at least `>=7.5`. The schema accepts `computeCapability` only on `cuda`.

Video SDKs version separately from CUDA: `nvenc` and `nvdec` take the Video Codec SDK API version (`>=13.0`), which sets its own driver floor.

```yaml
spec:
  requires: [gpu]
  resources:
    requests: { cpu: "2", memory: 4Gi, gpu: "1" }
    accelerators:
      - kind: gpu
        use: required
        vendor: nvidia
        driver: ">=580"
        memory: 4Gi
        apis:
          - { name: cuda, version: ">=13.0", computeCapability: ">=7.5" }
          - { name: nvenc }
```

Runtime rules. A runtime that cannot meet a `required` accelerator, including its `driver`, `version`, `computeCapability` and `memory`, MUST refuse the node with a condition naming the unmet requirement, as for `spec.requires[]` (section 7.5). For an `optional` accelerator a runtime MAY run the node without the device, MAY prefer placing it where the device exists, and MUST NOT refuse the node for lacking it. On Kubernetes the requirements map onto node labels published by NVIDIA GPU Feature Discovery (`nvidia.com/cuda.driver.*`, `nvidia.com/cuda.runtime.*`, `nvidia.com/gpu.compute.*`, `nvidia.com/gpu.memory`) or onto a DRA device class; the manifest does not prescribe either.

Tie to `spec.requires[]`. An accelerator with `use: required` MUST have its `kind` in `spec.requires[]`; the schema enforces this (`$defs/spec`, `allOf`). `requires` stays the one list a runtime checks first, and `accelerators` carries the detail. The JT-DMF CRM `reference_platform.host_capabilities.gpu[]` block describes the benchmark hardware, not a requirement, and is carried in `crm` unchanged.

The node manifest is the identity, packaging, port, configuration, discovery and licensing layer above the CRM resource contract. It does not redefine resource semantics, and it does not use the name "Media Function Descriptor". `spec.performance` stays free-form (`additionalProperties: true`); conventional keys are in `reference.md`.

## 9. Licensing

Two independent blocks: `metadata.license` is the posture the registry shows and the acquisition gate enforces; `spec.license` is the run-time entitlement. A GPL node can need no entitlement. A `LicenseRef-Vendor-EULA` node can need a DSL lease.

### 9.1 Posture: `metadata.license`

Either an SPDX identifier or `LicenseRef-<name>` (the source licence only), or the object (`$defs/metadataLicense`): `kind` (required), `summary` (at most 200 characters), `terms_url` (URI reference) and `contact` (email, `mailto:` or `https://`; required by the registry quality gate when `kind` is `commercial`).

| `kind` | Meaning | Registry, runtime and CLI behaviour |
|---|---|---|
| `free` | Anyone may pull and run. | Anonymous pull. |
| `commercial` | An entitlement from the publisher is required to pull. | A pull requires a valid entitlement token. |
| `unspecified` | The publisher has not declared. This is LOCKED. | Treated exactly like `commercial` by registries, runtimes and CLIs. |

Fail-closed is the only reading under which an undeclared posture cannot leak a commercial node.

### 9.2 Entitlement: `spec.license.entitlement`

Schema: `$defs/license`, `$defs/entitlement`. `spec.license` is optional; when it is present, `entitlement` is required and `entitlement.model` is required. A manifest without `spec.license` has no run-time entitlement: it means `entitlement.model: none` (`$defs/spec`, `license` description; `$defs/license`, description). The vocabulary is IAMT Dynamic Software Licensing v1.0.0 (2026-09-07), adopted declaratively. `issuer` (`name`, `url`, `contact`) and `display` (`name`, `url`, `termsSummary`, `trial.available`, `trial.url`) are descriptive.

| Field | Values | Meaning |
|---|---|---|
| `model` | `none`, `byol`, `dsl` | `none`: no run-time entitlement. `byol`: the operator supplies a vendor licence secret. `dsl`: the node obtains a lease from a DSL control plane the publisher names. |
| `onMissingLicense` | `STOP` (default), `DEGRADE` | Enforcement action when no entitlement is available at start, in DSL vocabulary. `DEGRADE` means the node runs in a node-defined reduced mode. |
| `byol.secretRef.path` | URI | Required when `model` is `byol`. `vault://`, `env://`, `aws-sm://`, `azure-kv://`, `gcp-sm://` or `k8s://<secret-name>`. |
| `byol.secretRef.format` | `opaque` (default), `jwt`, `json`, `x509` | How the runtime presents the secret to the node. |
| `byol.secretRef.envVar` | string, default `AIRCHAIN_LICENSE` | The environment variable the runtime injects the secret under. |
| `dsl.controlPlane` | URI | Required when `model` is `dsl`. Base URL of the publisher's DSL control plane. |
| `dsl.app` | string | Required when `model` is `dsl`. DSL application identifier. |
| `dsl.allowedModalities[]` | `time`, `process`, `outcome`, `credit`, `perpetual`; unique | Lease modalities the publisher offers. |
| `dsl.dimensions[]` | `{ name, maxQuantity }`; `name` required | Licensed dimensions, for example channels. |
| `dsl.defaultPolicy` | `renewBeforeSeconds`, `offlineGraceSeconds`, `onGraceExhausted` (`DRAIN`, `DEGRADE`, `STOP`) | The publisher's default lease policy, passed through to a DSL-capable license agent. |

DSL field names stay inside the `dsl` block so they can track IAMT revisions without re-cutting the open schema. This specification does not claim any DSL profile.

### 9.3 The registry's role

In DSL terms the registry is an entitlement registry and an acquisition gate. It records which identities hold an entitlement to pull a node, and the OCI proxy refuses a pull without one. It is never a lease issuer: it issues no leases, verifies no workload identity, signs nothing and meters nothing, and a running node needs no connectivity to it. Nothing in `spec.license` is enforced by the registry. The block is a declaration the registry displays and a DSL-capable runtime acts on by taking a lease from the publisher's control plane. `spec.requires[]` (section 7.5) is the other axis and is not licensing.

## 10. Extension policy

Every object in the schema is closed (`additionalProperties: false`) and admits vendor keys through one pattern, `^x-[a-z0-9]+-[A-Za-z0-9_.-]+$`, read as `x-<vendor>-<key>`. A conforming validator MUST accept such a key wherever an object admits it and MUST NOT attach meaning to one it does not define. A runtime that defines a key under its own vendor prefix MAY act on it; every other runtime ignores it. The vendor prefix is the vendor's registry slug: `x-acme-*` belongs to the publisher `acme`, and in general `x-<vendor>-*` to `<vendor>`.

What a vendor key is for. A vendor key carries something a runtime acts on that the core does not define and that only that vendor's runtime understands, for example a scheduling hint for its own fabric. It is not for:

- implementation detail: the libraries, framework, pipeline or language inside the container (a GStreamer pipeline, an SDK name, a DPDK note). The manifest describes the node's contract: its flows, configuration, requirements, health and licence. How the node meets that contract is the publisher's business and belongs in its documentation;
- a platform concept the core lacks: a GPU, a CUDA version, a liveness rule. Those are spec gaps, and the fix is a core field;
- a copy of a core field: a second description, a second realtime flag, a second CPU architecture list beside `spec.provisioning.platforms`;
- documentation: usage snippets, long-form catalogue prose. Those belong in `spec.ui.longDescription`, the publisher's homepage or its README.

`spec.integrations` is closed too (`$defs/integrations`): the named blocks are `mxl`, `nmos`, `standards` and `vendorRest`. An integration the node exposes to other systems belongs there; a library the node uses internally does not appear at all. The objects that stay open by design, because their shape belongs to another specification: `media.flowDefinition` (IS-04 Flow), `resources.crm.requirements` and `resources.crm.reference_platform` (JT-DMF CRM), `configParam.items` (JSON Schema), `integrations.nmos.is12.controlBlocks[]` items (IS-12), `integrations.vendorRest` (OpenAPI), `examples[].config` and `spec.performance`. Two small objects are closed without the vendor pattern, by design, because their shape is upstream's: `rational` and `flowDefinition.components[]` (IS-04). A vendor key there is rejected.

Moving a key out of a vendor namespace into the core is a spec change.

## 11. Worked example

[`examples/test-pattern.node.airchain.yaml`](./examples/test-pattern.node.airchain.yaml) is the canonical manifest: the quickstart test-pattern source, which wraps the upstream `mxl-gst-testsrc`. It validates against `node-manifest.schema.json` and is reproduced here in full.

```yaml
# Canonical Node Manifest example: the quickstart test-pattern source.
# A node is an MXL media function. It never authors its Domain path or
# its flow ids; the runtime hands it MXL_DOMAIN and it derives the ids of
# the flows it writes from its own identity and output port.
apiVersion: airchain.io/v1
kind: Node
metadata:
  name: test-pattern
  version: 0.2.0
  manifestVersion: "0.1"
  publisher: mxl-examples
  ref: mxl-examples/test-pattern
  description: SMPTE colour bars and a 1 kHz tone written to MXL (wraps mxl-gst-testsrc).
  license:
    kind: free
    summary: Apache-2.0. Wraps the upstream dmf-mxl GStreamer test source.
    terms_url: https://github.com/AirChainLive/airchain/blob/main/LICENSE
  image:
    ref: mxl-examples/test-pattern:0.2.0
  tags: [source, test, quickstart]
spec:
  role: source
  provisioning:
    type: container
    image: ghcr.io/airchainlive/test-pattern:0.2.0
    platforms: [linux/amd64, linux/arm64]
    user: "1000:1000"
  outputs:
    - id: video_out
      displayName: Video (MXL)
      media:
        type: video/v210
        constraints:
          width: [1920, 1280]
          height: [1080, 720]
          frameRates: [25, 29.97, 30, 50, 59.94, 60]
          colorspace: BT709
        flowDefinition:
          # Only what the node fixes. Raster and rate come from config.
          format: urn:x-nmos:format:video
          media_type: video/v210
          interlace_mode: progressive
    - id: audio_out
      displayName: Audio (MXL)
      media:
        type: audio/float32
        constraints:
          sampleRates: [48000]
          channels: [2]
        flowDefinition:
          # Channel count comes from config.
          format: urn:x-nmos:format:audio
          media_type: audio/float32
          bit_depth: 32
  config:
    - id: pattern
      displayName: Pattern
      type: enum
      values: [smpte, snow, black, checkers]
      default: smpte
    - id: width
      displayName: Width
      type: integer
      required: true
      unit: px
    - id: height
      displayName: Height
      type: integer
      required: true
      unit: px
    - id: frame_rate
      displayName: Frame rate
      type: object
      required: true
      description: Rational frames per second, e.g. {numerator 60000, denominator 1001}.
    - id: channels
      displayName: Audio channels
      type: integer
      required: true
    - id: tone_hz
      displayName: Tone frequency
      type: integer
      default: 1000
      unit: Hz
      range: [20, 20000]
  resources:
    requests: { cpu: 500m, memory: 256Mi }
    crm:
      requirements:
        cpu: { cpu: "500m" }
        memory: [{ type: ram, size: 256Mi }]
  health:
    probes:
      - kind: readiness
        type: http
        path: /healthz
        port: 8080
    metrics:
      - id: grains_written_total
        type: counter
        source: { transport: prometheus, locator: airchain_grains_written_total }
    events:
      - id: writer_restarted
        severity: warning
  integrations:
    mxl:
      version: ">=1.1.0 <2.0.0"
      role: [writer]
      flowTypes: [video, audio]
      domain:
        env: MXL_DOMAIN
    nmos:
      supported: true
      bcp00703: true
  lifecycle:
    startup: { typicalSeconds: 2, maxSeconds: 10 }
    shutdown: { graceful: true, typicalSeconds: 2, signal: SIGTERM }
  license:
    entitlement:
      model: none
  ui:
    displayName: Test Pattern
    categories: [video, audio, utility]
    badge: community
examples:
  - name: 1080p59.94 bars, stereo
    config:
      pattern: smpte
      width: 1920
      height: 1080
      frame_rate: { numerator: 60000, denominator: 1001 }
      channels: 2
```

Reading it:

- `metadata.manifestVersion: "0.1"` is the gate. `publisher`, `name` and `ref` agree. `license.kind: free` means anonymous pull. `image.ref` is the canonical reference; `spec.provisioning.image` is the wire one.
- `spec.role: source` with `integrations.mxl.role: [writer]` and `flowTypes: [video, audio]`: the node writes two flows and reads none. `domain.env: MXL_DOMAIN` is where it gets its Domain. There is no path and no flow id anywhere in the file.
- Each output names a registered type and carries a `flowDefinition` whose `media_type` equals `media.type`. `grain_rate` is rational (`60000/1001`). The audio template carries MXL's `channel_count`. `constraints` say what the node can produce; the template says what it produces by default.
- `config` entry `frame_rate` is `placeholder: true`: a runtime that knows the downstream need overrides it. `tone_hz` uses `range`.
- `resources.crm.requirements` is the CRM body a registry emits verbatim; `requests` is the Kubernetes shape.
- `health.metrics[0].source` is a Prometheus metric with its locator.
- `integrations.nmos.bcp00703: true` (also the default) says the runtime can connect it over IS-05 with `mxl_domain_id` and `mxl_flow_id`.
- `license.entitlement.model: none`: no run-time entitlement.
- `examples[]` gives a registry one rendered configuration and a quality gate something to run.

Validate with `airchain validate`, or with any JSON Schema 2020-12 validator against `node-manifest.schema.json`.

## 12. Conformance

"Validates" means all of the following:

1. The document is valid against `node-manifest.schema.json` under JSON Schema 2020-12 semantics. A validator SHOULD enable `format` assertions (`uri`, `uri-reference`).
2. `metadata.ref`, when present, equals `metadata.publisher`, `/`, `metadata.name` (`$defs/metadata`, `ref`); `metadata.image.ref`, when present, is `metadata.publisher`, `/`, `metadata.name`, `:`, `metadata.version` (`$defs/metadataImage`, `ref`).
3. For every port with a registered `media.type`: `flowDefinition.media_type`, when present, equals `media.type`, and `media.flowType`, when present, is the type's flow type (section 4.2).
4. For every port with a vendor `media.type`: `requiresSdkExtension` and `flowType` are present; for every `event/*` port that states a `flowType`, it is `event`. The schema enforces both.

The version clause. A runtime MUST validate a document against `node-manifest.schema.json` and MUST reject a document whose `metadata.manifestVersion` is not `"0.1"`.

Registries. A registry MUST surface `media.requiresSdkExtension` on every port that declares it and `metadata.deprecated` on every node that declares it, at the point of lookup: the node page, the search result and the CLI `inspect` output. A registry MUST keep serving a deprecated manifest (section 2). A registry SHOULD record `metadata.image.digest` at publish time, SHOULD check the OCI labels in section 7.3, SHOULD label a node by its `spec.requires[]`, and MAY emit a CRM manifest from `spec.resources.crm`.

Runtimes. A runtime MUST honour the version clause; MUST provide the Domain as section 3.1 says and MUST NOT ask the node for a flow id; MUST NOT connect across an incompatible `requiresSdkExtension` (section 5.2); MUST refuse, with a condition, a node whose `spec.requires[]` or `use: required` accelerators (section 8.4) it cannot meet or whose non-optional `spec.runtimePackages[]` it cannot deliver (section 7); and MUST treat `metadata.license.kind: unspecified` as `commercial` (section 9.1).

Conformance table. Each runtime that consumes manifests publishes one row, in its own documentation, from this template:

| Runtime | Manifest version | Chain version | Bindings supported | Notes |
|---|---|---|---|---|
| `<runtime>` `<version>` | `0.1` | `0.1` | for example `nmos-sender, external-source, nmos-receiver` | ref policy, closed enums, SDK extensions and `requires[]` features provided, deviations |

## 13. Open questions

Where this document thinks the schema is wrong or silent, it says so here and changes nothing.

1. **Event ports are tied to the node block in prose only.** The schema forces `flowType: event` on an `event/*` port, but nothing ties the port to `integrations.mxl.flowTypes` containing `event` or to `capabilities.eventFlows` (section 5.3). The DIT label scheme for `event/x-<vendor>:<name>` is also open until dmf-mxl #720 merges.
2. **`metadata.ref` is optional.** Every manifest sets it and the registry addresses by it; requiring it costs nothing.
3. **`source.transport: websocket` and `grpc` have no defined `locator` shape.** The schema admits them. Define the locator or mark them reserved in the description.
4. **Where the well-known `requires[]` values live.** The schema description lists five; nothing says where a new one is registered or how a runtime advertises what it provides. The vendor form `x-<vendor>-<feature>` is prose only; the pattern accepts any lowercase token.
5. **OCI labels are prose only** (section 7.3). No schema field, no quality gate. Decide whether a registry checks them at publish and whether a mismatch is a warning or a refusal.
6. **`spec.performance` has no schema** (a candidate for after the first release).
7. **The role rules stay prose-only.** An `analyzer` MUST declare a data or event output or a metric; `source` and `sink` SHOULD declare no media inputs or outputs respectively. The schema does not encode them. Decide whether the analyzer rule becomes a hard schema rule and the source and sink rules stay warnings, and where a validator is told so.
8. **No `spec.ui.custom`.** `spec.ui` is closed and the only home for a custom panel is a vendor key `x-<vendor>-<key>` under `spec.ui`. Confirm that is intended, or reserve the key.
9. **Quality gate names.** The registry and CLI quality gates (`displayName_trivial`, `no_homepage_url`, `no_long_description` and the rest) should be listed in the conformance section once they are stable.

