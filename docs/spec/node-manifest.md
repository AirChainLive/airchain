# Node Manifest

**Status:** Draft 0.1, unreleased. There is one version until the first release; this document has no history, changelog or migration notes.
**Authoritative schema:** [`node-manifest.schema.json`](./node-manifest.schema.json) (this directory, JSON Schema 2020-12). Where this document and the schema disagree, the schema is right and this document has a bug.
**Companion documents:** [`reference.md`](./reference.md) (field-by-field lookup); [`media-types.md`](./media-types.md) (the vocabulary, non-normative); [`airchain-spec.md`](./airchain-spec.md) (the chain file that instantiates nodes); and the canonical example [`examples/test-pattern.node.airchain.yaml`](./examples/test-pattern.node.airchain.yaml).

A node is one MXL media function: inside a graph it moves media only as MXL flows, and it ships as one or more containers, every one of which its manifest lists. The manifest describes that function: its identity, its containers, the flows it reads and writes, its settings and its own control API, what it needs from the runtime, the ports it listens on, the storage it needs, the services it calls, how it is observed and how it is licensed. It states the MXL rules (the Domain is runtime-provided, flow ids are never authored, and every node goes live over NMOS with the MXL transport of BCP-007-03), uses the AMWA-registered MXL media types and the IS-04 flow definition as the per-port template, defines data and event ports with declared SDK extensions, declares run-time entitlement in IAMT DSL vocabulary, declares run-time packages, feature requirements, every external service the node calls, every port it listens on and the storage it needs, defines the endpoint the platform pushes settings to, and closes every object to unknown keys except vendor extensions.

A runtime, throughout this document, is the platform that imports and runs airchain files.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be interpreted as described in RFC 2119 when they appear in capitals.

## 1. Document and identity

- `apiVersion` is `airchain.io/v1` and `kind` is `Node`.
- `metadata.manifestVersion` is required and its only legal value is the string `"0.1"` (`$defs/metadata`, `const`). A runtime MUST reject a document that declares anything else, or nothing.
- `metadata.name` (`^[a-z][a-z0-9-]*$`), `metadata.version` (semver), `metadata.publisher` (the registry namespace) and `metadata.ref` are required; `spec.role` is required.
- `metadata.ref` MUST equal `<publisher>/<name>`.
- `metadata.image.ref`, when present, is `<publisher>/<name>:<version>`, the canonical image reference a registry's OCI proxy resolves; `metadata.image.digest` is the OCI digest a registry records at publish time (section 7). `spec.provisioning.image` is the wire reference the runtime pulls; the two may differ.
- `metadata.license` is the licensing posture (section 9.1).
- `spec.role` is one of the roles in section 1.1.
- `spec.ui`, `spec.actions`, `spec.preview` and `spec.lifecycle` describe presentation, operator actions, an inline preview stream and lifecycle hooks. Their field tables are in [`reference.md`](./reference.md); each object is closed to unknown keys except `x-<vendor>-<key>`.
- `spec.operatorSurface` declares the GUI the node serves for operating it (section 8.3). Section 8.0 says how a node's control is organised.
- `examples[]` gives a registry rendered configurations. Its field table is in [`reference.md`](./reference.md).

### 1.1 Roles

`spec.role` says what the node does with media. There are four roles. The role rules are part of "validates" (section 12), and the schema enforces them (`$defs/spec`, `allOf`).

| Role | What it is | Rules |
|---|---|---|
| `source` | Brings media into MXL from outside: a device or protocol ingest, a file player, a remote guest. | MUST declare at least one output port. MAY declare input ports that carry a return feed out through the crossing (the programme sent back to a remote guest); it does not derive its outputs from them. |
| `generator` | Creates content itself, with no input and no media from outside: a test pattern, a tone, a slate, a clock. | MUST declare at least one output port and no input port. |
| `transform` | Reads flows and writes flows derived from them, whatever the output carries: video, audio, ancillary, data or events. A function that reads media and writes its findings as a data flow is a transform. | MUST declare at least one input port and at least one output port. |
| `sink` | Reads flows and writes none: a recorder, a protocol egress, a meter that reports only through `spec.health`. | MUST declare at least one input port and no output port. |

A validator MUST report a broken MUST in this table as an error.

## 2. Deprecation: `metadata.deprecated`

A publisher declares that new graphs should not use a node, and names what to use instead, with `metadata.deprecated` (`$defs/metadataDeprecated`, closed):

```yaml
metadata:
  deprecated:
    since: "2026-08-17"
    reason: >
      Superseded by a sender that supports ST 2022-7 and audio.
    replacement: "acme/st2110-send@^2.0.0"
```

- **`since`** (required): ISO-8601 date on which the deprecation was declared. Registries sort and age-display on it.
- **`reason`** (required): why, in operator terms. A deprecation without a reason reads as arbitrary, and an operator who cannot see it cannot judge how urgently to move.
- **`replacement`** (required): what to use instead: another ref with its version specifier (`"acme/srt-gateway@^2.0.0"`, airchain-spec.md Part 4), or a ref plus configuration (`"acme/srt-receive@^1.0.0 with mode: listener"`). Where nothing replaces the node, say so (`"none"`) so the reader can tell "no replacement" from "the author forgot".

| Question | Answer |
|---|---|
| Does the registry stop serving the manifest? | No. It MUST keep serving it; deployments in the field resolve against it. |
| Does a running instance stop? | No. A runtime MUST keep reconciling instances materialized before the deprecation. |
| Can a new or edited graph use it? | No. Airchain-file validation rule 12 refuses a ref whose resolved manifest carries `metadata.deprecated`, naming the replacement. |
| Does `airchain publish` reject it? | No. Publishing a deprecated manifest is how the deprecation reaches consumers. |
| Should an editor list it in a palette? | No. It SHOULD offer the replacement instead. |

Set `spec.ui.badge: deprecated` alongside: this block is what tooling reads, the badge is what a person sees.

## 3. A node is an MXL node

This section is normative for every node. Every node reads or writes MXL flows, whatever its role, so every node MUST declare `spec.integrations.mxl` with `supported` either `true` or absent (`$defs/spec` and `$defs/integrations`, `required`; `$defs/mxlIntegration`, `supported`). A function that does not read or write MXL flows is not a node under this specification. A platform connects those flows in one way, over NMOS, so every node MUST also declare `spec.integrations.nmos` (section 6).

### 3.1 The Domain is runtime-provided

An MXL Domain has two identities, and both are legitimate. The SDK addresses it by filesystem path. NMOS addresses it by UUID, read from `domain_def.json` as AMWA BCP-007-03 defines it. The runtime owns both. A node is attached to exactly one Domain by the runtime.

- A node MUST NOT author a Domain path. It MUST NOT assume `/dev/shm`, `/dev/shm/mxl`, `/run/mxl/domain` or any other location.
- A node receives its Domain path through the environment variable named in `integrations.mxl.domain.env`. The default is `MXL_DOMAIN` (`$defs/mxlIntegration`, `domain.env`). A node reads the Domain's UUID from `domain_def.json` in the Domain: it is the `mxl_domain_id` of its Senders and Receivers (section 6).
- A manifest MUST NOT carry a Domain path or a flow id anywhere, including `spec.config`. Configuration parameters such as `mxl_domain_path`, `mxl_video_flow_id`, `mxl_audio_flow_id` or `*_flow_label` MUST NOT be declared.

### 3.2 Flow ids are never authored

- A node receives the id of every flow it reads from the runtime, over IS-05: the `mxl_flow_id` staged on the flow's Receiver (section 6). There is no other route. No setting, environment variable or file carries a flow id.
- A node writes each flow under the id the runtime gives it: the `mxl_flow_id` staged on the flow's IS-05 Sender (section 6). When the runtime stages `"auto"` there, as BCP-007-03 allows on a Sender, the node chooses the id and the runtime reads it from the Sender's `/active`. How a node chooses is its own, and a runtime MUST NOT depend on it. How a runtime derives the ids it stages (the UUID namespace, the inputs to the hash) is runtime-defined and is not part of this specification. Two runtimes MAY derive differently; a node MUST NOT depend on the derivation.
- A flow can exist before its writer starts and outlive the writer's restarts: a runtime MAY create a flow, or keep one alive, independently of the node that writes it. A node given the id of a flow that exists opens it. It MUST NOT delete or recreate a flow it was given, and when the existing flow definition does not match its own it reports a condition instead of replacing the flow.
- The runtime makes every MXL connection, over IS-05 (section 6). A node MUST NOT connect itself to another node's flow; it reads what it is told to read.
- A node never knows whether a flow it reads was written on its own host or replicated into its Domain from another host. Cross-host replication is a runtime concern (section 3.3, `fabrics`).

### 3.3 `spec.integrations.mxl`

Schema: `$defs/mxlIntegration`. Every object is closed except for vendor keys (section 10).

