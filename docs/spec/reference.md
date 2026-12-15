# Node Manifest Field Reference

Field-by-field lookup for the **Node Manifest**, Draft 0.1 (unreleased).

This is **not** a spec rewrite. The authoritative documents are:

- Prose: [`node-manifest.md`](./node-manifest.md).
- Schema: [`node-manifest.schema.json`](./node-manifest.schema.json).
  Every table on this page is derived from it. Where a section intro names
  `$defs/<name>`, that is the schema definition the section describes.

The **airchain file** that instantiates nodes is
[`airchain-spec.md`](./airchain-spec.md), which is where open inputs,
sharing an airchain and the deprecated-ref rule (validation rule 12)
live.
Three sections near the end of this page cover the other documents that
reference nodes: the **sub-chain document**
([`subchain.schema.json`](./subchain.schema.json), airchain-spec Part 9),
the chain file's **`metadata`**, which carries the identity of a
published airchain (airchain-spec Part 2), and the chain-file entries
for **sub-chain instances** (airchain-spec Part 9).

`metadata.manifestVersion` is required and MUST be `"0.1"`; a runtime
rejects any other value. Every object is closed: a key the schema does not
name is rejected unless it matches the vendor-extension pattern
`x-<vendor>-<key>`.

The canonical worked example is
[`examples/test-pattern.node.airchain.yaml`](./examples/test-pattern.node.airchain.yaml).

This page is for someone who has read the
[Node Authoring Guide](../getting-started/node-authoring-guide.md) and
[Tutorial](../getting-started/tutorial-build-your-first-node.md) and
now needs a quick lookup.

**Conventions:**

- A "runtime" is the platform that imports and runs airchain files.
- "Required" means "required by the schema." Soft conventions (every
  numeric config *should* declare a `range`) are noted as "recommended."
- Type names match JSON Schema (`string`, `integer`, `number`, `boolean`,
  `array`, `object`). `enum` rows list the allowed values in the notes.
- Short example values are inline in backticks. Many come from the
  test-pattern example. It declares no health block and no `examples[]`,
  so the values shown for those are illustrative.
- "Closed" means `additionalProperties: false` plus the vendor-extension
  pattern `^x-[a-z0-9]+-[A-Za-z0-9_.-]+$` (for instance `x-acme-ring-size`).
  "Open" means unknown keys are allowed. The only open objects are the
  ones whose shape belongs to another specification: `media.flowDefinition`
  (IS-04 Flow), `resources.crm.requirements` / `reference_platform`
  (JT-DMF CRM), `spec.config[].items` (JSON Schema),
  `integrations.nmos.is12.controlBlocks[]` items (IS-12),
  `integrations.vendorRest` (OpenAPI) and `examples[].config`.

---

## Top-level shape

Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `apiVersion` | string | **yes** | Const `airchain.io/v1`. |
| `kind` | string | **yes** | Const `Node`. |
| `metadata` | object | **yes** | Identity. See `metadata.*`. |
| `spec` | object | **yes** | Node specification. See `spec.*`. |
| `examples` | array of object | optional | Worked configuration examples, rendered by registries and read by the `no_examples` quality gate. See `examples[]`. |
| `x-<vendor>-<key>` | any | optional | Vendor extension; opaque to validators. See Extension namespace. |

---

## `metadata.*`

`$defs/metadata`. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `metadata.name` | string | **yes** | Lowercase kebab-case, unique within the publisher. Pattern `^[a-z][a-z0-9-]*$`, max 64 chars. `test-pattern`. |
| `metadata.version` | string | **yes** | Strict semver `MAJOR.MINOR.PATCH` with optional pre-release and build metadata. `0.1.0`. |
| `metadata.manifestVersion` | string | **yes** | Const `"0.1"`. A runtime rejects any other value. |
| `metadata.publisher` | string | **yes** | Publisher identity and registry namespace. Pattern `^[a-z0-9][a-z0-9-]*$`. Registry addressing and the canonical image ref derive from it. `example`. |
| `metadata.ref` | string | **yes** | Canonical registry reference `<publisher>/<name>`; it MUST equal `metadata.publisher` + `/` + `metadata.name`. Pattern `^[a-z0-9][a-z0-9-]*/[a-z][a-z0-9-]*$`. `example/test-pattern`. |
| `metadata.license` | string \| object | optional | SPDX identifier or `LicenseRef-<name>` for the source licence, or the structured posture object. Distinct from `spec.license` (runtime entitlement). See `metadata.license`. |
| `metadata.image` | object | optional | Canonical airchain image reference, independent of `spec.provisioning.image`. See `metadata.image`. |
| `metadata.deprecated` | object | optional | Deprecation declaration. See `metadata.deprecated`. |
| `metadata.homepage` | string (uri) | optional | Project homepage URL. |
| `metadata.description` | string | optional | Short human-readable description. Long form goes in `spec.ui.longDescription`. The `description_too_short` gate wants at least 80 characters. |
| `metadata.tags` | array of string | optional | Free-form registry search tags. Distinct from `spec.ui.tags`. |
| `metadata.icon` | string | optional | Path or URI to an icon. `spec.ui.icon` wins when both are present. |

`metadata.displayName`, `metadata.homepage_url` and
`metadata.long_description` are not schema keys and are rejected. Use
`spec.ui.displayName`, `metadata.homepage` and `spec.ui.longDescription`.

---

## `metadata.license`

`$defs/metadataLicense`. Either form declares the licensing **posture**:
a label the registry shows. Runtime entitlement is `spec.license`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `kind` | enum | **yes** (object form) | `free`: anyone may use the node without an agreement. `commercial`: use needs an agreement with the publisher; see `contact`. `unspecified`: the publisher has not said; treated as `commercial` when shown to a person. |
| `summary` | string (max 200) | optional | One-line plaintext summary shown next to the kind badge. |
| `terms_url` | string (uri-reference) | optional | Where the operator reads the full terms. |
| `contact` | string | optional | Email, `mailto:` URI or `https://` URL for licensing inquiries. The `commercial_license_no_contact` gate requires it when `kind: commercial`. |

Closed object.

Registry treatment:

| Manifest state | Registry treatment |
|---|---|
| `metadata.license` absent | Surfaced as `kind: unspecified`. The `license_not_set` gate blocks publish. |
| String form (SPDX or `LicenseRef-`) | Source licence only, no posture. A registry, runtime or CLI MAY read the SPDX identifier of an OSI-approved licence as `free`; every other string, and every `LicenseRef-`, is `unspecified`. Emits `license_string_form`. |
| Object form | Authoritative; used verbatim. |

The kind neither opens nor closes a download. Who can download a node's
image is the `downloads` setting of the registry, which starts as
`public` for a node read as `free` and as `restricted` for any other
(registry-api.md §2.1, §5.1).

---

## `metadata.image`

`$defs/metadataImage`. Closed object. The registry's OCI proxy resolves
`<publisher>/<node>:<version>` through whichever registry serves the node; the runtime pulls
`spec.provisioning.image`, which is a different string.

| Field | Type | Required | Notes |
|---|---|---|---|
| `ref` | string | **yes** | `<publisher>/<node>:<version>`, pattern `^[a-z0-9][a-z0-9-]*\/[a-z][a-z0-9-]*:[a-zA-Z0-9-_.+]+$`. `<publisher>` matches `metadata.publisher`, `<node>` matches `metadata.name` (so it starts with a letter), `<version>` matches `metadata.version`. The `image_ref_mutable_tag` gate rejects non-semver tags (`:latest`, `:main`, `:edge`). `example/test-pattern:0.1.0`. |
| `digest` | string | optional | OCI digest of the published image, `sha256:<64 hex>`. Registries SHOULD record it at publish time. |

If `metadata.image` is absent the registry computes the canonical ref as
`<metadata.publisher>/<metadata.name>:<metadata.version>`. There is no
`metadata.image.registry` key.

---

## `metadata.deprecated`

`$defs/metadataDeprecated`. Closed object. Absent
means current.

| Field | Type | Required | Notes |
|---|---|---|---|
| `since` | string | **yes** | ISO-8601 date `YYYY-MM-DD` the deprecation was declared. |
| `reason` | string | **yes** | Why, in operator terms. Non-empty. |
| `replacement` | string | **yes** | What to use instead: another ref with its version specifier (`acme/srt-gateway@^2.0.0`), or a ref plus configuration. Say `none` explicitly when nothing replaces it. |

Deprecation governs **authoring**, never execution: registries keep serving
the manifest, runtimes keep reconciling instances already deployed against
it, and `airchain publish` accepts it, since publishing is how the
deprecation reaches consumers. A new or edited airchain file that uses the
ref is refused (airchain-spec validation rule 12), and editors stop
offering it. Set
`spec.ui.badge: deprecated` alongside: this block is what tooling reads,
the badge is what a person sees. `airchain inspect` renders the block
above the description.

Deprecation is not a yank. A yank is a registry action on one version:
it takes that version out of range resolution, while an exact pin still
fetches it, unless the publisher goes on to delete the version
(registry-api.md §5.3). A deprecation is a newer version whose
manifest carries this block.

---

## `spec.*`

