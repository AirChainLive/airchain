# Airchain Specification

**Status:** Draft 0.1, unreleased. There is one version until
the first release; this document has no history, changelog or migration
notes.
**Authoritative schema:** `airchain-spec.schema.json` (this directory).
**Companion:** `node-manifest.md` and `node-manifest.schema.json` (the
manifest a ref resolves to).
**Implementations:** see Part 8 §"Implementations" (non-normative).

## Overview

The Airchain Specification defines two complementary formats:

1. **Node Manifest** (`node.airchain.yaml`) — declares the interface,
   behavior, presentation, and entitlement of a single media processing
   node. Ships with each published node. See `node-manifest.md` for the
   authoritative description and `node-manifest.schema.json` for the
   schema.
2. **Airchain File** (`*.airchain`) — declares a complete media processing
   graph: the **external endpoints** it binds, the **node instances** it
   runs, the typed **connections** between them, parameters, secrets, and
   runtime hints. This is what operators build, share, and execute.

Both formats are YAML. The `.airchain` extension is distinctive for
recognition and tooling; content is always valid YAML 1.2. JSON
serialization against the same schema is permitted for machine use.

---

## Design principles

1. **Declarative, not imperative.** An airchain describes *what* the graph
   looks like, not *how* to execute it. The runtime decides the how.
2. **Transport-agnostic.** The spec does not assume MXL, ST 2110, SRT, or
   any specific transport. Transport is declared, never assumed.
3. **Registry-first references.** Nodes are referenced by registry ref, not
   by file path. This enables sharing, reproducibility, and dependency
   resolution.
4. **Type-safe connections.** Every connection is validated against the
   media types declared in node manifests.
5. **Runtime-pluggable provisioning.** Nodes declare how they are
   provisioned (`container`, `mxl-function`, `nmos-device`, `cloud-api`,
   `vendor-api`). Provisioning types are orthogonal to node refs.
6. **No secrets in files.** Credentials, API keys, and passphrases are
   always referenced indirectly, never inlined.
7. **Human-readable, machine-editable.** A text editor must be sufficient
   for inspection and simple edits, but the format is primarily consumed by
   tools.
8. **Spec is canonical input; runtime artifacts are derived.** A runtime
   MAY materialize implementation objects (Kubernetes CRDs, config files,
   process supervisor specs). The airchain file is the source of truth.
9. **A media function is a node; a transport bridge is not.**
   If a graph element transforms media, it is a node: it has a manifest, an
   image, ports, config, health, and a license posture. If it only moves
   media across the boundary of the graph, it is a binding: the runtime
   provisions the bridge, owns its lifecycle, and reclaims it on unbind.
   The device on the far side of the bridge is still *drawn* — the signal
   path stays visible end to end — but it is drawn as an endpoint, not as a
   stage.

Principle 9 comes from runtime experience. Modelling a transport bridge
as a pipeline stage made it compete with real media functions for a
producer's output ring: adding an ST 2110 egress node to a live chain
re-pointed a compositor's video output and took an unrelated egress off
air. As a binding, the same bridge is a second *reader* of a flow the
producer already writes, which costs nothing. So a graph declares two
binding arrays beside `spec.nodes`: `spec.sources[]` for signals that
originate outside it and `spec.sinks[]` for destinations that live
outside it. Neither is provisioned, licensed, scheduled or health-checked
as a node; the runtime materializes whatever transport plumbing a binding
needs as infrastructure it owns, and reclaims it when the binding goes
away.

---

## Part 1: Node Manifest (reference)

The Node Manifest specification is maintained as a separate document:
`docs/spec/node-manifest.md` (prose) and `docs/spec/node-manifest.schema.json`
(schema). A node manifest can carry `metadata.deprecated` (`since`,
`reason`, `replacement`): the publisher's declaration that the node should
no longer be used in new graphs. A registry MUST continue to serve a
deprecated manifest, and a runtime MUST continue to reconcile
already-running instances of it; deprecation is an authoring signal, not a
kill switch (rule 14).

Implementers MUST NOT embed manifest content directly inside an airchain
file. Manifests are resolved via the registry at load time. This is
deliberate — an airchain that inlined manifests would either duplicate
truth (drift) or freeze it (staleness). The ref-and-resolve pattern mirrors
dependency resolution in modern package managers: the file declares intent,
the registry supplies the artifact.

