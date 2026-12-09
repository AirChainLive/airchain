# Tutorial: Build Your First Node

Time: ~15 minutes.

This tutorial takes a reader from "I have a media service" to "I have a
published manifest." We build a `loudness-monitor` analyzer node that
reports BS.1770 LUFS values, then walk through the real publish flow on
`airchain.live`.

Two reference manifests are worth keeping open alongside:

- **[`mxl-examples/hello-broadcast`](../../catalog/mxl-examples/hello-broadcast.manifest.airchain.yaml)**
  — the canonical "first node" reference in the open reference set.
  Tiny and openly licensed. Step 0 walks through it.
- **[`test-pattern`](../spec/examples/test-pattern.node.airchain.yaml)**
  — the canonical worked example in `docs/spec/examples/`, with every
  section of the manifest populated. Step 8 uses it to show what a
  fuller manifest adds.

**Prerequisites:**

- A media service that consumes audio and reports loudness numbers. The
  fictional binary `loudness-monitor` is assumed to read from MXL,
  measure BS.1770 momentary / short-term / integrated LUFS, and surface
  those numbers as JSON fields under `GET /metrics`.
- A text editor.
- The `airchain` CLI installed (`go install github.com/AirChainLive/airchain/cli@latest`
  or build from source). Step 7 uses `airchain validate --quality` and
  `airchain publish --dry-run` directly.