`$defs/spec`. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `spec.role` | enum | **yes** | `source`, `generator`, `transform`, `sink`. The role decides which ports the node declares. See `spec.role`. |
| `spec.provisioning` | object | **yes** | See `spec.provisioning`. |
| `spec.runtimePackages` | array of object | optional | See `spec.runtimePackages[]`. |
| `spec.requires` | array of string | optional | See `spec.requires[]`. |
| `spec.externalServices` | array of object | conditional | **Required, for any role, when the node calls any service outside the runtime** (a hosted model, its own licence server, telemetry, storage). See `spec.externalServices[]`. |
| `spec.listeners` | array of object | conditional | **Required when a container of the node listens on a port for media or signalling from outside the platform.** See `spec.listeners[]`. |
| `spec.storage` | array of object | optional | The storage the node needs from the platform. See `spec.storage[]`. |
| `spec.inputs` | array of object | conditional | Typed input ports; every port is an MXL flow the node reads. **Required, with at least one port, for a `transform` and a `sink`; empty or absent for a `generator`.** See `spec.role`. |
| `spec.outputs` | array of object | conditional | Typed output ports; every port is an MXL flow the node writes. **Required, with at least one port, for a `source`, a `generator` and a `transform`; empty or absent for a `sink`.** See `spec.role`. |
| `spec.config` | array of object | optional | The node's settings. A chain file carries the values, and the platform pushes them to the settings endpoint. See `spec.config[]`. |
| `spec.settingsEndpoint` | object | conditional | Where the platform pushes the settings. **Required when `spec.config` has at least one entry.** See `spec.settingsEndpoint`. |
| `spec.resources` | object | optional | See `spec.resources`. |
| `spec.health` | object | optional | Observability contract. |
| `spec.integrations` | object | **yes** | `integrations.mxl` is required, with `mxl.supported` true or absent: every node reads or writes MXL flows. |
| `spec.lifecycle` | object | optional | Startup and shutdown characteristics. |
| `spec.license` | object | optional | Runtime entitlement. Absent means `entitlement.model: none`. |
| `spec.ui` | object | optional | UI hints. |
| `spec.actions` | array of object | optional | Declarative actions an operator invokes while the node runs. Part of the operator surface. |
| `spec.operatorSurface` | object | optional | The GUI the node serves for operating it. See `spec.operatorSurface`. |
| `spec.preview` | object | optional | Inline preview stream: the node's own preview. Part of the operator surface. |

---

## `spec.provisioning`

`$defs/provisioning`. Closed object. How the runtime brings an instance to
life.

| Field | Type | Required | Notes |
|---|---|---|---|
| `spec.provisioning.type` | enum | **yes** | `container` only. A transport crossing (an ST 2110 receiver or sender, an SRT gateway) is a node provisioned as a container. A slot in a platform's own pool of sources or outputs is not a node and has no manifest. |
| `spec.provisioning.image` | string | **yes** | Wire image reference the runtime pulls for the main container, the one that reads and writes MXL: `registry/repo:tag` or `registry/repo@sha256:<digest>`. A tag or digest is required. `airchain.live/example/test-pattern:0.1.0`. |
| `spec.provisioning.sidecars` | array of object | optional | Every other container of the node. See `spec.provisioning.sidecars[]`. |
| `spec.provisioning.platforms` | array of string | optional | OCI platforms every image of the node is published for, pattern `^[a-z0-9]+/[a-z0-9_]+$`, unique. Default `[linux/amd64]`. `[linux/amd64, linux/arm64]`. |
| `spec.provisioning.user` | string | optional | Numeric `uid` or `uid:gid` the main container runs as, pattern `^[0-9]+(:[0-9]+)?$`. Numeric only: a named `USER` cannot be mapped to file permissions on the MXL Domain, to which the runtime gives this user access. Non-root recommended. `"1000:1000"`. |

The container contract is normative (node-manifest section 7.2):

- a node is one media function and MAY ship as several containers; the
  manifest lists every one, and a runtime MUST NOT run, as part of the
  node, a container the manifest does not list;
- one process per container;
- SIGTERM-clean MXL writer close;
- logs to stdout and stderr;
- settings taken over the settings endpoint, keyed by `spec.config[].id`,
  with no interactive step (see `spec.settingsEndpoint`);
- no authored MXL paths or flow ids (see `integrations.mxl.domain`);
- the NMOS APIs served at `integrations.nmos.endpoint`, and a flow read
  or written only while its Receiver or Sender is active.

### `spec.provisioning.sidecars[]`

`$defs/sidecar`. Closed object. A container of the node beside the main
one: part of the same media function, run under the same contract.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable identifier, unique within the node. Pattern `^[a-z][a-z0-9-]*$`. |
| `image` | string | **yes** | Wire image reference, with a tag or digest. |
| `purpose` | string | **yes** | What the container does for the node, in operator terms. Non-empty. |
| `user` | string | optional | Numeric `uid` or `uid:gid`. Defaults to `spec.provisioning.user`. |

---

## `spec.runtimePackages[]`

`$defs/runtimePackage`. Closed object; the
array is `uniqueItems`. Files the runtime delivers beside the node's
images, described by their effect: model weights as a read-only volume, a
licensed library placed before the node starts.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable identifier, pattern `^[a-z][a-z0-9-]*$`. |
| `kind` | enum | **yes** | `volume`: the package's files appear read-only at `mountPath` for the life of the node. `prestart`: the package's files are placed at `mountPath` before the node starts, and the node may write to them. |
| `ref` | string | **yes** | OCI reference of the image that carries the files, with a tag or digest. |
| `mountPath` | string | **yes** | Absolute path where the files appear inside the node's containers. |
| `description` | string | optional | Free-form. |
| `optional` | boolean | optional | Default `false`. `true` when the node runs, degraded, without this package. |

---

## `spec.requires[]`

Array of string, unique. Each value is one of the seven well-known
values below or has the form `x-<vendor>-<feature>`; pattern
`^(st2110|ptp|gpu|npu|dpu|fpga|fabrics|x-[a-z0-9]+-[a-z0-9-]+)$`. Platform
features the runtime provides that the node needs before it can start,
declared so a runtime can refuse with a condition instead of crash-looping
and a registry can label the node.

| Value | What the platform provides |
|---|---|
| `st2110` | SMPTE ST 2110 networking on the host the node runs on. |
| `ptp` | A PTP clock available to the node. |
| `gpu` | A GPU scheduled to the node. Detail (vendor, driver, CUDA version, compute capability) goes in `spec.resources.accelerators`. |
| `npu` | An NPU scheduled to the node; detail as for `gpu`. |
| `dpu` | A DPU scheduled to the node; detail as for `gpu`. |
| `fpga` | An FPGA scheduled to the node; detail as for `gpu`. |
| `fabrics` | mxl-fabrics replication of MXL flows across hosts. |
| `x-<vendor>-<feature>` | Vendor-defined feature. |

Adding a well-known value is a change to the specification
(node-manifest section 7.5).

A value names something only the runtime can provide. A protocol SDK the
node bundles (NDI, for example) is part of the media function, which
writes MXL, so it is not a `requires` value (node-manifest section 7.5).

**This is not licensing.** `requires` names what the runtime must provide;
`spec.license` names what the operator or publisher must provide. A
licensed library delivered beside the image is a `runtimePackages[]` entry.

## `spec.externalServices[]`

`$defs/externalService`. Closed object. Any role. A node MUST list every service outside the runtime that it calls at run time, and MUST NOT call one it does not list (node-manifest section 7.6). Not listed: the runtime, the flows and control interfaces the manifest already declares, and the DSL lease exchange `spec.license` declares. Models shipped as files are `spec.runtimePackages[]` entries.

| Field | Type | Required | Notes |
|---|---|---|---|
| `kind` | enum | **yes** | `ai-model`, `license` (a licence or activation server the node calls itself), `telemetry`, `storage`, `other`. |
| `endpoint` | string | **yes** | Where calls go, described for an operator; names the config parameter when the endpoint is configurable. |
| `purpose` | string | **yes** | What the node uses the service for. |
| `dataSent` | string | **yes** | What leaves the node on each call. |
| `name` | string | **yes** for `ai-model` | The service, or the model, as the provider names it. |
| `provider` | string | **yes** for `ai-model` | Who runs the service. |
| `terms_url` | string (uri-reference) | **yes** for `ai-model` | Licence or service terms for the calls. |

A credential for the service is a `secret-ref` config parameter: a chain
file sets it to the name of one of its `spec.secrets[]`, and the
platform supplies the value. It never appears in the manifest.

## `spec.listeners[]`

`$defs/listener`. Closed object. Normative text in node-manifest section
7.7. The manifest lists every port a container of the node listens on for
media or signalling from outside the platform. It does not list the
settings endpoint, the GUI, health probes or NMOS, which the platform
itself calls.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable identifier, unique within the node. Pattern `^[a-z][a-z0-9-]*$`. `srt`. |
| `protocol` | enum | **yes** | `tcp`, `udp`. |
| `port` | integer 1 to 65535 | **yes** | The port inside the container. `9000`. |
| `endPort` | integer 1 to 65535 | optional | The last port of a contiguous range that starts at `port`. It MUST be greater than `port`; a validator checks that, the schema does not. Absent: the listener is the single port. |
| `container` | string | optional | The `id` of the `spec.provisioning.sidecars[]` entry that listens. Pattern `^[a-z][a-z0-9-]*$`. It MUST name an entry the manifest declares; a validator checks that, the schema does not. Absent: the main container listens. |
| `description` | string | **yes** | What arrives on the port, in operator terms. Non-empty. |

The platform maps an outside address and port to each listener and shows
them to the operator. They are never in a chain file, and a setting MUST
NOT carry a listening port.

## `spec.storage[]`

`$defs/storage`. Closed object. Normative text in node-manifest section
7.8. The storage the node needs from the platform.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable identifier, unique within the node. Pattern `^[a-z][a-z0-9-]*$`. `recordings`. |
| `mountPath` | string | **yes** | An absolute path in the container. Pattern `^/`. `/recordings`. |
| `access` | enum | **yes** | `read`: the node reads files there. `write`: the node writes files there. `read-write`: both. |
| `container` | string | optional | The `id` of the `spec.provisioning.sidecars[]` entry the directory is provided to. Pattern `^[a-z][a-z0-9-]*$`. It MUST name an entry the manifest declares; a validator checks that, the schema does not. Absent: the main container. |
| `description` | string | **yes** | What the node keeps or expects there, in operator terms. Non-empty. |