### Bindings have no manifest

`spec.sources[]` and `spec.sinks[]` entries are **not** ref-resolved. There
is no manifest to fetch, no image to pull, no license to check: the entity
on the far side is a device or an ingest definition the runtime knows about
through discovery or its own catalog, not a node the registry publishes.
Their port vocabulary is fixed by this spec (Part 2 §"Binding ports")
rather than declared per-entity. Nor does a binding carry an MXL Domain
path or flow id: the runtime resolves both (AMWA BCP-007-03), so a file
never names them.

---

## Part 2: Airchain File Format

An airchain file describes a complete media processing graph: what it binds
at its edges, what it runs inside, and how those are wired.

### Structure

```yaml
# studio-a.airchain
# Refs under example/ and acme/ are illustrative publishers; resolve real
# refs against your registry.
apiVersion: airchain.io/v1
kind: Airchain

metadata:
  name: studio-a-live-production
  version: 3.0.0
  author: cbc-operations
  description: |
    Three-camera studio with a remote host, loudness normalization,
    auto-captions, a redundant ST 2110 program feed to the house monitor
    wall, and an AES67 program audio output.
  tags: [live, studio, 3-cam, captioning]
  manifestVersion: "0.1"
  created: 2026-03-28T14:32:00Z
  modified: 2026-08-17T09:15:00Z

spec:
  parameters:
    - id: caption_language
      type: enum
      values: [en, fr, es]
      default: en

  requirements:
    minRuntimeVersion: "1.4.0"
    totalLatencyBudgetMs: 120
    deployment:
      type: hybrid
      zones: [facility-main, aws-us-east-1]

  # Signals that originate outside this graph.
  sources:
    - id: cam1
      kind: nmos-sender
      displayName: Camera 1
      sender:
        senderId: 6b9f1d2e-2b0e-4d5f-9a1c-0d3e8f7a1b22
        audioSenderId: 0f3a7c81-45de-4a1b-b2c9-7e6d5c4b3a21
        deviceId: 2e5c9a10-77bb-4c33-9de1-441f8a0c6b90
        label: "Studio A / Cam 1"
      redundancy_mode: st2022-7
      layout: { x: 50, y: 100 }

    - id: cam2
      kind: nmos-sender
      displayName: Camera 2
      sender:
        senderId: 8d2b4f60-91ac-4e7d-8f11-63b0a2c5e004
        deviceId: 2e5c9a10-77bb-4c33-9de1-441f8a0c6b90
      layout: { x: 50, y: 300 }

    - id: guest_feed
      kind: external-source
      displayName: Remote Guest (SRT)
      externalSource:
        name: studio-a-guest-srt
        protocol: srt
      layout: { x: 50, y: 500 }

    - id: host
      kind: participant
      displayName: Remote Host
      participant:
        name: studio-a-host
      layout: { x: 50, y: 700 }

  # Destinations that live outside this graph.
  sinks:
    - id: monitor_wall
      kind: nmos-receiver
      displayName: Gallery Monitor Wall
      receiver:
        receiverId: c41d7e93-5f2a-4b18-9c60-2d7e8a1f4b55
        deviceId: 9a7f2c04-13be-4d6a-b8e5-70c1d2f3a4b6
        label: "Gallery / Wall 1"
      layout: { x: 1400, y: 300 }

    - id: pgm_aes67
      kind: aes67-output
      displayName: Program Audio (AES67)
      aes67:
        channels: 2
        label: "Studio A / PGM"
      layout: { x: 1400, y: 500 }

  nodes:
    - id: switcher
      ref: example/switcher@1.0.0
      displayName: Program Switcher
      config:
        num_inputs: 4
        transition: { type: cut, duration_ms: 0 }
      layout: { x: 500, y: 300 }

    - id: loudness
      ref: example/loudness-processor@1.0.0
      displayName: R128 Loudness
      config: { target_lufs: -23, standard: ebu-r128 }
      layout: { x: 850, y: 250 }

    - id: captioner
      ref: acme/whisper-captioner@0.9.0
      displayName: Auto Captions
      license: { secretRef: captioner_license }
      config:
        language: ${parameters.caption_language}
        model: large-v3
      placement:
        zone: aws-us-east-1
        resources: { gpu: required }
      layout: { x: 850, y: 420 }

    - id: web_out
      ref: example/egress-gateway@1.0.0
      displayName: Web Distribution
      config:
        destinationType: srt
        destinationUri: "srt://distrib.example.com:9000"
        srtMode: caller
        encoderProfile: { videoBitrateKbps: 6000, rateControl: cbr }
      layout: { x: 1150, y: 480 }

  connections:
    # Sources appear on the `from` side, exactly like node outputs.
    - { from: cam1.video_out,  to: switcher.video_in_0 }
    - { from: cam2.video_out,  to: switcher.video_in_1 }
    - { from: guest_feed.video_out, to: switcher.video_in_2 }
    - { from: host.video_out,  to: switcher.video_in_3 }
    - { from: cam1.audio_out,  to: loudness.audio_in }

    - { from: switcher.video_out, to: web_out.video_in }
    - { from: loudness.audio_out, to: web_out.audio_in }
    - { from: loudness.audio_out, to: captioner.audio_in }

    # Sinks appear on the `to` side, exactly like node inputs.
    - { from: switcher.video_out, to: monitor_wall.video_in }
    - { from: loudness.audio_out, to: pgm_aes67.audio_in }

  secrets:
    - id: captioner_license
      ref: vault://secrets/airchain/acme/whisper-captioner/license
      usedBy: [captioner]

  editor:
    viewport: { x: 0, y: 0, zoom: 1.0 }
    grid: { snap: true, size: 50 }
    theme: dark
```