**Read first (5 min):**
[Node Authoring Guide §1–§3](./node-authoring-guide.md#1-what-is-a-node-manifest).
The tutorial assumes you know the manifest's overall shape. The
authoritative text is [`node-manifest.md`](../spec/node-manifest.md)
(Draft 0.1, unreleased) and its schema,
[`node-manifest.schema.json`](../spec/node-manifest.schema.json).

---

## Step 0: Read the canonical first node

Before writing your own, open
[`catalog/mxl-examples/hello-broadcast.manifest.airchain.yaml`](../../catalog/mxl-examples/hello-broadcast.manifest.airchain.yaml).

It exists for two reasons:

1. Anyone browsing airchain.live anonymously can see a real manifest
   entry without needing a license token. The publisher slug is
   `mxl-examples` precisely because every node under it is
   `metadata.license.kind: free`.
2. New authors writing their first node have a complete example to copy.

Note in particular:

- `metadata.license.kind: free` declares licensing posture (anyone may
  pull). The `terms_url` points at the licence text.
- `metadata.image.ref` is `<publisher>/<node>:<semver>`, pinned at a
  concrete version. The `image_ref_mutable_tag` quality gate (§10 of the
  registry API spec) would reject `:latest`.
- `metadata.description` is full prose, not a stub. The
  `description_too_short` quality gate enforces this at publish time.
- `spec.ui.displayName` is distinct from the slug. The
  `displayName_trivial` quality gate rejects a Title-cased copy of the
  slug.

When you build your own, treat it as the template: the shape it shows is
what the registry's quality gates expect.

---

## Step 1: Identify the role

Before writing YAML, decide what *kind* of node this is. `spec.role` is
required and takes one of six values:

| Role | Behavior |
|---|---|
| `source` | Produces media; expected to have zero media `inputs`. |
| `transform` | Consumes and produces media. |
| `sink` | Consumes media; expected to have zero media `outputs`. |
| `analyzer` | Consumes media; produces *observations* (metrics, events, or data/event outputs). |
| `control` | Drives other nodes via control messages. |
| `utility` | Doesn't fit the above. The only role that may omit `integrations.mxl`. |

The `loudness-monitor` consumes one audio flow and emits LUFS numbers
as health metrics. It does not transform the audio downstream. That is
the canonical **analyzer** shape.

Start the manifest:

```yaml
apiVersion: airchain.io/v1
kind: Node

metadata:
  name: loudness-monitor
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: example
  ref: example/loudness-monitor
  license:
    kind: free
    summary: "Apache-2.0. Anyone may pull and run."
    terms_url: https://www.apache.org/licenses/LICENSE-2.0
  image:
    ref: example/loudness-monitor:1.0.0
  description: >
    BS.1770 loudness monitor. Reads one MXL audio flow and reports
    momentary, short-term and integrated loudness as health metrics.
  tags: [audio, loudness, bs1770, r128]

spec:
  role: analyzer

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
- `publisher: example` is the registry namespace and is required. For a
  real node, use your org slug. `ref`, when present, MUST equal
  `<publisher>/<name>`.
- `metadata.license.kind: free` declares the licensing posture: anyone may
  pull and run this node. Use `commercial` if you require a license token
  or paid agreement. **Distinct from `spec.license`** (the run-time
  entitlement), which is set in Step 6.
- `spec.ui.displayName` is the human-readable label the registry and
  editors show. It is distinct from the slug: the `displayName_trivial`
  quality gate (Step 7) rejects a missing label or a copy of the slug.
- `metadata.image.ref` is the canonical image reference a registry's OCI
  proxy resolves; `spec.provisioning.image` is the wire reference the
  runtime pulls. The two may differ.

This starter does not validate yet: a non-`utility` node must declare
`spec.integrations.mxl`, which Step 5 adds.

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

- `required: true` because the analyzer cannot do anything useful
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

The node is a "pure sink" from the airchain graph's perspective: it does
not re-emit the audio downstream and has no data or event output. Its
observations land in `spec.health.metrics` (Step 6).

```yaml
spec:
  outputs: []
```

That is correct. An empty array is valid.

A small variation: a metering node can optionally pass the audio
through unchanged so downstream nodes can consume the metered audio, by
declaring an `audio_out` port. For this tutorial, keep `outputs: []`.
Pure sink is the simpler shape and lets the role rule apply cleanly.

> A `role: analyzer` node MUST declare at least one data or event output
> or at least one metric under `spec.health.metrics`.
> — [node-manifest.md §13](../spec/node-manifest.md#13-open-questions)

We satisfy the rule via the metrics in Step 6.

---

## Step 4: Write the config block

The operator-facing knobs are:

- The target LUFS value (the headline R128 number to converge toward,
  even though this monitor only *measures* — operators want the target
  visible to flag drift).
- The integration window in seconds.

```yaml
spec:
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

- **No MXL plumbing in config.** A manifest never carries a Domain path
  or a flow id, including in `spec.config`
  ([node-manifest.md §3](../spec/node-manifest.md#3-a-node-is-an-mxl-node)).
  The runtime hands the node its Domain through an environment variable
  (Step 5) and the flow ids it reads; the node derives the ids of flows
  it writes. Parameters like `mxl_domain_path` or `mxl_audio_in_flow_id`
  MUST NOT be declared.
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
which NMOS interfaces it speaks. The runtime handles registration and the
Domain; the manifest declares *that* they happen.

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
      supported: true
      is04: { version: ">=1.3" }
      is05: { version: ">=1.2" }
      is12: { supported: false }
      bcp00703: true
    standards:
      - ITU-R BS.1770-4
      - EBU R 128
```

Walk-through:

- `integrations.mxl` is required for every role except `utility`.
  `role` is an array (`[reader]` because this node only consumes from
  MXL), and `flowTypes` lists the flow types it touches.
- `domain.env: MXL_DOMAIN` names the environment variable through which
  the runtime hands the node its Domain path. The node MUST NOT assume a
  path.
- `is04` and `is05` say the node speaks discovery and connection
  management; BCP-007-03 needs IS-04 1.3 and IS-05 1.2 or later.
  `bcp00703: true` declares the MXL transport parameters.
- `is12: { supported: false }` is an explicit "no live property control
  today." Set this honestly. A later release of the node can flip it and
  add `is12.controlBlocks` binding live properties to config parameters.
- `standards` is informational. It tells the registry "this node
  implements BS.1770-4 and R 128." Search uses it.

---

## Step 6: Declare health metrics and entitlement

This is what an analyzer is *for*. Every observation the monitor emits
goes here.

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

This block satisfies the analyzer rule from Step 3 — the node has at
least one entry under `spec.health.metrics`.

The full Step-1-through-Step-6 manifest:

```yaml
apiVersion: airchain.io/v1
kind: Node

metadata:
  name: loudness-monitor
  version: 1.0.0
  manifestVersion: "0.1"
  publisher: example
  ref: example/loudness-monitor
  license:
    kind: free
    summary: "Apache-2.0. Anyone may pull and run."
    terms_url: https://www.apache.org/licenses/LICENSE-2.0
  image:
    ref: example/loudness-monitor:1.0.0
  description: >
    BS.1770 loudness monitor. Reads one MXL audio flow and reports
    momentary, short-term and integrated loudness as health metrics.
  tags: [audio, loudness, bs1770, r128]

spec:
  role: analyzer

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
      supported: true
      is04: { version: ">=1.3" }
      is05: { version: ">=1.2" }
      is12: { supported: false }
      bcp00703: true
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
the same checks airchain.live applies on `POST /v1/.../versions`:

```sh
$ airchain validate --quality loudness-monitor.manifest.airchain.yaml

✓ valid: loudness-monitor.manifest.airchain.yaml
⚠ no_examples — examples block is missing or empty — recommended for new manifests
⚠ no_homepage_url — metadata.homepage missing — recommended so consumers can find docs / source
```

Warnings (`⚠`) don't block publish; errors (`✗`) do. Pass `--strict` to
treat warnings as errors. The full table of codes is in
[Node Authoring Guide §6.4](./node-authoring-guide.md#64-publish-time-quality-gates)
and [`registry-api.md` §10](../spec/registry-api.md#10-publish-time-quality-gates-airchainlive).

If the file fails schema validation, the validator prints each issue
with a line pointer. Common errors:

- `metadata.name: 'loudness_monitor' does not match '^[a-z][a-z0-9-]*$'`
  → kebab-case, not snake_case, in the manifest's `metadata.name`.
- `metadata.manifestVersion` is not `"0.1"` → quote it; an unquoted
  `0.1` is a YAML number.
- `spec.role: 'analyser' is not one of [...]`
  → spelling. Use `analyzer` (American spelling), not `analyser`.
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

Open the canonical example,
[`docs/spec/examples/test-pattern.node.airchain.yaml`](../spec/examples/test-pattern.node.airchain.yaml).
It is a source rather than an analyzer, but it shows sections your
tutorial manifest left out. A production analyzer would consider the
same ones.

### A flow definition on each port

Each of its outputs carries a `media.flowDefinition`: the IS-04 Flow
template the node writes, in the shape MXL's `flow_def.json` carries it
(`format`, `media_type`, `grain_rate`, `sample_rate`, `channel_count`
and so on). A registry renders it; a runtime may use it as the initial
flow definition. Your input port could declare the flow it accepts the
same way.

### A data or event output

An analyzer may publish its readings as a flow, not only as metrics.
Sporadic observations such as loudness readings belong on an MXL event
port (`event/x-<vendor>:<name>`, `flowType: event`), and a continuous
vendor payload on a data port with a vendor type that declares
`flowType` and `requiresSdkExtension`. Event flows arrive with MXL 1.2,
so a registry labels an event port as reserved until then. See
[`media-types.md`](../spec/media-types.md) and
[node-manifest.md §5](../spec/node-manifest.md#5-data-and-event-ports).

### `spec.resources`, `spec.lifecycle` and `examples[]`

The example declares CPU and memory requests (and the JT-DMF CRM
manifest body under `resources.crm`), typical startup and shutdown
times, and one `examples[]` entry — which also clears the `no_examples`
quality warning from Step 7.

### `spec.ui`, `spec.actions`, `spec.preview`

`spec.ui` is how the registry and editor render the node: display name,
short and long descriptions, icon, categories, tags, colour, badge, and
a grouped config layout. Your tutorial manifest sets the display name and
descriptions; add an icon, categories and a config layout before you
publish. `spec.actions` declares operator buttons (a "Reset Meter"
action is the obvious one for this node); the dispatch wire protocol is
not yet specified, but declaring actions lets an editor render them.
Declare `spec.preview` only when the binary really serves a preview
stream. Field tables for all three are in
[`reference.md`](../spec/reference.md).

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

- Declares a `role: analyzer` node with one MXL audio input.
- Exposes operator-tunable target LUFS and integration window, and no
  MXL plumbing.
- Reports four LUFS / counter metrics with `source.transport: json-field`.
- Speaks NMOS IS-04 + IS-05 and declares its MXL use and Domain variable.
- Is licensed Apache-2.0 with no run-time entitlement.
- Validates against [`node-manifest.schema.json`](../spec/node-manifest.schema.json).

## Step 9: Publish for real

Once your manifest passes schema + quality gates, publish it:

1. **Get a Personal Access Token (PAT).** Sign in to airchain.live with
   GitHub, visit `/profile/tokens`, click "Create token", scope it to
   `publish:<your-publisher>`, copy the plaintext (shown ONCE) into
   `~/.config/airchain/credentials.toml` — or run `airchain login`,
   which opens a browser to do this for you and writes the credentials
   file automatically.

2. **Replace `example` with your publisher slug** in `metadata.publisher`,
   `metadata.ref`, `metadata.image.ref`, and any reference inside
   `spec.provisioning.image`. Pin `metadata.image.ref` at a concrete
   semver — never `:latest`.

3. **Publish:**

   ```sh
   $ airchain publish loudness-monitor.manifest.airchain.yaml

   ✓ valid: loudness-monitor.manifest.airchain.yaml
   ⚠ no_examples — examples block is missing or empty — recommended for new manifests
   ✓ published — https://airchain.live/nodes/<publisher>/loudness-monitor@1.0.0
   ```

   On a 422 (`QUALITY_GATE_FAILED`) the CLI surfaces the failing
   gates from the server and exits non-zero. On a 409 (version
   collision) bump `metadata.version` and retry.

### What you see on the dashboard after publish

Your published node lands on three surfaces of airchain.live:

- **Public detail page** at `/nodes/<publisher>/loudness-monitor` —
  shows `spec.ui.displayName`, the rendered long description, the
  license badge (`free`/`commercial`/`unspecified`) computed from
  `metadata.license.kind`, the publisher tier badge (community /
  Verified / Enterprise), and the version history.
- **Publisher manage page** at `/publishers/<publisher>/manage` —
  the Nodes tab lists every node under the publisher with their
  latest version and a per-version "Yank" button. Yanking marks a
  version as yanked; the manifest stays downloadable but the
  registry skips it for unpinned `<node>` resolution.
- **Per-version manifest viewer** at
  `/nodes/<publisher>/loudness-monitor?version=1.0.0` — syntax-
  highlighted YAML viewer, raw `manifest.yaml` link, sha256.

The license fields you set drive what the public detail page renders:

- `kind: free` → "Free" badge; OCI proxy allows anonymous pulls.
- `kind: commercial` → "Commercial" badge with `terms_url` and
  `contact` rendered as actionable links; OCI proxy gates pulls
  behind a license token.
- `kind: unspecified` → treated exactly like `commercial` (locked), with
  a warning banner.

### Cross-references

- For the licensing options summarized above, see
  [Node Authoring Guide §3.7](./node-authoring-guide.md#37-metadatalicense--licensing-posture).
- For the publisher tier badge logic, see
  [Node Authoring Guide §6.5](./node-authoring-guide.md#65-publisher-tiers--verification).
- For the OCI proxy behavior described above, see
  [`registry-api.md` §12](../spec/registry-api.md#12-oci-distribution-spec-v2-proxy-phase-3).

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
  [`catalog/mxl-examples/`](../../catalog/mxl-examples/), the worked examples
  in [`docs/spec/examples/`](../spec/examples/), and every vendor's
  published nodes on the registry.
