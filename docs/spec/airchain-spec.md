# Airchain Specification

**Status:** Draft 0.1, unreleased. There is one version until
the first release; this document has no history, changelog or migration
notes.
**Authoritative schema:** `airchain-spec.schema.json` (this directory).
**Companion:** `node-manifest.md` and `node-manifest.schema.json` (the
manifest a node ref resolves to); `subchain.schema.json` (the sub-chain
document, Part 9); `registry-api.md` (how a node manifest, a sub-chain
and an airchain are published, found and pulled).
**Implementations:** see Part 8 §"Implementations" (non-normative).

## Overview

The Airchain Specification defines three complementary formats:

1. **Node Manifest** (`*.manifest.airchain.yaml`) — declares the interface,
   behavior, presentation, and entitlement of a single media processing
   node. Ships with each published node. See `node-manifest.md` for the
   authoritative description and `node-manifest.schema.json` for the
   schema.
2. **Sub-chain** (`*.subchain.airchain.yaml`) — a reusable, published
   graph fragment: boundary ports, parameters, and the nodes and
   connections inside. A chain file instantiates it; the runtime
   expands it. See Part 9 and `subchain.schema.json`.
3. **Airchain File** (`*.airchain`) — declares a complete media processing
   graph: the **node instances** and **sub-chain instances** it runs,
   including the nodes where media enters and leaves it, the typed
   **connections** between them, the inputs it leaves **open** for a
   source to be linked to, parameters, secrets, and runtime hints. This
   is what operators build, share, and execute.