### Field reference

**`metadata`** — `name`, `version`, `author`, `description`, `tags`,
`created`, `modified`, and `manifestVersion`, which MUST be `"0.1"`.

**`spec.parameters`** — Runtime-overridable values,
referenced as `${parameters.<id>}`. Binding fields may reference parameters
wherever a node `config` value may.

**`spec.requirements`** — `minRuntimeVersion`, `totalLatencyBudgetMs`,
and `deployment` hints.

**`spec.sources[]`** — Bindings to signals originating
outside the graph. Each entry has:

* `id` — unique across `spec.sources`, `spec.sinks`, **and** `spec.nodes`.
  Used as the node part of a connection endpoint.
* `kind` — `nmos-sender`, `external-source`, or `participant`.
  Discriminates the referent.
* `displayName` — human label for editors. Optional.
* `sender` — required when `kind: nmos-sender`. The discovered device's
  IS-04 identifiers:
  * `senderId` (**required**) — the video-lane sender id.
  * `audioSenderId` — the audio-lane sender id, when audio arrives on a
    separate sender. Omit for a muxed sender.
  * `ancillarySenderId` — the ancillary-data sender id.
  * `deviceId` — the owning IS-04 device id. Optional but strongly
    recommended: some runtimes resolve a connection API from the device.
  * `label` — the device's human-readable name, for status and logs.
* `externalSource` — required when `kind: external-source`. A reference to
  an ingest definition the runtime manages on the operator's behalf:
  * `name` (**required**) — the definition's name in the runtime's own
    catalog, within the deployment scope the file is applied to. Names, not
    numeric ids, are the portable key: a file that travels between a
    rehearsal cluster and a show cluster must resolve against both.
  * `protocol` — advisory. One of `srt`, `rist`, `udp`, `rtsp`, `rtmp`,
    `rift`, `moq`, `cmaf`, `file`, `ndi`, `omt`, or a runtime-specific
    string. Editors display it; validators MAY warn on a mismatch against
    the resolved definition. It does not select behavior. A runtime MAY
    gate a protocol on a licence it holds (NDI receive needs the NDI SDK
    licence); a runtime that cannot honour the protocol refuses the
    binding at bind time, not at parse time.
  * `id` — optional runtime-native identifier. A resolution *hint* only:
    when `id` and `name` disagree, `name` wins. Present so an editor can
    round-trip what it read back to the same record without re-matching.
* `participant` — required when `kind: participant`. A binding to a remote
  guest the runtime admits and materializes as infrastructure it owns.
  The guest's return feed (what the
  guest sees and hears) is written by the runtime, not authored in this
  file. Exactly an external source's shape:
  * `name` (**required**) — the participant's stable, deployment-independent
    name.
  * `id` — optional runtime-native identifier. A resolution *hint* only;
    `name` wins.
