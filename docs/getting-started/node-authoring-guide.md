# Node Authoring Guide

Audience: a broadcast or media engineer who knows what their node *does* and
needs to express it as an Airchain Node Manifest.

This guide walks through every section of a manifest, gives a working example
for each, and lists the validation pitfalls that show up in real review.

It follows the Node Manifest **Draft 0.1** (unreleased). There is one version
until the first release: every manifest declares
`metadata.manifestVersion: "0.1"`.

**See also:**

- [Tutorial: Build Your First Node](./tutorial-build-your-first-node.md) — the
  hands-on walkthrough.
- [Field Reference](../spec/reference.md) — the lookup table.
- [Node Manifest](../spec/node-manifest.md) — the authoritative prose.
- [JSON Schema](../spec/node-manifest.schema.json) — the machine contract.
  Where prose and schema disagree, the schema is right.

---

## 1. What is a Node Manifest?

A **Node Manifest** is a YAML document that describes a single media
processing node: what it consumes, what it produces, how an operator
configures it, how the runtime observes its health, and how it presents in
a registry.

A node is one MXL media function: it reads or writes MXL flows and nothing
more. It ships as one or more containers, and the manifest lists every one
(`spec.provisioning.image` and `spec.provisioning.sidecars[]`); a runtime
runs no container the manifest does not list. The manifest is a contract. Once published, every airchain
that references the node trusts the manifest's declared inputs, outputs, and
configuration. Editors render the node from it. The runtime schedules the
node from it. The registry indexes the node from it.

A minimal example:

```yaml
apiVersion: airchain.io/v1
kind: Node

metadata:
  name: hello-passthrough
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/hello-passthrough
  license: Apache-2.0

spec:
  role: transform
  provisioning:
    type: container
    image: ghcr.io/example/hello-passthrough:1.0.0
  inputs:
    - id: audio_in
      media:
        type: audio/float32
  outputs:
    - id: audio_out
      media:
        type: audio/float32
  integrations:
    mxl:
      role: [reader, writer]
      flowTypes: [audio]
```

That is the entire shape: an API version, a `kind`, identifying metadata,
and a `spec` block. Everything else in this guide adds detail to the
`spec`.

---

## 2. The Minimum Viable Manifest

A real-world minimum needs slightly more than the example above so the
runtime can actually run the container and the registry can publish it.
Here is a small manifest that will validate, schedule, and start under a
conforming runtime:

```yaml
apiVersion: airchain.io/v1
kind: Node

metadata:
  name: hello-meter
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/hello-meter
  license:
    kind: free
    summary: "Apache-2.0. Anyone may pull and run."
    terms_url: https://www.apache.org/licenses/LICENSE-2.0
  description: Trivial meter that counts the audio samples it reads from one MXL flow.

spec:
  role: sink

  provisioning:
    type: container
    image: ghcr.io/example/hello-meter:1.0.0
    platforms: [linux/amd64]

  inputs:
    - id: audio_in
      required: true
      media:
        type: audio/float32
        constraints:
          sampleRates: [48000]
          channels: [2]

  outputs: []

  settingsEndpoint:
    port: 8080
    path: /settings

  config:
    - id: log_level
      type: enum
      values: [debug, info, warn, error]
      default: info

  health:
    probes:
      - kind: liveness
        type: http
        path: /health
        port: 8080
        intervalSeconds: 5
    metrics:
      - id: samples_seen
        type: counter

  integrations:
    mxl:
      role: [reader]
      flowTypes: [audio]
      domain:
        env: MXL_DOMAIN

  ui:
    displayName: Hello Sample Counter
```

Every field in this example is required by either the schema, by
real-world deployment, or by the registry's quality gates.

- **`apiVersion`** / **`kind`** — fixed at `airchain.io/v1` and `Node`.
- **`metadata.name`** — lowercase kebab-case, pattern `^[a-z][a-z0-9-]*$`.
- **`metadata.version`** — strict semver `MAJOR.MINOR.PATCH`.
- **`metadata.manifestVersion`** — required; the only legal value is
  `"0.1"` (quoted: an unquoted `0.1` is a YAML number). A runtime rejects
  any other value.
- **`metadata.publisher`** — required; the registry namespace (org slug).
- **`metadata.ref`** — required; `<publisher>/<name>`, the reference an
  airchain file names the node by.
- **`metadata.license`** — the licensing posture the registry shows
  (§3.7). Not the run-time entitlement; that lives at `spec.license`.
- **`spec.role`** — required: `source` | `generator` | `transform` |
  `sink`. What each role must declare is in node-manifest section 1.1:
  a `sink`, for example, MUST declare at least one input port and no
  output port, as `hello-meter` does. It reports through `spec.health`,
  with `samples_seen`.
- **`spec.provisioning`** — required; `type: container` is the only type,
  and `image` is the wire reference the runtime pulls, with a tag or
  digest.
- **`spec.inputs[]` / `outputs[]`** — typed ports.
- **`spec.config[]`** — the node's settings.
- **`spec.settingsEndpoint`** — where a platform pushes the settings over
  HTTP. Required as soon as the node has one setting (§3.3).
- **`spec.health.{probes,metrics,events}`** — observability contract.
- **`spec.integrations.mxl`** — required on every node: how the node
  uses MXL and receives its Domain.
- **`spec.ui.displayName`** — the human-readable label; the registry's
  `displayName_trivial` gate rejects a manifest without one (§6.1).

Every object in the manifest is closed: an unknown key is rejected unless
it is a vendor extension of the form `x-<vendor>-<key>`.

Sections 3 through 7 below build up from here.

---

## 3. Anatomy of `spec`

> Examples in this guide are excerpts from production-shaped manifests
> under a fictional vendor namespace, `acme/`. For complete files, use the
> open reference set (`catalog/example/`) and `docs/spec/examples/`.

### 3.1 `spec.inputs` — what the node consumes