The platform provides a directory at each `mountPath`. What is stored
there and where it really lives are the platform's and the site's. A
setting that holds a file path names a location under a declared
`mountPath`. Storage is different from `spec.runtimePackages[]`, which
are files the publisher fixes.

---

## `spec.inputs[]` / `spec.outputs[]`

Both arrays use `$defs/port`. Closed object. Every port is an MXL flow the
node reads (input) or writes (output).

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable, unique within the node. pattern `^[a-z][a-z0-9_-]*$`. Used in connection refs `<node>.<port>`. `video_out`. |
| `displayName` | string | optional | Editors fall back to `id`. |
| `description` | string | optional | Free-form. |
| `required` | boolean | optional | Default `false`. `true`: a chain MUST connect this port, or for an input list it as open (airchain-spec rule 5). |
| `media` | object | **yes** | What the flow carries. See `media.*`. |
| `maxConnections` | integer (min 1) | optional | Maximum concurrent connections: fan-out for outputs, fan-in for inputs. Unbounded if absent. |
| `cardinality` | object | optional | A dynamic port family: a port declared once that a chain may instantiate N times. See `cardinality`. |

### `cardinality`

`$defs/portCardinality`. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `min` | integer (min 0) | optional | Default `1`. |
| `max` | integer (min 1) | optional | Omit for unbounded. |
| `indexPattern` | string | optional | Template for the member ids: a prefix, then `-` or `_`, then `{index}` at the end, counted from 0. `pip-video-{index}` gives `pip-video-0`, `pip-video-1`, … |

### `media.*`

`$defs/media`. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `media.type` | string | **yes** | The payload type of the flow. See `media.type` values. |
| `media.flowType` | enum | conditional | `video`, `audio`, `ancillary`, `data`, `event`. Derived from `media.type` for the registered types; **required** for vendor types, where it cannot be derived. An `event/*` type MUST carry `flowType: event` when it states one. |
| `media.constraints` | object | optional | What the node can accept or produce. See `media.constraints` keys. |
| `media.flowDefinition` | object | optional | The IS-04 Flow resource template the node writes (outputs) or accepts (inputs). See `media.flowDefinition`. |
| `media.requiresSdkExtension` | string | conditional | `<vendor>-<extension>/<major>`, pattern `^[a-z0-9]+-[a-z0-9-]+/[0-9]+$`, e.g. `acme-mxl-vlg/1`. Declares that flows of this type cannot be created or correctly read by the stock MXL SDK and names the extension needed. **Required** for `application/x-*` and `urn:x-*` types. A port without it asserts stock-SDK compatibility. |
| `media.schema` | string (uri-reference) | optional | URI of the payload schema for data and event payloads: a JSON Schema, a protobuf descriptor, or a DIT register entry. |

**Connection rule:** validators MUST refuse to connect a port that requires
an SDK extension to one that does not declare support for the same
extension.

#### `media.type` values

`$defs/mediaType`.

| Form | Values or pattern | Notes |
|---|---|---|
| Registered MXL grain types | `video/v210`, `video/v210a`, `audio/float32`, `video/smpte291` | AMWA media-types register, BCP-007-03. The only registered port types. |
| Vendor payload | `application/x-<vendor>-<name>` or `urn:x-<vendor>:format:<name>` | A data flow is a container: its payload MUST be named. MUST carry `requiresSdkExtension` and `flowType`. |
| Event flow (MXL 1.2) | `event/smpte:<6-hex DIT>` or `event/x-<vendor>:<name>` | Reserved for MXL 1.2 event flows. Forces `flowType: event`. The DIT label scheme is open until upstream's event-flow work settles. |

Any other string fails validation.

#### `media.flowDefinition`

`$defs/mxlFlowDefinition`. Field names are IS-04's, as MXL's
`flow_def.json` carries them. **Open object**, so IS-04 fields not listed
here pass through. For registered media types `media_type` MUST equal
`media.type`.

| Field | Type | Notes |
|---|---|---|
| `format` | enum | `urn:x-nmos:format:video`, `urn:x-nmos:format:audio`, `urn:x-nmos:format:data`, `urn:x-nmos:format:event`. |
| `media_type` | string | IS-04 media type; equals `media.type` for registered types. |
| `grain_rate` | rational | `{numerator, denominator}`, both integers of at least 1; `denominator` defaults to 1. `{ numerator: 60000, denominator: 1001 }`. |
| `frame_width` | integer (min 1) | Video. |
| `frame_height` | integer (min 1) | Video. |
| `interlace_mode` | enum | `progressive`, `interlaced_tff`, `interlaced_bff`, `interlaced_psf`. |
| `colorspace` | enum | `BT601`, `BT709`, `BT2020`, `BT2100`. |
| `transfer_characteristic` | enum | `SDR`, `HLG`, `PQ`. |
| `components` | array of object | Each `{name, width, height, bit_depth}`, all four required, closed. |
| `sample_rate` | rational | Audio. `{ numerator: 48000 }`. |
| `bit_depth` | integer (min 1) | Audio. |
| `channel_count` | integer (min 1) | Audio. Required by MXL for audio flows; not part of standard IS-04. |
| `tags` | object | IS-04 tags of the Flow; each value is an array of string. |

#### `media.constraints` keys

`$defs/mediaConstraints`. Closed object; a key not
listed here is rejected unless it is `x-<vendor>-*`. Constraints declare
capability; a runtime MAY propagate the upstream flow definition into a
reader's effective format.