* `fabric` / `redundancy_mode` — as on nodes (see below). On a source
  binding these select the dataplane path(s) the runtime uses to *receive*
  the signal.
* `layout` — visual position. Opaque to the runtime.

**`spec.sinks[]`** — Bindings to destinations outside the
graph. Each entry has:

* `id` — unique across `spec.sources`, `spec.sinks`, and `spec.nodes`.
* `kind` — `nmos-receiver` or `aes67-output`. Discriminates the referent.
* `displayName` — human label. Optional.
* `receiver` — required when `kind: nmos-receiver`. The discovered device's
  IS-04 identifiers:
  * `receiverId` (**required**) — the video-lane receiver id.
  * `deviceId` (**required**) — the owning IS-04 device id. Required, not
    optional as on a source: a controller resolves the connection API from
    the device, so without it the receiver cannot be reached at all.
  * `audioReceiverId` / `ancillaryReceiverId` — **reserved.** Declared so
    the format does not have to change when audio and ancillary egress land,
    but no runtime is known to honour them today. A conforming runtime that
    does not implement them MUST emit a warning naming the unhonoured
    field rather than accepting it silently.
  * `label` — the device's human-readable name.
* `aes67` — required when `kind: aes67-output`. An announce-only AES67
  audio output. There is no IS-05
  receiver on the far side, so no `receiverId` or `deviceId`: the runtime
  transmits the stream and announces it over SAP, and any AES67 device on
  the fabric may subscribe. Inbound AES67 needs no kind of its own: a
  runtime that admits an AES67 stream exposes it as an IS-04 Sender, so
  it is bound as `kind: nmos-sender`.
  * `channels` (**required**) — 1 to 64.
  * `sampleRate` — `44100`, `48000` (default), or `96000`.
  * `bitDepth` — `16` or `24` (default).
  * `packetTimeUs` — `125`, `250`, `333`, `1000` (default), or `4000`.
  * `announce` — SAP announcement on (default `true`).
  * `label` — the announced stream name, for status and logs.
* `fabric` / `redundancy_mode` — as on nodes. On a sink binding these
  select the dataplane path(s) the runtime transmits on.
* `layout` — visual position.

**`spec.nodes[]`** — Node instances in the graph: `id`, `ref`,
`displayName`, `config`, `placement`, `layout`, `fabric`,
`redundancy_mode`, and `license.secretRef`.

* `fabric` — `"red"` or `"blue"`. Pins this instance to a single ST2022-7
  dataplane path. Absent: the runtime's default applies.
* `redundancy_mode` — `"none"` (or absent) is a no-op; `"st2022-7"` means
  schedule on both dataplane paths simultaneously. Mutually exclusive with
  `fabric` on the same entry.
* `license` — `{secretRef: <secret_id>}`. Per-instance pin to one of this
  airchain's `spec.secrets[].id` entries, for when one airchain
  instantiates several copies of the same commercial node under different
  entitlement scopes. When absent the runtime falls back to the
  `spec.secrets[].usedBy` reverse index.

**`spec.connections[]`** — the edges of the graph, and the *only*
wiring mechanism. Each connection points `from: <id>.<port>` to
`to: <id>.<port>`, where each `<id>` names a source binding, a node
instance, or a sink binding:

| `from` | `to` | Meaning |
|---|---|---|
| source binding | node | The graph consumes an external signal. |
| node | node | Ordinary media function chaining. |
| node | sink binding | The graph emits to an external device. |
| source binding | sink binding | Pass-through bridge. Legal, but a runtime MAY reject it as having no media function; validators SHOULD warn. |

`mediaType` remains an optional hint (`video`, `audio`, `ancillary`,
`data`, `mux`); when omitted it is inferred from the source port.

**`spec.secrets[]`** — `id`, `ref` (a provider URI such as
`vault://…`), and `usedBy`. Bindings do not
consume secrets: an external device's credentials, where they exist, belong
to the runtime's own device inventory, not to a portable graph file.

**`spec.editor`** — Opaque to the runtime.

### Binding ports

Bindings have no manifest, so their ports are fixed by this specification.

**Source binding outputs**

| Port | Media | Present when |
|---|---|---|
| `video_out` | video | Always. |
| `audio_out` | audio | `kind: nmos-sender` with `audioSenderId`, or any `kind: external-source` or `kind: participant` (a runtime-managed ingest or a remote guest carries audio when the incoming stream does). |
| `ancillary_out` | ancillary | `kind: nmos-sender` with `ancillarySenderId`. |