| Field | Type | Meaning |
|---|---|---|
| `supported` | boolean, default `true` | MUST be `true` or absent, whatever the node's role; the schema enforces this. |
| `version` | string, default `">=1.1.0 <2.0.0"` | Semver range of the MXL SDK the node is built against. This draft targets MXL 1.1.0. The Flow API is unchanged across 1.x, so a range is the right shape. |
| `role` | array of `reader`, `writer`; one or two unique items | Whether the node reads flows, writes flows or both. Required. |
| `flowTypes` | array of `video`, `audio`, `ancillary`, `data`, `event`; unique | Flow types the node reads or writes. Required. |
| `capabilities.fabrics` | boolean | Reads or writes flows replicated across hosts by mxl-fabrics (MXL 1.1). |
| `capabilities.syncGroups` | boolean | Uses Flow Synchronization Groups (MXL 1.1). |
| `capabilities.eventFlows` | boolean | Reads or writes event flows (MXL 1.2). Reserved until that release ships. |
| `domain.env` | string, default `MXL_DOMAIN` | The environment variable that carries the Domain path. |
| `fabrics.role` | `initiator`, `target`, `both` | The node's side of a cross-host replication. |
| `fabrics.providers` | array of `tcp`, `verbs`, `efa`, `shm`; unique | libfabric providers the node supports. |
| `fabrics.linuxCapabilities` | array of string; unique | Linux capabilities the container needs for the provider, for example `IPC_LOCK` and `SYS_RESOURCE`. |

Upstream distinguishes features by minor version without ABI breaks, so `version` says what the node links against and `capabilities` says what it uses. Target-information exchange for fabrics is out of band and therefore a runtime concern; the manifest declares needs, not addresses (`$defs/mxlIntegration`, `fabrics`). This document uses "fabrics" for cross-host MXL replication only. The word "fabric" alone is taken by ST 2022-7 in the airchain file (`fabric: red` or `blue`) and is not used here for anything else.

### 3.4 Format propagation

Port `media.constraints` declare what a node can accept or produce. They are capability, not configuration (`$defs/mediaConstraints`, description). A runtime MAY propagate the upstream flow definition into a reader's effective format when the node passes essence through. A configuration parameter whose value is a rate or raster that the upstream flow decides is marked `placeholder: true` (`$defs/configParam`); a runtime overrides such a value from the upstream flow definition, and the manifest default is what the node uses when nothing is connected. A transforming node (a scaler, a frame-rate converter) does not mark its output format as a placeholder, because the output is its own decision. The flag is advisory.

### 3.5 Evidence base

These are the precedents the rules above were tested against. They are cited as evidence, not incorporated by reference, and nothing in them is normative for another runtime.

- Runtime practice: one MXL Domain per host, identified by a UUID in `domain_def.json`, with the path never carried on the wire.
- Runtime practice: the runtime derives a flow id from the node, lane and source port and stages it on the writer and on every reader; no node and no file authors one.
- Runtime practice: the runtime's orchestrator alone makes the IS-05 connection for every MXL leg, and discovery is a boundary concern.
- AMWA BCP-007-03 v1.0.0 (2026-08-18): the NMOS transport `urn:x-nmos:transport:mxl`, the IS-05 transport parameters `mxl_domain_id` and `mxl_flow_id`, `domain_def.json` as the Domain's NMOS identity, and IS-04 v1.3 and IS-05 v1.2 as the lowest versions a Node implements.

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
| `tags` | object of string arrays | IS-04 tags of the Flow. |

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

Together these state the additional requirements a runtime has to meet to run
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
> 2. Permitted forms: `video/smpte291`; a vendor type `application/x-<vendor>-<name>` or `urn:x-<vendor>:format:<name>`; or an event type `event/smpte:<hex DIT>` or `event/x-<vendor>:<name>` (reserved, point 4).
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

`event/*` is reserved for MXL 1.2 event flows (`urn:x-nmos:format:event`): non-periodic, variable-size timed events with deque semantics, 4096-byte entries with fragmentation, and a data-item type label. Two label forms are accepted (`$defs/mediaType`, pattern `^event/(smpte:[0-9a-fA-F]{6}|x-[a-z0-9]+:[a-z0-9.-]+)$`): `event/smpte:<6 hex digits>` for a SMPTE ST 2110-41 Data Item Type register entry, and `event/x-<vendor>:<name>` for a vendor label. An event port's `flowType` is `event`; when the port states one, the schema requires `event` (`$defs/media`, `allOf`). A node with an `event/*` port MUST include `event` in `integrations.mxl.flowTypes`; the schema enforces that (`$defs/spec`, `allOf`). It SHOULD set `integrations.mxl.capabilities.eventFlows: true`. Until MXL 1.2 ships, a registry SHOULD label an event port as reserved and a runtime MAY refuse it. Event flows have no fabrics support upstream yet (dmf-mxl #731); a cross-host event lane is a runtime concern. Event flows are the intended home for sporadic data (SCTE-35, cues, tally, analysis, telemetry) once MXL 1.2 is released. Until then such data travels as a declared vendor data flow (section 5.1), and this draft does not yet say whether it must then move (section 13).

### 5.4 Sizes and schemas

- `media.constraints.maxPayloadBytes` (integer >= 1): the maximum payload per grain for a vendor data payload. A runtime sizes the ring from it.
- `media.constraints.maxEventBytes` (integer >= 1): the maximum logical event size for an event port; the wire fragments at 4096 bytes.
- `media.schema` (URI reference): the payload schema for a data or event payload: a JSON Schema, a protobuf descriptor, or a DIT register entry. A vendor data port and an event port SHOULD set it. A registry renders it.

## 6. NMOS: going live and activation

Schema: `$defs/nmosIntegration`. This section is normative for every node. There is one way for a platform to take a media function live, and it is NMOS. Every node MUST declare `spec.integrations.nmos` (`$defs/integrations`, `required`), MUST serve the NMOS Node API of AMWA IS-04 and the NMOS Connection API of AMWA IS-05, and MUST implement AMWA BCP-007-03, NMOS Support for MXL, for every flow it reads or writes. This is the layer at which a node goes live (section 8.0). A function that a platform cannot connect and activate over IS-05 is not a node under this specification.

| Field | Type | Meaning |
|---|---|---|
| `endpoint.port` | integer, 1 to 65535; required | The port the node serves its NMOS APIs on (section 6.1). |
| `endpoint.container` | string | The `id` of the `provisioning.sidecars[]` entry that serves them; it MUST name an entry the manifest declares. Absent: the main container serves them. |
| `is04.version` | string, default `">=1.3"` | IS-04 range the node implements. BCP-007-03 requires v1.3 or higher. |
| `is05.version` | string, default `">=1.2"` | IS-05 range the node implements. BCP-007-03 requires v1.2 or higher. |
| `is07.version` | string | IS-07 (Event and Tally) range. The `is07` block is present only when the node supports IS-07. |
| `is08.version` | string | IS-08 (Audio Channel Mapping) range. The `is08` block is present only when the node supports IS-08. |
| `is11.version` | string | IS-11 (Stream Compatibility Management) range. The `is11` block is present only when the node supports IS-11. |
| `is12.supported` | boolean, default `false` | The node exposes an IS-12 control endpoint. |
| `is12.controlBlocks[]` | array of objects; `role` required, otherwise open | The objects of the node's IS-12 control model, one entry per object, and the settings their properties are bound to. |
| `bcp008.receiver`, `bcp008.sender` | boolean, default `false` | Implements the BCP-008-01 receiver status monitor, the BCP-008-02 sender status monitor. |

`endpoint` is required (`$defs/nmosIntegration`, `required`). Every other field is optional, and the `is07`, `is08`, `is11`, `is12` and `bcp008` blocks describe what a node offers beyond going live.

### 6.1 Where the node serves its NMOS APIs

`integrations.nmos.endpoint` says where: a port, and the container when the node has several. A container of the node serves HTTP at that port, to the platform. Both APIs are there, at the paths NMOS defines: the Node API under `/x-nmos/node/` and the Connection API under `/x-nmos/connection/`, each followed by its version (`/x-nmos/node/v1.3/senders`, `/x-nmos/connection/v1.2/single/receivers/<id>/staged`). The block carries no path, because the paths are NMOS's own. The port MAY be the port of `spec.settingsEndpoint` (section 8.2): IS-04 lets a Node serve other HTTP resources on the port of its NMOS APIs, provided the NMOS resources are under `/x-nmos/`. It MAY be a port of its own, when another process of the node serves the NMOS APIs. Either way it is the port the manifest declares, at every start: a node does not choose its NMOS port at run time. The endpoint is not a `spec.listeners[]` entry, because the platform itself calls it (section 7.7).

A platform reaches both APIs at the address it gave the node and at this port. It does not depend on an address the node reports about itself.

Registration. A platform reads a node's resources from its Node API and never depends on the node finding a registry: a node registers with an IS-04 Registration API as IS-04 specifies, when one is advertised to it, and a platform that keeps a registry of its own MAY register there what it reads.

### 6.2 What a node exposes

A node exposes, in its Node API, one Source, one Flow and one Sender for each flow it writes, and one Receiver for each flow it reads. That is one for each output port and each input port of its manifest, and one for each member of a port family (section 8.4). So `integrations.mxl.role` maps onto NMOS directly: `writer` means Senders, `reader` means Receivers. Each Sender and each Receiver belongs to a Device of the node, as IS-04 requires. That Device lists the Connection API in its `controls`, with the type `urn:x-nmos:control:sr-ctrl/` followed by the IS-05 version (`urn:x-nmos:control:sr-ctrl/v1.2`), as IS-05 recommends. BCP-007-03 v1.0.0 says what these resources carry:

