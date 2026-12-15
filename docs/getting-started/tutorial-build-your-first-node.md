# Tutorial: Build Your First Node

Time: ~15 minutes.

This tutorial takes a reader from "I have a media service" to "I have a
published manifest." We build a `loudness-monitor` sink node that
reports BS.1770 LUFS values, then walk through the real publish flow
against a registry. The examples use the public registry at
`airchain.live`, the CLI's default; point the CLI at another with
`--registry` or `AIRCHAIN_REGISTRY_URL`. Any registry that implements
the [registry API](../spec/registry-api.md) works the same way.

Two reference manifests are worth keeping open alongside:

- **[`example/file-record`](../../catalog/example/file-record.manifest.airchain.yaml)**:
  the recorder in the open reference set. It is a sink, like the node
  this tutorial builds, and openly licensed. Step 0 walks through it.
- **[`test-pattern`](../spec/examples/test-pattern.node.airchain.yaml)**:
  the worked example of the specification
  ([node-manifest.md §11](../spec/node-manifest.md#11-worked-example)).
  It is the test pattern of the open reference set. Step 8 reads it
  beside your manifest.

**Prerequisites:**

- A media service that consumes audio and reports loudness numbers. The
  fictional binary `loudness-monitor` is assumed to read from MXL,
  measure BS.1770 momentary / short-term / integrated LUFS, and surface
  those numbers as JSON fields under `GET /metrics`. It serves HTTP on
  port 8080, and takes its settings there too, at `/settings` (Step 4).
  Its NMOS Node API and Connection API are on the same port, under
  `/x-nmos/` (Step 5).
- A text editor.
- The `airchain` CLI installed (`go install github.com/AirChainLive/airchain/cli/cmd/airchain@latest`
  or build from source). Step 7 uses `airchain validate --quality` and
  `airchain publish --dry-run` directly.

**Read first (5 min):**
[Node Authoring Guide §1–§3](./node-authoring-guide.md#1-what-is-a-node-manifest).
The tutorial assumes you know the manifest's overall shape. The
authoritative text is [`node-manifest.md`](../spec/node-manifest.md)
(Draft 0.1, unreleased) and its schema,
[`node-manifest.schema.json`](../spec/node-manifest.schema.json).

---

## Step 0: Read a reference node

Before writing your own, open
[`catalog/example/file-record.manifest.airchain.yaml`](../../catalog/example/file-record.manifest.airchain.yaml).

The open reference set exists for two reasons:

1. Anyone browsing a public registry anonymously can see a real manifest
   entry without needing an account. Every node under the publisher slug
   `example` is `metadata.license.kind: free`.
2. New authors writing their first node have a complete example to copy.

Note in particular:

- `metadata.license.kind: free` declares licensing posture (anyone may
  use it without an agreement). The `terms_url` points at the licence text.
- `metadata.image.ref` is `<publisher>/<node>:<semver>`, pinned at a
  concrete version. The `image_ref_mutable_tag` quality gate (§10 of the
  registry API spec) would reject `:latest`.
- `metadata.description` is full prose, not a stub. The
  `description_too_short` quality gate enforces this at publish time.
- `spec.ui.displayName` is distinct from the slug. The
  `displayName_trivial` quality gate rejects a Title-cased copy of the
  slug.
- `spec.settingsEndpoint` says where a platform pushes the recorder's
  settings, and `spec.storage` declares the directory it records into.
  Your node gets a settings endpoint in Step 4. It reads and writes no
  files, so it declares no storage.

When you build your own, treat it as the template for identity, ports,
settings and storage. It declares no `spec.health`, because its image
serves no probe and no metric, and `airchain validate --quality` gives
it the warning `no_health_block` for that. Your node reports its
readings as health metrics, so it declares the block (Step 6).

---

## Step 1: Identify the role

Before writing YAML, decide what *kind* of node this is. `spec.role` is
required and takes one of four values:

| Role | Behavior |
|---|---|
| `source` | Brings media into MXL from outside; MUST declare at least one output port, and MAY declare input ports that carry a return feed out through the crossing. |
| `generator` | Creates content itself, with no input and no media from outside; MUST declare at least one output port and no input port. |
| `transform` | Reads flows and writes flows derived from them, whatever the output carries; MUST declare at least one input port and at least one output port. |
| `sink` | Reads flows and writes none; MUST declare at least one input port and no output port. |

The rules are normative in
[node-manifest.md §1.1](../spec/node-manifest.md#11-roles).

The `loudness-monitor` consumes one audio flow and emits LUFS numbers
as health metrics. It reads a flow and writes none. That is a **sink**:
a meter that reports only through `spec.health`.

Start the manifest:

```yaml
apiVersion: airchain.io/v1
kind: Node

metadata:
  name: loudness-monitor
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/loudness-monitor
  license:
    kind: free
    summary: "Apache-2.0. Anyone may pull and run."
    terms_url: https://www.apache.org/licenses/LICENSE-2.0
  image:
    ref: acme/loudness-monitor:1.0.0
  description: >
    BS.1770 loudness monitor. Reads one MXL audio flow and reports
    momentary, short-term and integrated loudness as health metrics.
  tags: [audio, loudness, bs1770, r128]

spec:
  role: sink

  ui:
    displayName: Loudness Monitor (BS.1770)
    shortDescription: Measures programme loudness on one MXL audio flow.
    longDescription: |
      Reads one MXL audio flow and reports BS.1770-4 momentary,
      short-term and integrated loudness as health metrics, with events
      for silence and drift from the target.

  provisioning:
    type: container
    image: ghcr.io/example/loudness-monitor:1.0.0
    platforms: [linux/amd64]
```

Why each field:

- `manifestVersion: "0.1"` is required and is the only legal value while
  the spec is unreleased. A runtime rejects anything else.
- `publisher: acme` is the registry namespace and is required. For a
  real node, use your org slug. `ref` is required and MUST equal
  `<publisher>/<name>`.
- `metadata.license.kind: free` declares the licensing posture: anyone may
  use this node without an agreement. Use `commercial` if use needs an
  agreement with you. **Distinct from `spec.license`** (the run-time
  entitlement), which is set in Step 6.
- `spec.ui.displayName` is the human-readable label the registry and
  editors show. It is distinct from the slug: the `displayName_trivial`
  quality gate (Step 7) rejects a missing label or a copy of the slug.
- `metadata.image.ref` is the canonical image reference a registry's OCI
  proxy resolves; `spec.provisioning.image` is the wire reference the
  runtime pulls. The two may differ.

This starter does not validate yet: a sink must declare an input port,
which Step 2 adds, and every node must declare `spec.integrations.mxl`,
which Step 5 adds.

---

## Step 2: Declare the input

The node consumes one audio MXL flow. That is exactly one input port,
typed `audio/float32` (the MXL audio format: 32-bit float PCM,
interleaved, as registered with AMWA for MXL), with the constraints the
binary actually accepts.

```yaml
spec:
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

Why:

- `required: true` because the monitor cannot do anything useful
  without audio. Validators will refuse to start an airchain that does
  not wire `audio_in`.
- `maxConnections: 1` because the BS.1770 measurement only operates on
  a single source. Editors will refuse to wire a second connection.
- `constraints` mirror the implementation's actual capacity. There is no
  bit-depth constraint: the type string fixes the sample format, and an
  exact bit depth, if you need one, lives in `media.flowDefinition.bit_depth`.
- The `media.type` is `audio/float32` because that is what an MXL
  audio flow carries; any L24 or L16 conversion happens at the
  facility edge (ST 2110-30, AES67), never between nodes. Declare the
  type the node reads on MXL, not an internal processing type.
- `media.flowType` is omitted: for a registered type it is derived
  (`audio`).

---

## Step 3: Declare the output

The node writes no flow: it does not re-emit the audio downstream and
has no data or event output. Its observations land in
`spec.health.metrics` (Step 6).

```yaml
spec:
  outputs: []
```

That is correct. An empty array is valid, and so is leaving `outputs`
out.

A variation: a metering node can declare an output port, to pass the
audio on or to write its readings as a data flow. A node that writes a
flow derived from what it reads is a `transform`, not a `sink`, so its
`spec.role` changes with it. For this tutorial, keep `outputs: []`.

> A `sink` MUST declare at least one input port and no output port.
> — [node-manifest.md §1.1](../spec/node-manifest.md#11-roles)

The input from Step 2 and the empty `outputs` satisfy the rule.

---

## Step 4: Write the config block

The operator-facing knobs are:

- The target LUFS value (the headline R128 number to converge toward,
  even though this monitor only *measures* — operators want the target
  visible to flag drift).
- The integration window in seconds.

A node that has settings also says where a platform pushes them:
`spec.settingsEndpoint`.

```yaml
spec:
  settingsEndpoint:
    port: 8080
    path: /settings

  config:
    - id: target_lufs
      displayName: Target LUFS
      description: >
        The reference loudness for drift detection. Common values:
        -23 (EBU R128), -24 (ATSC A/85), -16 (streaming).
      type: number
      default: -23.0
      range: [-36, -10]
      unit: LUFS

    - id: integration_window_seconds
      displayName: Integration Window
      description: >
        Sliding window over which integrated loudness is computed.
        0 = no upper bound (re-integrate from samples_processed=0).
      type: integer
      default: 0
      range: [0, 3600]
      unit: seconds
```

Notes on the choices:

- **Settings are pushed over HTTP.** The platform sends `PUT /settings`
  on port 8080 with a JSON object keyed by setting id, so a change of
  value does not restart the container. The binary answers `200` with
  the values in force, or `422` with
  `{ "errors": { "<id>": "<reason>" } }` when it refuses a value, and
  then applies none of the request. `GET /settings` answers with the
  values in force. At start the binary applies no settings and reads no
  flow until its first successful `PUT`, which carries the complete set:
  the chain file's values, and the defaults below for the rest. The
  schema requires `settingsEndpoint` as soon as `config` has one entry.
  The full rules are in
  [node-manifest.md §8.2](../spec/node-manifest.md#82-specconfig-and-specsettingsendpoint).
- **Both settings apply at once.** Neither is marked
  `requiresRestart`, so a new target or window takes effect with no
  restart. A setting the binary could only read at start would carry
  `requiresRestart: true`.
- **No MXL plumbing in config.** A manifest never carries a Domain path
  or a flow id, including in `spec.config`
  ([node-manifest.md §3](../spec/node-manifest.md#3-a-node-is-an-mxl-node)).
  The runtime hands the node its Domain through an environment variable
  and stages its flow ids over IS-05 (Step 5). Parameters like
  `mxl_domain_path` or `mxl_audio_in_flow_id` MUST NOT be declared.
- **Every numeric has a `range`.** Without one, editors render an
  unbounded text field and operators type garbage. `target_lufs`
  ranges over the practical broadcast range (-36 to -10 LUFS).
- **Every parameter has a `displayName`.** Editors fall back to the
  `id` when missing.
- **`unit` is set wherever it applies.** `LUFS`, `seconds`. The editor
  uses this to render suffix labels.

Resist the temptation to declare every config the binary accepts. The
convention is to expose what an *operator* should be able to change.
Internal debug toggles belong in the binary's own config file.

---

## Step 5: Declare MXL and NMOS

The manifest tells the runtime and the registry how the node uses MXL and
where it serves its NMOS APIs. Every node goes live over NMOS: the
runtime pushes the settings, then stages the Domain and a flow id on
each Sender and Receiver over IS-05 and activates it. The node reads or
writes a flow only while that Receiver or Sender is active.

```yaml
spec:
  config:
    # ... target_lufs, integration_window_seconds from Step 4 ...

    - id: node_label
      displayName: Node Label
      type: string
      default: "Loudness Monitor"

  integrations:
    mxl:
      version: ">=1.1.0 <2.0.0"
      role: [reader]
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
```

Walk-through:

- `integrations.mxl` is required on every node, whatever its role.
  `role` is an array (`[reader]` because this node only consumes from
  MXL), and `flowTypes` lists the flow types it touches.
- `domain.env: MXL_DOMAIN` names the environment variable through which
  the runtime hands the node its Domain path. The node MUST NOT assume a
  path.
- `integrations.nmos` is required on every node. `endpoint.port: 8080`
  is where the binary serves its NMOS Node API and Connection API, the
  port of its settings endpoint.
- `is04` and `is05` give the versions the node implements. BCP-007-03,
  which every node implements, needs IS-04 v1.3 and IS-05 v1.2 or
  higher. The binary exposes one Receiver for `audio_in`, with BCP-004-01
  Receiver Capabilities, and gives it the group hint
  `urn:x-nmos:tag:grouphint/v1.0` with the value
  `loudness-monitor:audio_in`. The role `audio_in` tells a platform
  which input the Receiver is. It reads the flow only while that
  Receiver is active
  ([node-manifest.md §6](../spec/node-manifest.md#6-nmos-going-live-and-activation)).
- `is07`, `is08` and `is11` are left out: each is present only when the
  node supports that interface. `bcp008` is left out too, since the
  binary implements no BCP-008 status monitor.
- `is12: { supported: false }` is an explicit "no live property control
  today." Set this honestly. A later release of the node can flip it and
  add `is12.controlBlocks` binding live properties to config parameters.
- `standards` is informational. It tells the registry "this node
  implements BS.1770-4 and R 128." Search uses it.

---

## Step 6: Declare health metrics and entitlement

This is what the monitor is *for*. Every observation it emits goes
here.

The fictional binary surfaces metrics as JSON fields under
`GET /metrics`. That is not Prometheus, so each metric declares a
`source` with `transport: json-field` and a locator of the form
`<METHOD> <path> <dotted.field>`:

```yaml
spec:
  health:
    probes:
      - kind: liveness
        type: http
        path: /metrics
        port: 8080
        intervalSeconds: 5
      - kind: readiness
        type: http
        path: /metrics
        port: 8080
        intervalSeconds: 5

    metrics:
      - id: integrated_lufs
        type: gauge
        unit: LUFS
        description: >
          Integrated (gated long-term) loudness over the integration
          window. The headline R128 number. -70 LUFS is the
          "no signal" sentinel.
        source: { transport: json-field, locator: "GET /metrics integrated_lufs" }

      - id: short_term_lufs
        type: gauge
        unit: LUFS
        description: 3-second sliding-window short-term loudness.
        source: { transport: json-field, locator: "GET /metrics short_term_lufs" }

      - id: momentary_lufs
        type: gauge
        unit: LUFS
        description: 400 ms sliding-window momentary loudness.
        source: { transport: json-field, locator: "GET /metrics momentary_lufs" }

      - id: samples_processed
        type: counter
        description: Total audio samples consumed by the metering loop.
        source: { transport: json-field, locator: "GET /metrics samples_processed" }

    events:
      - id: silence_detected
        severity: info
        description: >
          Integrated loudness reads -70 LUFS — input audio is silent
          or below the BS.1770 absolute gating sentinel.
      - id: target_drift
        severity: warning
        description: >
          Integrated loudness has drifted more than 1 LU from
          target_lufs over the last integration window.

  license:
    entitlement:
      model: none
```

Walk-through:

- **Probes** declare `kind` (`liveness`, `readiness` or `startup`) and
  `type`. An `http` probe needs `path` and `port`. They point at
  `/metrics` because the binary serves both liveness and metrics on the
  same endpoint. Match reality. If the binary served a separate
  `/healthz`, declare that path here.
- **Metric types**: `integrated_lufs`, `short_term_lufs`,
  `momentary_lufs` are gauges (current value, can go up or down).
  `samples_processed` is a counter (monotonic increase, resets only
  on restart).
- **`source`**: absent means Prometheus with the metric `id` as the
  metric name. Here every metric is a JSON field, so every metric says so.
- **Events** are advisory; the runtime can route them to the alerting
  system. Severity is `info`, `warning`, or `critical`.
- **`spec.license.entitlement.model: none`** says the node needs no
  run-time entitlement. (Omitting `spec.license` means the same.) A
  commercial node would use `byol` or `dsl` instead; see the
  [Node Authoring Guide §3.6](./node-authoring-guide.md#36-speclicense--run-time-entitlement).

The node writes no flow, so this block is its whole report: a runtime
collects the readings from `spec.health.metrics`.

The full Step-1-through-Step-6 manifest:

```yaml
apiVersion: airchain.io/v1
kind: Node

metadata:
  name: loudness-monitor
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: acme
  ref: acme/loudness-monitor
  license:
    kind: free
    summary: "Apache-2.0. Anyone may pull and run."
    terms_url: https://www.apache.org/licenses/LICENSE-2.0
  image:
    ref: acme/loudness-monitor:1.0.0
  description: >
    BS.1770 loudness monitor. Reads one MXL audio flow and reports
    momentary, short-term and integrated loudness as health metrics.
  tags: [audio, loudness, bs1770, r128]

spec:
  role: sink

  ui:
    displayName: Loudness Monitor (BS.1770)
    shortDescription: Measures programme loudness on one MXL audio flow.
    longDescription: |
      Reads one MXL audio flow and reports BS.1770-4 momentary,
      short-term and integrated loudness as health metrics, with events
      for silence and drift from the target.

  provisioning:
    type: container
    image: ghcr.io/example/loudness-monitor:1.0.0
    platforms: [linux/amd64]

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

  outputs: []

  settingsEndpoint:
    port: 8080
    path: /settings

  config:
    - id: target_lufs
      displayName: Target LUFS
      type: number
      default: -23.0
      range: [-36, -10]
      unit: LUFS
    - id: integration_window_seconds
      displayName: Integration Window
      type: integer
      default: 0
      range: [0, 3600]
      unit: seconds
    - id: node_label
      displayName: Node Label
      type: string
      default: "Loudness Monitor"

  health:
    probes:
      - kind: liveness
        type: http
        path: /metrics
        port: 8080
        intervalSeconds: 5
      - kind: readiness
        type: http
        path: /metrics
        port: 8080
        intervalSeconds: 5
    metrics:
      - id: integrated_lufs
        type: gauge
        unit: LUFS
        source: { transport: json-field, locator: "GET /metrics integrated_lufs" }
      - id: short_term_lufs
        type: gauge
        unit: LUFS
        source: { transport: json-field, locator: "GET /metrics short_term_lufs" }
      - id: momentary_lufs
        type: gauge
        unit: LUFS
        source: { transport: json-field, locator: "GET /metrics momentary_lufs" }
      - id: samples_processed
        type: counter
        source: { transport: json-field, locator: "GET /metrics samples_processed" }
    events:
      - id: silence_detected
        severity: info
      - id: target_drift
        severity: warning

  integrations:
    mxl:
      version: ">=1.1.0 <2.0.0"
      role: [reader]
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

  license:
    entitlement:
      model: none
```

Save this as `loudness-monitor.manifest.airchain.yaml`.

---

## Step 7: Validate locally

Run the schema validator first:

```sh
$ airchain validate loudness-monitor.manifest.airchain.yaml

✓ valid: loudness-monitor.manifest.airchain.yaml
```

If schema validation passes, run the publish-time **quality gates** —
the same checks a registry applies on `POST /v1/.../versions`:

```sh
$ airchain validate --quality loudness-monitor.manifest.airchain.yaml

✓ valid: loudness-monitor.manifest.airchain.yaml
⚠ no_examples — examples block is missing or empty — recommended for new manifests
⚠ no_homepage_url — metadata.homepage missing — recommended so consumers can find docs / source
```

Warnings (`⚠`) don't block publish; errors (`✗`) do. Pass `--strict` to
treat warnings as errors. The full table of codes is in
[Node Authoring Guide §6.1](./node-authoring-guide.md#61-publish-time-quality-gates)
and [`registry-api.md` §10](../spec/registry-api.md#10-publish-time-quality-gates).

If the file fails schema validation, the validator prints each issue
with a line pointer. Common errors:

- `metadata.name: 'loudness_monitor' does not match '^[a-z][a-z0-9-]*$'`
  → kebab-case, not snake_case, in the manifest's `metadata.name`.
- `metadata.manifestVersion` is not `"0.1"` → quote it; an unquoted
  `0.1` is a YAML number.
- `spec.role: 'meter' is not one of [...]`
  → the role says what the node does with flows, not what it is called.
  A node that reads a flow and writes none is a `sink`.
- `spec: missing properties: 'settingsEndpoint'` → a node with
  `spec.config` entries declares where its settings are pushed (Step 4).
- `metadata: missing properties: 'ref'` → `metadata.ref` is required.
- An unknown key anywhere → every object is closed. Rename a vendor note
  to `x-<vendor>-<key>`, or remove it.

Common quality-gate failures:

- `description_too_short` — bump `metadata.description` to ≥ 80
  characters of real prose.
- `displayName_trivial` — set `spec.ui.displayName` to something more
  informative than a Title-cased copy of the slug.
- `image_ref_mutable_tag` — pin `metadata.image.ref` at a concrete
  semver, not `:latest`.

### Step 7b: Dry-run the publish

Before contacting the registry for real, see exactly what `airchain
publish` would send:

```sh
$ airchain publish --dry-run loudness-monitor.manifest.airchain.yaml

✓ valid: loudness-monitor.manifest.airchain.yaml
⚠ no_examples — examples block is missing or empty — recommended for new manifests
DRY RUN — would POST to https://airchain.live/api/v1/nodes/example/loudness-monitor/versions
  metadata.version: 1.0.0
  X-Airchain-Schema-Version: 0.1
```

Dry-run never touches the network; it's purely "what would I send."
Useful in CI to catch quality-gate failures before they reach the
registry.

---

## Step 8: What a fuller manifest adds

Open the worked example,
[`docs/spec/examples/test-pattern.node.airchain.yaml`](../spec/examples/test-pattern.node.airchain.yaml).
It is the test pattern of the open reference set: a generator, not a
sink, built on the sample test source of the MXL project. It shows
sections your tutorial manifest left out, and it leaves out what its
image does not do. A production meter would consider each of them.

### What the example leaves out

The example declares no `spec.health`. Its tool serves no probe and no
metric, so its manifest claims none. Your binary serves `/metrics`, so
your manifest declares it. Both declare `integrations.nmos`, as every
node does. A manifest states what the binary does.

### Settings that need a restart

Every setting of the example carries `requiresRestart: true`. Its tool
takes its values when it starts, so a change restarts the node, and its
flows stop and start again. Your two settings apply at once (Step 4).

### A flow definition on a port

A port may carry a `media.flowDefinition`: the IS-04 Flow template the
node writes or accepts, in the shape MXL's `flow_def.json` carries it
(`format`, `media_type`, and whatever else the node fixes, such as
`interlace_mode` or `bit_depth`). The example carries none: the raster
and the rate of its video flow are settings. A registry renders a
template, and a runtime may use it as the initial flow definition. Your
input port could declare the flow it accepts this way
([node-manifest.md §4.3](../spec/node-manifest.md#43-flowdefinition-the-is-04-flow-template)).

### A data or event output

A meter may publish its readings as a flow, not only as metrics. It
then writes a flow derived from what it reads, so its role is
`transform`, not `sink`.
Sporadic observations such as loudness readings belong on an MXL event
port (`event/x-<vendor>:<name>`, `flowType: event`), and a continuous
vendor payload on a data port with a vendor type that declares
`flowType` and `requiresSdkExtension`. Event flows arrive with MXL 1.2,
so a registry labels an event port as reserved until then. See
[`media-types.md`](../spec/media-types.md) and
[node-manifest.md §5](../spec/node-manifest.md#5-data-and-event-ports).

### Listeners and storage

Your meter listens on no port for media or signalling from outside the
platform, and keeps no files, so it declares neither of these. A node
that needs them declares them in its manifest:

- **`spec.listeners[]`** lists every port a container listens on for
  media or signalling from outside the platform, such as an SRT
  listener: `id`, `protocol` (`tcp` or `udp`), `port` and `description`.
  The platform maps an outside address and port to each one and shows
  them to the operator. A listening port is never a setting.
- **`spec.storage[]`** lists the directories the platform provides:
  `id`, `mountPath`, `access` (`read`, `write` or `read-write`) and
  `description`. The recorder from Step 0 declares `/recordings`, and
  its `output_file` setting names a file under that path.

See [Node Authoring Guide §3.11 and §3.12](./node-authoring-guide.md#311-speclisteners--the-ports-the-node-listens-on).

### `spec.resources`, `spec.lifecycle` and `examples[]`

The example declares CPU and memory requests, typical startup and
shutdown times, and the signal it stops on. A node that has a JT-DMF
CRM manifest carries its body under `resources.crm`
([node-manifest.md §8.5](../spec/node-manifest.md#85-specresources)).

The example sets `metadata.homepage`, which clears the
`no_homepage_url` warning from Step 7. Neither manifest has an
`examples[]` entry, so both get the `no_examples` warning. An entry is
a name and a set of values keyed by setting id
([`reference.md`](../spec/reference.md)).

### `spec.ui`, `spec.actions`, `spec.preview`

`spec.ui` is how the registry and editor render the node: display name,
short and long descriptions, icon, categories, tags, colour, badge, and
a grouped config layout. Your tutorial manifest sets the display name and
descriptions; add an icon, categories and a config layout before you
publish, as the example does. `spec.actions` declares operator actions
(a "Reset Meter" action is the obvious one for this node). Actions are part of the
node's operator surface, what an operator uses while the node runs;
declaring them lets a platform render them. A node that serves its own
web GUI declares it in `spec.operatorSurface.gui`
([Node Authoring Guide §3.10](./node-authoring-guide.md#310-specoperatorsurface--the-operator-surface)).
Declare `spec.preview` only when the binary really serves a preview
stream. Field tables for `spec.ui`, `spec.actions` and `spec.preview`
are in [`reference.md`](../spec/reference.md).

### Front-loaded surprises

When you author a manifest for a real binary, start the file with
comments calling out gaps between the manifest and what the binary does
today:

```yaml
# Surprises flagged during authoring:
#   - JSON-field metrics: momentary_lufs, short_term_lufs, ...
#   - No IS-12 today even though target_lufs is a prime candidate ...
#   - No preview today ...
```

When you submit a real node, lead with honest gaps. Reviewers spot them
faster than they would in the diff.

---

## What you now have

A working manifest that:

- Declares a `role: sink` node with one MXL audio input and no output.
- Exposes operator-tunable target LUFS and integration window, and no
  MXL plumbing.
- Takes its settings over its settings endpoint, with no restart when a
  value changes.
- Reports four LUFS / counter metrics with `source.transport: json-field`.
- Speaks NMOS IS-04 + IS-05 and declares its MXL use and Domain variable.
- Is licensed Apache-2.0 with no run-time entitlement.
- Validates against [`node-manifest.schema.json`](../spec/node-manifest.schema.json).

## Step 9: Publish for real

Once your manifest passes schema + quality gates, publish it:

1. **Get a Personal Access Token (PAT).** Sign in to your registry,
   create a token with the `publish:write` scope, and run
   `airchain login --registry <registry URL>`, which stores it in
   `~/.config/airchain/credentials.toml`. (On airchain.live you sign in
   with GitHub and create the token under `/profile/tokens`; the
   plaintext is shown once.)

2. **Replace `example` with your publisher slug** in `metadata.publisher`,
   `metadata.ref`, `metadata.image.ref`, and any reference inside
   `spec.provisioning.image`. Pin `metadata.image.ref` at a concrete
   semver — never `:latest`.

3. **Publish:**

   ```sh
   $ airchain publish loudness-monitor.manifest.airchain.yaml

   ⚠ no_examples — examples block is missing or empty — recommended for new manifests
   publishing <publisher>/loudness-monitor@1.0.0 to https://airchain.live ...
   ✓ published <publisher>/loudness-monitor@1.0.0
     manifest: https://airchain.live/api/v1/nodes/<publisher>/loudness-monitor@1.0.0/manifest.yaml
     digest:   sha256:…
     page:     https://airchain.live/nodes/<publisher>/loudness-monitor
   ```

   On a 422 (`QUALITY_GATE_FAILED`) the CLI surfaces the failing
   gates from the server and exits non-zero. On a 409 (version
   collision) bump `metadata.version` and retry.

4. **Make your publisher public.** A new publisher is `private`: only its
   members, and the people it gave access, can see its nodes.
   Everyone else gets a 404 until you set the publisher's `visibility`
   to `public`
   ([`registry-api.md` §5.6](../spec/registry-api.md#56-update-a-publisher)).
   You need the `admin` or `owner` role on the publisher and a token with
   the `org:admin` scope:

   ```sh
   $ curl -X PATCH https://airchain.live/api/v1/publishers/<publisher> \
       -H "Authorization: Bearer $PAT" \
       -H "Content-Type: application/json" \
       -d '{"visibility": "public"}'
   ```

   The setting belongs to the publisher, not to one node, so you set it
   once.

### What you see on the registry after publish

On airchain.live (other registries have their own pages), your
published node lands on three surfaces. The detail page and the manifest
viewer are open to everyone once your publisher is public:

- **Public detail page** at `/media-functions/<publisher>/loudness-monitor` —
  shows `spec.ui.displayName`, the rendered long description, the
  licence badge (`free`/`commercial`/`unspecified`) computed from
  `metadata.license.kind`, the publisher's badge (Verified or
  Enterprise; a community publisher shows none), and the version
  history.
- **Publisher manage page** at `/publishers/<publisher>/manage` —
  the Nodes tab lists every node under the publisher with their
  latest version and a per-version "Yank" button. A yank takes a
  version out of range resolution (`^1.0.0`, `@latest`); an exact pin
  still fetches it, so chains deployed against it keep working
  ([`registry-api.md` §5.3](../spec/registry-api.md#53-yank-a-version)).
  A yanked version can be deleted through the API; an exact pin to a
  deleted version answers `410 VERSION_DELETED`.
  A yank is not a deprecation: to retire a node, publish a newer
  version that carries `metadata.deprecated`.
- **Per-version manifest viewer** at
  `/media-functions/<publisher>/loudness-monitor?version=1.0.0` — syntax-
  highlighted YAML viewer, raw `manifest.yaml` link, sha256.

The licence fields you set drive what the public detail page renders:

- `kind: free` → "Free" badge.
- `kind: commercial` → "Commercial" badge with `terms_url` and
  `contact` rendered as actionable links. Publishing a commercial node
  requires a verified publisher.
- `kind: unspecified` → treated as `commercial`, with a warning banner.

The badge does not decide who can download the image. The node's
`downloads` setting does: it starts as `public` for this node, because
its kind is `free`, and as `restricted` for a node of any other kind. You
change it with `PATCH /v1/nodes/<publisher>/<name>`
([`registry-api.md` §5.2](../spec/registry-api.md#52-update-node-metadata)).

### Cross-references

- For the licensing options summarized above, see
  [Node Authoring Guide §3.7](./node-authoring-guide.md#37-metadatalicense--licensing-posture).
- For the publisher tier badge logic, see
  [Node Authoring Guide §6.2](./node-authoring-guide.md#62-publisher-tiers--verification).
- For the OCI proxy behavior described above, see
  [`registry-api.md` §12](../spec/registry-api.md#12-oci-distribution-spec-v2-proxy).

---

## Where to go next

- **More detail on each section**:
  [Node Authoring Guide](./node-authoring-guide.md).
- **Quick lookup**:
  [Field Reference](../spec/reference.md).
- **The spec**:
  [`docs/spec/node-manifest.md`](../spec/node-manifest.md) (Draft 0.1,
  unreleased) and
  [`node-manifest.schema.json`](../spec/node-manifest.schema.json).
- **Browse real manifests**: the open reference set under
  [`catalog/example/`](../../catalog/example/), the worked examples
  in [`docs/spec/examples/`](../spec/examples/), and every vendor's
  published nodes on the registry.
- **Put a node in a flow**: an airchain file names nodes by ref and
  connects them. The open reference set holds two,
  [`quickstart.airchain`](../../catalog/example/quickstart.airchain) and
  [`file-playout.airchain`](../../catalog/example/file-playout.airchain).
  An airchain is published to a registry, found there and pulled from
  it, as a node manifest is
  ([`airchain-spec.md`](../spec/airchain-spec.md) Part 2, "Sharing an
  airchain").