**Sink binding inputs (`kind: nmos-receiver`)**

| Port | Media | Status |
|---|---|---|
| `video_in` | video | Honoured. |
| `audio_in` | audio | **Reserved** — pairs with `receiver.audioReceiverId`. |
| `ancillary_in` | ancillary | **Reserved** — pairs with `receiver.ancillaryReceiverId`. |

**Sink binding inputs (`kind: aes67-output`)**

| Port | Media | Status |
|---|---|---|
| `audio_in` | audio | Honoured. The only port: an AES67 output has no `video_in`. |

A connection to a reserved port MUST be reported (rule 19) rather than
accepted silently. An operator who draws an audio lane to a monitor wall
and sees no error will assume audio is on air.

### What is still a node

The binding rule removes transport bridges, not a role. These remain ordinary
`spec.nodes[]` entries with manifests, images, and licenses:

* Media functions — compositors, switchers, mixers, keyers, scalers,
  encoders, packagers, analyzers, captioners.
* **Source-role generators** — a test-pattern generator, a slate, a
  playout node that reads from a volume. These are `role: source` nodes
  with zero media inputs. They are *not* transport bridges: they synthesize
  or read media rather than moving it across the graph boundary.
* **Distribution egress** — nodes that encode and package for SRT, RIST,
  MoQ, CMAF or similar. They are media functions whose output happens to
  be a wire contract rather than an MXL flow.
* **LAN egress** — an NDI or OMT sender node encodes a flow onto the LAN,
  so it is a node. Its ingest counterpart is not: an OMT or NDI *source*
  is an External Source protocol, bound with `kind: external-source`.
* **Caption rendering** — a node that renders `video/smpte291` captions
  into video.

The dividing line is principle 9: does it transform media, or only move it
across the boundary?

---

## Part 3: Media Types

Every node port declares one `media.type`: one of the four registered MXL
types (`video/v210`, `video/v210a`, `audio/float32`, `video/smpte291`), a
declared vendor type, or an MXL event type. The vocabulary and its rules
are in `node-manifest.md` sections 4 and 5; `media-types.md` is a short
non-normative summary.

### Connection compatibility rules

1. **Type equality** — an output and the input it feeds declare the same
   `media.type`.
2. **Constraint subset** — the output's constraints must be a subset of the
   input's accepted constraints.
3. **Matched parameters** — if an input declares `channelsMatch`, its
   accepted channel count is bound to whatever connects to the referenced
   input.
4. **SDK extensions** — two ports connect only if their
   `media.requiresSdkExtension` declarations are compatible (both absent,
   or both present and identical; `node-manifest.md` section 5.2).
5. **Transcoding nodes** — type transformations are explicit. No implicit
   transcoding.

**Bindings and type checking.** A binding declares no media
constraints, because the format of a discovered device is a property of
the live signal, not of the file. Type checking across a binding edge is
therefore *deferred to the runtime*, which knows the resolved SDP or
stream format. A validator MUST NOT reject a binding edge for type
mismatch; a runtime SHOULD report one at bind time.

---

## Part 4: Reference Syntax

Nodes in airchain files are referenced using a URI-like syntax:

```
<publisher>/<name>@<version-specifier>
```

A `ref` is an **open string**. No registry-wide enumeration of legal refs
exists; any publisher can register a name under their namespace and any
airchain file can reference it. A runtime encountering an unknown ref MUST
NOT fail on the basis of the ref string alone; it MUST resolve the ref
against the configured registry and validate against the returned manifest.

### Resolution

Every `spec.nodes[].ref` is resolved through the configured registry (or
a local cache of it) to a manifest, and the file is validated against
that manifest. This specification reserves no publisher namespace and
enumerates no refs. Which refs a publisher offers, how they are licensed,
and when they are deprecated is the publisher's decision,
declared in the manifests it publishes. A runtime MAY ship a cache of manifests for the refs it expects to
run, but a cached manifest MUST be the one the registry serves for that
ref and version.

### Deprecated refs