- **Transport.** The `transport` of each such Sender and Receiver is `urn:x-nmos:transport:mxl`, and its `interface_bindings` is an empty array. MXL has no transport file: a Sender's `manifest_href` is `null`, and its `/transportfile` answers `404`.
- **Formats.** A Source and a Flow take their `format`, and a Flow its `media_type`, from the NMOS parameter registers. A Receiver states its `format` and at least one media type. They are the flow type and the `media.type` of the port (section 4).
- **Receiver Capabilities.** Every Receiver declares BCP-004-01 Receiver Capabilities, as `constraint_sets` in its `caps`, so a platform can check a flow against a Receiver before it connects the two. They state the formats the Receiver accepts with the settings in force, and every format they admit is one the port's `media.constraints` admit. A Receiver MAY admit fewer: a node whose settings give the format of an input admits that one format (section 3.4).
- **Transport parameters.** The IS-05 transport parameters are `mxl_domain_id` and `mxl_flow_id`. Each Sender and each Receiver has one set of them, present in `/staged`, `/active` and `/constraints`. A value is `null` while it is undetermined, and otherwise an MXL UUID: a lowercase UUID, as the `mxl_uuid` schema of BCP-007-03 defines it. In `/staged`, `"auto"` asks the node to choose. BCP-007-03 requires a Sender to support `"auto"` for `mxl_flow_id` where it resolves the id itself, and for `mxl_domain_id` where one Domain applies. It requires a Receiver to support `"auto"` for `mxl_domain_id` where it can determine the Domain, and a Receiver's `mxl_flow_id` MUST NOT accept `"auto"`. A node is attached to one Domain (section 3.1) and chooses a write id when asked (section 3.2). So every Sender of a node accepts `"auto"` for both parameters, and every Receiver for `mxl_domain_id`. `/constraints` never lists `"auto"`.
- **Activation.** An activation that sets `master_enable` to `true` starts the MXL write or read, and one that sets it to `false` stops it.
- **The Domain.** `mxl_domain_id` is the `id` in the Domain's `domain_def.json` (section 3.1).

The AMWA transports register has no entry for the MXL URN, and the formats register has none for `urn:x-nmos:format:event`. Neither changes the manifest.

### 6.3 Port group hints