| Key | Applies to | Type | Notes |
|---|---|---|---|
| `width`, `height` | video | array of integer (min 1) | Allowed pixel dimensions. `[1280, 1920]`, `[720, 1080]`. |
| `frameRates` | video | array of number \| rational | Each item is a number in fps (min 0) or a `{numerator, denominator}` rational for an exact match against `flowDefinition.grain_rate`. `[25, 29.97, { numerator: 30000, denominator: 1001 }]`. |
| `interlaceModes` | video | array of enum | `progressive`, `interlaced_tff`, `interlaced_bff`, `interlaced_psf`. |
| `colorspace` | video | enum \| array of enum (unique) | `BT601`, `BT709`, `BT2020`, `BT2100`; the same vocabulary as `flowDefinition.colorspace`. |
| `transfer` | video | enum \| array of enum (unique) | `SDR`, `HLG`, `PQ`; the same vocabulary as `flowDefinition.transfer_characteristic`. |
| `sampleRates` | audio | array of integer (Hz, min 1) | `[48000]`. |
| `channels` | audio | array of integer (min 1) | `[2]`. |
| `channelsMatch` | audio, inputs only | string | Bind this port's channel count to another port's resolved value (that port's `id`). |
| `did`, `sdid` | `video/smpte291` | string | ANC DID and SDID byte, hex, pattern `^0x[0-9a-fA-F]{2}$`. `0x60`. |
| `codecs` | framed vendor payloads | array of string (min 1, unique) | RFC 6381 `codecs` values, e.g. `avc1.640028`, `hvc1.1.6.L120.90`, `mp4a.40.2`, `opus`. Capability ceiling: each value means that codec and profile at that level or lower, on input and output ports alike. Never a configured setting; a running flow's exact value comes from its bitstream and flow definition. |
| `maxPayloadBytes` | vendor data payloads | integer (min 1) | Maximum payload size per grain. |
| `maxEventBytes` | event ports | integer (min 1) | Maximum logical event size; fragmented at 4096 bytes on the wire. |

There is no `format` or `bitDepths` key. The registered media type fixes
the pixel and sample format (`video/v210` is 10-bit 4:2:2, `audio/float32`
is 32-bit float), and `flowDefinition.bit_depth` or
`components[].bit_depth` carry depth where IS-04 does. Singular forms
(`framerate`, `samplerate`, `bit_depth`) and any other unlisted key are
rejected.

---

## `spec.config[]`

`$defs/configParam`. Closed object. Each entry is one setting of the
node; a chain file carries the values. Also the shape of each
`spec.actions[].input[]` entry and of each sub-chain `spec.params[]`
entry.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable parameter ID, unique within `spec.config`. Pattern `^[a-z][a-z0-9_]*$` (snake_case). `frame_rate`. |
| `type` | enum | **yes** | `string`, `number`, `integer`, `boolean`, `enum`, `object`, `array`, `secret-ref`, `node-ref`. |
| `displayName` | string | optional | **Recommended on every entry.** |
| `description` | string | optional | Tooltip text in editors. |
| `default` | any | optional | Default value; type matches `type`. |
| `values` | array | required when `type: enum` | Allowed enum values. `[29.97, 59.94, 25, 50, 24]`. |
| `range` | array of number, exactly 2 | recommended for `number` and `integer` | `[min, max]`. `[320, 3840]`. **Separate `min` / `max` keys are not allowed**; the object is closed. |
| `unit` | string | optional | Display unit (`Hz`, `fps`, `LUFS`, `Mbps`). |
| `required` | boolean | optional | Default `false`. `true`: the node needs a value, and the chain file sets it. |
| `requiresRestart` | boolean | optional | Default `false`. `true`: a change to the value takes effect at the node's next start; the platform restarts the node and sends the settings again. A setting without it applies at once, with no restart, and is part of the operator surface. |
| `items` | object | optional | JSON Schema for the elements of an `array` parameter, or for the value of an `object` parameter. Open by design. |
| `placeholder` | boolean | optional | Default `false`. Marks a rate or raster value a runtime overrides from the upstream flow definition (format propagation). Advisory. |

A setting MUST NOT carry a port the node listens on (see
`spec.listeners[]`). A setting that holds a file path names a location
under a declared `spec.storage[].mountPath`.

## `spec.settingsEndpoint`

`$defs/settingsEndpoint`. Closed object. Normative text in node-manifest
section 8.2. Where the platform pushes the node's settings, so that a
change of value does not restart the container. **Required when
`spec.config` has at least one entry.**

| Field | Type | Required | Notes |
|---|---|---|---|
| `port` | integer 1 to 65535 | **yes** | The port the endpoint is served on. `8080`. |
| `path` | string | optional | The path the endpoint is served at. Pattern `^/`. Default `/settings`. |
| `container` | string | optional | The `id` of the `spec.provisioning.sidecars[]` entry that serves the endpoint. Pattern `^[a-z][a-z0-9-]*$`. It MUST name an entry the manifest declares; a validator checks that, the schema does not. Absent: the main container serves it. |

The node serves HTTP at that port and path, to the platform. Every body
is JSON, in a request and in an answer, with the media type
`application/json`.

| Request | Answer |
|---|---|
| `GET` | `200` with a JSON object that holds the value in force of every setting, keyed by `spec.config[].id`. Before the first successful `PUT`: `200` with an empty object. |
| `PUT` with a JSON object, keyed by setting id, that holds the complete set of settings | `200` with the values in force. If the node refuses any value: `422` with `{ "errors": { "<id>": "<reason>" } }`, and none of the request is applied. |
| `PUT` that names an id the node does not declare, or leaves out a setting that is `required` or has a `default` | `422`, with that id in `errors`. |
| `PUT` with a value inside the setting's declared range that the node cannot apply | The node MAY answer `422`. |
| `PUT` with a body that is not one JSON object | `400`. |

- At start the node applies no settings, serves the endpoint, and reads
  or writes no flow until its first successful `PUT`. After it, the node
  reads or writes a flow only while the platform has that flow's
  Receiver or Sender active (`integrations.nmos`). The platform sends
  the complete set at start (the chain file's values, and the manifest's
  defaults for the rest) and again whenever a value changes.
- A setting without `requiresRestart` applies at once, with no restart.
  A change to a setting with `requiresRestart: true` takes effect at the
  node's next start: the platform restarts the node, sends the set
  again and activates its Senders and Receivers again. A node MAY
  instead apply such a change itself when the platform sends the
  changed set, by restarting what reads and writes its flows; its
  Senders and Receivers are then inactive until the platform activates
  them again.
- A body never carries a secret value. A chain file gives a
  `secret-ref` setting the name of a secret (`spec.secrets[].id`), and
  the platform holds the value. For such a setting the body carries the
  path of a file that the platform mounts in the container and that
  holds the secret.
- A value changed through the node's own GUI, or through an IS-12
  property bound to a setting, shows in `GET`.
- A node does not authenticate operators and is not told who they are.
  The platform decides who reaches the endpoint and keeps the record.

---

## `spec.resources`

`$defs/resources`. Closed object with four keys.

| Field | Type | Required | Notes |
|---|---|---|---|
| `requests` | object | optional | Quantities the node needs. Keys `cpu`, `memory`, `gpu`, `hugepages`, each a resource quantity (node-manifest section 8.5): an integer or decimal with an optional suffix `m`, `k`, `M`, `G`, `T`, `P`, `E`, `Ki`, `Mi`, `Gi`, `Ti`, `Pi` or `Ei` (`500m`, `2`, `256Mi`, `4Gi`). Closed. `{ cpu: 500m, memory: 256Mi }`. |
| `limits` | object | optional | Same keys and quantity form as `requests`; the ceiling. |
| `accelerators` | array | optional | Accelerator devices the node uses; see `spec.resources.accelerators[]` below. |
| `crm` | object | optional | JT-DMF Compute Resource Management manifest body (`apiVersion: mxl.media.fn/v1alpha1`, `kind: MxlMediaFunctionParameters`): the `requirements` and `reference_platform` objects, verbatim. Registries emit the CRM manifest from this block; orchestrators consume it unchanged. Closed at this level; both children are open. |

`requests` / `limits` are what a scheduler places the node by; `crm` is
the DMF-side description of the same need. The quantity pattern is
`^[0-9]+(\.[0-9]+)?(m|k|M|G|T|P|E|Ki|Mi|Gi|Ti|Pi|Ei)?$`: `m` is one
thousandth, `k` to `E` are powers of 1000, `Ki` to `Ei` powers of 1024.

Where common resource needs go:

| Need | Field |
|---|---|
| CPU cores | `requests.cpu` (`"2"`, `500m`) |
| CPU architecture | `spec.provisioning.platforms` (`linux/amd64`, `linux/arm64`) |
| Memory | `requests.memory` (`2Gi`) |
| GPU, required | `requests.gpu`, `spec.requires: [gpu]` and an `accelerators` entry with `use: required` |
| GPU, optional (hardware decode with a software fallback) | an `accelerators` entry with `use: optional`; not in `requires` |
| CUDA version, driver, compute capability | `accelerators[].apis[{name: cuda}].version` and `.computeCapability`, `accelerators[].driver` |
| Realtime networking, DPDK, SR-IOV | `spec.requires: [st2110]` for the host feature; NIC-specific needs go in `crm.requirements` or an `x-<vendor>-*` key |
| Hugepages | `requests.hugepages` |

### `spec.resources.accelerators[]`

`$defs/accelerator`. Closed. Normative text in node-manifest section 8.5.

| Field | Type | Required | Notes |
|---|---|---|---|
| `kind` | enum | **yes** | `gpu`, `npu`, `dpu`, `fpga`. |
| `use` | enum | **yes** | `required` (the node cannot start without it; `kind` MUST be in `spec.requires`) or `optional` (used when present). |
| `vendor` | string | optional | `nvidia`, `amd`, `intel`, `apple`, `any` (default), `x-<vendor>-<name>`. |
| `driver` | version range | optional | Host driver, vendor numbering. `">=580"`. |
| `memory` | quantity | optional | Minimum device memory per device. `8Gi`. |
| `apis` | array (min 1) | optional | `$defs/acceleratorApi`, below. |

`$defs/acceleratorApi`. Closed.

| Field | Type | Required | Notes |
|---|---|---|---|
| `name` | string | **yes** | `cuda`, `nvenc`, `nvdec`, `nvjpeg`, `tensorrt`, `vulkan`, `opencl`, `rocm`, `hip`, `level-zero`, `oneapi`, `vaapi`, `vdpau`, `metal`, or `x-<vendor>-<api>`. |
| `version` | version range | optional | API version the host must support. For `cuda`, the CUDA runtime in the image (`">=13.0"`). |
| `computeCapability` | version range | optional | `cuda` only. GPU architectures the kernels run on (`">=7.5"`). |

A version range (`$defs/versionRange`) is a version (`13.0`), one comparator (`>=13.0`) or two bounds separated by a space (`>=13.0 <14.0`).

---

## `spec.health.*`

`$defs/health`. `health` and every probe,
metric and event is a closed object. Three arrays: `probes`, `metrics`,
`events`.

### `spec.health.probes[]`

`$defs/probe`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `kind` | enum | **yes** | `liveness`, `readiness`, `startup`. |
| `type` | enum | **yes** | `http`, `grpc`, `tcp`, `exec`. |
| `path` | string | **yes** for `http` | HTTP path; not used by other types. |
| `port` | integer 1 to 65535 | **yes** for `http`, `grpc`, `tcp` | TCP port. `8080`. |
| `command` | array of string | **yes** for `exec` | Command and arguments. |
| `intervalSeconds` | number (min 0) | optional | Probe interval; runtime default if absent. |
| `timeoutSeconds` | number (min 0) | optional | — |
| `failureThreshold` | integer (min 1) | optional | Consecutive failures before the probe is considered failed. |
| `description` | string | optional | What the probe checks and what a pass means. |

No `liveness` probe means the node is live while its process runs; no `readiness` probe means ready once live. A node without a health endpoint declares no probe.

### `spec.health.metrics[]`

`$defs/metric`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Pattern `^[a-z][a-z0-9_]*$`. `samples_processed`. |
| `type` | enum | **yes** | `counter`, `gauge`, `histogram`, `summary`. |
| `displayName` | string | optional | — |
| `description` | string | optional | Human-readable description. |
| `unit` | string | optional | Display unit (`LUFS`, `Mbps`, `ns`). |
| `source` | object | optional | How a runtime fetches the metric. Closed. Absent means Prometheus with the metric `id` as the metric name. |
| `source.transport` | enum | **yes** when `source` is present | `prometheus`, `json-field`. |
| `source.locator` | string | optional | Transport-specific: a Prometheus metric name; `<METHOD> <path> <dotted.field>` or `<path>#<json-pointer>` for `json-field`. `GET /metrics samples_processed`. |

### `spec.health.events[]`

`$defs/event`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Pattern `^[a-z][a-z0-9_]*$`. `silence_detected`. |
| `severity` | enum | **yes** | `info`, `warning`, `critical`. |
| `description` | string | optional | Human-readable description. |

---

## `spec.integrations`

`$defs/integrations`. Closed object. `mxl` and `nmos`
are schematized; `standards` and `vendorRest` are the only other named
blocks; any other integration (a GStreamer, DPDK or vendor-SDK note) is a
vendor extension named `x-<vendor>-<key>`. **Required on every node,
with `mxl` and `nmos` present, `mxl.supported` true or absent, and
`nmos.endpoint` declared.**

### `integrations.mxl`

`$defs/mxlIntegration`. Normative. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `supported` | boolean | optional | Default `true`. MUST be `true` or absent, whatever the node's role: every node reads or writes MXL flows. |
| `version` | string | optional | Semver range of the MXL SDK the node is built against. Default `>=1.1.0 <2.0.0`; this draft targets 1.1.0 and the Flow API is unchanged across 1.x. |
| `role` | array of enum | **yes** | One or two of `reader`, `writer`, unique. |
| `flowTypes` | array of enum | **yes** | `video`, `audio`, `ancillary`, `data`, `event`, unique. `[video, audio]`. |
| `capabilities` | object | optional | MXL features used, distinguished by minor version without ABI breaks. Closed. |
| `capabilities.fabrics` | boolean | optional | Reads or writes flows replicated across hosts by mxl-fabrics (MXL 1.1). |
| `capabilities.syncGroups` | boolean | optional | Uses Flow Synchronization Groups (MXL 1.1). |
| `capabilities.eventFlows` | boolean | optional | Reads or writes event flows (MXL 1.2; reserved until released). |
| `domain` | object | optional | How the node receives its Domain. Closed. |
| `domain.env` | string | optional | Environment variable through which the runtime hands the node its MXL Domain path. Default `MXL_DOMAIN`. |
| `fabrics` | object | optional | Cross-host replication needs. Closed. |
| `fabrics.role` | enum | optional | `initiator`, `target`, `both`. |
| `fabrics.providers` | array of enum | optional | `tcp`, `verbs`, `efa`, `shm`, unique. |
| `fabrics.linuxCapabilities` | array of string | optional | Linux capabilities the container needs, e.g. `IPC_LOCK`, `SYS_RESOURCE`. |

Normative statements the block encodes:

- The Domain is **runtime-provided** and dual-identified: a path for the
  SDK, a UUID for NMOS. The node MUST NOT assume a path; it reads the
  variable named by `domain.env`, and the UUID from `domain_def.json`
  in the Domain.
- **Flow ids are never authored.** The node takes each flow id over
  IS-05 and by no other route: it reads the flow whose id is staged on a
  Receiver and writes under the id staged on a Sender. Only when
  `"auto"` is staged on a Sender does it choose the id itself. It never
  deletes or recreates a flow it was given.
- `version` is a semver range; the runtime matches its SDK against it.
- `capabilities` names the MXL minor-version features the node uses, so a
  runtime without them can refuse with a condition rather than fail late.
- `fabrics` describes what the node needs for cross-host replication;
  target-information exchange is a runtime concern.

### `integrations.nmos`

`$defs/nmosIntegration`. Normative. Closed object. **Required on every
node.** Going live and activation: the node serves the IS-04 Node API
and the IS-05 Connection API at `endpoint.port` and implements AMWA
BCP-007-03 (NMOS Support for MXL) for every flow it reads or writes.
The platform pushes the settings, stages the Domain and the flow id on
each Sender and Receiver and activates it, and the node reads or writes
a flow only while that Receiver or Sender is active. Normative text in
node-manifest section 6.

| Field | Type | Required | Notes |
|---|---|---|---|
| `endpoint` | object | **yes** | Where the node serves its NMOS APIs, over HTTP, to the platform: the Node API under `/x-nmos/node/` and the Connection API under `/x-nmos/connection/`. Closed. |
| `endpoint.port` | integer 1 to 65535 | **yes** | The port both APIs are served on, the same at every start. MAY be the port of `spec.settingsEndpoint`, or a port of their own. `3212`. |
| `endpoint.container` | string | optional | The `id` of the `spec.provisioning.sidecars[]` entry that serves the APIs. Pattern `^[a-z][a-z0-9-]*$`. It MUST name an entry the manifest declares; a validator checks that, the schema does not. Absent: the main container serves them. |
| `is04.version` | string | optional | IS-04 version range the node implements. BCP-007-03 requires v1.3 or higher (the default is `>=1.3`). |
| `is05.version` | string | optional | IS-05 version range the node implements. BCP-007-03 requires v1.2 or higher (the default is `>=1.2`). |
| `is07.version` | string | **yes** in `is07` | IS-07 (Event and Tally) version range, e.g. `>=1.0`. The `is07` block is present only when the node supports IS-07. |
| `is08.version` | string | **yes** in `is08` | IS-08 (Audio Channel Mapping) version range. The `is08` block is present only when the node supports IS-08. |
| `is11.version` | string | **yes** in `is11` | IS-11 (Stream Compatibility Management) version range. The `is11` block is present only when the node supports IS-11. |
| `is12.supported` | boolean | optional | Default `false`. The node exposes an IS-12 control endpoint. |
| `is12.controlBlocks` | array of object | optional | The objects of the node's own control API that its IS-12 control model exposes, one entry per object. See `is12.controlBlocks[]` below. |
| `bcp008.receiver` | boolean | optional | Default `false`. Implements the BCP-008-01 receiver status monitor. |
| `bcp008.sender` | boolean | optional | Default `false`. Implements the BCP-008-02 sender status monitor. |

`endpoint`, `is04`, `is05`, `is07`, `is08`, `is11`, `is12` and `bcp008`
are closed objects.

**What a node exposes.** One Source, one Flow and one Sender for each
flow it writes and one Receiver for each flow it reads, on the transport
`urn:x-nmos:transport:mxl`, with the IS-05 transport parameters
`mxl_domain_id` and `mxl_flow_id`, and BCP-004-01 Receiver Capabilities
on every Receiver. A Receiver's capabilities admit only formats that the
port's `media.constraints` admit, and MAY admit fewer, such as the one
format its settings give. They belong to a Device whose `controls` list
the Connection API (node-manifest section 6.2).

**Port group hints.** Each Sender and each Receiver that a node exposes
for an MXL flow MUST carry in its `tags` the BCP-002-01 group hint
`urn:x-nmos:tag:grouphint/v1.0`. Its first value is
`<group name>:<role in group>`, where the role is the `id` of the
manifest port the flow belongs to, or the member id for a port family
(`pip-video-2`, as the family's `cardinality.indexPattern` gives it).
The group name is the node's choice: `test-pattern:video_out`. Neither
part contains a colon, and an optional `:device` or `:node` scope
leaves the role unchanged. A platform matches on the role in the first
value and reads no port from other values. No two Senders or Receivers
of a node carry the same port role (node-manifest section 6.3).

**Going live.** The node starts and serves its settings endpoint; the
platform pushes the settings; once they are in force the node serves its
NMOS APIs, with every Sender and Receiver inactive (a node with no
settings serves them from its start); the platform reads the node's
Senders and Receivers and matches each to a port by the role in its
group hint; it stages
`mxl_domain_id` and `mxl_flow_id` on each one and activates it over
IS-05. A node reads or writes a flow only while that Receiver or Sender
is active, and deactivating it takes the flow off air (node-manifest
section 6.4).

#### `is12.controlBlocks[]`

Each entry describes one object of the node's own control API, as its
IS-12 control model exposes it. The object is addressed by its role
path. **Open object**: every key not listed here, in an entry and in a
`properties[]` entry, is IS-12's or the publisher's.

| Field | Type | Required | Notes |
|---|---|---|---|
| `role` | string | **yes** | The object's role path, dotted, below the root block; the root's own role is not written. Pattern `^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`. MUST be stable across versions of the node and unique within the manifest. `switcher.me1`. |
| `classId` | string | optional | The object's MS-05-02 class id, dotted. Pattern `^[0-9]+(\.[0-9]+)*$`. `1.2.1`. |
| `properties[]` | array of object | optional | Properties of the object. |
| `properties[].name` | string | **yes** | The MS-05-02 property name. Non-empty. |
| `properties[].bindsConfig` | string | optional | The `spec.config[].id` the property is bound to: the property and the setting are one value, so writing one is writing the other. A parameter with `requiresRestart: true` SHOULD NOT be bound. |

### `integrations.standards`

An array of string naming the standards the node implements at its edges,
e.g. `["SMPTE ST 2110-30", "EBU R 128"]`.

### `integrations.vendorRest`

The node's own REST control API: base path and OpenAPI document, or an
`endpoints[].{path, methods, description}` list. Part of the operator
surface. Open by design.

### Other integration sub-objects

Any other block is rejected because `integrations` is closed. Libraries
the node uses internally (GStreamer, DPDK, MTL, an SDK) do not appear in the
manifest at all; a GPU or CUDA need goes in `spec.resources.accelerators`,
and files the runtime delivers beside the image go in
`spec.runtimePackages`. A protocol SDK the node bundles is part of the
node and appears nowhere. See node-manifest section 10 for what a vendor
key is for.

---

## `spec.lifecycle`

`$defs/lifecycle`. Closed at every level.

| Field | Type | Notes |
|---|---|---|
| `startup.typicalSeconds` | number (min 0) | Typical container-running to ready time. |
| `startup.maxSeconds` | number (min 0) | Worst case; doubles as the recommended startup-probe grace period. |
| `startup.readinessSignal` | string | Description of the ready signal, e.g. `http 200 /healthz`. |
| `startup.requires` | array of string (unique) | Named external dependencies that SHOULD be reachable before the node is ready (`nmos-registry`, `ptp-grandmaster`). Advisory; distinct from `spec.requires[]`, which gates scheduling. |
| `shutdown.graceful` | boolean | Honors the shutdown signal and drains cleanly. |
| `shutdown.typicalSeconds` | number (min 0) | Typical drain window; the runtime SHOULD use it as the SIGTERM to SIGKILL grace period. |
| `shutdown.signal` | enum | `SIGTERM` (default), `SIGINT`, `SIGQUIT`, `SIGHUP`. |

---

## `spec.license`

`$defs/license`. Runtime entitlement in IAMT Dynamic Software Licensing
vocabulary. Distinct from `metadata.license`
(posture). Closed object at every level.
When `spec.license` is absent the node has no runtime entitlement
(`entitlement.model: none`).

| Field | Type | Required | Notes |
|---|---|---|---|
| `entitlement` | object | **yes** | The entitlement declaration. |
| `entitlement.model` | enum | **yes** | `none`: no runtime entitlement. `byol`: the operator supplies a vendor licence secret, which the chain file names. `dsl`: the node obtains a lease from a licence server ([`licensing-profile.md`](./licensing-profile.md) §8.3). |
| `entitlement.onMissingLicense` | enum | optional | What the node does while it holds no valid entitlement. `STOP` (default): it processes no media until it is licensed. `DEGRADE`: it runs in a node-defined reduced mode. |
| `entitlement.byol` | object | optional | Holds `secretRef`. Optional even when `model: byol`; the defaults then apply. |
| `entitlement.byol.secretRef.format` | enum | optional | The licence secret's format, which is how the runtime presents it: `opaque` (default), `jwt`, `json`, `x509`. |
| `entitlement.byol.secretRef.envVar` | string | optional | Env var the runtime injects. Default `AIRCHAIN_LICENSE`. |
| `entitlement.dsl` | object | **yes** when `model: dsl` | DSL binding. |
| `entitlement.dsl.controlPlane` | string (uri) | **yes** | Base URL of the publisher's default licence server. A facility policy may name another (licensing-profile.md §8.3). |
| `entitlement.dsl.app` | string | **yes** | DSL application identifier. |
| `entitlement.dsl.allowedModalities` | array of enum | optional | `time`, `process`, `outcome`, `credit`, `perpetual`, unique. |
| `entitlement.dsl.dimensions[]` | array of object | optional | Each `{name (required), maxQuantity (number, min 0)}`. |
| `entitlement.dsl.defaultPolicy.renewBeforeSeconds` | number (min 0) | optional | Renew the lease this long before expiry. |
| `entitlement.dsl.defaultPolicy.offlineGraceSeconds` | number (min 0) | optional | How long the node keeps running without reaching its licence server. |
| `entitlement.dsl.defaultPolicy.onGraceExhausted` | enum | optional | `DRAIN`, `DEGRADE`, `STOP`. |
| `issuer.name` | string | optional | Display name of the licence issuer. |
| `issuer.url` | string (uri) | optional | Issuer homepage. |
| `issuer.contact` | string | optional | Email or URL for licensing inquiries. |
| `display.name` | string | optional | Operator-facing licence name. |
| `display.url` | string (uri) | optional | Licence URL. |
| `display.termsSummary` | string | optional | Plain-language summary. |
| `display.trial.available` | boolean | optional | Whether a trial is offered. |
| `display.trial.url` | string (uri) | optional | Trial signup page. |

Where a BYOL secret is kept is never in the manifest, nor in the chain
file: the platform that runs the chain keeps the value. The chain file
names the secret in `spec.secrets[]`. The secret of a node is the one
named by the instance's `license` pin, by a `spec.secrets[]` entry whose
`usedBy` lists the instance, or by the sub-chain instance's `licenses[]`
(airchain-spec rules 10 and 20).

The registry displays this block, and never issues leases or enforces
policy. Leases come from a licence server
([`licensing-profile.md`](./licensing-profile.md)).

---

## `spec.ui`

`$defs/ui`. UI hints for registries and editors. Closed at every level.

| Field | Type | Notes |
|---|---|---|
| `displayName` | string | Falls back to `metadata.name` humanized. The `displayName_trivial` gate rejects the slug itself. `Test Pattern (SMPTE bars and tone)`. |
| `shortDescription` | string (max 200) | Blurb for cards. |
| `longDescription` | string | Markdown-capable detail copy. |
| `icon` | string | URI, relative path, or `builtin:<id>`. |
| `categories` | array of string | Coarse taxonomy: `audio`, `video`, `ingress`, `egress`, `compositing`, `analysis`, `control`. |
| `tags` | array of string | Free-form search tokens. |
| `color` | string | Hex colour `#rgb`, `#rrggbb` or `#rrggbbaa`. |
| `badge` | enum | `vendor`, `community`, `certified`, `beta`, `deprecated`. A registry reserves `certified` for its operator. |
| `config.schemaRef` | string | JSON Pointer or URI to the form's schema; conventional value `#/spec/config`. |
| `config.layout.groups[]` | array of object | Each `{id (required), title, fields[] (required), collapsed (default false)}`. Closed. |

There is no `spec.ui.custom` key. A node's own panel is its GUI
(`spec.operatorSurface.gui`). A custom panel inside a platform's
rendering of the settings has no home but a vendor key
`x-<vendor>-<key>` under `spec.ui`.

---

## `spec.actions[]`

`$defs/action`. Declarative node actions an operator invokes while the
node runs. Part of the operator surface (node-manifest section 8.0).
Closed object. The dispatch protocol is out of scope.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Pattern `^[a-z][a-z0-9_-]*$`. `reset_meter`. |
| `displayName` | string | **yes** | Button label. |
| `description` | string | recommended | Tooltip or confirm-dialog body. |
| `icon` | string | optional | Same resolution rules as `ui.icon`. |
| `confirm` | boolean | optional | Default `false`. `true`: the frontend MUST prompt for confirmation. |
| `confirmMessage` | string | optional | Used when `confirm: true`. Supports `${config.<id>}` interpolation. |
| `idempotent` | boolean | optional | Advisory; default `false`. |
| `input[]` | array of object | optional | Action parameters, each shaped like a `spec.config[]` entry. |
| `output.type` | string | optional | Response media type. |
| `output.schema` | string (uri-reference) | optional | Schema of the response. |
| `rateLimit.perSeconds` | number (min 0) | optional | Minimum interval between invocations. |

---

## `spec.role`

Required. Normative text in node-manifest section 1.1. The schema
enforces every MUST in this table, so a manifest that breaks one does
not validate. Every node, whatever its role, declares
`integrations.mxl`.

| Value | Description | Rule |
|---|---|---|
| `source` | Brings media into MXL from outside: a device or protocol ingest, a file player, a remote guest. | **MUST** declare at least one output port. MAY declare input ports that carry a return feed out through the crossing (the programme sent back to a remote guest); it does not derive its outputs from them. |
| `generator` | Creates content itself, with no input and no media from outside: a test pattern, a tone, a slate, a clock. | **MUST** declare at least one output port and no input port. |
| `transform` | Reads flows and writes flows derived from them, whatever the output carries: video, audio, ancillary, data or events. A function that reads media and writes its findings as a data flow is a transform. | **MUST** declare at least one input port and at least one output port. |
| `sink` | Reads flows and writes none: a recorder, a protocol egress, a meter that reports only through `spec.health`. | **MUST** declare at least one input port and no output port. |

Examples by role, from the open reference set (`catalog/example/`) and
`docs/spec/examples/`:

- `source`: [`file-loop`](../../catalog/example/file-loop.manifest.airchain.yaml),
  [`file-playlist`](../../catalog/example/file-playlist.manifest.airchain.yaml).
  An ingest from outside the graph (ST 2110, AES67, NDI, OMT, SRT, RIST, a
  remote guest) is a source node too.
- `generator`: [`test-pattern`](../../catalog/example/test-pattern.manifest.airchain.yaml),
  which is also the worked example
  ([`examples/test-pattern.node.airchain.yaml`](./examples/test-pattern.node.airchain.yaml)).
- `sink`: [`file-record`](../../catalog/example/file-record.manifest.airchain.yaml).

A `role: source` node brings media into MXL from outside: a file playout
node, or an ingest that brings a signal into the graph (an ST 2110,
AES67, NDI, OMT, SRT or RIST receiver) with the protocol SDK inside it.
Every crossing between MXL and the outside world is a node
(airchain-spec.md principle 9). A remote guest is a source node whose
input ports take its return feed (what the guest sees and hears), fed by
ordinary nodes in the file. A `role: generator` node creates its content
itself and is not a crossing.

Likewise a `role: sink` node reads flows and writes none: a recorder, or
an egress that sends a flow out of the graph (an ST 2110, AES67, NDI,
OMT, SRT or RIST sender). An input fed from outside the file is listed
in the chain file's `openInputs`: it needs a source linked to it, and
the file names no source (airchain-spec.md Part 2 §"Open inputs").

---

## `spec.operatorSurface`

`$defs/operatorSurface`, `$defs/operatorSurfaceGui`. Closed object.
Normative text in node-manifest sections 8.0 and 8.3. The operator
surface is the node's own application for control while it runs: an
API, a GUI or both. This block declares the GUI, and has one member,
`gui`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `gui` | object | optional | The GUI. Closed. |
| `gui.port` | integer 1 to 65535 | **yes** in `gui` | The port the GUI is served on. `8080`. |
| `gui.path` | string | optional | The path the GUI is served at. Pattern `^/`. Default `/`. `/panel/`. |
| `gui.container` | string | optional | The `id` of the `spec.provisioning.sidecars[]` entry that serves the GUI. Pattern `^[a-z][a-z0-9-]*$`. It MUST name an entry the manifest declares; a validator checks that, the schema does not. Absent: the main container serves it. |
| `gui.description` | string | optional | What the GUI is for, in operator terms. |

The GUI is a web application that a container of the node serves over
HTTP at that port and path. It MUST work when a platform serves it under
a path prefix behind a reverse proxy, so it uses relative URLs. A node
does not authenticate operators and is not told who they are: the
platform decides who reaches the GUI and keeps the record. Everything
the GUI can change that is also a `spec.config` setting MUST stay
consistent with that setting, and the changed value shows in `GET` on
the settings endpoint.

The API side of the operator surface has no field of its own. A node's
control is declared at three layers:

| Layer | Declared in |
|---|---|
| Settings | `spec.config[]` and `spec.settingsEndpoint`; `spec.ui.config.layout` groups them. A chain file carries the values, and the platform pushes them to the settings endpoint. |
| Going live and activation | `integrations.nmos`: the NMOS Node API and Connection API at `endpoint.port`. |
| Operator surface | `spec.config[]` entries that apply live, `spec.actions[]`, `integrations.nmos.is12`, `integrations.vendorRest`, `spec.operatorSurface.gui` and `spec.preview`. |

How a platform presents these, who may operate a node, and any
automation that operates one are the platform's.

---

## `spec.preview`

`$defs/preview`. Inline preview stream declaration: the node's own
preview, part of the operator surface. Closed; `transport` and `endpoint`
are required when the block is present.

| Field | Type | Required | Notes |
|---|---|---|---|
| `enabled` | boolean | optional | Default `true`. |
| `transport` | enum | **yes** | `mjpeg`, `hls`, `webrtc`, `moqt`, `custom`. |
| `endpoint` | string | **yes** | URL template with `${runtime.host}`, `${runtime.preview_port}`, `${instance.id}`, `${config.<id>}` placeholders. |
| `authHint` | enum | optional | `none` (default), `bearer`, `basic`, `mtls`, `query-token`. Token issuance is the runtime's. |
| `constraints.maxWidth` | integer (min 1) | optional | Advisory cap. |
| `constraints.maxHeight` | integer (min 1) | optional | Advisory cap. |
| `constraints.maxFps` | number (min 0) | optional | Advisory cap. |
| `audio.enabled` | boolean | optional | Default `false`. |
| `fallback.poster` | string | optional | Still image when the stream is unavailable. |

No node in the open reference set declares `spec.preview`; omit it rather
than fabricate it.

---

## `examples[]`

`$defs/example`. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `name` | string | **yes** | `EBU R 128 programme`. |
| `description` | string | optional | Free-form. |
| `config` | object | optional | Values keyed by `spec.config[].id`. Open. `{ standard: ebu_r128, target_lufs: -23 }`. |

---

## Extension namespace

Every closed object accepts keys matching `^x-[a-z0-9]+-[A-Za-z0-9_.-]+$`,
that is `x-<vendor>-<key>`. A conforming validator MUST accept them
wherever they appear and MUST NOT attach meaning to them.
A bare `x-<key>` with no vendor segment does not match and is rejected.

Vendor keys are opaque to validators, registries and other runtimes;
only the runtime that defines a key under its own prefix may act on it.

---

## Sub-chain document

[`subchain.schema.json`](./subchain.schema.json). `kind: Subchain`. Every
object is closed with vendor keys. Normative text in airchain-spec Part 9;
the worked example is
[`examples/source-conditioning.subchain.airchain.yaml`](./examples/source-conditioning.subchain.airchain.yaml).
Port media, parameter, deprecation and `ui` shapes are this page's
node-manifest definitions, referenced by the schema.

| Field | Type | Required | Notes |
|---|---|---|---|
| `apiVersion` | string | **yes** | Const `airchain.io/v1`. |
| `kind` | string | **yes** | Const `Subchain`. |
| `metadata.name` | string | **yes** | As a node's; one namespace per publisher across nodes, sub-chains and airchains. |
| `metadata.version` | string | **yes** | Strict semver. |
| `metadata.manifestVersion` | string | **yes** | Const `"0.1"`. |
| `metadata.publisher` | string | **yes** | Registry namespace. |
| `metadata.ref` | string | optional | `<publisher>/<name>`. |
| `metadata.deprecated` | object | optional | As `metadata.deprecated` above. |
| `metadata.homepage`, `description`, `tags` | | optional | As on a node. No `image`, no `icon`. |
| `spec.params[]` | array of object | optional | Each a `spec.config[]` entry. No `default` means every instance MUST set it. A `secret-ref` param takes the id of one of the chain file's `spec.secrets[]`; inner nodes read it through `{ $param: <id> }` like any value. Values are fixed when the chain loads. |
| `spec.inputs[]`, `spec.outputs[]` | array of object | optional | Boundary ports, below. |
| `spec.nodes[]` | array of object | optional | `id`, `ref` (required), `displayName`, `config`, `layout`. No placement, fabric, redundancy mode, licence pin or `openInputs`: the chain-file instance carries those. |
| `spec.subchains[]` | array of object | optional | Nested instances: `id`, `ref` (required), `displayName`, `params`, `layout`. No `licenses`, `placement`, `fabric` or `redundancy_mode`: a nested instance takes them from the chain-file instance it expands under. No `openInputs`. No `local:` ref in a published document. Wired by `spec.connections[]`. |
| `spec.connections[]` | array of object | optional | Inner edges, below. The only wiring in the body. |
| `spec.ui` | object | optional | As `spec.ui` above. `ui.config.layout` lays out the params form. |

### Boundary ports

Closed objects.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Pattern `^[a-z][a-z0-9_-]*$`, and never ending in `-` or `_` followed by digits, the form of a family member id. Unique within the sub-chain's inputs and outputs. |
| `displayName`, `description` | string | optional | — |
| `required` | boolean | optional | Inputs only; the schema rejects it on an output. Default `false`. `true`: an instance MUST feed it, or list it as open (rule 16). |
| `media` | object | **yes** | As `media.*` above; vendor types carry `flowType` and `requiresSdkExtension`. MUST match the media of the inner port it connects to (rule 21). |
| `cardinality.param` | string | **yes** in `cardinality` | The id of an `integer` param; its value is the member count. Pattern `^[a-z][a-z0-9_]*$`. A size the connected inner family's cardinality cannot hold is a validation error (rule 18). |
| `cardinality.indexPattern` | string | **yes** in `cardinality` | A prefix, then `-` or `_`, then `{index}` at the end, counted from 0. `vcam-{index}`. Only the parent file addresses a single member (`cam1_cond.vcam-0`). |

### Inner connections (`spec.connections[]`)

`$defs/innerConnection`. Closed object. Normative text in airchain-spec
Part 9 §"Boundary".

| Field | Type | Required | Notes |
|---|---|---|---|
| `from` | string | **yes** | `$inputs.<id>` (a boundary input), or `<innerId>.<port>`. Never `$outputs.<id>`. |
| `to` | string | **yes** | `$outputs.<id>` (a boundary output), or `<innerId>.<port>`. Never `$inputs.<id>`. |
| `mediaType` | enum | optional | `video`, `audio`, `ancillary`, `data`, `event`. |
| `members` | integer (min 1) \| `{ $param: <id> }` | conditional | On an edge that joins an output port family of one inner node or nested instance to an input port family of another, both named by their declared ids: the number of members both families have. An integer, or a reference to an `integer` param. No other edge carries it: an edge with a boundary family at one end takes its size from that family's param (rule 18). |

A boundary family is connected whole, member by member with a port
family of an inner node or nested instance; `$outputs.<family>-N` is
rejected. An edge names a port family by its declared id at both ends
or at neither.

### Parameter references

`{ $param: <id> }`: an object with exactly that one key, replaced by the
param's value. Legal wherever a value appears in an inner node's
`config` and a nested instance's `params`, and as the `members` of an
edge. The param's type matches what the position expects (rule 17).
The schema rejects a malformed `$param` object and any string containing
`${parameters.` inside a sub-chain body. A chain file rejects `$param`
anywhere outside `spec.definitions.subchains`.

---

## Chain-file entries: `metadata`

[`airchain-spec.schema.json`](./airchain-spec.schema.json).
`kind: Airchain`. Open object. Normative text in airchain-spec Part 2
(field reference and §"Sharing an airchain"). The schema requires only `name`
and `manifestVersion`: a file that is never published needs nothing
else. The "Published" column says what a registry requires on an
airchain published to it
([`registry-api.md` §5.7](./registry-api.md#57-graph-documents-sub-chains-and-airchains)).
The deprecation shape is this page's node-manifest definition,
referenced by the schema.

| Field | Type | Required | Published | Notes |
|---|---|---|---|---|
| `metadata.name` | string | **yes** | **yes** | Pattern `^[a-z][a-z0-9-]*$`, at most 128 characters. One namespace per publisher across nodes, sub-chains and airchains. |
| `metadata.manifestVersion` | string | **yes** | **yes** | Const `"0.1"`. |
| `metadata.version` | string | optional | **yes** | Strict semver. |
| `metadata.publisher` | string | optional | **yes** | Registry namespace. Pattern `^[a-z0-9][a-z0-9-]*$`. |
| `metadata.description` | string | optional | **yes** | What the airchain does. A registry's `description_too_short` gate asks for 80 characters. |
| `metadata.ref` | string | optional | optional | `<publisher>/<name>`. MUST equal `metadata.publisher`, `/` and `metadata.name`. No field of a file takes it. |
| `metadata.homepage` | string | optional | optional | URL of the airchain's documentation or source. |
| `metadata.deprecated` | object | optional | optional | As `metadata.deprecated` above: the airchain should not be imported anew. A registry reports it on resolve. Validation rule 12 does not reach it. |
| `metadata.tags` | array of string | optional | optional | Registry search tags. |
| `metadata.author` | string | optional | optional | Free text. Names no namespace. |
| `metadata.created`, `metadata.modified` | string | optional | optional | RFC 3339 timestamps. |

An airchain has no `spec.ui`, no `image` and no `icon`. A registry shows
its `metadata.name` as its display name.

---

## Chain-file entries: sub-chain instances

[`airchain-spec.schema.json`](./airchain-spec.schema.json). A
`spec.subchains[]` entry and `spec.definitions` are closed objects with
vendor keys; the rest of the chain file is open. An instance has no
inputs field: `spec.connections[]` is the only wiring, and feeds an
instance as `<instanceId>.<inputId>`.

### `spec.subchains[]`

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Pattern `^[a-zA-Z_][a-zA-Z0-9_-]*$`; unique across `spec.nodes[]` and `spec.subchains[]` (rule 13). |
| `ref` | string | **yes** | `<publisher>/<name>@<version-specifier>` (the specifier is required) or `local:<name>`. |
| `displayName` | string | optional | — |
| `params` | object | optional | Keyed by param id. MAY use `${parameters.<id>}`, type-checked after substitution. A `secret-ref` param takes the id of a `spec.secrets[]` entry, whose `usedBy` lists this instance. Values are fixed for the deployment; changing one is a redeploy. |
| `licenses` | array of object | optional | Licence pins by product: each `{ ref: <publisher>/<name>, secretRef: <secret id> }` (both required, no version) applies to every node of that product in the expansion, nested instances included (rule 20). |
| `openInputs` | array of string (unique) | optional | Boundary inputs, or members of boundary input families, that need a source linked to them (airchain-spec Part 2 §"Open inputs"). Each entry matches `^[a-z][a-z0-9_-]*$`. On expansion, the inner inputs each one feeds are open. |
| `placement` | object | optional | Where the runtime should run the instance's nodes, the shape of a node instance's `placement`: `zone` (string), `resources` (object), `affinity` (string); open. Applies to every node the instance expands to, at any depth. |
| `fabric` | enum | optional | `red`, `blue`, as on a node instance. Pins every node the instance expands to to one ST 2022-7 path. |
| `redundancy_mode` | enum | optional | `none`, `st2022-7`, as on a node instance. `st2022-7` schedules every node the instance expands to on both paths, and is mutually exclusive with `fabric` (rule 11). |
| `layout` | object | optional | — |

Only a chain file's instance carries `placement`, `fabric` and
`redundancy_mode`. A node inside a sub-chain body and an instance nested
inside one carry none (airchain-spec Part 9 §"Instances").

### `spec.definitions.subchains`

An object keyed by name (`^[a-z][a-z0-9-]*$`). Each value is a sub-chain
body (`params`, `inputs`, `outputs`, `nodes`, `subchains`, `connections`,
`ui`) plus an optional `description`, closed. Instantiated as
`local:<name>`.

---

## What is **not** in this draft

Do not author manifests that reference these.

| Feature | Status |
|---|---|
| A resolving chain validator | `airchain validate` checks an airchain file or sub-chain against its schema. The validation rules that need the referenced manifests resolved (airchain-spec Part 5) are left to the runtime, which has a per-runtime conformance table. |
| A DSL lease issuer in the registry | The registry displays `spec.license`; leases come from a licence server ([`licensing-profile.md`](./licensing-profile.md) §8.3), by default the one `entitlement.dsl.controlPlane` names. |
| Per-node metering | `entitlement.dsl.dimensions` declares what a lease may meter; nothing in the manifest or the registry counts. |
| An `event/*` payload registry beyond the DIT reference | `event/smpte:<DIT>` points at the DIT register; `event/x-<vendor>:*` labels are vendor-defined until upstream's event-flow work settles the scheme. |
| An action dispatch protocol | `spec.actions[]` declares a node's actions; how one is invoked is out of scope. |

---

## Registry-side vocabulary

A registry keeps a set of fields that live
**on the registry**, not in the manifest. They show up in API responses
and on the website, and the manifest references them indirectly (a
publisher's `tier` is a property of the publisher, not the node). This section pins the vocabulary so authors and integrators
agree on what each label means.

### Quality-gate codes (publish-time)

Layered on top of the schema. The full prose lives in
[`registry-api.md` §10](./registry-api.md#10-publish-time-quality-gates);
the per-code summary:

| Code | Severity | Triggered when |
|---|---|---|
| `description_too_short` | error | `metadata.description` < 80 characters. |
| `displayName_trivial` | error | No `spec.ui.displayName`, or the value is `metadata.name` itself or the publisher slug. |
| `license_not_set` | error | `metadata.license` missing OR object form's `kind` not in `{free, commercial, unspecified}`. The SPDX-string form passes this gate but emits `license_string_form`. |
| `commercial_license_no_contact` | error | `metadata.license.kind == "commercial"` but `metadata.license.contact` empty. |
| `image_ref_mutable_tag` | error | `metadata.image.ref` set with a non-semver tag (`:latest`, `:main`, `:edge`, etc.). Pre-release tags (`-rc.1`) accepted. |
| `health_no_endpoints` | error | `spec.health` declared but with zero `probes` / `metrics` / `events`. (Absent `spec.health` triggers the warning `no_health_block` instead.) |
| `no_examples` | warning | `examples` block missing or empty. |
| `no_homepage_url` | warning | `metadata.homepage` missing. |
| `no_tags` | warning | `metadata.tags` missing or empty. |
| `no_long_description` | warning | `spec.ui.longDescription` missing. |
| `displayName_matches_name` | warning | `spec.ui.displayName` is `metadata.name` written out (`Test Pattern` for `test-pattern`), or < 3 Levenshtein edits from it. |
| `no_health_block` | warning | `spec.health` absent entirely. |
| `license_string_form` | warning | `metadata.license` is the SPDX-string form, which declares only the source licence. Use the object form to declare the posture. |
| `subchain_unpinned_ref` | warning | A sub-chain names an inner node or nested sub-chain ref with a specifier wider than a patch range (`^` or `@latest`). |
| `airchain_unpinned_ref` | warning | An airchain names a node or sub-chain ref that is not an exact version, in the file or in one of its local definitions. A `local:<name>` ref is not checked. |

Every gate applies to a node manifest except the two on refs. A
sub-chain gets `description_too_short`, `no_homepage_url` and `no_tags`
on its `metadata`, the three gates on `spec.ui`, and
`subchain_unpinned_ref`. An airchain gets `description_too_short`,
`no_homepage_url`, `no_tags` and `airchain_unpinned_ref`; it has no
`spec.ui`. The gates on the licence posture, images, health and
`examples` apply to a node manifest only.

Errors block publish (HTTP 422 `QUALITY_GATE_FAILED`); warnings ride
along in the 201 response body. `airchain publish --strict` promotes
warnings to errors; `airchain publish --no-quality` skips the local
pre-flight (the server still applies its own gates). A gate reads only
keys that the schema for the document's kind defines.

### Publisher tier vocabulary

Stored on the publisher record as `tier`. Surfaced in API responses
(`tier` on a publisher, `publisher.tier` on node detail, `publisher_tier`
in lists) and rendered as a badge. Normative text in
[`registry-api.md` §11](./registry-api.md#11-publisher-tiers--verification).

| Value | Description |
|---|---|
| `community` | Default for any publisher. No badge. |
| `verified` | Shows the "Verified" badge. Set when the registry operator approves verification. |
| `enterprise` | A badge for a contractual relationship with the registry operator. |

A tier is a badge and nothing else. Tier, sponsorship and payment never
change what a publisher may publish, rate limits, quality gates, search
ranking, sort order or placement in listings.

**Publishing a commercial node requires a verified publisher.** This is a
verification rule, not a tier rule: a registry refuses to publish a
node manifest whose `metadata.license.kind` is `commercial` from a
publisher that is not verified. The verification criteria are
published, objective and open to every publisher
([`registry-api.md` §11.6](./registry-api.md#116-verification-criteria)).
A publisher requests verification through the API (§11.3), which a
registry's pages typically offer on the publisher manage page,
`/publishers/<publisher>/manage`; the registry operator decides.

### Visibility and downloads vocabulary

Stored as `visibility` on the publisher record, and on each node,
sub-chain and airchain. Orthogonal to `tier`:
visibility controls *who can see* them; the tier is only a badge.

For a publisher:

| Value | Description |
|---|---|
| `public` | Anyone can browse the publisher and its public nodes via the website and the JSON API. |
| `private` | Default for a new publisher. Publisher and its nodes are hidden from anonymous and unauthenticated browse. The publisher's members see all of it. A person the publisher gave access sees the publisher and what they have access to; everyone else gets a 404 (registry-api.md §2.1). |

For others to see a new publisher's nodes, an admin of the publisher sets
`visibility` to `public` (registry-api.md §5.6). The open reference set
publishes `example` as `visibility: public`.

For a node, a sub-chain or an airchain of a public publisher:

| Value | Description |
|---|---|
| `public` | Default. Anyone can browse it. |
| `private` | The publisher's members, and the people the publisher gave access to it, see it. Everyone else gets a 404 for its page and its manifest, and cannot download its image. Set at the first publish (`airchain publish --private`) or later (registry-api.md §5.2). |

A node also has `downloads`, which says who can download its image
through the registry's OCI proxy (registry-api.md §12.1). A sub-chain and
an airchain have no image and no `downloads`.

| Value | Description |
|---|---|
| `public` | Anyone who can see the node can download its image. With a public node of a public publisher, that is everyone, without an account. Set at the first publish when `metadata.license.kind` is `free`, or when the string form names an OSI-approved licence. |
| `restricted` | The publisher's members, and the people the publisher gave access to the node, can download its image. Set at the first publish of every other node. |

The publisher changes it at any time (registry-api.md §5.2). Later
publishes leave it as it is.

---

## Cross-links

- [Node Authoring Guide](../getting-started/node-authoring-guide.md)
- [Tutorial: Build Your First Node](../getting-started/tutorial-build-your-first-node.md)
- [Node Manifest spec (prose)](./node-manifest.md) (authoritative)
- [Node Manifest schema (JSON Schema)](./node-manifest.schema.json)
- [Node Manifest example](./examples/test-pattern.node.airchain.yaml)
  (the canonical test-pattern manifest)
- [Airchain Specification](./airchain-spec.md) (file format: crossing
  nodes, open inputs, sharing an airchain, deprecated refs, sub-chains)
- [Sub-chain schema](./subchain.schema.json)
- [Registry API](./registry-api.md)
- [Media types taxonomy](./media-types.md)
- [Catalog: open reference set](../../catalog/example/) (four nodes and
  two airchains)