A **deprecated** ref is one whose resolved manifest carries
`metadata.deprecated`. It still resolves (its manifest is still served,
and instances already deployed against it keep running), but a conforming
runtime MUST refuse to materialize it in a new or edited graph (rule 14).
The replacement is the manifest's `metadata.deprecated.replacement`:
another ref, a ref plus configuration, or a binding (for example
"`spec.sources[]` entry with `kind: external-source`, `protocol: srt`").

A publisher deprecates one of its own refs by publishing a manifest
version that carries `metadata.deprecated`, and by continuing to serve it.
The registry carries the deprecation, so a validator needs no list from
this document.

### Publisher namespaces

Every publisher uses its own namespace:

* `mxl-examples/test-pattern@0.1.0` — a node in the open reference set
  (`catalog/mxl-examples/` in the spec repository).
* `community/r128-normalizer@1.2.0` — open-source community node.
* `acme/watermark-pro@2.4.1` — commercial vendor node.
* `cbc-rd/custom-graphics@latest` — broadcaster-internal R&D node.
* `localhost://my-dev-node` — local development reference.

When a runtime encounters a ref, it MUST:

1. Resolve the ref against the configured registry (or local cache).
2. Load the manifest and validate it against the manifest schema matching
   its declared `metadata.manifestVersion`.
3. Apply **generic manifest-driven lifecycle**: provisioning per
   `spec.provisioning`, health per `spec.health`, UI per `spec.ui`, license
   gating per `spec.license`. No per-ref hardcoded behavior is permitted
   for refs the runtime does not know.

A runtime MAY apply ref-specific optimizations for refs it knows (its
own vendor's nodes, for instance: zero-copy paths, co-location rules,
specialized probes). Such optimizations MUST be equivalent in observable
behavior to the generic path.

### Version specifiers

* `@2.0.1` — exact version.
* `@^1.2.0` — semver range (caret: compatible).
* `@~0.9.0` — semver range (tilde: patch updates only).
* `@latest` — latest (not recommended for production).

### Registry resolution

The runtime resolves references against the configured registry (default:
`airchain.live`). Private or alternative registries can be specified via
runtime configuration. Registry visibility is orthogonal to a node's
runtime license posture.

---

## Part 5: Validation Rules

An airchain file is **valid** if and only if rules 1–19 hold.

1. Every `spec.nodes[].ref` resolves to a manifest in the configured
   registry (or local cache). The ref string itself is not validated
   against any fixed enumeration — see Part 4.
2. Every `spec.connections[].from` points to an existing output on an
   existing **node instance or source binding**. For a binding, "existing
   output" means a port listed in Part 2 §"Binding ports" and present for
   that binding's `kind` and declared identifiers.
3. Every `spec.connections[].to` points to an existing input on an existing
   **node instance or sink binding**, under the same rule.
4. Every connection's media types are compatible per Part 3. Edges that
   touch a binding are exempt (Part 3 §"Bindings and type checking").
5. Every required input (`required: true` in the node manifest) has exactly
   one connection, or a default the runtime can satisfy.
6. Every `config` value satisfies the type and constraints declared in the
   node manifest.
7. Every `${parameters.X}` reference points to a declared parameter.
8. Every `spec.secrets[].ref` URI uses a supported provider.
9. The graph contains no cycles unless explicitly declared as a feedback
   loop (deferred to a later revision).
10. All nodes' declared `minRuntimeVersion` (from their manifests) are
    satisfied by `spec.requirements.minRuntimeVersion`.
11. **License gating.** For every node instance whose manifest declares
    `spec.license.required: true` or `metadata.license.kind: commercial`,
    an entitlement MUST be resolvable at deploy time — by the instance's
    `license.secretRef` pin when present, otherwise via the
    `spec.secrets[].usedBy` reverse index. An airchain that does not
    satisfy this MUST NOT be promoted to a running state; it MAY be
    saved and loaded for editing.
12. **Role soft-warnings.** Validators SHOULD warn (not error) when:
    * a `role: source` node appears on the `to` side of a media connection;
    * a `role: sink` node appears on the `from` side;
    * a `role: analyzer` node has media outputs connected downstream.
13. **ST2022-7 capability.** For every node instance or binding with
    `fabric: red | blue` or `redundancy_mode: st2022-7`, the runtime MUST
    advertise `runtime.dataplane.st2022-7 = true` through its capability
    API. A runtime that does not MUST reject at deploy time and SHOULD
    reject at validate time when the capability is known to the validator.
    A node or binding MUST NOT set both `fabric` and
    `redundancy_mode: st2022-7`; `redundancy_mode: none` does not conflict
    with `fabric`.