Each Sender and each Receiver that a node exposes for an MXL flow MUST carry in its `tags` the group hint of AMWA BCP-002-01 (Natural Grouping), the key `urn:x-nmos:tag:grouphint/v1.0`. Its first value has the form `<group name>:<role in group>`. The role in group is the `id` of the manifest port the flow belongs to, or the member id for a port family (`pip-video-2`, as the family's `cardinality.indexPattern` gives it, section 8.4). The group name is the node's choice. The video Sender of the test pattern (section 11) carries `"urn:x-nmos:tag:grouphint/v1.0": ["test-pattern:video_out"]`. A platform matches on the role: it tells which Sender is which output and which Receiver is which input by the role in that first value.

- **Grammar.** A value follows the grammar the NMOS Parameter Registers give the tag: `<group name>:<role in group>[:<group scope>]`. Neither the group name nor the role contains a colon. A value MAY end in a group scope, `:device` (the default) or `:node`, and the role is the same with it or without it.
- **Several values.** A Sender or a Receiver MAY carry several values, and is then a member of each group. The first value is its natural group, and it is the one that names the port. A platform reads no port from the other values.
- **One port, one resource.** The role that names a port is unique among the Senders and Receivers of the node: no two of them carry it in their first value.

### 6.4 Going live

A platform takes any node live by the same sequence, and a node behaves as each step says.

1. **Start.** The node starts. It applies no settings, serves its settings endpoint when it has settings (section 8.2), and reads and writes no flow. A node with no entry in `spec.config` serves its NMOS APIs from its start. A node with settings MAY serve them only once its first settings are in force (step 2).
2. **Settings.** The platform pushes the complete set of settings (section 8.2, rule 3). A node with no entry in `spec.config` has none to wait for, and the platform goes on to step 3. Once its settings are in force, or from its start when it has none, the node serves its NMOS APIs and exposes a Sender for every flow it writes and a Receiver for every flow it reads, and the settings decide how many members a port family has. Every Sender and Receiver it exposes is inactive: `master_enable` is `false` in its `/active`. The platform waits until the Node API lists them. Between its first settings and its first activation the node reads and writes nothing.
3. **Match.** The platform reads the node's Senders and Receivers from its Node API and matches each one to a manifest port by the role in its group hint (section 6.3).
4. **Stage and activate.** For each flow, the platform stages the Domain and the flow id on the Sender of the port that writes the flow and on the Receiver of every port that reads it, and activates each one over IS-05: a `PATCH` to `/staged` that carries `mxl_domain_id` and `mxl_flow_id` in `transport_params`, `master_enable: true` and an activation, and no transport file. `mxl_domain_id` is the UUID of the Domain the platform attached that node to, or `"auto"`. `mxl_flow_id` is the same id on the Sender and on every Receiver of the flow. On the Sender the platform MAY stage `"auto"` instead, and it then reads the id from the Sender's `/active`. The platform SHOULD activate the Sender of a flow before its Receivers. A node MUST refuse a staged value it cannot apply, as BCP-007-03 says: an `mxl_domain_id` that is not its Domain's is one. When it cannot resolve `"auto"` on an immediate activation, it answers `500`.
5. **On air.** A node writes a flow only while that flow's Sender is active, and reads a flow only while that flow's Receiver is active. A Sender or a Receiver that the platform leaves inactive carries nothing. An input that has no connection and no source linked to it is one.
6. **Off air.** The platform takes a flow off air by activating its Sender or its Receiver with `master_enable: false`. The node stops writing or reading that flow and keeps running. To move a Receiver to another flow, the platform stages the other `mxl_flow_id` and activates.
7. **Restart.** A node keeps no activation across a restart. After every start it is at step 1, and the platform runs the sequence again.

### 6.5 IS-12 control blocks

Each entry of `is12.controlBlocks[]` describes one object of the node's own control API, as its IS-12 control model exposes it. The object is addressed by its role path. Three keys are defined:

- `role` (required): the object's role path, dotted, below the root block; the root's own role is not written (`switcher.me1`). It MUST be stable across versions of the node and unique within the manifest.
- `classId` (optional): the object's MS-05-02 class id, dotted (`1.2.1`).
- `properties[]` (optional): properties of the object. Each entry has `name` (required; the MS-05-02 property name) and MAY have `bindsConfig`, the `spec.config[].id` the property is bound to: the property and the setting are one value, so writing one is writing the other. A parameter with `requiresRestart: true` SHOULD NOT be bound, since changing it restarts the node.

Every other key of an entry, and of a `properties[]` entry, is IS-12's or the publisher's and is not constrained by this schema (a label, a description, a datatype, a range).

## 7. Provisioning, the container contract and run-time packages

### 7.1 `spec.provisioning`

Schema: `$defs/provisioning`. Required: `type` and `image`.

| Field | Type | Meaning |
|---|---|---|
| `type` | `container` | The only value. A transport crossing (an ST 2110 receiver or sender, an SRT gateway) is a node like any other, provisioned as a container. A slot in a platform's own pool of sources or outputs is not a node and has no manifest. A future non-container type is a spec change, not a reserved word. |
| `image` | string | The wire image reference the runtime pulls for the main container, the one that reads and writes MXL: `registry/repo:tag` or `registry/repo@sha256:<digest>`. A tag or digest is required (`$defs/provisioning`, pattern). Independent of `metadata.image.ref`, which is the canonical registry reference the OCI proxy resolves. |
| `sidecars[]` | array of `$defs/sidecar` | Every other container of the node (section 7.2): `id` (`^[a-z][a-z0-9-]*$`; required), `image` (tag or digest required; required), `purpose` (required) and `user` (defaults to `provisioning.user`). |
| `platforms[]` | array of `<os>/<arch>`, unique, default `[linux/amd64]` | OCI platforms every image of the node is published for. |
| `user` | `<uid>` or `<uid>:<gid>`, numeric only | The user the main container runs as. Numeric only, because a named `USER` cannot be mapped to file permissions on the MXL Domain, to which the runtime gives this user access (`$defs/provisioning`, `user`). Non-root is recommended. |

### 7.2 The container contract

The contract is normative (`$defs/provisioning`, description).

A node is one media function. It MAY ship as more than one container: the main container in `provisioning.image`, and every other container as a `provisioning.sidecars[]` entry with its image and its purpose. A sidecar is part of the node's media function, not a separate service. The manifest MUST list every container the node runs, and a runtime MUST NOT run, as part of the node, a container the manifest does not list. A run-time package (section 7.4) is files the runtime delivers, not a container of the node.

A runtime's own helper beside a node (an init step that prepares the Domain mount, a log or metrics collector, a service-mesh proxy) is not a container of the node. What a platform runs for its own purposes is outside this specification. A media function on the path of a flow is a node, and the chain file declares it (airchain-spec.md principle 10).

Every image of a node:

1. MUST be published for every platform in `provisioning.platforms`, as an OCI image or manifest list, one tag.
2. MUST link the MXL SDK through the libmxl C ABI or an official binding (C++, Rust, Python, GStreamer) at a version inside `integrations.mxl.version`, when it reads or writes MXL flows.
3. MUST run one process per container.
4. SHOULD run as a non-root uid: the main container as `provisioning.user`, a sidecar as its own `user` or else `provisioning.user`. The runtime gives `provisioning.user`, and the user of any sidecar that opens a flow, read and write access to the Domain it mounts. A Domain can be shared by every node on a host, so the runtime grants access (through a shared group or the mode, for example) and does not make one node's user the owner.
5. MUST close every MXL writer cleanly on `SIGTERM` (or the signal in `lifecycle.shutdown.signal`) within `lifecycle.shutdown.typicalSeconds`, so that readers see an orderly end and the runtime can reclaim the ring.
6. MUST log to stdout and stderr, and MUST NOT depend on a writable log path.
7. MUST take the node's settings over its settings endpoint (section 8.2), keyed by `spec.config[].id`, and MUST NOT require an interactive step. At start a node that has settings applies none, and reads or writes no flow until its first successful `PUT`.
8. MUST NOT author an MXL Domain path or a flow id (section 3). It reads the variable named by `domain.env`, takes each flow id over IS-05 (section 6), and never deletes or recreates a flow it was given.
9. MUST expose the probes declared in `health.probes[]` and the metrics declared in `health.metrics[]` at the locations declared.
10. MUST serve the node's NMOS APIs at the port in `integrations.nmos.endpoint`, from the container that block names (section 6.1), and MUST read or write a flow only while that flow's Receiver or Sender is active (section 6.4).

This is the contract mxl-k8s and the upstream examples imply, written down once.

### 7.3 OCI labels

A node image SHOULD carry the standard annotations `org.opencontainers.image.title`, `org.opencontainers.image.version`, `org.opencontainers.image.source`, `org.opencontainers.image.licenses` and `org.opencontainers.image.description`, and SHOULD carry these airchain labels, each equal to the manifest field it names:

| Label | Equals |
|---|---|
| `io.airchain.name` | `metadata.name` |
| `io.airchain.publisher` | `metadata.publisher` |
| `io.airchain.version` | `metadata.version` |
| `io.airchain.manifest-version` | `metadata.manifestVersion` |
| `io.airchain.ref` | `metadata.ref` |

The labels are a recommendation. A registry is not asked to check them. They let a tool that has only the image find the manifest. Nothing in the manifest schema carries them; they live on the image.

### 7.4 `spec.runtimePackages[]`

Schema: `$defs/runtimePackage`. Files the runtime delivers to the node beside its images, described by their effect. Each package travels as an OCI image that carries the files; how a runtime delivers them is its own business. Required: `id`, `kind`, `ref` and `mountPath`. Items are unique.

| Field | Meaning |
|---|---|
| `id` | Stable identifier, `^[a-z][a-z0-9-]*$`. |
| `kind` | `volume`: the package's files appear read-only at `mountPath` for the life of the node. `prestart`: the package's files are placed at `mountPath` before the node starts, and the node may write to them. |
| `ref` | OCI reference of the image that carries the files, with a tag or digest (`$defs/runtimePackage`, pattern). |
| `mountPath` | Absolute path where the files appear inside the node's containers. |
| `description` | Free text. |
| `optional` | Default `false`. `true` when the node runs, degraded, without the package. |

Two real-world patterns:

- Model weights as a volume. The weights are large, immutable and versioned separately from the node. Publish them as an OCI image, declare `kind: volume`, and the runtime makes them readable at `mountPath`. The node's image stays small and the weights can be shared between instances on a host.
- A licensed runtime library placed before start. A third-party runtime whose licence forbids redistribution inside the node's image ships as its own image; `kind: prestart` places it at `mountPath` before the node starts, and the node loads it from there. Whether the operator may run that library is between the operator and the library's vendor. It is not a `spec.requires[]` value (section 7.5), because the runtime provides nothing beyond the delivery.

A runtime that cannot deliver a package that is not `optional` MUST refuse to start the node with a condition naming the package. It MUST NOT start the service and let it crash-loop.

### 7.5 `spec.requires[]`

Platform features the runtime provides that the node needs before it can start (`$defs/spec`, `requires`). Each value is unique. The well-known values are these seven:

| Value | What the platform provides |
|---|---|
| `st2110` | SMPTE ST 2110 networking on the host the node runs on. |
| `ptp` | A PTP clock available to the node. |
| `gpu` | A GPU scheduled to the node. The detail (vendor, driver, APIs, memory) is in `spec.resources.accelerators` (section 8.5). |
| `npu` | An NPU scheduled to the node; detail as for `gpu`. |
| `dpu` | A DPU scheduled to the node; detail as for `gpu`. |
| `fpga` | An FPGA scheduled to the node; detail as for `gpu`. |
| `fabrics` | mxl-fabrics replication of MXL flows across hosts (section 3.3). |

Adding a well-known value is a change to this specification. Any other value uses the form `x-<vendor>-<feature>`. The schema accepts the seven values and that form, and nothing else.

A value names something only the runtime can provide. A protocol SDK, such as NDI, is part of the media function that bundles it: the function speaks the protocol and writes MXL, so the runtime provides nothing, and the SDK is not a `requires[]` value. The same holds for any library the node ships or receives as a run-time package (section 7.4).

A runtime that does not provide a listed feature MUST refuse the node with a condition naming the feature instead of starting it. A registry SHOULD label the node with its requirements. This is not licensing: `requires` says what the runtime must have, `spec.license` says what the operator must hold. The two axes are kept apart on purpose.

### 7.6 `spec.externalServices[]`

Schema: `$defs/externalService`. A node of any role MUST declare here every service outside the runtime that it calls at run time: a hosted AI model, a licence or activation server of its own, a telemetry or crash-report collector, a storage service. An operator then sees, before deploying, which services receive data from the node, what they receive and on what terms. A node MUST NOT call an external service it does not declare.

Not listed here: the runtime itself, the MXL flows and control interfaces the manifest already declares (`spec.inputs[]`, `spec.outputs[]`, `spec.integrations`), and the DSL lease exchange `spec.license` declares (section 9.2).

Each entry is closed:

| Field | Required | Meaning |
|---|---|---|
| `kind` | yes | `ai-model` (an LLM, a VLM, a speech, vision or translation API), `license` (a licence or activation server the node calls itself), `telemetry`, `storage` or `other`. |
| `endpoint` | yes | Where the calls go, described for an operator: the service, and the region or deployment when it is fixed. An operator-configurable endpoint says so and names the config parameter. |
| `purpose` | yes | What the node uses the service for. |
| `dataSent` | yes | What leaves the node on each call: feature data, stills, audio, text, usage counts. |
| `name` | for `ai-model` | The service, or for `ai-model` the model, as the provider names it. |
| `provider` | for `ai-model` | Who runs the service. |
| `terms_url` | for `ai-model` | The licence or service terms that govern the calls. |

The schema requires `name`, `provider` and `terms_url` when `kind` is `ai-model` (`$defs/externalService`, `allOf`). A model shipped as files is a `spec.runtimePackages[]` entry (section 7.4), not an external service. The credential for a service is a `secret-ref` configuration parameter: a chain file sets it to the name of one of its `spec.secrets[]`, and the platform supplies the value. The credential never appears in the manifest. A registry MUST show `spec.externalServices[]` wherever the node is shown (section 12).

### 7.7 `spec.listeners[]`

Schema: `$defs/listener`. The manifest MUST list every port a container of the node listens on for media or signalling from outside the platform: an SRT listener, an RTMP ingest, a signalling port for a remote guest. It does not list the settings endpoint (section 8.2), the GUI (section 8.3), health probes (section 8.1) or NMOS (section 6), which the platform itself calls. A listener is a port the platform must make reachable from outside, so a receiver that joins a multicast group, such as an ST 2110 receiver, declares no listener for it: the group and the port belong to the stream it is told to receive.

Each entry is closed. Required: `id`, `protocol`, `port` and `description`.

| Field | Meaning |
|---|---|
| `id` | Stable identifier, `^[a-z][a-z0-9-]*$`, unique within the node. |
| `protocol` | `tcp` or `udp`. |
| `port` | Integer, 1 to 65535. The port inside the container. |
| `endPort` | Integer, 1 to 65535. The last port of a contiguous range that starts at `port`; it MUST be greater than `port`. Absent: the listener is the single port. |
| `container` | The `id` of the `provisioning.sidecars[]` entry that listens; it MUST name an entry the manifest declares. Absent: the main container listens. |
| `description` | What arrives on the port, in operator terms. |

The platform maps an outside address and port to each listener and shows them to the operator. The address and the port are never in a chain file, and a setting MUST NOT carry a listening port. The port inside the container is fixed by the manifest; where the outside world reaches it is the platform's.

```yaml
spec:
  listeners:
    - id: srt
      protocol: udp
      port: 9000
      description: SRT listener for the incoming contribution feed.
```

### 7.8 `spec.storage[]`

Schema: `$defs/storage`. The storage the node needs from the platform: a directory to record into, a directory of media to play.

Each entry is closed. Required: `id`, `mountPath`, `access` and `description`.

| Field | Meaning |
|---|---|
| `id` | Stable identifier, `^[a-z][a-z0-9-]*$`, unique within the node. |
| `mountPath` | An absolute path in the container. |
| `access` | `read`: the node reads files there. `write`: the node writes files there. `read-write`: both. |
| `container` | The `id` of the `provisioning.sidecars[]` entry the directory is provided to; it MUST name an entry the manifest declares. Absent: the main container. |
| `description` | What the node keeps or expects there, in operator terms. |

The platform provides a directory at each `mountPath`. What is stored there and where it really lives are the platform's and the site's. A setting that holds a file path names a location under a declared `mountPath`.

Storage is different from `spec.runtimePackages[]` (section 7.4), which are files the publisher fixes.

```yaml
spec:
  storage:
    - id: recordings
      mountPath: /recordings
      access: write
      description: The files the recorder writes.
  config:
    - id: output_file
      type: string
      default: /recordings/output.mp4
```

## 8. Control, health, configuration, ports and resources

### 8.0 Control: three layers

A media function is controlled at three layers, and its manifest declares each one. The operator surface is the function's own application for control: an API, a GUI or both. A function offers as many of the interfaces in the third row as it has.

| Layer | What it is | Declared in |
|---|---|---|
| Settings | Each setting the function has: its type, range, default and whether a change needs a restart. A chain file carries the values. The platform pushes them to the function over its settings endpoint, and renders the settings its own way. | `spec.config[]` and `spec.settingsEndpoint` (section 8.2); `spec.ui.config.layout` groups them. |
| Going live and activation | The function serves the NMOS Node API and Connection API. A platform stages the Domain and the flow id on each of its Senders and Receivers over IS-05 and activates it, and the function reads or writes a flow only while it is active. | `integrations.nmos` (section 6). |
| Operator surface | What an operator uses while the function runs: settings that apply live, actions, IS-12 objects, a REST API, a GUI and the function's own preview. | `spec.config[]` entries that apply live, `spec.actions[]`, `integrations.nmos.is12` (section 6), `integrations.vendorRest`, `spec.operatorSurface.gui` (section 8.3) and `spec.preview`. |

How a platform presents these, who may operate a function, and any automation that operates one are the platform's.

### 8.1 `spec.health`

Schema: `$defs/health`, `$defs/probe`, `$defs/metric`, `$defs/event`. The block is closed, and `metrics` and `events` live only here. A manifest with `spec.metrics` or `spec.events` fails validation.

Probes (`probes[]`): `kind` (`liveness`, `readiness`, `startup`; required), `type` (`http`, `grpc`, `tcp`, `exec`; required), `path`, `port` (1 to 65535), `command[]`, `intervalSeconds`, `timeoutSeconds`, `failureThreshold` (>= 1), `description`. What each type requires is enforced (`$defs/probe`, `allOf`): `http` requires `path` and `port`; `grpc` and `tcp` require `port`; `exec` requires `command`.

Defaults when a probe kind is absent. A node with no `liveness` probe is live while its process runs: the runtime restarts it when the process exits and at no other time. A node with no `readiness` probe is ready once it is live. A node with no `startup` probe is subject to its liveness probe from the start. These are the container-platform defaults, so a node that has no health endpoint declares nothing; it does not invent a probe or a vendor key to say so.

Metrics (`metrics[]`): `id` (`^[a-z][a-z0-9_]*$`; required), `displayName`, `description`, `type` (`counter`, `gauge`, `histogram`, `summary`; required), `unit`, and `source`:

- `source.transport` (required when `source` is present): how a runtime fetches the metric. One of `prometheus`, `json-field`.
- `source.locator`: transport-specific. A Prometheus metric name; for `json-field`, `<METHOD> <path> <dotted.field>` or `<path>#<json-pointer>`.

A metric without `source` is a Prometheus metric whose metric name is its `id` (`$defs/metric`, `source` description).

Events (`events[]`): `id` (`^[a-z][a-z0-9_]*$`; required), `severity` (`info`, `warning`, `critical`; required), `description`.

### 8.2 `spec.config[]` and `spec.settingsEndpoint`

Schema: `$defs/configParam`. Required: `id` (`^[a-z][a-z0-9_]*$`) and `type` (`string`, `number`, `integer`, `boolean`, `enum`, `object`, `array`, `secret-ref`, `node-ref`). Other fields: `displayName`, `description`, `default`, `values[]` (for `enum`), `range` (`[min, max]`, exactly two numbers), `unit`, `required` (default `false`), and three more:

- `requiresRestart` (default `false`): a change to the value takes effect at the node's next start (rule 4 below). A setting without it applies at once, with no restart, and is part of the operator surface (section 8.0).
- `items`: the JSON Schema of the elements of an `array` parameter, or of the value of an `object` parameter. Open object.
- `placeholder` (default `false`): the value is a rate or raster the runtime overrides from the upstream flow definition (section 3.4). Advisory.

Each entry defines one setting of the node (section 8.0). `spec.ui.config.layout` groups the settings for presentation, a chain file carries their values, and the platform pushes the values to the node over its settings endpoint.

A setting MUST NOT carry a port the node listens on (section 7.7). A setting that holds a file path names a location under a declared `spec.storage[].mountPath` (section 7.8).

#### The settings endpoint

Schema: `$defs/settingsEndpoint`. Settings are pushed to the node over HTTP, so a change of value does not restart the container. A node that has settings MUST declare `spec.settingsEndpoint`: the schema requires the block whenever `spec.config` has at least one entry (`$defs/spec`, `allOf`). A node with no entry in `spec.config` has no settings to wait for, and needs no settings endpoint. The block is closed:

| Field | Type | Meaning |
|---|---|---|
| `port` | integer, 1 to 65535; required | The port the endpoint is served on. |
| `path` | string beginning with `/`; default `/settings` | The path the endpoint is served at. |
| `container` | string | The `id` of the `provisioning.sidecars[]` entry that serves the endpoint; it MUST name an entry the manifest declares. Absent: the main container serves it. |

The node serves HTTP at that port and path, to the platform. Every body is JSON, in a request and in an answer, with the media type `application/json`. These rules are normative:

1. **`GET`.** The node answers `200` with a JSON object that holds the value in force of every setting, keyed by `spec.config[].id`. Before its first successful `PUT` no value is in force, and the node answers `200` with an empty object.
2. **`PUT`.** The request carries a JSON object, keyed by setting id, with the complete set of settings. On success the node answers `200` with the values in force. If the node refuses any value, it answers `422` with `{ "errors": { "<id>": "<reason>" } }` and applies none of the request.
   - A request that names an id the node does not declare, or leaves out a setting that is `required` or has a `default`, is refused with `422`, with that id in `errors`.
   - A node MAY refuse with `422` a value inside a setting's declared range that it cannot apply.
   - A request whose body is not one JSON object is answered `400`.
3. **Start.** At start the node applies no settings, serves the endpoint, and reads or writes no flow until its first successful `PUT`. After it, the node reads or writes a flow only while the platform has that flow's Receiver or Sender active (section 6.4). The platform sends the complete set at start: the chain file's values, and the manifest's defaults for the rest. It sends the complete set again whenever a value changes.
4. **Restart.** A setting without `requiresRestart` applies at once, with no restart. A change to a setting with `requiresRestart: true` takes effect at the node's next start: the platform restarts the node, sends the set again and activates its Senders and Receivers again (section 6.4). A node MAY instead apply such a change itself when the platform sends the changed set, by restarting what reads and writes its flows. Its Senders and Receivers are then inactive, as after a start, and the platform activates them again.
5. **Secrets.** A body never carries a secret value. A chain file gives a `secret-ref` setting the name of a secret, the `id` of one of its `spec.secrets[]` (airchain-spec.md Part 2), and the platform holds the value. For such a setting the body carries the path of a file that the platform mounts in the container and that holds the secret. The licence secret of a `byol` node is not a setting; it reaches the node as section 9.2 says.
6. **Other writers.** A value changed through the node's own GUI (section 8.3), or through an IS-12 property bound to a setting (section 6), shows in `GET`.
7. **Operators.** A node does not authenticate operators and is not told who they are. The platform decides who reaches the endpoint and keeps the record.

```yaml
spec:
  settingsEndpoint:
    port: 8080
    path: /settings
  config:
    - id: standard
      type: enum
      values: [ebu_r128, atsc_a85]
      default: ebu_r128
    - id: target_lufs
      type: number
      default: -23
      range: [-36, -10]
```

The platform sends `PUT /settings` with the complete set, and the node answers `200` with the values in force:

```json
{ "standard": "ebu_r128", "target_lufs": -23 }
```

A node that refuses a value answers `422` and changes nothing:

```json
{ "errors": { "target_lufs": "must be between -36 and -10" } }
```

### 8.3 `spec.operatorSurface`

Schema: `$defs/operatorSurface`, `$defs/operatorSurfaceGui`. The block declares the GUI side of the operator surface (section 8.0). It is closed, and has one member in this draft, `gui`:

| Field | Type | Meaning |
|---|---|---|
| `gui.port` | integer, 1 to 65535; required | The port the GUI is served on. |
| `gui.path` | string beginning with `/`; default `/` | The path the GUI is served at. |
| `gui.container` | string | The `id` of the `provisioning.sidecars[]` entry that serves the GUI; it MUST name an entry the manifest declares. Absent: the main container serves it. |
| `gui.description` | string | What the GUI is for, in operator terms. |

The GUI is a web application that a container of the node serves over HTTP at that port and path, for operating the function while it runs. It MUST work when a platform serves it under a path prefix behind a reverse proxy, so it uses relative URLs. A node does not authenticate operators and is not told who they are: the platform decides who reaches the GUI and keeps the record, and the node serves the GUI to whatever the platform forwards. Everything the GUI can change that is also a `spec.config` setting MUST stay consistent with that setting, and the changed value shows in `GET` on the settings endpoint (section 8.2).

The API side of the operator surface has no field of its own: it is `spec.actions[]`, the settings that apply live, `integrations.nmos.is12` and `integrations.vendorRest`.

```yaml
spec:
  operatorSurface:
    gui:
      port: 8080
      path: /panel/
      description: Switcher panel with the programme and preview buses.
```

### 8.4 Ports and `cardinality`

Schema: `$defs/port`, `$defs/portCardinality`. A port is one MXL flow the node reads (`spec.inputs[]`) or writes (`spec.outputs[]`). Required: `id` (`^[a-z][a-z0-9_-]*$`, unique within the node) and `media`. Other fields: `displayName`, `description`, `required` (default `false`; when `true` a chain MUST connect the port), `maxConnections` (integer >= 1; fan-out for an output, fan-in for an input) and `cardinality`.

`cardinality` declares a dynamic port family: a port declared once that a chain may instantiate N times. `min` (integer >= 0, default 1), `max` (integer >= 1; omit for unbounded), `indexPattern` (a template for the member ids: a prefix, then `-` or `_`, then `{index}` at the end, counted from 0, so `pip-video-{index}` gives `pip-video-0`, `pip-video-1`; a member id uses only the characters of a port id). `{index}` counts from 0: the first member of `pip-video-{index}` is `pip-video-0`. The same base applies to every port family in this specification, including a sub-chain's boundary families (airchain-spec.md Part 9). A port without `cardinality` is a single port.

### 8.5 `spec.resources`

Schema: `$defs/resources`, `$defs/resourceQuantities`, `$defs/accelerator`, `$defs/acceleratorApi`, `$defs/versionRange`.

- `requests` and `limits`: `cpu`, `memory`, `gpu` and `hugepages` as resource quantities, pattern-enforced (`$defs/resourceQuantities`). `requests` is what the node needs to be placed; `limits` is the most it may use.
- `accelerators[]`: the accelerator devices the node uses, described below.
- `crm`: the JT-DMF Compute Resource Management manifest body, verbatim. The CRM manifest is `apiVersion: mxl.media.fn/v1alpha1`, `kind: MxlMediaFunctionParameters`; its `spec.requirements` and `reference_platform` objects are carried here as `crm.requirements` and `crm.reference_platform`, both open, and nothing else (`crm` is otherwise closed). A registry emits the CRM manifest from this block without translation, and an orchestrator consumes it unchanged.

Resource quantities. A quantity is a non-negative integer or decimal number with an optional suffix (`^[0-9]+(\.[0-9]+)?(m|k|M|G|T|P|E|Ki|Mi|Gi|Ti|Pi|Ei)?$`). Without a suffix it counts units: cores for `cpu`, bytes for `memory` and `hugepages`, devices for `gpu`. `m` is one thousandth (`500m` CPU is half a core). `k`, `M`, `G`, `T`, `P` and `E` are powers of 1000; `Ki`, `Mi`, `Gi`, `Ti`, `Pi` and `Ei` are powers of 1024 (`256Mi` is 268,435,456 bytes). The notation is the one Kubernetes uses for resource quantities.

#### Accelerators

An accelerator is a platform resource the runtime schedules and exposes to the container, so it is declared in the core and not under a vendor key. Each entry of `accelerators[]` is one class of device:

| Field | Required | Meaning |
|---|---|---|
| `kind` | yes | `gpu`, `npu`, `dpu` or `fpga`. |
| `use` | yes | `required`: the node cannot start without the device. `optional`: the node runs without it and uses it when present, for example hardware decode with a software fallback. |
| `vendor` | no | `nvidia`, `amd`, `intel`, `apple`, `any` (the default) or `x-<vendor>-<name>`. Name a vendor when the APIs tie the node to one. |
| `driver` | no | Host driver versions, in the vendor's own numbering (NVIDIA `>=580`). |
| `memory` | no | Minimum device memory per device, as a resource quantity (`8Gi`). |
| `apis[]` | no | The APIs the node calls: `name`, and optionally `version` and `computeCapability`. |

`apis[].name` well-known values: `cuda`, `nvenc`, `nvdec`, `nvjpeg`, `tensorrt`, `vulkan`, `opencl`, `rocm`, `hip`, `level-zero`, `oneapi`, `vaapi`, `vdpau`, `metal`. Vendor values use `x-<vendor>-<api>`.

Versions are `$defs/versionRange`: a version (`13.0`), one comparator (`>=13.0`), or a lower and an upper bound separated by a space (`>=13.0 <14.0`). Components compare numerically.

The device count is `requests.gpu` (and `limits.gpu`), a resource quantity. When an accelerator is `required` and `requests.gpu` is absent, the count is 1.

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

Runtime rules. A runtime that cannot meet a `required` accelerator, including its `driver`, `version`, `computeCapability` and `memory`, MUST refuse the node with a condition naming the unmet requirement, as for `spec.requires[]` (section 7.5). For an `optional` accelerator a runtime MAY run the node without the device, MAY prefer placing it where the device exists, and MUST NOT refuse the node for lacking it. How a runtime matches these requirements to hosts (device labels, a device class) is its own business; the manifest does not prescribe it.

Tie to `spec.requires[]`. An accelerator with `use: required` MUST have its `kind` in `spec.requires[]`; the schema enforces this (`$defs/spec`, `allOf`). `requires` stays the one list a runtime checks first, and `accelerators` carries the detail. The JT-DMF CRM `reference_platform.host_capabilities.gpu[]` block describes the benchmark hardware, not a requirement, and is carried in `crm` unchanged.

The node manifest is the identity, packaging, port, configuration, discovery and licensing layer above the CRM resource contract. It does not redefine resource semantics, and it does not use the name "Media Function Descriptor".

## 9. Licensing

Two independent blocks: `metadata.license` is the posture, a label the registry shows; `spec.license` is the run-time entitlement, which is where a paid licence is enforced. A GPL node can need no entitlement. A `LicenseRef-Vendor-EULA` node can need a DSL lease.

### 9.1 Posture: `metadata.license`

Either an SPDX identifier or `LicenseRef-<name>` (the source licence only), or the object (`$defs/metadataLicense`): `kind` (required), `summary` (at most 200 characters), `terms_url` (URI reference) and `contact` (email, `mailto:` or `https://`; required by the registry quality gate when `kind` is `commercial`). Only the object declares a posture.

| `kind` | Meaning |
|---|---|
| `free` | Anyone may use the node without an agreement. |
| `commercial` | Use needs an agreement with the publisher; see `contact`. |
| `unspecified` | The publisher has not said. Registries, runtimes and CLIs treat it as `commercial` when they show it to a person. |

The kind is a label. No field of a manifest opens or closes a download: who can download a node's image is the `downloads` setting of the registry ([`registry-api.md`](./registry-api.md) §2.1). Apart from its quality gates, a registry reads the kind for two things: the value `downloads` starts with (§5.1 there), and the rule that the publisher of a `commercial` node is verified (§11 there).

A manifest that declares no posture is `unspecified`. An absent `metadata.license` is that case: a runtime, a registry and a CLI MUST treat it exactly as `kind: unspecified`. The string form declares no posture either, since it names the licence of the source and says nothing about who may use the node. For a string, a runtime, a registry or a CLI MAY read the SPDX identifier of an OSI-approved open-source licence as `free`; it MUST treat every other string, and every `LicenseRef-<name>`, as `unspecified`. A publisher that wants its posture read the same way everywhere uses the object.

Read this way, a commercial node whose posture is undeclared is never shown as free.

### 9.2 Entitlement: `spec.license.entitlement`

Schema: `$defs/license`, `$defs/entitlement`. `spec.license` is optional; when it is present, `entitlement` is required and `entitlement.model` is required. A manifest without `spec.license` has no run-time entitlement: it means `entitlement.model: none` (`$defs/spec`, `license` description; `$defs/license`, description). The vocabulary is IAMT Dynamic Software Licensing v1.0.0 (2026-09-07), adopted declaratively. `issuer` (`name`, `url`, `contact`) and `display` (`name`, `url`, `termsSummary`, `trial.available`, `trial.url`) are descriptive.

| Field | Values | Meaning |
|---|---|---|
| `model` | `none`, `byol`, `dsl` | `none`: no run-time entitlement. `byol`: the operator supplies a vendor licence secret. `dsl`: the node obtains a lease from a licence server ([`licensing-profile.md`](./licensing-profile.md) §8.3). |
| `onMissingLicense` | `STOP` (default), `DEGRADE` | What the node does while it holds no valid entitlement, in DSL vocabulary. `STOP`: it processes no media until it is licensed. `DEGRADE`: it runs in a node-defined reduced mode. |
| `byol.secretRef.format` | `opaque` (default), `jwt`, `json`, `x509` | The format of the licence secret, which is how the runtime presents it to the node. |
| `byol.secretRef.envVar` | string, default `AIRCHAIN_LICENSE` | The environment variable the runtime injects the secret under. |
| `dsl.controlPlane` | URI | Required when `model` is `dsl`. Base URL of the publisher's default licence server. A facility policy may name another; precedence is in licensing-profile.md §8.3. |
| `dsl.app` | string | Required when `model` is `dsl`. DSL application identifier. |
| `dsl.allowedModalities[]` | `time`, `process`, `outcome`, `credit`, `perpetual`; unique | Lease modalities the publisher offers. |
| `dsl.dimensions[]` | `{ name, maxQuantity }`; `name` required | Licensed dimensions, for example channels. |
| `dsl.defaultPolicy` | `renewBeforeSeconds`, `offlineGraceSeconds`, `onGraceExhausted` (`DRAIN`, `DEGRADE`, `STOP`) | The publisher's default lease policy, passed through to a DSL-capable license agent. |

BYOL. A `byol` node needs a licence secret. The manifest states that, and the secret's format; it never says where the secret is kept. The chain file names it: the instance's licence entry names one of the chain file's `spec.secrets[]` (airchain-spec.md). The platform that runs the chain keeps the value, and the runtime injects it under `byol.secretRef.envVar`. The `byol` block MAY be omitted, and the defaults then apply.

DSL. The node takes its lease from a licence server (licensing-profile.md §8.3). `dsl.controlPlane` is the publisher's default; a facility policy decides which server a deployment uses.

DSL field names stay inside the `dsl` block so they can track IAMT revisions without re-cutting the open schema. This specification does not claim any DSL profile. A `dsl` node and its licence server interoperate through the airchain licensing profile, [`licensing-profile.md`](./licensing-profile.md).

### 9.3 The registry's role

The registry shows both blocks and enforces no licence. The publisher decides who can see a node and who can download its image, as settings of the registry ([`registry-api.md`](./registry-api.md) §2.1). The registry is never a lease issuer: it issues no leases, verifies no workload identity, signs nothing and meters nothing, and a running node needs no connectivity to it. `spec.license` is a declaration that a DSL-capable runtime acts on by taking a lease from a licence server (licensing-profile.md §8.3). `spec.requires[]` (section 7.5) is the other axis and is not licensing.

## 10. Extension policy

Every object in the schema is closed (`additionalProperties: false`) and admits vendor keys through one pattern, `^x-[a-z0-9]+-[A-Za-z0-9_.-]+$`, read as `x-<vendor>-<key>`. A conforming validator MUST accept such a key wherever an object admits it and MUST NOT attach meaning to one it does not define. A runtime that defines a key under its own vendor prefix MAY act on it; every other runtime ignores it. The vendor prefix is the vendor's registry slug: `x-acme-*` belongs to the publisher `acme`, and in general `x-<vendor>-*` to `<vendor>`.

What a vendor key is for. A vendor key carries something a runtime acts on that the core does not define and that only that vendor's runtime understands, for example a scheduling hint for its own fabric. It is not for:

- implementation detail: the libraries, framework, pipeline or language inside the container (a GStreamer pipeline, an SDK name, a DPDK note). The manifest describes the node's contract: its flows, configuration, requirements, health and licence. How the node meets that contract is the publisher's business and belongs in its documentation;
- a platform concept the core lacks: a GPU, a CUDA version, a liveness rule. Those are spec gaps, and the fix is a core field;
- a copy of a core field: a second description, a second realtime flag, a second CPU architecture list beside `spec.provisioning.platforms`;
- documentation: usage snippets, long-form catalogue prose. Those belong in `spec.ui.longDescription`, the publisher's homepage or its README.

`spec.integrations` is closed too (`$defs/integrations`): the named blocks are `mxl`, `nmos`, `standards` and `vendorRest`. An integration the node exposes to other systems belongs there; a library the node uses internally does not appear at all. The objects that stay open by design, because their shape belongs to another specification: `media.flowDefinition` (IS-04 Flow), `resources.crm.requirements` and `resources.crm.reference_platform` (JT-DMF CRM), `configParam.items` (JSON Schema), `integrations.nmos.is12.controlBlocks[]` items (IS-12), `integrations.vendorRest` (OpenAPI) and `examples[].config`. Two small objects are closed without the vendor pattern, by design, because their shape is upstream's: `rational` and `flowDefinition.components[]` (IS-04). A vendor key there is rejected.

Moving a key out of a vendor namespace into the core is a spec change.

## 11. Worked example

[`examples/test-pattern.node.airchain.yaml`](./examples/test-pattern.node.airchain.yaml) is the canonical manifest. It is the test pattern of the open reference set (`catalog/example/`): a GStreamer test source in a container that serves the settings endpoint and the NMOS APIs. The manifest states what that image does and nothing more. It validates against `node-manifest.schema.json` and is reproduced here in full.

```yaml
# The worked example of node-manifest.md section 11.
#
# It is the test pattern of the open reference set
# (catalog/example/test-pattern.manifest.airchain.yaml): a GStreamer test
# source in a container that serves the settings endpoint and the NMOS
# APIs.

apiVersion: airchain.io/v1
kind: Node
metadata:
  ref: example/test-pattern
  name: test-pattern
  version: 0.1.0
  manifestVersion: '0.1'
  publisher: example
  license:
    kind: free
    summary: >
      Apache-2.0. A GStreamer pipeline of open-source components: the MXL plugin
      of the dmf-mxl/mxl project and Apache-2.0 NMOS elements. No runtime
      entitlement; no commercial restrictions.
    terms_url: https://github.com/AirChainLive/airchain/blob/main/LICENSE
  image:
    ref: example/test-pattern:0.1.0
  homepage: https://github.com/AirChainLive/airchain/tree/main/docker/test-pattern
  description: >
    Generates a video test pattern, SMPTE colour bars by default, and a tone, and
    writes them to MXL as one video flow and one audio flow. The tone is a 1 kHz
    sine at -18 dBFS on both audio channels. Useful for demos, end-to-end
    validation and bring-up tests when you need a known input. Multi-arch Docker
    image; no external dependencies.
  tags:
    - generator
    - test
    - demo
    - quickstart
    - smpte-bars
    - tone
    - mxl
    - gstreamer
spec:
  role: generator
  provisioning:
    type: container
    image: airchain.live/example/test-pattern:0.1.0
    platforms:
      - linux/amd64
      - linux/arm64
    user: '1000:1000'
  inputs: []
  outputs:
    - id: video_out
      displayName: Video (MXL)
      media:
        type: video/v210
        constraints:
          width: [1280, 1920]
          height: [720, 1080]
          frameRates: [29.97, 59.94, 25, 50]
    - id: audio_out
      displayName: Audio (MXL)
      required: false
      media:
        type: audio/float32
        constraints:
          sampleRates: [48000]
          channels: [2]
  settingsEndpoint:
    port: 8080
    path: /settings
  config:
    - id: width
      displayName: Width
      type: integer
      default: 1920
      range: [320, 3840]
      unit: px
      requiresRestart: true
    - id: height
      displayName: Height
      type: integer
      default: 1080
      range: [240, 2160]
      unit: px
      requiresRestart: true
    - id: frame_rate
      displayName: Frame Rate
      description: >
        Output frame rate in fps. 29.97 = NTSC; 25 = PAL.
      type: enum
      values: [29.97, 59.94, 25, 50, 24]
      default: 29.97
      requiresRestart: true
    - id: pattern
      displayName: Video Test Pattern
      description: >
        GStreamer videotestsrc pattern enum value. 0 = SMPTE color bars; 1 = snow;
        18 = ball; 25 = SMPTE RP 219 bars; see videotestsrc docs for the full list.
      type: integer
      default: 0
      range: [0, 25]
      requiresRestart: true
  resources:
    requests:
      cpu: 500m
      memory: 256Mi
  integrations:
    mxl:
      version: '>=1.1.0 <2.0.0'
      role:
        - writer
      flowTypes:
        - video
        - audio
      domain:
        env: MXL_DOMAIN
    nmos:
      endpoint:
        port: 3212
  lifecycle:
    startup:
      typicalSeconds: 1
      maxSeconds: 5
      readinessSignal: Senders video_out and audio_out listed in the NMOS Node API
    shutdown:
      graceful: true
      typicalSeconds: 1
      signal: SIGTERM
  license:
    entitlement:
      model: none
    display:
      name: Apache License 2.0
      url: https://www.apache.org/licenses/LICENSE-2.0
  ui:
    displayName: Test Pattern (SMPTE bars and tone)
    shortDescription: Synthetic test signal generator → MXL. Where the quickstart
      starts.
    longDescription: |
      Generates a video test pattern, SMPTE colour bars by default,
      and a tone, and writes them to MXL as one video flow and one
      audio flow. The tone is a 1 kHz sine at -18 dBFS on both audio
      channels. Use it at the head of any pipeline when you need a
      known input: demos, bring-up, end-to-end validation.

      Multi-arch (amd64 + arm64) container; no external dependencies.
      A GStreamer pipeline with the MXL plugin of the [dmf-mxl/mxl]
      project.

      [dmf-mxl/mxl]: https://github.com/dmf-mxl/mxl
    icon: builtin:test-card
    categories:
      - generator
      - test
      - demo
    tags:
      - smpte-bars
      - tone
      - quickstart
      - mxl-writer
    color: '#FFB300'
    badge: community
    config:
      schemaRef: '#/spec/config'
      layout:
        groups:
          - id: video
            title: Video Format
            fields:
              - width
              - height
              - frame_rate
              - pattern
```

Reading it:

- `metadata.manifestVersion: '0.1'` is the gate. `ref` is `<publisher>/<name>`. `metadata.image.ref` is the canonical reference a registry's OCI proxy resolves, and `spec.provisioning.image` is the wire reference the runtime pulls. Here the wire reference is the canonical one with a registry host, `airchain.live`, in front. `spec.provisioning.user` is the uid and gid the image runs as, to which the runtime gives access to the MXL Domain.
- `spec.role: generator`: the node creates its content itself, so it declares outputs and no input (section 1.1). Each output is one MXL flow of a registered type (section 4.1), and the type fixes the sample format: `video/v210` is 10-bit 4:2:2, `audio/float32` is 32-bit float. `constraints` are capability, not configuration (section 3.4): two widths, two heights and four frame rates on `video_out`, and 48 kHz with two channels on `audio_out`.
- Neither port carries a `flowDefinition`. The template is where a node states what it fixes in a flow beyond the type (section 4.3), and this manifest states nothing there. The raster and the rate of the video flow are left to the settings `width`, `height` and `frame_rate`, and the id of each flow comes from the runtime (section 3.2).
- `spec.config` holds four settings. Each has a `default`, so a chain file sets only the ones it changes. `width` and `height` are integers with a `range` and a `unit`, `frame_rate` is an `enum` of numbers, and `pattern` is an integer, the number of the pattern in the GStreamer test source. `spec.ui.config.layout` groups the four for presentation and defines none of them. The tone has no setting: the node writes one tone, and `metadata.description` says which.
- Every setting carries `requiresRestart: true`. The node's pipeline takes its values when it starts. When the platform sends a changed set, the node restarts the pipeline, its flows stop, and its Senders are inactive until the platform activates them again (section 8.2, rule 4). No setting applies live, so none is part of the operator surface (section 8.0).
- `spec.settingsEndpoint` is where the platform pushes the settings: `PUT /settings` on port 8080, with a JSON object keyed by the four ids. The node writes no flow until its first successful `PUT` (section 8.2, rule 3), and after it only a flow whose Sender the platform has activated.
- `integrations.mxl` agrees with the role and the ports: `role: [writer]` and `flowTypes: [video, audio]`, two flows written and none read. `version` is the range of the MXL SDK the image is built against. `domain.env: MXL_DOMAIN` names the variable that carries the Domain path. There is no path and no flow id anywhere in the file (section 3).
- There is no `spec.health`. The image serves no probe and no metric, and emits no event, so the manifest declares none and the defaults of section 8.1 apply: the node is live while its process runs, and ready once it is live. `lifecycle.startup.readinessSignal` is a description for a person, not a probe.
- `integrations.nmos.endpoint.port: 3212`: the node serves its NMOS APIs on a port of their own, under `/x-nmos/`, once its settings are in force (sections 6.1 and 6.4). It exposes a Device with two Senders, each with its Source and its Flow (section 6.2). Their group hints are `test-pattern:video_out` and `test-pattern:audio_out`, so each role is the id of the port the Sender writes (section 6.3). A platform pushes the four settings, stages the Domain and a flow id on each Sender and activates it, and the node then writes that flow (section 6.4). `is04` and `is05` are left at their defaults, the versions BCP-007-03 requires.
- `resources.requests` is what the node needs to be placed (section 8.5). It declares no accelerator and no `spec.requires[]` (section 7.5). `lifecycle.shutdown` names the signal on which the node closes its MXL writers, and the time that takes (section 7.2, item 5).
- Licensing is two blocks that answer two questions (section 9). `metadata.license.kind: free` is the posture: anyone may use the node without an agreement. `spec.license.entitlement.model: none` is the run-time entitlement: the node needs none to run. `summary`, `terms_url` and `spec.license.display` are descriptive.
- The other blocks of a manifest do not appear, because the node has nothing to declare in them. It listens on no port for media or signalling from outside the platform (section 7.7), needs no storage (section 7.8) and no run-time package (section 7.4), calls no external service (section 7.6), and has no action, no GUI and no preview (sections 8.0 and 8.3). It carries no `examples[]`; the field table for that block is in [`reference.md`](./reference.md).

Validate with `airchain validate`, or with any JSON Schema 2020-12 validator against `node-manifest.schema.json`.

## 12. Conformance

"Validates" means all of the following:

1. The document is valid against `node-manifest.schema.json` under JSON Schema 2020-12 semantics. A validator SHOULD enable `format` assertions (`uri`, `uri-reference`).
2. `metadata.ref` equals `metadata.publisher`, `/`, `metadata.name` (`$defs/metadata`, `ref`); `metadata.image.ref`, when present, is `metadata.publisher`, `/`, `metadata.name`, `:`, `metadata.version` (`$defs/metadataImage`, `ref`).
3. For every port with a registered `media.type`: `flowDefinition.media_type`, when present, equals `media.type`, and `media.flowType`, when present, is the type's flow type (section 4.2).
4. For every port with a vendor `media.type`: `requiresSdkExtension` and `flowType` are present; for every `event/*` port that states a `flowType`, it is `event`; a node with an `event/*` port lists `event` in `integrations.mxl.flowTypes` (section 5.3). The schema enforces all three.
5. A node with at least one `spec.config` entry declares `spec.settingsEndpoint` (section 8.2), and every `spec.requires[]` value is one of the seven well-known values or has the form `x-<vendor>-<feature>` (section 7.5). The schema enforces both.
6. Every `container` that names a sidecar, when present, is the `id` of a `provisioning.sidecars[]` entry: `spec.settingsEndpoint.container` (section 8.2), `integrations.nmos.endpoint.container` (section 6.1), `spec.operatorSurface.gui.container` (section 8.3), and the `container` of a `spec.listeners[]` or `spec.storage[]` entry (sections 7.7 and 7.8). A listener's `endPort`, when present, is greater than its `port`. A validator checks these; the schema does not.
7. The role rules of section 1.1 hold: a broken MUST is an error. The schema enforces every MUST in the table, that is, the ports each role declares (`$defs/spec`, `allOf`). It also enforces that every node declares `integrations.mxl` with `supported` true or absent (section 3), and `integrations.nmos` with its `endpoint` (section 6). The table leaves nothing for a validator to check beyond the schema. That a source does not derive its outputs from its return feed is the node's behaviour: a manifest does not show it, and no validator checks it.

The version clause. A runtime MUST validate a document against `node-manifest.schema.json` and MUST reject a document whose `metadata.manifestVersion` is not `"0.1"`.

Registries. A registry MUST surface `media.requiresSdkExtension` on every port that declares it, `metadata.deprecated` on every node that declares it, and `spec.externalServices[]` and `provisioning.sidecars[]` on every node that declares them, at the point of lookup: the node page, the search result and the CLI `inspect` output. A registry MUST keep serving a deprecated manifest (section 2). A registry SHOULD record `metadata.image.digest` at publish time, SHOULD label a node by its `spec.requires[]`, and MAY emit a CRM manifest from `spec.resources.crm`. It is not asked to check the OCI labels of section 7.3.

Nodes. A node MUST serve the settings endpoint its manifest declares (section 8.2) and its NMOS APIs at `integrations.nmos.endpoint` (section 6.1); MUST implement BCP-007-03 for every flow it reads or writes, with the port group hint on each Sender and Receiver (sections 6.2 and 6.3); and MUST read or write a flow only while that flow's Receiver or Sender is active (section 6.4).

Runtimes. A runtime MUST honour the version clause; MUST provide the Domain as section 3.1 says and MUST NOT ask the node for a flow id; MUST take a node live by the sequence of section 6.4, giving it each flow id over IS-05 and by no other route; MUST NOT connect across an incompatible `requiresSdkExtension` (section 5.2); MUST refuse, with a condition, a node whose `spec.requires[]` or `use: required` accelerators (section 8.5) it cannot meet or whose non-optional `spec.runtimePackages[]` it cannot deliver (section 7); MUST NOT run, as part of a node, a container the manifest does not list (section 7.2); and MUST treat `metadata.license.kind: unspecified` and an absent `metadata.license` as `commercial` when it shows a node's licence to a person, and MUST NOT read a string-form `metadata.license` as `free` unless it is the SPDX identifier of an OSI-approved licence (section 9.1).

Conformance table. Each runtime that consumes manifests publishes one row, in its own documentation, from this template:

| Runtime | Manifest version | Chain version | Open inputs | Notes |
|---|---|---|---|---|
| `<runtime>` `<version>` | `0.1` | `0.1` | for example `MXL pool, ST 2110 pool` (the sources it can link to an open input) | ref policy, closed enums, SDK extensions and `requires[]` features provided, deviations |

## 13. Limits of this draft

1. **Vendor event type names.** The names of vendor event types (`event/x-<vendor>:<name>`, section 5.3) follow upstream MXL once it settles them.
2. **Sporadic data.** Sporadic data (cues, tally, SCTE-35) travels as a declared vendor data flow until MXL 1.2 is released. This draft does not yet say whether it must then move to event flows.
3. **Security of the platform-facing APIs.** A node serves its settings endpoint and its NMOS APIs over HTTP, to the platform. This draft declares no TLS and no authorization for them.
4. **IS-04 registration.** This draft does not say how a node is told of an IS-04 Registration API. A platform reads the Node API at the declared port (section 6.1).