A port has an `id`, a `media.type`, and optional `constraints` plus
`required` / `maxConnections` flags. Full per-field breakdown:
[Field Reference §spec.inputs/outputs](../spec/reference.md#specinputs--specoutputs).

`media.type` is one of a closed set, carries no parameters, and names the
MXL flow the port reads or writes:

- the four registered MXL types: `video/v210`, `video/v210a`,
  `audio/float32`, `video/smpte291`;
- a vendor payload type, `application/x-<vendor>-<name>` or
  `urn:x-<vendor>:format:<name>`, which MUST also declare `media.flowType`
  and `media.requiresSdkExtension`;
- an MXL event type, `event/smpte:<dit>` or `event/x-<vendor>:<name>`.

See [`media-types.md`](../spec/media-types.md) for the vocabulary and
[node-manifest.md §4–§5](../spec/node-manifest.md#4-media-types-and-flow-definitions)
for the rules. `constraints` narrow what the node actually accepts inside
the type; the runtime validates connections against them.

#### Example: `acme/r128-meter` audio input

```yaml
inputs:
  - id: audio_in
    displayName: Audio (MXL)
    required: true
    media:
      type: audio/float32
      constraints:
        sampleRates: [48000]
        channels: [1, 2, 4, 6, 8]
    maxConnections: 1
```

#### Common mistakes

- **Declaring a port without an `id`.** The schema requires `id`. Editors
  use it as the connection target (`<node_id>.<port_id>`).
- **Putting format details in the type string or in made-up constraint
  keys.** `media.type` carries no parameters, and `constraints` is closed:
  there is no `format` or `bitDepths` key. The pixel format is the type
  string; an exact bit depth lives in `media.flowDefinition.bit_depth`.
- **Using an unregistered type** such as `audio/pcm`, `video/uncompressed`
  or `data/json`. Validation fails. Use a registered type, or declare a
  vendor type with `flowType` and `requiresSdkExtension`.
- **Missing `required: true` on a port the node cannot start without.**
  Without `required: true`, validators will not enforce that an airchain
  wires the port. Result: the node starts, then crashes on first frame.
- **Source nodes declaring graph inputs for their network ingest.**
  Network arrival (an SRT connection, an ST 2110 multicast group) is a
  *transport* contract, not a *graph* edge. An ingest node, such as an
  SRT or ST 2110 receiver, is a `role: source` node: it receives the
  signal with the protocol SDK inside it and writes MXL flows, and its
  network settings are `spec.config` parameters, not input ports
  ([airchain-spec.md](../spec/airchain-spec.md), principle 9). A port it
  listens on is a `spec.listeners[]` entry (§3.11), not a setting.
  Declare an input on a source only for a return feed, such as what a
  remote guest sees and hears.

### 3.2 `spec.outputs` — what the node produces

Same shape as `inputs`. Examples:

#### Pure sink (`example/file-record`)

```yaml
outputs: []
```

A sink has no graph outputs: a recorder writes its file and nothing
else. Every egress is a sink node too: an ST 2110, AES67, SRT, RIST, NDI
or OMT sender reads an MXL flow and sends it out of the graph, with the
protocol SDK inside the node ([airchain-spec.md](../spec/airchain-spec.md),
principle 9).

#### Single output (`acme/r128-meter`)

```yaml
outputs:
  - id: audio_out
    displayName: Audio (MXL — metered/normalized passthrough)
    description: >
      In `measure_only` mode this is a sample-accurate passthrough of
      audio_in. In `normalize` mode it carries the input audio with a
      gain offset applied.
    required: false
    media:
      type: audio/float32
      constraints:
        sampleRates: [48000]
        channels: [1, 2, 4, 6, 8]
    maxConnections: 1
```

#### Rendition ladder (`acme/abr-encoder`)

Encoded essence (H.264, HEVC, AAC, CMAF) is not a registered MXL type. It
travels over MXL only as a declared, namespaced vendor extension: a vendor
type with the MXL flow type that carries it and the SDK extension a reader
needs.

```yaml
outputs:
  - id: video_out
    media:
      type: application/x-acme-annexb
      flowType: data
      requiresSdkExtension: acme-mxl-vlg/1
      constraints:
        codecs: [avc1.640033]   # ceiling: H.264 High up to level 5.1
    cardinality:
      min: 1
      indexPattern: "video_out_{index}"
config:
  - id: ladder
    type: array
    description: >-
      One entry per rendition. Each rung sets its own width, height,
      bitrate and profile; frame rate follows the input flow unless a
      rung sets it. Nothing is assumed.
    items:
      type: object
      required: [width, height, bitrate_kbps]
      properties:
        width: { type: integer, minimum: 1 }
        height: { type: integer, minimum: 1 }
        bitrate_kbps: { type: integer, minimum: 1 }
        profile: { type: string, enum: [baseline, main, high] }
        frame_rate: { type: object, properties: { numerator: { type: integer }, denominator: { type: integer } } }
```

A port that declares `requiresSdkExtension` only connects to a port that
declares the same extension; validators refuse anything else, and
registries surface the requirement on the node page. When a node produces
multiple parallel outputs of the same shape (a rendition ladder, a
multiview tile array), declare each as its own port, or declare one port
with `cardinality` (`min`, `max`, `indexPattern`) when a chain may
instantiate a variable number of them.

#### Common mistakes

- **`required: true` on an output.** `required` on outputs has no
  meaning; the schema accepts it but validators ignore it. Drop it.
- **Free-form output IDs.** Port ids match `^[a-z][a-z0-9_-]*$`. The
  connection syntax is `<node>.<port>` — punctuation in port IDs makes
  connection strings ambiguous.
- **Declaring an output that does not exist.** If the runtime cannot
  produce a port the manifest declares, every airchain wiring it
  breaks at start. Publish only what the binary actually emits.

### 3.3 `spec.config` — operator-facing parameters

Each entry has `id` and `type` (required) plus `displayName`,
`description`, `default`, `values` (for enums), `range` (for
numerics), `unit`, `required`, `requiresRestart`, `items` (for arrays
and objects) and `placeholder`. Full per-field breakdown:
[Field Reference §spec.config](../spec/reference.md#specconfig).

The `type` is one of `string`, `number`, `integer`, `boolean`, `enum`,
`object`, `array`, `secret-ref`, `node-ref`.

#### Example: standard + target_lufs (from `acme/r128-meter`)

```yaml
config:
  - id: standard
    displayName: Loudness Standard
    description: >
      Measurement standard. Each picks a default target LUFS and
      an integration window per the standard's recommendation.
    type: enum
    values: [ebu_r128, atsc_a85, arib_tr_b32]
    default: ebu_r128

  - id: target_lufs
    displayName: Target Integrated Loudness
    description: >
      Operator-overridable target. Overrides the standard default.
      Range -36 .. -10 LUFS covers the practical broadcast range.
    type: number
    default: -23.0
    range: [-36, -10]
    unit: LUFS
```

#### The settings endpoint

A platform pushes the settings to the node over HTTP, so a change of
value does not restart the container. A node that has settings declares
where it takes them:

```yaml
settingsEndpoint:
  port: 8080
  path: /settings
```

`port` is required. `path` begins with `/` and defaults to `/settings`.
`container` names the sidecar that serves the endpoint; leave it out
when the main container does. The schema requires the block whenever
`spec.config` has at least one entry.

What the binary does at that port and path
([node-manifest.md §8.2](../spec/node-manifest.md#82-specconfig-and-specsettingsendpoint)):

- **`GET`** answers `200` with a JSON object that holds the value in
  force of every setting, keyed by setting id.
- **`PUT`** carries the complete set of settings as a JSON object keyed
  by setting id. Answer `200` with the values in force. If you refuse
  any value, answer `422` with `{ "errors": { "<id>": "<reason>" } }`
  and apply none of the request.
- **At start**, apply no settings, serve the endpoint, and read or write
  no flow until the first successful `PUT`. The platform sends the
  complete set at start (the chain file's values, and your defaults for
  the rest) and again whenever a value changes.
- **A setting without `requiresRestart` applies at once.** Mark a
  setting `requiresRestart: true` when it cannot: a change then takes
  effect at the node's next start, and the platform restarts the node
  and sends the set again.
- **A `secret-ref` setting arrives as a file path.** A chain file
  gives the setting the name of a secret, and the platform holds the
  value. The body carries the path of a file the platform mounts that
  holds the secret, never the secret itself. Read the secret from that
  file.
- **Other writers show in `GET`.** A value changed through the node's
  own GUI, or through an IS-12 property bound to a setting, shows in
  `GET`.
- **No operator identity.** The node does not authenticate operators
  and is not told who they are. The platform decides who reaches the
  endpoint and keeps the record.

For the two settings above, the platform sends `PUT /settings` with:

```json
{ "standard": "ebu_r128", "target_lufs": -23.0 }
```

The node answers `200` with the same object. Had `target_lufs` been
`-50`, it would answer `422` and change nothing:

```json
{ "errors": { "target_lufs": "must be between -36 and -10" } }
```

#### Common mistakes

- **Settings with no endpoint.** A manifest with a `spec.config` entry
  and no `spec.settingsEndpoint` fails validation.
- **Reading settings from the environment or a file at start.**
  Settings arrive in the first `PUT` and nowhere else. Until then the
  node reads and writes no flow.
- **Applying half a `PUT`.** A refused value refuses the whole request.
- **A listening port as a setting.** A setting MUST NOT carry a port the
  node listens on. Declare the port in `spec.listeners[]` (§3.11).
- **A file path that points anywhere.** A setting that holds a file path
  names a location under a `spec.storage[]` mount path (§3.12).
- **Declaring MXL plumbing as config.** A manifest never carries an MXL
  Domain path or a flow id, including in `spec.config`. Parameters such
  as `mxl_domain_path`, `mxl_audio_in_flow_id` or `*_flow_label` MUST NOT
  be declared: the runtime hands the node its Domain (through the
  variable named in `integrations.mxl.domain.env`) and stages its flow
  ids over IS-05 (§4). The node chooses a write id itself only when the
  runtime stages `"auto"` on that Sender.
- **Omitting `range` on a numeric parameter.** The schema does not
  require it, but a number with no range is unbounded. Editors render
  unbounded numerics as a free-form text field; operators type
  garbage; the runtime rejects at start. Declare `range: [min, max]`.
- **Enum without `values`.** An enum config with no `values` array is
  meaningless.
- **Using `type: object` for what should be discrete fields.** A
  config of `type: object` opts out of form rendering unless it declares
  `items` (a JSON Schema). Prefer discrete fields.
- **Marking a rate or raster the upstream flow decides as ordinary
  config.** Set `placeholder: true` on it: a runtime overrides such a
  value from the upstream flow definition.

### 3.4 `spec.integrations` — MXL, NMOS and standards

`spec.integrations` is closed. The named blocks are `mxl`, `nmos`,
`standards` and `vendorRest`. A library the node uses internally
(GStreamer, DPDK, a vendor SDK) is implementation detail and does not
appear in the manifest at all (node-manifest section 10).

#### Example: MXL + NMOS + standards (from `acme/r128-meter`)

```yaml
integrations:
  mxl:
    version: ">=1.1.0 <2.0.0"
    role: [reader, writer]
    flowTypes: [audio]
    domain:
      env: MXL_DOMAIN
  nmos:
    endpoint: { port: 8080 }
    is04: { version: ">=1.3" }
    is05: { version: ">=1.2" }
    is12: { supported: false }
  standards:
    - ITU-R BS.1770-4
    - EBU R 128
    - ATSC A/85
    - ARIB TR-B32
  vendorRest:
    endpoints:
      - path: /x-acme/state
        methods: [GET]
        description: Full meter state.
      - path: /x-acme/health
        methods: [GET]
        description: Liveness + LUFS / true-peak metrics.
```

- `mxl` is required on every node, with `supported` true or absent.
  `role` is an array (`[reader]`, `[writer]` or
  `[reader, writer]`); `flowTypes` lists the flow types the node touches;
  `domain.env` names the environment variable through which the runtime
  hands the node its Domain path.
- `nmos` is required on every node too. It is how the node goes live:
  a platform stages the Domain and a flow id on each of its Senders and
  Receivers over IS-05 and activates it. `endpoint.port` is the port the
  node serves its NMOS Node API and Connection API on; it can be the
  port of the settings endpoint, or a port of its own. Every node implements BCP-007-03, which
  needs IS-04 v1.3 and IS-05 v1.2 or higher. `is07`, `is08` and `is11`
  are present only when the node supports them, and `bcp008` declares
  the status monitors (§4).
- `standards` is a list of the standards the node implements at its
  edges. Search uses it.
- `vendorRest` is an open object (OpenAPI-shaped) describing the node's
  own REST API. It is part of the operator surface (§3.10). Settings do
  not go here: the platform pushes them to `spec.settingsEndpoint`
  (§3.3).

For the full set of fields, see the [Field
Reference](../spec/reference.md#specintegrations).

#### Common mistakes

- **Declaring `nmos` and serving nothing there.** A platform has one
  way to take a node live. The node serves the Node API and the
  Connection API at `nmos.endpoint.port`, with a Sender for each output
  port and a Receiver for each input port, and reads or writes a flow
  only while that Receiver or Sender is active.
- **Claiming MXL flow types the node does not touch.** A node that
  only reads MXL audio declares `role: [reader]` and
  `flowTypes: [audio]`. Listing `[video, audio, ancillary]` is
  misleading and the registry has no way to detect it.
- **Adding an integration block for a library.** `integrations.gstreamer`
  is rejected, and a vendor key is not the place for it either: the
  libraries inside the container are not part of the contract. Say what
  the node does, not how.

### 3.5 `spec.health` — observability contract

Three sub-arrays: `probes[]` (liveness, readiness, startup), `metrics[]`
(named counters, gauges, histograms, summaries), `events[]`
(info/warning/critical). The full field-level breakdown is in the
[Field Reference §spec.health.*](../spec/reference.md#spechealth).

#### Example: probes, metrics, events (from `acme/r128-meter`)

```yaml
health:
  probes:
    - kind: liveness
      type: http
      path: /x-acme/health
      port: 80
      intervalSeconds: 5
    - kind: readiness
      type: http
      path: /x-acme/health
      port: 80
      intervalSeconds: 5

  metrics:
    - id: integrated_lufs
      type: gauge
      unit: LUFS
      description: >
        Integrated (gated long-term) loudness over the integration
        window.
      source: { transport: json-field, locator: "GET /x-acme/health integrated_lufs" }
    - id: samples_processed
      type: counter
      description: Total audio samples consumed by the metering loop.
      source: { transport: json-field, locator: "GET /x-acme/health samples_processed" }

  events:
    - id: target_reached
      severity: info
      description: >
        Integrated loudness has converged within ±0.5 LU of target_lufs.
    - id: silence_detected
      severity: info
      description: >
        Integrated loudness reads -70 LUFS — input is silent.
```

A probe declares `kind` and `type`: an `http` probe needs `path` and
`port`; `grpc` and `tcp` need `port`; `exec` needs `command`. See section 5
below for the full metrics story.

#### Common mistakes

- **Listing metrics the runtime does not emit.** Validators do not
  check this — the registry trusts the manifest. But operators wiring
  dashboards from `spec.health.metrics` will get empty graphs. Treat
  the metric list as a publisher promise.
- **`type: gauge` for monotonic counts.** Frame counts are counters,
  not gauges. Use `counter` for "increases over time, resets only on
  restart" and `gauge` for "current value, can go up or down".
- **Probes pointing at unimplemented endpoints.** A liveness probe
  against `/health/live` when the node only exposes `/x-acme/health`
  will keep the runtime restarting the node. Match the manifest to reality.

### 3.6 `spec.license` — run-time entitlement

Distinct from `metadata.license` (posture, §3.7). `spec.license`
declares whether *running* the node requires an entitlement, in IAMT
Dynamic Software Licensing vocabulary. Field-level breakdown:
[Field Reference §spec.license](../spec/reference.md#speclicense).
See §6 below for the model-by-model patterns.

#### Example (no entitlement)

```yaml
license:
  entitlement:
    model: none
```

Canonical pattern for an openly licensed node with no run-time
entitlement. Omitting `spec.license` entirely means the same thing.

#### Example (bring your own licence)

```yaml
license:
  entitlement:
    model: byol
    onMissingLicense: STOP
    byol:
      secretRef:
        format: jwt
        envVar: AIRCHAIN_LICENSE
  issuer:
    name: Acme Media
    url: https://acme.example
  display:
    name: Acme Commercial EULA
    url: https://acme.example/licensing
```

The manifest says that a licence secret is needed and what format it has.
Where the secret is kept is not the manifest's business. The chain
file's `spec.secrets[]` names the secret, the node instance's `license`
pin (or a sub-chain instance's `licenses[]`) refers to it, and the
platform that runs the chain keeps the value.

#### Common mistakes

- **Putting the SPDX identifier under `spec.license`.** The SPDX
  identifier describes the source licence and belongs in
  `metadata.license`.
- **Putting a secret location, or the secret itself, in the manifest.**
  Never. There is no path field: the chain file names the secret, and
  the platform keeps it.
- **`model: dsl` without `dsl.controlPlane` and `dsl.app`.** The schema
  rejects it.

### 3.7 `metadata.license` — licensing posture

`metadata.license` (object form) is how you declare to the registry, the
website, and the CLI whether your node is **free** or **commercial**.
Distinct from `spec.license` (run-time entitlement, §3.6). A bare SPDX
string (`metadata.license: Apache-2.0`) is also accepted, but it states
only the source licence, not a posture.

Why the field exists: a person who finds your node needs to know whether
they may use it, and whom to ask. SPDX strings are taxonomy ("this is
Apache-2.0"); the `kind` enum is a *posture* ("anyone may use this", or
"talk to me first"). It is a label. It neither opens nor closes a
download: that is the node's `downloads` setting on the registry (§6.2).

Set `metadata.license.kind` to:

- **`free`** if anyone may use your node without an agreement. The
  registry shows a "free" badge.
- **`commercial`** if use needs an agreement with you, for example a paid
  licence. The registry shows a "commercial" badge with the `terms_url`
  and `contact` you declare, and `airchain pull` prints the contact. The
  publisher of a commercial node must be verified (§6.2).
- **`unspecified`** if you have not decided. It is treated as
  `commercial` when it is shown to a person. Declare `free` or
  `commercial` explicitly; the registry's publish-time quality gates
  (§6.1) reject manifests that omit `metadata.license` entirely. A
  manifest with no `metadata.license` is read as `unspecified`.

A paid licence is enforced at run time, by `spec.license` (§3.6), and not
by the registry.

The `terms_url` and `contact` fields surface in the registry UI. For
`commercial` nodes the `contact` field is required (an empty contact on
a commercial node fails the `commercial_license_no_contact` quality gate
at publish time — see §6.1).

#### Example (free)

```yaml
metadata:
  license:
    kind: free
    summary: "Apache-2.0. Anyone may pull and run."
    terms_url: https://www.apache.org/licenses/LICENSE-2.0
```

#### Example (commercial)

```yaml
metadata:
  license:
    kind: commercial
    summary: "Per-instance commercial license. Contact us for pricing."
    terms_url: https://acme.example/licensing
    contact: licensing@acme.example
```

The `contact` field is a string — email, `mailto:` URI, or `https://`
URL all work.

#### Common mistakes

- **Mixing the SPDX string and the object form.** A manifest uses one or
  the other.
- **Using `metadata.license.kind` for the SPDX identifier.** The `kind`
  enum is exactly `free` / `commercial` / `unspecified`. The SPDX identifier
  belongs in `summary` (free-text) or `terms_url` (linking to the licence
  text), not in `kind`.
- **Conflating `metadata.license` with `spec.license`.** `metadata.license`
  describes the node's **licensing posture** (free or commercial).
  `spec.license` describes what the runtime needs to **run** it (`none`,
  `byol`, `dsl`). A `commercial` node can need no run-time entitlement,
  a BYOL secret or a DSL lease.

### 3.8 `metadata.image` — canonical image reference

`metadata.image.ref` is the canonical airchain reference
`<publisher>/<node>:<version>` that a registry's OCI proxy resolves.
`metadata.image.digest` is the OCI digest a
registry records at publish time.

```yaml
metadata:
  image:
    ref: "acme/transcription:1.0.0"
```

The block is **independent** of `spec.provisioning.image` (the wire ref the
runtime pulls at deploy time, typically a private registry). The two fields
can carry different values, and vendors conventionally make them differ:

| Field | Example value |
|---|---|
| `spec.provisioning.image` | `registry.acme.example/media/transcription:1.0.0-b42` |
| `metadata.image.ref` | `acme/transcription:1.0.0` |

The `metadata.image.ref` segments are `metadata.publisher`,
`metadata.name` and `metadata.version`:

- `<publisher>` is lowercase alphanumeric with internal hyphens; `<node>`
  starts with a letter, like `metadata.name`.
- `<version>` admits semver plus pre-release/build metadata.

#### Pin a concrete semver — never `:latest`

The publish-time quality gates (§6.1) reject any `metadata.image.ref`
whose tag is not a strict semver shape. Mutable tags (`:latest`, `:main`,
`:edge`, `:dev`) make a published version's content non-reproducible — a
customer pulling `acme/transcription@1.0.0` today and the same manifest
tomorrow has no guarantee they get the same image bytes. Pin a concrete
`:1.0.0` (or `:1.0.0-rc.1` etc.) and bump it on every release.

A non-semver tag fails the `image_ref_mutable_tag` gate; the CLI exits
non-zero before contacting the registry, and the registry rejects the
publish with HTTP 422 if the CLI is bypassed.

If `metadata.image` is absent, the registry computes the canonical ref as
`<metadata.publisher>/<metadata.name>:<metadata.version>` automatically.
Declare the block when you want the canonical ref discoverable from the
manifest alone.

#### Common mistakes

- **Adding keys the block does not define** (for example a `registry`
  hint). The block is closed; only `ref`, `digest` and vendor keys are
  accepted.
- **Using `metadata.image.ref` instead of `spec.provisioning.image`.** They
  serve different consumers. `spec.provisioning.image` is required.

### 3.9 `metadata.deprecated` — retiring your own node

A publisher declares that new graphs should not use a node
with `metadata.deprecated`:

```yaml
metadata:
  deprecated:
    since: "2026-08-17"
    reason: >
      Replaced by a general SRT receiver that also supports caller mode.
    replacement: "acme/srt-receive@^1.0.0 with mode: listener"
```

`since`, `reason` and `replacement` are all required. The registry keeps
serving the manifest and running instances keep running, but an airchain
file that references the ref is refused in new or edited graphs
(airchain-spec rule 12). Set `spec.ui.badge: deprecated` alongside, and
publish the deprecation as a new manifest version. When the replacement is
another node, name it with a version specifier
(`acme/srt-gateway@^2.0.0`). See
[node-manifest.md §2](../spec/node-manifest.md#2-deprecation-metadatadeprecated).

Deprecating is not yanking. A yank is a registry action on one version
you published by mistake: it leaves range resolution, but an exact pin
still fetches it, so chains deployed against it keep working
([registry-api.md §5.3](../spec/registry-api.md#53-yank-a-version)).
You may go on to delete a version you have yanked. An exact pin to a
deleted version answers `410 VERSION_DELETED`, and its version number is
never published again.

### 3.10 `spec.operatorSurface` — the operator surface

A node is controlled at three layers, and the manifest declares each one
(node-manifest section 8.0):

| Layer | What you declare |
|---|---|
| Settings | `spec.config[]`: each setting's type, range, default and whether a change needs a restart. `spec.ui.config.layout` groups them. A chain file carries the values, and a platform pushes them to `spec.settingsEndpoint` (§3.3) and renders them its own way. |
| Going live and activation | `spec.integrations.nmos`: the node serves the NMOS Node API and Connection API at `endpoint.port`, and a platform stages the Domain and a flow id on each of its Senders and Receivers over IS-05 and activates it (§4). |
| Operator surface | What an operator uses while the node runs: settings that apply live, `spec.actions[]`, IS-12 objects (§4), a REST API (`integrations.vendorRest`), a GUI (`spec.operatorSurface.gui`) and the node's own preview (`spec.preview`). |

The operator surface is the node's own application for control: an API,
a GUI or both. Declare as many of its interfaces as the node has. How a
platform presents them, who may operate the node, and any automation
that operates it are the platform's business, not the manifest's.

If a container of the node serves a web GUI, declare it:

```yaml
spec:
  provisioning:
    type: container
    image: registry.acme.example/media/switcher:2.1.0
    sidecars:
      - id: panel
        image: registry.acme.example/media/switcher-panel:2.1.0
        purpose: Serves the operator GUI.
  operatorSurface:
    gui:
      port: 8080
      path: /panel/
      container: panel
      description: Switcher panel with the programme and preview buses.
```

`port` is required. `path` begins with `/` and defaults to `/`.
`container` names the sidecar that serves the GUI; leave it out when the
main container does.

#### Common mistakes

- **Absolute URLs in the GUI.** A platform serves the GUI under a path
  prefix behind a reverse proxy, so the GUI MUST use relative URLs for
  its own pages, assets and API calls.
- **Access control in the node.** The node does not authenticate
  operators and is not told who they are. The platform decides who
  reaches the GUI and keeps the record; the node serves the GUI to
  whatever the platform forwards.
- **A GUI that disagrees with the settings.** Everything the GUI can
  change that is also a `spec.config` setting MUST stay consistent with
  that setting, and the changed value shows in `GET` on the settings
  endpoint (§3.3).
- **Looking for an API field.** The API side has no field of its own: it
  is `spec.actions[]`, the settings that apply live,
  `integrations.nmos.is12` and `integrations.vendorRest`.

### 3.11 `spec.listeners` — the ports the node listens on

List every port a container of the node listens on for media or
signalling from outside the platform. An SRT receiver in listener mode
is the usual case:

```yaml
listeners:
  - id: srt
    protocol: udp
    port: 9000
    description: SRT listener for the incoming contribution feed.
```

`id`, `protocol` (`tcp` or `udp`), `port` and `description` are
required. `port` is the port inside the container. `endPort` declares a
contiguous range that runs from `port` to `endPort`. `container` names
the sidecar that listens; leave it out when the main container does.

The platform maps an outside address and port to each listener and shows
them to the operator. Neither is ever in a chain file
([node-manifest.md §7.7](../spec/node-manifest.md#77-speclisteners)).

#### Common mistakes

- **A listening port as a setting.** A `listen_port` setting is not
  allowed. The port inside the container is fixed by the manifest, and
  where the outside world reaches it is the platform's.
- **Listing what the platform calls.** The settings endpoint, the GUI,
  health probes and NMOS are not listeners. Each has its own field, and
  the platform itself calls them.
- **Listing a destination.** A port the node sends to, such as an SRT
  caller's destination, is not a listener.

### 3.12 `spec.storage` — the directories the platform provides

A node that reads or writes files declares the storage it needs. The
platform provides a directory at each `mountPath`:

```yaml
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

`id`, `mountPath`, `access` and `description` are required. `mountPath`
is an absolute path in the container. `access` is `read`, `write` or
`read-write`. `container` names the sidecar the directory is provided
to; leave it out for the main container.

What is stored there and where it really lives are the platform's and
the site's. A setting that holds a file path names a location under a
declared `mountPath`, as `output_file` does above. The recorder and the
two file players in the open reference set (`catalog/example/`)
declare their storage this way
([node-manifest.md §7.8](../spec/node-manifest.md#78-specstorage)).

#### Common mistakes

- **Storage for files you ship.** Files the publisher fixes, such as
  model weights or a licensed library, are `spec.runtimePackages[]`
  entries, not storage.
- **Naming where the files really live.** The manifest names a path in
  the container and nothing else. The site decides what is behind it.

---

## 4. NMOS Integration

NMOS is the AMWA-defined IP discovery and control suite, and it is how
every node goes live. A node serves the IS-04 Node API and the IS-05
Connection API at the port `integrations.nmos.endpoint` declares, and
implements BCP-007-03 for every flow it reads or writes
([node-manifest.md §6](../spec/node-manifest.md#6-nmos-going-live-and-activation)).
A platform takes any node live the same way:

1. The node starts and serves its settings endpoint. It reads and
   writes no flow.
2. The platform pushes the settings (§3.3). Once they are in force the
   node serves its NMOS APIs, with every Sender and Receiver inactive.
   A node with no settings serves them from its start.
3. The platform reads the node's Senders and Receivers and matches each
   to a manifest port by the role in its group hint.
4. The platform stages `mxl_domain_id` and `mxl_flow_id` on each one
   and activates it over IS-05.
5. The node reads or writes a flow only while that Receiver or Sender
   is active. Deactivating it takes the flow off air.

Between its first settings and its first activation the node reads and
writes nothing. Three NMOS specs are the most relevant for a Node
Manifest, plus the MXL best practice:

- **IS-04** — Discovery and Registration. Nodes register themselves
  (and their senders / receivers) with a registry; clients discover
  them.
- **IS-05** — Connection Management. Operators activate / deactivate
  connections between a sender and a receiver.
- **IS-12** — NMOS Control Protocol (NCP). Live property control over
  named control blocks.
- **BCP-007-03** — NMOS with MXL: the `urn:x-nmos:transport:mxl`
  transport and the `mxl_domain_id` / `mxl_flow_id` transport
  parameters. Every node implements it: a Source, a Flow and a Sender
  for each flow it writes, a Receiver with BCP-004-01 Receiver
  Capabilities for each flow it reads.

A node that supports more declares it in `integrations.nmos` too:
`is07` (Event and Tally), `is08` (Audio Channel Mapping) and `is11`
(Stream Compatibility Management), each with a `version` and each
present only when the node supports it, and `bcp008` with `receiver`
and `sender` for the BCP-008-01 receiver and BCP-008-02 sender status
monitors:

```yaml
integrations:
  nmos:
    endpoint: { port: 8080 }
    is04: { version: ">=1.3" }
    is05: { version: ">=1.2" }
    is08: { version: ">=1.0" }
    bcp008: { receiver: true, sender: true }
```

### IS-04: sender / receiver labels

Nodes that register IS-04 senders or receivers should describe them in
the manifest comments and surface their labels via `spec.config` so the
operator can override the defaults. A common convention:

```yaml
config:
  - id: node_label
    displayName: Node Label
    type: string
    default: "Acme Loudness Meter"
  - id: node_description
    displayName: Node Description
    type: string
    default: "Acme - EBU R128 Loudness Meter"
```

Per-sender / per-receiver identities come from the runtime. A manifest
never authors flow ids or Domain paths
([node-manifest.md §3](../spec/node-manifest.md#3-a-node-is-an-mxl-node)).

### IS-04: the port group hint

Every IS-04 Sender and Receiver the node exposes for an MXL flow MUST
carry the group hint of AMWA BCP-002-01, the tag
`urn:x-nmos:tag:grouphint/v1.0`. Its first value is
`<group name>:<role in group>`. The role is the `id` of the manifest
port the flow belongs to, or the member id for a port family, and the
group name is yours to choose. Neither part may contain a colon. A
platform matches each Sender and Receiver to its port by that role
([node-manifest.md §6](../spec/node-manifest.md#6-nmos-going-live-and-activation)).

```json
{
  "tags": {
    "urn:x-nmos:tag:grouphint/v1.0": ["hello-meter:audio_in"]
  }
}
```

### IS-05: transport parameters

Between nodes, IS-05 carries the BCP-007-03 MXL transport parameters
(`mxl_domain_id`, `mxl_flow_id`), which the runtime stages on each
Sender and Receiver; a node authors nothing. A wire transport such as
ST 2110 or SRT is the business of the ingest or egress node that
carries it: its multicast groups, destination ports and payload types
are that node's configuration, set in the airchain file, and no other
node declares them. A port the node listens on is the exception: it is
declared in `spec.listeners[]` (§3.11) and is never a setting.

### IS-12: controlBlocks

IS-12 exposes a tree of control blocks with named, typed, live-settable
properties. They are objects of the node's own control API. Declare them
under `integrations.nmos.is12.controlBlocks[]`, one entry per object.
Each entry needs a `role`: the object's dotted role path below the root
block, by which the object is addressed. Keep it stable across versions
of the node. `classId` is optional. Under
`properties[]`, `name` is required and `bindsConfig` ties the property
to a `spec.config` entry. Every other key is yours or IS-12's.

```yaml
integrations:
  nmos:
    endpoint: { port: 8080 }
    is04: { version: ">=1.3" }
    is05: { version: ">=1.2" }
    is12:
      supported: true
      controlBlocks:
        - role: aac-encoder-config
          label: AAC Encoder Configuration
          description: Audio encoding parameters
          properties:
            - name: bitrateKbps
              displayName: Bitrate
              dataType: Int32
              readOnly: false
              default: 128
              min: 32
              max: 512
              step: 32
              bindsConfig: bitrate_kbps
```

`bindsConfig` links the IS-12 property to a `spec.config` entry so the
editor knows that setting one is equivalent to the other. A parameter
with `requiresRestart: true` SHOULD NOT be bound, since changing it
restarts the node.

### Cross-references

- AMWA NMOS specs: <https://specs.amwa.tv/>
- IS-04: <https://specs.amwa.tv/is-04/>
- IS-05: <https://specs.amwa.tv/is-05/>
- IS-12: <https://specs.amwa.tv/is-12/>

---

## 5. Health Metrics

`spec.health.metrics` is the publisher's contract about what numbers the
node will emit. The runtime is responsible for scraping or fetching them
at the cadence its monitoring stack dictates.

### Prometheus baseline

If the node exposes a standard `/metrics` Prometheus endpoint, declare
each metric by its Prometheus name and type. No `source` needed:

```yaml
metrics:
  - id: frames_processed
    type: counter
  - id: queue_depth
    type: gauge
    unit: items
```

A metric without `source` is a Prometheus metric whose metric name is
its `id`.

### Non-Prometheus sources: `metrics[].source`

Some services do not expose a Prometheus endpoint — health and metrics
are surfaced as JSON fields under a vendor REST endpoint. Declare that
with `source`:

```yaml
metrics:
  - id: integrated_lufs
    type: gauge
    unit: LUFS
    source:
      transport: json-field
      locator: "GET /x-acme/health integrated_lufs"
```

`source.transport` values:

| Value | Meaning |
|---|---|
| `prometheus` | Default. Scraped from the standard `/metrics` endpoint; `locator` is the Prometheus metric name. |
| `json-field` | Read from a JSON field returned by an HTTP endpoint. |

`locator` syntax for `json-field`:

```
"<METHOD> <path> <dotted-field-path>"
```

Examples:

```
"GET /x-acme/health integrated_lufs"
"GET /x-acme/health stats.audio.peak_db"
"GET /x-acme/state metrics.video_frames_received"
```

A JSON-Pointer-style alternative is also accepted:

```
"/x-acme/health#/streams/audio/level"
```

### Mapping a Prometheus gauge name to a manifest entry

If the node's binary exposes:

```
# HELP r128_integrated_lufs Integrated loudness in LUFS.
# TYPE r128_integrated_lufs gauge
r128_integrated_lufs -23.5
```

…the manifest entry is simply:

```yaml
metrics:
  - id: r128_integrated_lufs
    type: gauge
    unit: LUFS
```

The `id` MUST match the Prometheus name verbatim when `source` is absent
(or `transport: prometheus` without a `locator`). Metric ids match
`^[a-z][a-z0-9_]*$`.

---

## 6. Licensing and publishing

The three run-time entitlement models are covered in §3.6 above. Quick summary:

| `entitlement.model` | When to use | Manifest pattern |
|---|---|---|
| `none` | Open-source nodes (Apache, BSD, MIT, GPL, MPL), or any node that needs nothing at run time. | `model: none`, or omit `spec.license`. The runtime does nothing special. |
| `byol` | Bring-your-own-licence. Vendor ships the image, customer buys the licence direct. | `model: byol`, optionally `byol.secretRef.format`. The chain file names the secret, and the platform keeps it. |
| `dsl` | The node takes a lease, in IAMT DSL terms, from a licence server ([licensing-profile.md §8.3](../spec/licensing-profile.md)). | `model: dsl`, `dsl.controlPlane` (your default licence server) and `dsl.app`. A facility policy may point the node at another server. |

A DSL node starts, then waits for its lease. `onMissingLicense` says what
it does while it holds none: `STOP` (the default) processes no media until
it is licensed, `DEGRADE` runs a reduced mode. The registry displays these
fields; it never issues leases.

Keep `metadata.license` (posture) and `spec.license` (run-time
entitlement) **independent**. A GPL-3.0 node can need no entitlement; a
proprietary `LicenseRef-Vendor-EULA` node can need a BYOL secret or a DSL
lease. What a node needs from the *runtime* (a GPU, ST 2110, PTP) is
`spec.requires[]`, not licensing. A protocol SDK the node bundles, such as
NDI, is part of the node and is not a requirement.

If the node calls any service outside the runtime (a hosted AI model, its
own licence or activation server, telemetry, storage), list each one in
`spec.externalServices[]` with its endpoint, purpose and what data it
sends (node-manifest section 7.6). An undeclared call is not allowed.

Authoritative spec:
[node-manifest.md §9](../spec/node-manifest.md#9-licensing).

### 6.1 Publish-time quality gates

A registry layers a small set of **quality gates** on top of schema
validation. A manifest that
validates clean against the JSON Schema MAY still fail one or more
gates; the schema describes structural validity, the gates describe
publication-readiness.

The CLI's `airchain validate --quality <file>` runs the same checks
locally; `airchain publish --dry-run` prints the gate results then
short-circuits before the network round-trip. The full table is in
[`registry-api.md` §10](../spec/registry-api.md#10-publish-time-quality-gates);
the headline rules:

#### Errors (block publish)

| Code | Why it matters |
|---|---|
| `description_too_short` | `metadata.description` < 80 chars. Search and detail pages need real prose to surface a node usefully — one-liner descriptions starve discovery. |
| `displayName_trivial` | `spec.ui.displayName` is unset, or is `metadata.name` itself or the publisher slug. People read this label; a slug is written for machines. |
| `license_not_set` | `metadata.license` is missing or its `kind` is not one of `free`/`commercial`/`unspecified`. Downstream consumers need a deterministic licensing posture. |
| `commercial_license_no_contact` | `metadata.license.kind == commercial` but `metadata.license.contact` is empty. Commercial nodes need a route for licensing inquiries. |
| `image_ref_mutable_tag` | `metadata.image.ref` carries a non-semver tag (`:latest`, `:main`, etc.). Mutable tags break per-version immutability — pin a concrete `:1.0.0`. |
| `health_no_endpoints` | `spec.health` is present but declares no `probes`, `metrics` or `events`. An empty health block is worse than no block. |

#### Warnings (publish accepted; advisory)

| Code | Why it matters |
|---|---|
| `no_examples` | `examples` block missing. Recommended so consumers see realistic configurations on the detail page. |
| `no_homepage_url` | `metadata.homepage` missing. Recommended so consumers can find docs / source. |
| `no_tags` | `metadata.tags` missing. Recommended so the node surfaces in registry search. |
| `no_long_description` | `spec.ui.longDescription` missing. Recommended for richer detail pages. |
| `displayName_matches_name` | `spec.ui.displayName` is the slug written out, such as `Test Pattern` for `test-pattern`. It is accepted; a label that says more, such as `Test Pattern (SMPTE bars and tone)`, is easier to find. |
| `no_health_block` | `spec.health` absent entirely. Recommended so the orchestrator has a liveness/readiness contract. |
| `license_string_form` | `metadata.license` is a bare SPDX string (`"Apache-2.0"`). Use the object form so the posture is explicit. |

`airchain publish` exits non-zero on any error; passes warnings through
unless `--strict` is set. `airchain publish --no-quality` skips the
local pre-flight (the server still applies its own gates on a real
publish).

---

### 6.2 Publisher tiers + verification

A publisher carries a `verified` flag and a `tier`, both on the registry,
not in the manifest. They are orthogonal to the node-level
`metadata.license` and `spec.license`.

| Tier | Meaning |
|---|---|
| `community` | Default for any publisher. No badge. |
| `verified` | Shows the "Verified" badge. Set when the registry operator approves verification. |
| `enterprise` | A badge for a contractual relationship with the registry operator. |

A tier is a badge and nothing else. Tier, sponsorship and payment never
change what you may publish, rate limits, quality gates, search ranking
or placement.

**Publishing a `commercial` node requires a verified publisher.** That is
a verification rule, not a tier rule: a registry refuses a commercial
publish from a publisher that is not verified. The verification criteria
are published, objective and the same for every publisher
([`registry-api.md` §11.6](../spec/registry-api.md#116-verification-criteria)).

The `tier` is also separate from the publisher's `visibility`
(`public` / `private`), which controls who can see the publisher's nodes.
A new publisher is `private`: its nodes are visible to its members and to
the people it gave access, and to nobody else. To open them to
everyone, an admin of the publisher sets `visibility` to `public` with
`PATCH /v1/publishers/<publisher>`
([`registry-api.md` §5.6](../spec/registry-api.md#56-update-a-publisher)).

A public publisher can keep single nodes private. `airchain publish
--private` creates the node private with its first version, and
`PATCH /v1/nodes/<publisher>/<name>` with `visibility` changes it later
([`registry-api.md` §2.1](../spec/registry-api.md#21-visibility-and-downloads)).

A node's `downloads` says who can download its image from the registry.
It starts as `public` for a `free` node, and as `restricted` for any
other: only your publisher's members and the people you gave access can
then download the image, while anyone can still read the manifest of a
public node. The same `PATCH` request with `downloads` changes it.

A person you gave access uses their own account. Their server pulls with
a token they created there, with the `read` scope; you never hand out a
secret
([`registry-api.md` §12.2](../spec/registry-api.md#122-credentials)).

#### Requesting verified status

1. Sign in to the registry as an admin of the publisher.
2. Open the publisher manage page (`/publishers/<publisher>/manage`), or
   call `POST /v1/publishers/<publisher>/verification-request` directly.
3. Give a justification, supporting links and a contact email.
4. The registry operator approves or rejects the request. A rejection
   names the criterion that is not met, and you can apply again once you
   meet it.

You may have at most one **pending** request per publisher at a time; you
can withdraw a pending request and resubmit.

For the field-level vocabulary (`tier`, `visibility`, the verification
endpoints) see
[`registry-api.md` §11](../spec/registry-api.md#11-publisher-tiers--verification).

---

## 7. Authoring Workflow

The workflow for adding a node to a registry:

1. **Pick a similar manifest** as a template, from the open reference
   set (`catalog/example/`) or the worked examples
   (`docs/spec/examples/`). Match by role:
   - source → [`example/file-loop`](../../catalog/example/file-loop.manifest.airchain.yaml)
     (a transport ingest, such as an ST 2110 or SRT receiver, is a source
     node too).
   - generator → [`test-pattern`](../spec/examples/test-pattern.node.airchain.yaml),
     the canonical worked example.
   - sink → [`example/file-record`](../../catalog/example/file-record.manifest.airchain.yaml),
     or, for a meter that reports through `spec.health`, the manifest
     built in the [tutorial](./tutorial-build-your-first-node.md).

   Do not use a manifest carrying `metadata.deprecated` as a template;
   registries keep serving those for chains deployed against them.

2. **Edit it down to the node's reality.** Walk through every section.
   Good manifests include a leading comment block calling out
   surprises ("the service does NOT emit Prometheus metrics", "no IS-12
   registered today", etc.). Match that style — flag what is *not*
   true so reviewers can spot gaps fast.

3. **Run `airchain validate`:**

   ```sh
   airchain validate path/to/your-node.manifest.airchain.yaml
   airchain validate --quality path/to/your-node.manifest.airchain.yaml
   ```

   Any JSON Schema 2020-12 validator against
   `docs/spec/node-manifest.schema.json` gives the same schema result.

4. **Publish** to the registry with `airchain publish` (see the
   [tutorial, Step 9](./tutorial-build-your-first-node.md#step-9-publish-for-real)).
   Vendors publish their own manifests through the registry API; the
   airchain repository's `catalog/` holds only the open reference set.

5. **Make the publisher public**, if it is new. A new publisher is
   `private`, and others cannot see its nodes until its `visibility` is
   `public` (§6.2; the tutorial's Step 9 has the request).

---

## 8. Common Pitfalls

Pre-publish checklist. The "Common mistakes" callouts under §3 cover the
section-specific traps; this is the cross-cutting list.

### Schema basics

- [ ] `apiVersion` is `airchain.io/v1`. `kind` is `Node`.
- [ ] `metadata.name` matches `^[a-z][a-z0-9-]*$`. `metadata.version`
      is strict semver.
- [ ] `metadata.manifestVersion: "0.1"` (quoted).
- [ ] `metadata.publisher`, `metadata.ref` and `spec.role` are set, and
      `ref` is `<publisher>/<name>`.
- [ ] `spec.provisioning` has `type: container` and an `image`.
- [ ] Every port has a unique `id` and a `media.type` from the closed
      set; every vendor type declares `flowType` and
      `requiresSdkExtension`.
- [ ] Every numeric `config` has a `range`. Every enum has `values`.
- [ ] No unknown keys anywhere; vendor notes are `x-<vendor>-<key>`.

### Role / shape consistency

- [ ] Every node declares `integrations.mxl` with `role` (array) and
      `flowTypes`.
- [ ] `role: source` → at least one output port; input ports only for a
      return feed, such as the programme sent back to a remote guest.
- [ ] `role: generator` → at least one output port and no input port.
- [ ] `role: transform` → at least one input port and at least one
      output port.
- [ ] `role: sink` → at least one input port and no output port.
- [ ] Every container the node runs is listed: the main one in
      `spec.provisioning.image`, the rest in `spec.provisioning.sidecars[]`.
- [ ] Every outside service the node calls is in
      `spec.externalServices[]`.
- [ ] `integrations.nmos.is12.supported: true` → paired with
      `is12.controlBlocks[]`.
- [ ] `integrations.nmos.endpoint.port` is the port the node serves
      its NMOS Node API and Connection API on.
- [ ] The node exposes a Sender for each output port and a Receiver for
      each input port, and reads or writes a flow only while that
      Receiver or Sender is active.
- [ ] Every IS-04 Sender and Receiver for an MXL flow carries the
      `urn:x-nmos:tag:grouphint/v1.0` tag, and the role in its first
      value is its port id.
- [ ] A GUI the node serves is declared in `spec.operatorSurface.gui`
      and uses relative URLs.
- [ ] A node with settings declares `spec.settingsEndpoint`, and reads
      or writes no flow until its first successful `PUT`.
- [ ] Every port the node listens on for media or signalling from
      outside the platform is in `spec.listeners[]`, and no setting
      carries a listening port.
- [ ] Every directory the node needs is in `spec.storage[]`, and every
      setting that holds a file path names a location under a declared
      `mountPath`.

### MXL

- [ ] No `mxl_domain_path`, flow id or flow label in `spec.config`.
- [ ] `integrations.mxl.domain.env` names the variable the node reads its
      Domain from.

### Honesty

- [ ] Every metric in `spec.health.metrics[]` is actually emitted.
- [ ] Every probe endpoint actually responds 200.
- [ ] The settings endpoint answers `GET` and `PUT` as declared, and a
      refused `PUT` applies nothing.
- [ ] Comments at the top of the file flag *gaps* between the manifest
      and the binary.

### Licensing

- [ ] `metadata.license.kind` is one of `free`, `commercial`,
      `unspecified` when the object form is used;
      `metadata.license.summary` is ≤200 chars; `terms_url` parses as a
      URI reference.
- [ ] `spec.license.entitlement` carries no secret location (the
      platform keeps the secret); `model: dsl` has `dsl.controlPlane`
      and `dsl.app`.
- [ ] `metadata.image.ref`, when present, is
      `<publisher>/<name>:<version>`.

### Quality gates (publish-time)

A registry layers a small set of **quality gates** on top of
the schema (§6.1). See [`registry-api.md` §10](../spec/registry-api.md#10-publish-time-quality-gates)
for the full table; the fast pre-flight is `airchain validate --quality
<file>` (or `airchain publish --dry-run`).

- [ ] `metadata.description` is ≥ 80 characters of real prose, not a stub.
- [ ] `spec.ui.displayName` is a human-readable label, and says more
      than `metadata.name` does. The slug itself is rejected as
      `displayName_trivial`.
- [ ] `metadata.license` is set in the object form
      (`{kind: free | commercial | unspecified, ...}`). Bare SPDX strings
      pass with a `license_string_form` warning.
- [ ] When `metadata.license.kind` is `commercial`, `metadata.license.contact`
      is a non-empty email or URL.
- [ ] `metadata.image.ref`, when set, has a semver-shaped tag — pin a
      concrete `:1.0.0`, never `:latest` / `:main` / `:edge`.
- [ ] If `spec.health` is present, it has at least one `probes`,
      `metrics` or `events` entry. (Absent `spec.health` is a warning, not an error.)
- [ ] Advisory warnings (don't block publish, but recommended): include
      `examples`, `metadata.homepage`, `metadata.tags`,
      `spec.ui.longDescription`, and `spec.health`.

### Don't

- **Don't declare features the spec does not define**: feedback loops,
  dynamic topology, conditional routing, runtime-resolved parameter
  binding. Sub-chains are graph documents of their own (airchain-spec.md
  Part 9), not something a node manifest declares.
- **Don't invent new core fields.** Use the `x-<vendor>-*` extension
  namespace; a runtime's own fields live under its vendor prefix.
- **Don't embed manifest content inside an airchain file.** Manifests
  are resolved via the registry at load time. Inlining is forbidden
  by [airchain-spec.md Part 1](../spec/airchain-spec.md#part-1-node-manifest-reference).

---

## Where to go next

- **Hands-on**: walk through
  [Tutorial: Build Your First Node](./tutorial-build-your-first-node.md).
- **Looking up a field**: jump to the
  [Field Reference](../spec/reference.md).
- **Authoritative spec**: read
  [Node Manifest](../spec/node-manifest.md) (Draft 0.1, unreleased) and
  the companion [JSON Schema](../spec/node-manifest.schema.json).
- **Putting a node in a flow**: an airchain file names nodes by ref and
  connects them. Read
  [`quickstart.airchain`](../../catalog/example/quickstart.airchain) in
  the open reference set, and
  [Airchain Specification](../spec/airchain-spec.md) Part 2. An airchain
  is published to a registry, found there and pulled from it, as a node
  manifest is.