14. **Deprecated refs.** No `spec.nodes[].ref` in a new or edited file may
    resolve to a manifest that carries `metadata.deprecated` (Part 4
    §"Deprecated refs"). A runtime MUST reject such a file and the error
    MUST name both the offending node id and the manifest's
    `metadata.deprecated.replacement`. A runtime MUST continue to
    reconcile deployments materialized before the deprecation, so that
    deprecating a ref never takes a live chain off air.

15. **Identifier uniqueness.** `id` values are unique across the union of
    `spec.sources[]`, `spec.nodes[]`, and `spec.sinks[]`. A connection
    endpoint names exactly one of them.

16. **Binding shape.** A `kind: nmos-sender` source declares
    `sender.senderId`. A `kind: external-source` source declares
    `externalSource.name`. A `kind: participant` source declares
    `participant.name`. A `kind: nmos-receiver` sink declares both
    `receiver.receiverId` and `receiver.deviceId`. A `kind: aes67-output`
    sink declares `aes67.channels`.

17. **Bindings are not nodes.** No `spec.sources[]` or `spec.sinks[]` entry
    carries a `ref`, a `config`, a `placement`, or a `license`. A file that
    tries to configure a binding as if it were a node MUST be rejected: the
    runtime provisions the bridge and there is nothing on the far side for
    a node config to reach.

18. **Sink terminality.** A sink binding MUST NOT appear on the `from` side
    of any connection, and MUST NOT be the `to` of more than one connection
    per port. A source binding MUST NOT appear on the `to` side.

19. **Reserved ports.** A connection to a port marked *Reserved* in Part 2
    §"Binding ports" MUST be reported by a runtime that does not honour it
    — as a rejection, or as a warning that names the port and states that
    no media will flow on it. Silent acceptance is non-conforming.

A conforming runtime MUST reject any file that fails rules 1–11 or 13–18,
and report the specific failing rule. Rule 12 is advisory. Rule 19 demands
a report but leaves its severity to the runtime — a rejection and a warning
both conform; silence does not.

### Graphs with no source binding

A graph is not required to declare a source binding. A chain headed by a
source-role node (a test-pattern generator, a file playout node, a
switcher taking its inputs from elsewhere) is complete without one.
Validators SHOULD emit an informational note — not a warning — when a graph
has neither a source binding nor a zero-media-input node, since such a
graph has no way to acquire media.

---

## Part 6: File Extensions and MIME Types

File naming:

* **Node manifest:** `*.node.airchain.yaml` or `node.airchain.yaml`.
* **Airchain graph:** `*.airchain` (YAML content) or `*.airchain.yaml`.
* **Proposed MIME type:** `application/vnd.airchain+yaml` (and
  `application/vnd.airchain+json` for JSON serialization).

---

## Part 7: Open Questions

1. **Audio and ancillary egress lanes.** `receiver.audioReceiverId` and
   `receiver.ancillaryReceiverId` are declared and reserved. They become
   normative once a runtime honours them end to end. Audio egress to an
   announced AES67 stream is covered by `kind: aes67-output`; audio egress
   to a discovered NMOS receiver is not.
2. **Sub-chains / composition.** An airchain referencing another airchain
   as a black-box node.
3. **Source failover.** Runtimes model primary/backup source sets with
   health criteria and cooldowns; the spec has no portable equivalent. A
   likely surface is a `failoverGroup` on source bindings.
4. **Conditional routing.** Runtime-conditional connections. Open.
5. **Dynamic topology.** Primitives for runtime-added/removed nodes
   (guest joins, live breakouts). Open.
6. **Signing and provenance.** Cryptographically signable airchains, for
   multi-operator handoffs.
7. **Feedback loops.** Explicit syntax for declared feedback (mix-minus,
   effect loops) that bypasses the acyclicity rule.
8. **Schedule and triggers.** In-file activation schedules. Current
   position: a runtime concern.
9. **Partial execution / graceful degradation.** Semantics when one node
   fails to start. Currently runtime-defined.
10. **Action dispatch wire protocol.** The declarative action surface is in
    the manifest; the dispatch protocol (`airchain.actions/v1`) is a
    separate deliverable.