All three documents are published to a registry, found there and pulled
from it, each under a `<publisher>/<name>` and a version
([`registry-api.md`](./registry-api.md)). A file refers to a node or a
sub-chain by ref. No file refers to an airchain by ref: a person or a
platform finds it in a registry and imports it (Part 2 §"Sharing an
airchain").

All three formats are YAML. The `.airchain` extension is distinctive for
recognition and tooling; content is always valid YAML 1.2. JSON
serialization against the same schema is permitted for machine use.

A **runtime** is the platform that imports and runs airchain files.

---

## Design principles

1. **Declarative, not imperative.** An airchain describes *what* the graph
   looks like, not *how* to execute it. The runtime decides the how.
2. **MXL inside, declared at the edges.** Inside a graph every port
   carries an MXL flow. The spec assumes no transport outside it: ST
   2110, SRT or any other transport enters and leaves through a crossing
   node that declares it (principle 9).
3. **Registry-first references.** Nodes and published sub-chains are
   referenced by registry ref, not by file path. This enables sharing,
   reproducibility, and dependency resolution.
4. **Type-safe connections.** Every connection is validated against the
   media types declared in node manifests.
5. **Runtime-pluggable provisioning.** A node declares how it is
   provisioned in its manifest's `spec.provisioning`. This draft defines
   one type, `container`; the runtime decides where and how the container
   runs. A transport crossing is a node (principle 9), not a provisioning
   type. Provisioning is orthogonal to node refs.
6. **No secrets in files.** A file names the secrets it needs. It never
   holds a credential, an API key or a passphrase, nor where one is
   kept.
7. **Human-readable, machine-editable.** A text editor must be sufficient
   for inspection and simple edits, but the format is primarily consumed by
   tools.
8. **Spec is canonical input; runtime artifacts are derived.** A runtime
   MAY materialize implementation objects (Kubernetes CRDs, config files,
   process supervisor specs). The airchain file is the source of truth
   (Part 8).
9. **Every crossing is a node.** Inside a graph, media moves as MXL
   flows. Whatever moves media between MXL and the outside world is a
   node: an ST 2110 or AES67 receiver or sender, an NDI, OMT, SRT or
   RIST gateway, a file player or recorder, a remote guest. It has a
   manifest, an image, ports, config, health and a licence posture, and
   the protocol's SDK lives inside it. A crossing into the graph is a
   `role: source` node that writes MXL; a crossing out of it is a
   `role: sink` node that reads MXL. A `role: generator` node creates
   its content itself and is not a crossing. There are no bindings. A
   crossing that a file declares is a node, provisioned as a container
   with an image; a slot in a platform's own pool of sources is not a
   node. A flow that exists outside the file reaches a node only
   through an input the file declares open (Part 2 §"Open inputs");
   pools are outside the scope of this specification.
10. **The file is complete for the flow it describes.** Every media
    function on the path, crossings included, is a node in the file or
    in a sub-chain it places. What a platform runs for its own purposes
    (monitoring, its pools of sources, automation, operator screens) is
    the platform's and outside this specification.

Principle 9 comes from runtime experience. A runtime that bridged
transports itself, beside the graph, ran media functions nobody had
declared: an ST 2110 receive is a depacketizer and often a decoder, a
send is an encoder and packetizer, and each has health, a licence and
failure modes of its own. As nodes they are visible, licensed and
health-checked like every other media function. MXL makes this cheap: a
flow has one writer and any number of readers, so a send node is one
more reader of a flow its producer already writes, and adding one never
re-points the producer. Even a switcher that takes its sources from a
facility pool is a node; only the pool, which the runtime owns, stays
out of the file.

---

## Part 1: Node Manifest (reference)

The Node Manifest specification is maintained as a separate document:
`docs/spec/node-manifest.md` (prose) and `docs/spec/node-manifest.schema.json`
(schema). A node manifest can carry `metadata.deprecated` (`since`,
`reason`, `replacement`): the publisher's declaration that new graphs
should not use the node. A registry MUST continue to serve a
deprecated manifest, and a runtime MUST continue to reconcile
already-running instances of it; deprecation is an authoring signal, not a
kill switch (rule 12).

Implementers MUST NOT embed manifest content directly inside an airchain
file. Manifests are resolved via the registry at load time. This is
deliberate — an airchain that inlined manifests would either duplicate
truth (drift) or freeze it (staleness). The ref-and-resolve pattern mirrors
dependency resolution in modern package managers: the file declares intent,
the registry supplies the artifact.

A sub-chain local definition (Part 9 §"Local definitions") is not
manifest content. It is a graph fragment that names nodes by ref, and
every ref in it is resolved like any other.

---

## Part 2: Airchain File Format

An airchain file describes a complete media processing graph: the nodes
it runs, crossings included, and how they are wired.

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
  publisher: acme
  author: example-operations
  description: |
    Three-camera studio with a remote host, loudness normalization,
    auto-captions, a redundant ST 2110 program feed to the house monitor
    wall, an AES67 program audio output, and an NDI program feed on the
    LAN.
  tags: [live, studio, 3-cam, captioning]
  manifestVersion: "0.1"
  created: "2026-03-28T14:32:00Z"
  modified: "2026-08-17T09:15:00Z"

spec:
  parameters:
    - id: caption_language
      type: enum
      values: [en, fr, es]
      default: en

  requirements:
    totalLatencyBudgetMs: 120
    deployment:
      type: hybrid
      zones: [facility-main, aws-us-east-1]

  nodes:
    # Crossings in: each receives an outside signal and writes MXL flows.
    - id: cam1
      ref: acme/st2110-receive@1.0.0
      displayName: Camera 1
      config:
        sender_id: 6b9f1d2e-2b0e-4d5f-9a1c-0d3e8f7a1b22
        audio_sender_id: 0f3a7c81-45de-4a1b-b2c9-7e6d5c4b3a21
      redundancy_mode: st2022-7
      layout: { x: 50, y: 100 }

    - id: cam2
      ref: acme/st2110-receive@1.0.0
      displayName: Camera 2
      config:
        sender_id: 8d2b4f60-91ac-4e7d-8f11-63b0a2c5e004
      layout: { x: 50, y: 300 }

    - id: guest_feed
      ref: acme/srt-receive@1.0.0
      displayName: Remote Guest (SRT)
      config:
        mode: listener
        passphrase: guest_srt_passphrase
      layout: { x: 50, y: 500 }

    # A remote guest is one node: it writes the guest's picture and sound,
    # and its return inputs take what the guest sees and hears.
    - id: host
      ref: acme/guest-link@1.0.0
      displayName: Remote Host
      config:
        session: studio-a-host
      layout: { x: 50, y: 700 }

    # Media functions.
    - id: switcher
      ref: acme/switcher@1.0.0
      displayName: Program Switcher
      config:
        num_inputs: 4
        transition: { type: cut, duration_ms: 0 }
      layout: { x: 500, y: 300 }

    - id: loudness
      ref: acme/loudness-processor@1.0.0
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

    # Crossings out: each reads MXL flows and sends them.
    - id: web_out
      ref: acme/egress-gateway@1.0.0
      displayName: Web Distribution
      config:
        destinationType: srt
        destinationUri: "srt://distrib.example.com:9000"
        srtMode: caller
        encoderProfile: { videoBitrateKbps: 6000, rateControl: cbr }
      layout: { x: 1150, y: 480 }

    - id: monitor_wall
      ref: acme/st2110-send@1.0.0
      displayName: Gallery Monitor Wall
      config:
        receiver_id: c41d7e93-5f2a-4b18-9c60-2d7e8a1f4b55
        device_id: 9a7f2c04-13be-4d6a-b8e5-70c1d2f3a4b6
      redundancy_mode: st2022-7
      layout: { x: 1400, y: 300 }

    - id: pgm_aes67
      ref: acme/aes67-send@1.0.0
      displayName: Program Audio (AES67)
      config:
        channels: 2
        label: "Studio A / PGM"
      layout: { x: 1400, y: 500 }

    - id: pgm_ndi
      ref: acme/ndi-send@1.0.0
      displayName: Program (NDI)
      config:
        ndi_name: "Studio A PGM"
      layout: { x: 1400, y: 650 }

  connections:
    - { from: cam1.video_out,  to: switcher.video_in_0 }
    - { from: cam2.video_out,  to: switcher.video_in_1 }
    - { from: guest_feed.video_out, to: switcher.video_in_2 }
    - { from: host.video_out,  to: switcher.video_in_3 }
    - { from: cam1.audio_out,  to: loudness.audio_in }

    - { from: loudness.audio_out, to: captioner.audio_in }

    # Every destination is a node input.
    - { from: switcher.video_out, to: web_out.video_in }
    - { from: loudness.audio_out, to: web_out.audio_in }
    - { from: switcher.video_out, to: monitor_wall.video_in }
    - { from: loudness.audio_out, to: pgm_aes67.audio_in }
    - { from: switcher.video_out, to: pgm_ndi.video_in }
    - { from: loudness.audio_out, to: pgm_ndi.audio_in }

    # The remote host's return feed: what the host sees and hears.
    - { from: switcher.video_out, to: host.return_video }
    - { from: loudness.audio_out, to: host.return_audio }

  secrets:
    - id: captioner_license
      description: Licence key for acme/whisper-captioner, issued by the vendor.
      usedBy: [captioner]
    - id: guest_srt_passphrase
      description: Passphrase shared with the remote guest for the SRT feed.
      usedBy: [guest_feed]

  editor:
    viewport: { x: 0, y: 0, zoom: 1.0 }
    grid: { snap: true, size: 50 }
    theme: dark
```

### Field reference

**`metadata`** — `name` and `manifestVersion`, which MUST be `"0.1"`,
are required. `version`, `author`, `description`, `tags`, `created` and
`modified` describe the file. Four more fields describe a published
airchain, with the shapes they have on a sub-chain document (Part 9):

* `publisher`: the registry namespace the airchain is published under.
  `author` is free text and names no namespace.
* `ref`: `<publisher>/<name>`. When present it MUST equal
  `metadata.publisher`, `/` and `metadata.name`.
* `homepage`: a URL for the airchain's documentation or source.
* `deprecated`: `since`, `reason` and `replacement`, the publisher's
  declaration that the airchain should not be imported anew. A registry
  reports it when the airchain is resolved. Rule 12 does not reach it,
  because no file refers to an airchain.

The schema requires none of the four, nor `version` or `description`: a
file that is never published needs none of them. A registry requires
`publisher`, `version` and `description` on an airchain published to it
([`registry-api.md`](./registry-api.md) §5.7). See §"Sharing an
airchain". The licences an airchain needs are those of the nodes it
runs (Part 9 §"Licensing and health").

**`spec.parameters`** — Values set when the chain is deployed,
referenced as `${parameters.<id>}`. Each has a `type`: the node manifest's
configuration types, including `secret-ref` (the id of a `spec.secrets[]`
entry) and `node-ref` (the id of an element of this file). The file holds
the reference in its string form wherever a value is expected; a
validator substitutes the parameter's value and then checks it against
the parameter's declared type and against what the position expects
(rule 7). A parameter that feeds a sub-chain instance's `params` is fixed
when the chain loads; changing it is a redeploy (Part 9 §"Parameters").

**`spec.requirements`** — `totalLatencyBudgetMs` and `deployment` hints.

**`spec.nodes[]`** — Node instances in the graph: `id`, `ref`,
`displayName`, `config`, `placement`, `layout`, `fabric`,
`redundancy_mode`, `license.secretRef` and `openInputs`. The nodes
include every crossing between MXL and the outside world (principle 9):
an ingest is a `role: source` node and an egress a `role: sink` node,
configured like any other.

* `id` — unique across `spec.nodes` **and** `spec.subchains` (rule 13).
  Used as the node part of a connection endpoint.
* `openInputs` — inputs that need a source linked to them (§"Open
  inputs").
* `fabric` — `"red"` or `"blue"`. Pins this instance to a single ST2022-7
  dataplane path: for an ST 2110 receive or send node, the path it
  receives or transmits on. Absent: the runtime's default applies.
* `redundancy_mode` — `"none"` (or absent) is a no-op; `"st2022-7"` means
  schedule on both dataplane paths simultaneously. Mutually exclusive with
  `fabric` on the same entry.
* `license` — `{secretRef: <secret_id>}`. Per-instance pin to one of this
  airchain's `spec.secrets[].id` entries, for when one airchain
  instantiates several copies of the same commercial node under different
  entitlement scopes. When absent, the secret is the `spec.secrets[]`
  entry whose `usedBy` lists the instance (rule 10).

**`spec.subchains[]`** — sub-chain instances: `id`, `ref` (a published
sub-chain, or `local:<name>`), `displayName`, `params`, `licenses`,
`openInputs` (boundary inputs that need a source linked to them),
`placement`, `fabric`, `redundancy_mode` and `layout`. `placement`,
`fabric` and `redundancy_mode` have the shapes they have on a node
instance and apply to every node the instance expands to (Part 9
§"Instances"). Only an instance in a chain file carries `licenses`,
`placement`, `fabric` or `redundancy_mode`; an instance nested in a
sub-chain body has none.
Connections feed its boundary inputs and read its boundary outputs. The
runtime expands each instance into nodes and connections whose ids are
`<instanceId>/<innerId>`. See Part 9.

**`spec.definitions.subchains`** — sub-chains defined in this file for
its own use, keyed by name, instantiated as `local:<name>`. A definition
has no registry entry of its own. See Part 9 §"Local definitions".

**`spec.connections[]`** — the edges of the graph, and the *only*
wiring mechanism. Each connection points `from: <id>.<port>` to
`to: <id>.<port>`:

| `from` | `to` | Meaning |
|---|---|---|
| node output | node input | Media function chaining, including into a crossing out: `{ from: switcher.video_out, to: monitor_wall.video_in }`. |
| node or instance output | sub-chain instance input | The graph feeds an instance: `{ from: cam1.video_out, to: cam1_cond.video_in }`. |
| sub-chain instance output | node or instance input | The graph consumes what an instance produces. `cam1_cond.vcam-0` names member 0 of the instance's `vcam` family. |

A connection names an instance only by a boundary port, never an inner
element: `cam1_cond/reframe.video_in` is not an endpoint.

`mediaType` is an optional hint naming the flow type of the edge
(`video`, `audio`, `ancillary`, `data`, `event`, the values of a port's
`media.flowType`); when omitted it is inferred from the source port.

A runtime makes every connection in one way, over NMOS IS-05. Every
node serves the NMOS Node API and Connection API at the port its
manifest declares. The runtime stages one flow id on the Sender of the
`from` port and on the Receiver of the `to` port, and activates both
([`node-manifest.md`](./node-manifest.md) section 6.4). A node reads or
writes a flow only while that Receiver or Sender is active.

**`spec.secrets[]`** — the secrets the file needs, each by name. An
entry has an `id`, and MAY have `usedBy` and `description`:

* `id`: the name of the secret, unique in the file (rule 8). A licence
  pin names a secret by it, and so does the value of a `secret-ref`
  setting, parameter or param.
* `usedBy`: the ids of the node instances and sub-chain instances of
  this file that use the secret, never an expanded id (rule 8). A node
  inside a sub-chain instance takes its licence secret from the
  instance's `licenses[]` (Part 9 §"Licensing and health"), and any
  other secret through a `secret-ref` param the instance sets (Part 9
  §"Parameters"); `usedBy` then lists the instance.
* `description`: what the secret is for, so that whoever imports the
  file knows what to supply.

An entry holds no value and nothing about where a value is kept. On
import, the platform asks for the value of each secret the file names.
Where the platform keeps the value, and how it reaches a node, is the
platform's (Part 8). A node receives it in the form `node-manifest.md`
gives: the value of a `secret-ref` setting as a file the platform
mounts (section 8.2), a licence secret as the manifest's `spec.license`
declares (section 9.2). A crossing node's credentials (an SRT
passphrase, a stream key) are `secret-ref` configuration values like
any other: the value in `config` is the `id` of an entry.

**`spec.editor`** — Opaque to the runtime.

**Unknown keys.** Where `airchain-spec.schema.json` leaves an object
open, a key this specification does not define is editor or runtime
metadata. It MUST NOT change what runs: a runtime MUST NOT start,
configure, connect, place or license anything because of one. An import
derives what runs only from the file's nodes, sub-chains, definitions
and connections, even when the importing runtime wrote the editor key
itself. A tool preserves an unknown key on a round trip (Conformance).

### Open inputs

An open input is an input of a node that needs a source linked to it. A
**source** is a flow that exists outside the file: a node of another
airchain file writes it, or something the platform runs does. The file
marks the input with `openInputs` and says nothing about which source:

```yaml
nodes:
  - id: switcher
    ref: acme/vision-switcher@^3.0.0
    config: { num_inputs: 8 }
    # Inputs 6 and 7 each need a source linked to them.
    openInputs: [video_in_6, video_in_7]
connections:
  - { from: cam1.video_out, to: switcher.video_in_0 }
```

A set of source crossings MAY live in an airchain file of its own.
Whoever imports a chain links their own sources to its open inputs.
Which source is linked is never written into the file, and what the
platform does to a source before it is linked is outside this
specification.

* `openInputs` is a list on a node instance or a sub-chain instance in
  a chain file. Each entry names one input of that
  element: an input port, a member of an input family, or a whole input
  family, as its manifest declares them; for a sub-chain instance, a
  boundary input or a member of a boundary input family.
* An open input is not also connected in the file, and a family listed
  whole has no member connected (rule 14).
* A required input is connected or open (rules 5 and 16).
* Only an input the file declares open is fed from outside the file. A
  runtime MAY link a source to an open input, and MUST NOT link one to
  any other input. It links a source as it makes a connection: it stages
  the source's flow id on the input's Receiver and activates it.
* A runtime MUST check the media of a source against the input before it
  links it, and MUST refuse a source whose media the input does not
  accept (Part 3).
* A node or nested instance inside a sub-chain body MUST
  NOT carry `openInputs`; the sub-chain schema rejects it. A sub-chain
  takes sources through its boundary inputs; the parent lists an
  instance's boundary input as open, and on expansion the inner inputs
  that boundary input feeds become open.

A file never names an MXL Domain path or a flow id, for a connection or
an open input: the runtime resolves both. It gives a node its Domain
path in the node's environment, and each flow id over IS-05 (AMWA
BCP-007-03).

### Sharing an airchain

An airchain is published to a registry under
`<publisher>/<name>@<version>`, from its `metadata.publisher`,
`metadata.name` and `metadata.version`, as a node manifest and a
sub-chain are. It is found there by browsing and by search, and pulled
as the file its publisher wrote. A registry requires
`metadata.publisher`, `metadata.version` and `metadata.description` on a
published airchain ([`registry-api.md`](./registry-api.md) §5.7).

Nothing in a file refers to an airchain by ref. A person or a platform
that wants to import one resolves `<publisher>/<name>@<version>` against
a registry, pulls the file and imports it like any other (Conformance).

A file meant to run at another site is written for it:

* **Open inputs.** Whoever imports the airchain links their own sources
  to its open inputs (§"Open inputs"). The file names no source.
* **Secrets.** A secret in the file is a name: the `id` of a
  `spec.secrets[]` entry, which the nodes and instances of the file
  refer to. The file holds neither the value nor where it is kept
  (principle 6). Each entry carries a `description` of what the secret
  is for. On import, the platform asks for each secret the file names,
  and whoever imports the file supplies the value.
* **Parameters.** A value that differs per site is a chain parameter
  (`spec.parameters`), set when the chain is deployed, and not a literal
  in a node's `config`.
* **Exact versions.** Every node ref and every sub-chain ref pins an
  exact version, the refs inside a local definition included, so that
  the file runs the same nodes wherever it is imported (Part 4 §"Version
  specifiers"). A registry warns about a ref that does not
  ([`registry-api.md`](./registry-api.md) §10.2,
  `airchain_unpinned_ref`).
* **No airchain inside an airchain.** An airchain does not include
  another airchain. A group of nodes meant for reuse is a sub-chain
  (Part 9), which an airchain places by ref.

The open reference set holds two airchains written this way:
`example/quickstart` and `example/file-playout` (`catalog/example/` in
the spec repository).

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
2. **Format against constraints** — advisory. A validator SHOULD warn
   when an output's declared format (its `flowDefinition`) falls outside
   the `constraints` of the input it feeds, and MUST NOT refuse the file
   for it. Constraints declare capability, not configuration, and a
   runtime can propagate the upstream flow definition into a reader
   (`node-manifest.md` section 3.4), so the format that runs is decided
   at run time.
3. **Matched parameters** — for rule 2, an input that declares
   `channelsMatch` accepts the channel count resolved for the port it
   names.
4. **SDK extensions** — two ports connect only if their
   `media.requiresSdkExtension` declarations are compatible (both absent,
   or both present and identical; `node-manifest.md` section 5.2).
5. **Transcoding nodes** — type transformations are explicit. No implicit
   transcoding.

Rules 1 and 4 decide whether two ports connect: a validator MUST refuse
an edge that fails either. Rules 2 and 3 produce warnings only.

Every edge in a file joins two declared ports, so a validator checks
every edge. A crossing node declares the media of the flows it writes
or reads like any other node; what it does when the outside signal does
not match is its own behaviour, reported through its health.

**Open inputs and type checking.** A source linked to an open input
(Part 2 §"Open inputs") is not in the file, so a validator cannot check
it. A runtime MUST check the source's media against the input under these
rules before it links the source, and MUST refuse a source that fails rule
1 or rule 4, naming the input. A source whose format falls outside the
input's constraints is a warning under rule 2; a runtime MAY refuse it.

---

## Part 4: Reference Syntax

Nodes in airchain files are referenced using a URI-like syntax:

```
<publisher>/<name>@<version-specifier>
```

The version specifier is required: a ref without one is malformed, and
the schemas reject it. The one exception is a `localhost://<name>` ref
(§"Publisher namespaces"), which names a node under local development
and resolves through no registry.

A `ref` is an **open string**. No registry-wide enumeration of legal refs
exists; any publisher can register a name under their namespace and any
airchain file can reference it. A runtime encountering an unknown ref MUST
NOT fail on the basis of the ref string alone; it MUST resolve the ref
against the configured registry and validate against the returned manifest.

### Resolution

Every `spec.nodes[].ref` is resolved through
the configured registry (or a local cache of it) to a manifest, and the
file is validated against that manifest. Every `spec.subchains[].ref`
that is not `local:` is resolved the same way to a sub-chain document,
and every ref inside the sub-chain is resolved in turn (Part 9
§"Resolution").

A published airchain has a ref of the same form,
`<publisher>/<name>@<version>`, and a registry resolves it through the
same endpoint. No field of a file takes it: whoever imports the airchain
resolves it (Part 2 §"Sharing an airchain").

This specification reserves no publisher namespace and
enumerates no refs. Which refs a publisher offers, how they are licensed,
and when they are deprecated is the publisher's decision,
declared in the manifests it publishes. A runtime MAY ship a cache of manifests for the refs it expects to
run, but a cached manifest MUST be the one the registry serves for that
ref and version.

### Deprecated refs

A **deprecated** ref is one whose resolved manifest carries
`metadata.deprecated`. It still resolves (its manifest is still served,
and instances already deployed against it keep running), but a conforming
runtime MUST refuse to materialize it in a new or edited graph (rule 12).
The replacement is the manifest's `metadata.deprecated.replacement`:
another ref, or a ref plus configuration (for example a protocol-specific
ingest replaced by a general one, "`acme/srt-receive` with
`mode: listener`").

A publisher deprecates one of its own refs by publishing a manifest
version that carries `metadata.deprecated`, and by continuing to serve it.
The registry carries the deprecation, so a validator needs no list from
this document.

### Publisher namespaces

Every publisher uses its own namespace:

* `example/test-pattern@0.1.0` — a node in the open reference set
  (`catalog/example/` in the spec repository).
* `example/quickstart@0.1.0` — an airchain in the open reference set.
* `community/r128-normalizer@1.2.0` — open-source community node.
* `acme/watermark-pro@2.4.1` — commercial vendor node.
* `example-broadcaster/custom-graphics@latest` — broadcaster-internal R&D node.
* `localhost://my-dev-node` — local development reference.

When a runtime encounters a ref, it MUST:

1. Resolve the ref against the configured registry (or local cache).
2. Load the manifest and validate it against the manifest schema matching
   its declared `metadata.manifestVersion`. A sub-chain ref loads a
   document with `kind: Subchain` and validates it against
   `subchain.schema.json`.
3. Apply **generic manifest-driven lifecycle**: provisioning per
   `spec.provisioning`, health per `spec.health`, UI per `spec.ui`,
   licensing per `spec.license`. No per-ref hardcoded behavior is permitted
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

A ref with a range specifier can resolve to different versions over time
and between sites, and so can every ref inside a sub-chain (Part 9
§"Resolution"). A file meant to reproduce exactly pins exact versions. A
shared airchain is such a file (Part 2 §"Sharing an airchain").

### Registry resolution

Which registries a runtime uses, public or private, is the runtime's
configuration. This specification names no default registry, and a file
never names a registry. Registry visibility is orthogonal to a node's
run-time licence posture.

---

## Part 5: Validation Rules

An airchain file is **valid** if and only if rules 1–21 hold. Rules that
name nodes and connections apply to the graph as expanded (Part 9
§"Expansion"): to every node inside a sub-chain instance, and to every
edge the expansion produces.

1. Every `spec.nodes[].ref` resolves to a
   manifest in the configured registry (or local cache). The ref string
   itself is not validated against any fixed enumeration — see Part 4.
2. Every `spec.connections[].from` points to an existing output: an
   output port (or a member of an output family) that a **node
   instance**'s manifest declares, or a boundary output (or a member of
   a boundary output family) of a **sub-chain instance**.
3. Every `spec.connections[].to` points to an existing input: an input
   port (or a member of an input family) that a **node instance**'s
   manifest declares, or a boundary input (or a
   member of a boundary input family) of a **sub-chain instance**.
4. Every connection's media types are compatible per Part 3: the same
   `media.type` and compatible SDK extensions (Part 3 rules 1 and 4). A
   format outside the input's constraints is a warning, not a failure of
   this rule (Part 3 rule 2). A runtime checks a source linked to an open
   input the same way when it links it (Part 3 §"Open inputs and type
   checking").
5. Every required input (`required: true` in the node manifest) has exactly
   one connection or is open (`openInputs`, Part 2 §"Open inputs").
6. Every `config` value satisfies the type and constraints declared in the
   node manifest.
7. Every `${parameters.X}` reference names a declared parameter. The file
   holds the reference as a string; after substitution, the value MUST
   satisfy the parameter's declared type, and then what the position
   expects (rules 6, 8 and 16).
8. Every `spec.secrets[].id` is unique in the file. Every `usedBy` entry
   is the `id` of an entry of `spec.nodes[]` or `spec.subchains[]`,
   never an expanded id. Every reference to a secret names an entry of
   `spec.secrets[]`: the value of a `secret-ref` setting under this
   rule, a `license.secretRef` under rule 10, the value of a
   `secret-ref` param of a sub-chain instance under rule 16, and a
   `licenses[].secretRef` under rule 20.
9. The graph contains no cycles. A path does not run through a
   `role: source` node from one of its inputs to one of its outputs:
   such a node is a crossing into the graph, and an input it declares
   carries a return feed out of it (a remote guest sees the programme,
   and the guest's picture comes back only through the guest). There is
   no declared feedback loop (Part 7).
10. **Licence secrets.** A node instance whose manifest's
    `spec.license.entitlement.model` is `byol` names the secret that
    holds its licence: by its `license.secretRef`, or by a
    `spec.secrets[]` entry whose `usedBy` lists it. A `license.secretRef`
    names an entry of `spec.secrets[]`. A `byol` node inside a sub-chain
    instance takes its secret from that instance's `licenses[]` entry
    for its product (rule 20). An image whose download needs a
    credential and a `dsl` lease need nothing in the file: where a
    platform keeps a registry credential is in
    [`registry-api.md`](./registry-api.md) §12.2, and leases are in
    [`licensing-profile.md`](./licensing-profile.md).
11. **ST2022-7 capability.** For every node instance or sub-chain
    instance with `fabric: red | blue` or `redundancy_mode: st2022-7`,
    the runtime MUST advertise `runtime.dataplane.st2022-7 = true`
    through its capability API. A runtime that does not MUST reject at
    deploy time and SHOULD reject at validate time when the capability
    is known to the validator. A node instance or sub-chain instance
    MUST NOT set both `fabric` and `redundancy_mode: st2022-7`;
    `redundancy_mode: none` does not conflict with `fabric`. What a
    sub-chain instance sets applies to every node it expands to (Part 9
    §"Instances").

12. **Deprecated refs.** A node or sub-chain ref in a new or
    edited file, including every ref inside an expanded sub-chain, MUST
    NOT resolve to a document that carries `metadata.deprecated` (Part 4
    §"Deprecated refs"). A runtime MUST reject such a file and the error
    MUST name both the offending node id and the manifest's
    `metadata.deprecated.replacement`. A runtime MUST continue to
    reconcile deployments materialized before the deprecation, so that
    deprecating a ref never takes a live chain off air.

13. **Identifier uniqueness.** `id` values are unique across the union of
    `spec.nodes[]` and `spec.subchains[]`. A connection endpoint names
    exactly one of them. Inside a sub-chain body, ids are unique across
    its nodes and nested instances. An authored id never contains `/`,
    so an expanded id (`cam1_cond/reframe`) cannot collide with one.

14. **Input feeds.** No input, and no member of an input family, is the
    `to` of more than one connection. Every `openInputs` entry names an
    input of its element: an input port, a member of an input family or
    a whole input family that the manifest declares, or for a sub-chain
    instance a boundary input or a member of a boundary input family. An
    entry appears once. An open input is not also the `to` of a
    connection, and a family listed whole has no member that is.
    `openInputs` appears only on a chain file's nodes and instances,
    never in a sub-chain body.

15. **Sub-chain resolution.** Every `spec.subchains[].ref`, at every
    depth, resolves to a document with `kind: Subchain` (Part 4), or is
    `local:<name>` naming an entry of this file's
    `spec.definitions.subchains`. A published sub-chain never contains a
    `local:` ref. Sub-chain refs form no cycle, and instances nest at most
    four deep (Part 9 §"Expansion").

16. **Sub-chain instances.** Every key of an instance's `params` is a
    declared param of the sub-chain, and every value satisfies that
    param's `type`, `values` and `range`; the value of a `secret-ref`
    param names an entry of `spec.secrets[]`. Every param without a
    `default` is set. A connection that names an instance names a
    declared boundary port, or a member of a declared family within its
    size: a boundary input on the `to` side, a boundary output on the
    `from` side. Every `required` boundary input has exactly one
    connection or is open.

17. **Parameter references.** Every `{ $param: <id> }` names a param of
    the enclosing sub-chain, and the param's type matches what the
    position expects: the inner manifest's `spec.config[]` type, the
    nested sub-chain's param type, or an `integer` for an edge's
    `members`. A param that sizes a boundary family is an `integer`.
    `$param` appears only inside a sub-chain body; `${parameters.<id>}`
    never does.

18. **Sub-chain bodies.** Inside a body, `$inputs.<id>` names a declared
    boundary input and appears only on the `from` side; `$outputs.<id>`
    names a declared boundary output and appears only on the `to` side.
    Neither ever names a member of a boundary family: a body connects
    a boundary family whole, and only the parent addresses a single
    member (`cam1_cond.vcam-0`). An edge with a boundary family at one
    end has a port family of an inner node or nested instance at the
    other, and joins them member by member; the boundary family's size
    param sizes both, and a size the inner family's cardinality cannot
    hold is an error. An edge that names an output port family of one
    inner node or nested instance and an input port family of another,
    both by their declared ids, joins them member by member too; its
    `members` sizes both, and a size either family's cardinality cannot
    hold is an error. Such an edge carries `members`, and no other edge
    does. An edge names a port family by its declared id at both ends or
    at neither, and every edge that joins a family whole gives it the
    same size. Every boundary output, and every member of a boundary
    output family, is fed by exactly one edge. A validator SHOULD warn
    on a boundary input that feeds nothing.

19. **Errors inside instances.** An error that any rule finds in the
    expanded graph (Part 9 §"Expansion") names the expanded id of the
    element at fault and the chain-file instance that produced it.

20. **Instance licences.** Every `licenses[].ref` on a sub-chain instance
    names the product (`<publisher>/<name>`, no version) of at least one
    node in that instance's expanded graph whose manifest's
    `spec.license.entitlement.model` is `byol`, and names a product at
    most once per instance. Every `licenses[].secretRef` names an entry
    of `spec.secrets[]`. `licenses` appears only on instances in a chain
    file; an instance inside a sub-chain body has no secrets to pin.

21. **Boundary media.** Every boundary port of a sub-chain declares the
    media of the inner port it connects to, under Part 3: a boundary
    input matches every inner input it feeds, and a boundary output
    matches the inner output that feeds it. A registry checks this when
    the sub-chain is published, and a validator when it expands an
    instance, for a local definition as for a published sub-chain.

A conforming runtime MUST reject any file that fails any of rules 1–21,
and report the specific failing rule. A warning that a rule names (rules
4 and 18) does not fail the file. One fault can fail several rules (a
required boundary input left unfed fails rules 16 and 5); reporting any
one of the rules it fails conforms.

Rules 13–21 and the cross-field parts of the sub-chain schema are
checked by a validator that resolves refs, not by
`airchain-spec.schema.json` alone. The schemas enforce shape: closed
instance entries, the `$inputs` / `$outputs` sides, no boundary family
member inside a body, no `openInputs`, `placement`, `fabric` or
`redundancy_mode` inside one, not both `fabric` and
`redundancy_mode: st2022-7` on one entry, well-formed `$param`
objects, no `$param` outside a sub-chain body, no `${parameters.<id>}`
inside one, a version on every registry ref, no `local:` ref in a
published sub-chain, and no expanded id in a secret's `usedBy`.

---

## Part 6: File Extensions and MIME Types

File naming is a convention. A tool identifies a document by its `kind`
(`Node`, `Airchain` or `Subchain`), not by its name.

* **Node manifest:** `*.manifest.airchain.yaml` or
  `*.node.airchain.yaml`.
* **Sub-chain:** `*.subchain.airchain.yaml`.
* **Airchain graph:** `*.airchain` (YAML content) or `*.airchain.yaml`.
* **Proposed MIME types:** `application/vnd.airchain+yaml` (and
  `application/vnd.airchain+json` for JSON serialization);
  `application/vnd.airchain.subchain+yaml` (and
  `application/vnd.airchain.subchain+json`) for a sub-chain document.
  These are proposals and are not registered. A registry serves
  documents as `application/yaml` or `application/json`
  (`registry-api.md` §4.4).

---

## Part 7: Limits of this draft

1. **Connections are fixed.** A file cannot make a connection depend on
   a condition.
2. **The set of nodes is fixed while a chain runs.** A file has no way
   to say that a node joins or leaves.
3. **A graph has no cycles**, apart from a return feed through a source
   (rule 9). There is no syntax for a declared feedback loop.
4. **Repetition is written out:** one sub-chain instance per source
   (Part 9 §"No repetition").
5. **A file is not signed.**
6. **A file has no lock of resolved versions.** A file meant to
   reproduce pins exact versions (Part 4).
7. **An airchain does not include another airchain.** Reuse is by
   sub-chain (Part 9).
8. **A file does not say when a connection goes live.** A runtime
   activates the connections of a chain when it deploys the chain. A
   file cannot hold one back or schedule one.

---

## Part 8: The file and the platform

### Position

The `.airchain` format is the **canonical, user-facing input** to a
conforming runtime, and the form in which a graph is shared: an airchain
is published to a registry and pulled from it, as a node manifest and a
sub-chain are (Part 2 §"Sharing an airchain"). A runtime
MAY internally represent an airchain as any implementation artifact —
Kubernetes Custom Resources, config files, process supervisor specs,
in-memory graphs. Those artifacts are implementation details; they are
not the spec.

Under this position:

* An operator or editor produces a `.airchain` file, or pulls a
  published one from a registry.
* The runtime parses it and **materializes** its own implementation
  objects from it.
* Observed state is not written back into the file.

This means:

* Spec fields and a runtime's own fields are intentionally allowed to
  diverge in shape where the runtime reflects implementation concerns (K8s placement, NMOS SDP
  parsing, MXL flow IDs, multicast allocation). MXL Domain paths and flow
  ids in particular never appear in the file; the runtime resolves both,
  and gives each node its flow ids over IS-05 (AMWA BCP-007-03).
* A runtime MAY add fields that have no spec counterpart; these MUST
  NOT leak into the `.airchain` file.
* A runtime MAY omit fields for spec features it has not implemented;
  validation (Part 5) MUST still reject a file whose required features are
  unsupported.

### What the file carries and what the platform keeps

This table is non-normative.

| | The file carries | The platform keeps |
|---|---|---|
| Finding and sharing | the identity each document is published under: `<publisher>/<name>` and a version, with a description and tags. All three documents (node manifest, sub-chain, airchain) are found in a registry and pulled from it | which registries are used; registry credentials; which airchains are imported |
| Media functions | which ones, by registry ref and version, and each one's manifest | where images are pulled from; registry credentials |
| Capabilities and requirements | ports and media types, resources, accelerators, required platform features, containers, the ports a function listens on, the storage it needs, outside services called | scheduling, hosts, sharing of accelerators; the outside address and port of each listener; where storage lives |
| The flow | nodes, connections, sub-chains, and the inputs that need a source linked | the MXL Domain, flow ids, addresses; staging and activating each connection over IS-05; which source is linked to each open input |
| Settings | every setting a function offers and the value this chain uses; chain parameters for values that differ per site | values changed while running, until saved back to the file |
| Operator surface | the controls each function offers: live settings, actions, IS-12 objects, a REST API, a GUI, a preview | the screens and panels; who may operate; logging; automation that operates a function |
| Crossings | a node like any other, with its settings | pools of sources; anything done to a source before it is linked |
| Secrets and licences | the names of the secrets a node needs; its licence posture and model | secret values and stores; registry credentials; enforcing leases |
| Health | what each function reports | collecting it; monitoring, previews, alarms |
| Lifecycle | nothing | deploy, start, stop; events, tenants, schedules |

### Runtime-supplied context

Some values a runtime requires are deliberately **not** in the file: for
example, the event, tenant or scheduling scope a chain is deployed into.
A runtime takes these as parameters at import rather than as file
content: the same portable graph is imported into a rehearsal on Monday
and a show on Saturday, and burning either into the file would make it
non-portable. Runtime-supplied context scopes where a chain runs; it
never changes the flow the file describes (principle 10).

### Implementations (non-normative)

Runtimes are listed here as they publish a conformance statement. A
runtime that maps an airchain file to Kubernetes Custom Resources, for
example, documents that mapping in its own repository.

---

## Part 9: Sub-chains

A sub-chain is a reusable graph fragment: boundary inputs and outputs,
parameters, and the nodes, nested sub-chain instances and connections
inside. A publisher ships it as a document with
`kind: Subchain` (schema: `subchain.schema.json`); a facility can also
define one inside a chain file, with no registry entry of its own. A
chain file uses a sub-chain through instances in `spec.subchains[]`.

A sub-chain runs nothing of its own. The runtime expands every instance
into ordinary nodes and connections, and only the expanded
graph runs. Expansion keeps every inner element visible under a
deterministic id, so a sub-chain shortens the file without hiding
anything (principle 10).

### The sub-chain document

```yaml
# source-conditioning.subchain.airchain.yaml (abridged; the full document
# is examples/source-conditioning.subchain.airchain.yaml)
apiVersion: airchain.io/v1
kind: Subchain
metadata:
  name: source-conditioning
  version: 0.1.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/source-conditioning
spec:
  params:
    - { id: virtual_cameras, type: integer, default: 2, range: [1, 8] }
    - { id: framing, type: enum, values: [faces, action, wide], default: faces }
  inputs:
    - { id: video_in, required: true, media: { type: video/v210 } }
  outputs:
    - id: vcam
      media: { type: video/v210 }
      cardinality: { param: virtual_cameras, indexPattern: "vcam-{index}" }
    - id: features
      media:
        type: application/x-acme-scene-features
        flowType: data
        requiresSdkExtension: acme-mxl-features/1
  nodes:
    - id: conform
      ref: acme/frame-conform@~1.2.0
    - id: reframe
      ref: acme/reframer@~2.0.0
      config:
        cameras: { $param: virtual_cameras }
        strategy: { $param: framing }
    - id: perception
      ref: acme/perception-tap@~0.4.0
  connections:
    - { from: $inputs.video_in, to: conform.video_in }
    - { from: conform.video_out, to: reframe.video_in }
    - { from: conform.video_out, to: perception.video_in }
    - { from: reframe.vcam_out, to: $outputs.vcam }
    - { from: perception.features_out, to: $outputs.features }
```

| Field | Meaning |
|---|---|
| `apiVersion`, `kind` | `airchain.io/v1` and `Subchain`. |
| `metadata` | `name`, `version`, `manifestVersion` (`"0.1"`), `publisher` (required); `ref`, `description`, `tags`, `homepage`, `deprecated`. The same identity rules as a node manifest (node-manifest section 1). A publisher's names are one namespace: a name is a node, a sub-chain or an airchain, and only one of them. There is no `image`: a sub-chain is not a container. |
| `spec.params[]` | Parameters an instance sets. Each has the shape of a node manifest `spec.config[]` entry. A param without a `default` MUST be set on every instance. `requiresRestart` and `placeholder` mean nothing on a param; a validator SHOULD warn. |
| `spec.inputs[]`, `spec.outputs[]` | Boundary ports: `id`, `displayName`, `description`, `required` (inputs only; the schema rejects it on an output), `media` (the node manifest's media shape, so a vendor type declares `flowType` and `requiresSdkExtension`) and `cardinality`. A boundary port's media matches the inner port it connects to (rule 21). |
| `spec.nodes[]` | Inner node instances: `id`, `ref`, `displayName`, `config`, `layout`. No `placement`, `fabric`, `redundancy_mode` or `license` pin: those are decisions of the deployment, not of a reusable fragment. A chain file sets them on the instance (§"Instances", §"Licensing and health"). |
| `spec.subchains[]` | Nested sub-chain instances, shaped as in a chain file but with no `licenses`, `placement`, `fabric` or `redundancy_mode`: a nested instance takes them from the chain-file instance it expands under (§"Instances", §"Licensing and health"). |
| `spec.connections[]` | Inner edges, and the only wiring inside the body: `from`, `to`, an optional `mediaType`, and `members` on an edge that joins two inner port families. The boundary is `$inputs.<id>` and `$outputs.<id>`. See §"Boundary". |
| `spec.ui` | The node manifest's `spec.ui` shape. `ui.config.layout` lays out the params form. |

Every object is closed to unknown keys except vendor keys
`x-<vendor>-<key>` (node-manifest section 10).

### Boundary

Inside a body, `$inputs.<id>` is the flow an instance receives on boundary
input `<id>`, and appears only on the `from` side of an edge.
`$outputs.<id>` is boundary output `<id>`, and appears only on the `to`
side. The schema enforces both sides. A boundary input MAY feed several
inner inputs. Each boundary output is fed by exactly one edge.

A boundary port with `cardinality` is a port family.
`cardinality.param` names an `integer` param; the family has exactly as
many members as that param's value. `cardinality.indexPattern` gives the
member ids: a prefix, then `-` or `_`, then `{index}`, counting from 0
as for any port family (node-manifest section 8.4): `vcam-0`, `vcam-1`,
and so on. A boundary port id never ends in `-` or `_` and digits, so a
member id cannot be mistaken for a port id.

Inside a body, a boundary family is connected whole. An edge whose ends
name a boundary family and a port family of an inner node or nested
instance, both by their declared ids, joins them member by member:
`{ from: reframe.vcam_out, to: $outputs.vcam }` connects member *i* of
the inner node's `vcam_out` family to `vcam-<i>`, for every *i* the
boundary family has. The boundary family's size param sizes both
families; a size the inner family's cardinality cannot hold is a
validation error (rule 18). A body never names a single member of a
boundary family (`$outputs.vcam-0`); the schema rejects it. Only the
parent addresses one member, as `cam1_cond.vcam-0`.

An edge whose ends name an output port family of one inner node or
nested instance and an input port family of another, both by their
declared ids, joins them member by member in the same way. The two
families have the same number of members, and the edge states it in
`members`: an integer, or a `$param` reference to an `integer` param.

```yaml
connections:
  - { from: encode.rendition, to: package.rendition_in, members: { $param: renditions } }
```

This connects member *i* of `encode`'s `rendition` family to member *i*
of `package`'s `rendition_in` family, for every *i* below the value of
`renditions`. The edge's `members` sizes both families; a size either
family's cardinality cannot hold is a validation error (rule 18). A
family of a nested instance holds exactly the size its own param gives
it, and a family that several edges join whole has the same size on
each. An edge names a port family by its declared id at both ends or at
neither: to connect one member of an inner family, a body names the
member (`encode.rendition-0`).

### Parameters

A param reaches inner content only as a whole value. A `$param`
reference is an object with exactly one key:

```yaml
config:
  cameras: { $param: virtual_cameras }
```

The object is replaced by the instance's value for the param, or by its
default. There is no templating and there are no expressions: a string
that contains `$param` is just a string, and `${parameters.<id>}` MUST NOT
appear in a sub-chain body (a sub-chain sees only its own params). A
`$param` MAY appear wherever a value appears in an inner node's `config`
and a nested instance's `params`, and as the `members` of an edge. The
param's declared type MUST match what the position expects (rule 17).

A chain-file parameter reaches a sub-chain through an instance's
`params`: `params: { framing: ${parameters.framing} }`. It is checked
after substitution against its declared type, then against the param's
(rules 7 and 16).

Params, and the chain-file parameters that feed them, are typed whole
values substituted when the chain loads, before expansion. They are
fixed for the life of the deployment: changing one is a redeploy. A
value that should change on air is a live configuration parameter of an
inner node, not a param.

A param of type `secret-ref` carries a secret into the body. The
instance sets it to the id of one of the chain file's `spec.secrets[]`
entries, whose `usedBy` lists the instance id, and inner nodes take it
through `{ $param: <id> }` like any other value:

```yaml
# In the sub-chain:
params:
  - { id: model_key, type: secret-ref }
nodes:
  - id: perception
    ref: acme/perception-tap@~0.4.0
    config:
      api_key: { $param: model_key }

# In the chain file:
subchains:
  - id: cam1_cond
    ref: acme/source-conditioning@^0.1.0
    params: { model_key: perception_model_key }
secrets:
  - id: perception_model_key
    description: API key for the perception model service.
    usedBy: [cam1_cond]
```

A sub-chain body names no secret itself: every secret a chain needs is
named in the chain file's `spec.secrets[]`, and reaches a body only
through a param.

### Local definitions

A chain file MAY define sub-chains for its own use under
`spec.definitions.subchains.<name>`. A definition is a sub-chain body
(`params`, `inputs`, `outputs`, `nodes`, `subchains`, `connections`,
`ui`) plus an optional `description`. It has no identity or version
and no registry entry of its own, and it is not resolved through a
registry: it travels with the file that defines it.
An instance names it as `ref: local:<name>`.

```yaml
spec:
  definitions:
    subchains:
      wide-conform:
        description: House-format conform for a locked-off camera.
        inputs:
          - { id: video_in, required: true, media: { type: video/v210 } }
        outputs:
          - { id: conformed, media: { type: video/v210 } }
        nodes:
          - id: conform
            ref: acme/frame-conform@^1.2.0
        connections:
          - { from: $inputs.video_in, to: conform.video_in }
          - { from: conform.video_out, to: $outputs.conformed }
  subchains:
    - id: cam3_wide
      ref: local:wide-conform
  connections:
    - { from: cam3.video_out, to: cam3_wide.video_in }
```

A local definition MAY instantiate published sub-chains and other local
definitions of the same file. A published sub-chain MUST NOT contain a
`local:` ref; the schema enforces this. Use a local definition for a
facility profile that encodes local conventions. When a profile is
useful beyond one file, publish it.

### Instances

`spec.subchains[]` entries are closed objects:

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | Shares one namespace with every other element (rule 13). |
| `ref` | yes | `<publisher>/<name>@<version-specifier>` (Part 4), or `local:<name>`. |
| `displayName` | no | Editor label. |
| `params` | no | Values keyed by param id. MAY use `${parameters.<id>}`. |
| `licenses` | no | `[{ ref, secretRef }]`: the licence secret for every node of product `ref` (`<publisher>/<name>`) in this instance's expansion, at any depth. See §"Licensing and health". |
| `openInputs` | no | Boundary inputs (or members) that need a source linked to them (Part 2 §"Open inputs"). Chain-file instances only. |
| `placement` | no | Where the runtime should run the instance's nodes: `zone`, `resources`, `affinity`, as on a node instance. Chain-file instances only. |
| `fabric` | no | `"red"` or `"blue"`, as on a node instance. Chain-file instances only. |
| `redundancy_mode` | no | `"none"` or `"st2022-7"`, as on a node instance. Mutually exclusive with `fabric` when `"st2022-7"` (rule 11). Chain-file instances only. |
| `layout` | no | Visual position. |

Connections wire an instance like any node, through its boundary ports:
`<instanceId>.<inputId>` on the `to` side, `<instanceId>.<outputId>` on
the `from` side, and `<instanceId>.<memberId>` for a family member.

```yaml
subchains:
  - id: cam1_cond
    ref: acme/source-conditioning@^0.1.0
    params: { virtual_cameras: 3, framing: faces }
    placement: { zone: machine-room, resources: { gpu: required } }
    fabric: red
connections:
  - { from: cam1.video_out, to: cam1_cond.video_in }
  - { from: cam1_cond.vcam-0, to: switcher.video_in_0 }
```

`placement`, `fabric` and `redundancy_mode` have the shapes they have on
a node instance (Part 2) and the same meaning. A value set on an
instance applies to every node the instance expands to, at any depth:
here `cam1_cond/conform`, `cam1_cond/reframe` and `cam1_cond/perception`
all run in `machine-room`, on a host with a GPU, on the red path. A
node inside a sub-chain body, and an instance nested inside a body,
carry none of the three; the sub-chain schema rejects them. The inside
of a sub-chain stays private: a chain file sets these fields on the
instance as a whole and never on an inner node.

### Expansion

Expansion is deterministic. For each instance, depth first:

1. Resolve `ref` to a sub-chain document (Part 4) or a local definition.
2. Bind every param to the instance's value, or else its default. Check
   each value against the param's `type`, `values` and `range`.
3. Replace every `$param` object with its bound value.
4. Size every boundary family from its param and every other
   family-to-family edge from its `members`, and expand every
   family-to-family edge member by member.
5. Expand nested instances by these same steps.
6. Prefix every inner node and nested instance id with
   `<instanceId>/`, and rewrite inner endpoints to match.
7. Give every node the instance expands to, at any depth, the
   `placement`, `fabric` and `redundancy_mode` the instance sets
   (§"Instances").
8. Splice the boundary. For a parent edge `E → <instanceId>.<x>` and an
   inner edge `$inputs.<x> → P`, add `E → <instanceId>/P`. When the
   parent lists boundary input `<x>` in the instance's `openInputs`,
   every inner input `<instanceId>/P` that `$inputs.<x>` feeds is open
   instead. For an inner edge
   `Q → $outputs.<y>` and a parent edge `<instanceId>.<y> → R`, add
   `<instanceId>/Q → R`. An inner edge `$inputs.<x> → $outputs.<y>` joins
   `E` to `R` directly.
9. Remove the instance.

The expanded graph contains only nodes, connections and
open inputs. It MUST pass every rule in Part 5, and an error in it names
the expanded id and the instance (rule 19).

Expanded ids are `<instanceId>/<innerId>`, nesting further for nested
instances: `studio/cam1_cond/reframe`. An authored id never contains `/`,
so an expanded id never collides with an authored one. An instance in a
chain file is at depth 1; instances MUST NOT nest deeper than 4. Sub-chain
refs MUST NOT form a cycle (an instance of A inside B inside A), whatever
their version specifiers.

Inner ids are private to a sub-chain. A parent MUST NOT name an expanded
id in a connection: it reaches inside an instance only through boundary
ports. There is no exception: licences are pinned by
product on the instance (§"Licensing and health"), and `placement`,
`fabric` and `redundancy_mode` are set on the instance as a whole
(§"Instances"), never by inner id. A
sub-chain MAY rename or replace its inner nodes in a new version without
breaking a parent, as long as its boundary ports keep their ids.

### Resolution

A published sub-chain resolves like a node: the version specifiers of
Part 4, the registries the runtime is configured with (Part 4
§"Registry resolution"), and the registry's resolve endpoint, which
reports `kind: Subchain`
([`registry-api.md`](./registry-api.md) §5.7). The canonical form and
`manifest_digest` apply to a sub-chain document exactly as to a node
manifest ([`registry-api.md`](./registry-api.md) §16).

The refs inside a sub-chain are resolved when a chain file is loaded,
through the registries the consuming runtime is configured with, not when
the sub-chain is published. A publisher that wants a sub-chain to expand
the same way everywhere pins its inner refs to an exact version or a
patch range.

`metadata.deprecated` on a sub-chain works as on a node manifest; rule 12
applies to sub-chain refs and to every ref in the expanded graph.

### Licensing and health

A licence belongs to a media function. What it takes to run a sub-chain
or an airchain is the licences of the nodes it runs, each carried by
that node's manifest (`node-manifest.md` section 9). The registry lists,
for each published sub-chain version and each published airchain
version, the products in its expansion that need a run-time
entitlement or an agreement with their publisher, as
`required_entitlements` ([`registry-api.md`](./registry-api.md) §5.7),
so an operator knows which vendors to license before deploying.

A sub-chain has no run-time entitlement and no health of its own. Each
expanded node carries its own manifest's posture,
entitlement, requirements and health, and rule 10 applies to each one.

A sub-chain can combine nodes from several vendors. The author of the
sub-chain holds no run-time licence for them: the party that runs the
chain holds an entitlement from each node's vendor, and each node runs
under its own vendor's terms whatever sub-chain it sits in. An author
who wants to be paid for a composition ships a node of
their own under a licence; the composition stays readable.

What the chain file names for a node inside an instance:

- **Licence secret (`byol`).** The instance's `licenses[]`
  pins a secret per product: `{ ref: acme/perception-tap, secretRef:
  perception_license }` applies to every node of that
  product in the expansion, nested instances included. Only a chain
  file's instances carry `licenses`: a sub-chain body holds no secrets,
  so a nested instance inherits its parent's pins. The product ref is
  already visible on expansion, so the pin reveals nothing the operator
  cannot see, and it survives the author renaming inner nodes.
- **Registry credential or `dsl` lease.** Nothing (rule 10).

Every node of one product in one instance shares one entitlement. A
file that needs two copies of a product under different entitlements
uses two instances.

### No repetition

This draft has no loop, no for-each and no conditional instantiation.
Applying a profile to N sources is N instances in the file. A tool MAY
generate them, and writes them out as explicit instances.
This follows from principle 10: the file is complete for the flow it
describes, and an instance per source keeps every source's conditioning
and parameters readable on its own. A for-each over sources the runtime
discovers would make what runs depend on what the runtime finds.

---

## Conformance

Conformance for a runtime is the import test: a runtime that imports a
valid file can deploy it and go live with the flow the file describes,
so that a file can be shared. A conforming runtime:

1. MUST accept any valid airchain file that declares
   `manifestVersion: "0.1"`, and MUST reject any other
   `manifestVersion`.
2. MUST resolve refs (Part 4) through its configured registries, with no
   closed list of node types.
3. MUST enforce the validation rules of Part 5.
4. MUST run what the file declares: every node at its resolved version,
   every connection as a direct MXL flow with no media function inserted
   on it, and every setting value. It MUST take each node live as
   [`node-manifest.md`](./node-manifest.md) section 6.4 says: push the
   node's settings, then stage and activate each connection over IS-05.
5. MUST feed an input the file leaves open only from a source linked to
   it, after checking the source's media type (Part 2 §"Open inputs").
6. MUST NOT let a key this specification does not define change what
   runs (Part 2 §"Unknown keys").
7. MUST refuse a deprecated ref in a new or edited file (rule 12).
8. MUST treat refs it knows specially (its own vendor's nodes, cached
   manifests) only in ways that behave the same as generic
   manifest-driven handling (Part 4).

A conforming tool:

1. MUST preserve unknown keys on a round trip.
2. MUST write repetition out explicitly: it MUST NOT save a file that
   depends on a loop the format does not have (Part 9 §"No repetition").