11. **Preview token minting.** `authHint` is declared in manifests; token
    issuance belongs with the runtime spec.

---

## Part 8: CRD Reconciliation

### Position

The `.airchain` format is the **canonical, user-facing input** to a
conforming runtime. A runtime MAY internally represent an airchain as any
implementation artifact — Kubernetes Custom Resources, config files,
process supervisor specs, in-memory graphs. Those artifacts are
implementation details; they are not the spec.

Under this position:

* An operator or editor produces a `.airchain` file.
* The runtime parses it and **materializes** its own implementation
  objects from it.
* Observed state is surfaced back through the runtime's status API, not
  through the canonical file.

This means:

* Spec fields and a runtime's own fields are intentionally allowed to
  diverge in shape where the runtime reflects implementation concerns (K8s placement, NMOS SDP
  parsing, MXL flow IDs, multicast allocation). MXL Domain paths and flow
  ids in particular never appear in a binding; the runtime resolves both
  (AMWA BCP-007-03).
* A runtime MAY add fields that have no spec counterpart; these MUST
  NOT leak into the `.airchain` file.
* A runtime MAY omit fields for spec features it has not implemented;
  validation (Part 5) MUST still reject a file whose required features are
  unsupported.

### Runtime-supplied context

Some values a runtime requires are deliberately **not** in the file: for
example, the event, tenant or scheduling scope a chain is deployed into.
A runtime takes these as parameters at import rather than as file
content: the same portable graph is imported into a rehearsal on Monday
and a show on Saturday, and burning either into the file would make it
non-portable.

### Out of scope for Part 8

* A runtime object's status — pure observed state.
* Runtime fields with no spec equivalent (failover policies, pipeline
  redundancy, scheduling policies). Part 7 tracks the ones a later
  revision may standardize.

### Implementations (non-normative)

Runtimes are listed here as they publish a conformance statement. A
runtime that maps an airchain file to Kubernetes Custom Resources, for
example, documents that mapping in its own repository.

---

## Conformance

A conforming runtime:

1. MUST accept any well-formed airchain file that declares
   `manifestVersion: "0.1"` and references no deprecated ref, and MUST
   reject any other `manifestVersion`.
2. MUST resolve refs (Part 4) via its configured registry without
   referencing a closed node-type enumeration.
3. MUST enforce validation rules 1–11 and 13–19 (Part 5).
4. SHOULD emit soft-warnings for rule 12.
5. MUST materialize `spec.sources[]` and `spec.sinks[]` as infrastructure
   it owns — never as node instances — and MUST reclaim that
   infrastructure when a binding is removed.
6. MUST reject a new or edited graph containing a deprecated ref with an
   error naming the replacement (rule 14), and MUST NOT disturb
   deployments materialized before the deprecation.
7. MUST treat refs it handles specially (its own vendor's nodes, cached
   manifests) as observationally equivalent to generic manifest-driven
   handling.
8. MUST resolve license entitlements — by `spec.nodes[].license.secretRef`
   when present, otherwise via `spec.secrets[].usedBy` — before starting
   any node whose manifest declares `spec.license.required: true` or
   `metadata.license.kind: commercial`.
9. MUST advertise the `runtime.dataplane.st2022-7` capability accurately
   and honour `fabric` / `redundancy_mode` when it does.
10. MUST report, not silently accept, a connection to a reserved binding
    port (rule 19).

A conforming editor/tool:

1. MUST preserve unknown keys round-trip.
2. MUST render source and sink bindings on the canvas as endpoints, so the
   signal path remains visible end to end even though the transport bridge
   is hidden.
3. MUST NOT offer a deprecated ref in a node palette, and SHOULD offer the
   replacement in its place when an operator opens a file that uses one.
4. SHOULD surface `metadata.deprecated` from a resolved manifest wherever
   that node is displayed.
5. SHOULD surface `spec.ui.*`, `spec.role`, `spec.preview`, and
   `spec.actions` from each node's manifest when rendering the graph.
6. SHOULD render a per-instance redundancy chip when `fabric` or
   `redundancy_mode` is set, distinguishing single-fabric from
   dual-fabric visually.
7. SHOULD warn when a file uses ST2022-7 selectors and the configured
   runtime advertises `runtime.dataplane.st2022-7 = false`.
