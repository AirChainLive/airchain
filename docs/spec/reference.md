# Node Manifest Field Reference

Field-by-field lookup for the **Node Manifest**, Draft 0.1 (unreleased).

This is **not** a spec rewrite. The authoritative documents are:

- Prose: [`node-manifest.md`](./node-manifest.md).
- Schema: [`node-manifest.schema.json`](./node-manifest.schema.json).
  Every table on this page is derived from it. Where a section intro names
  `$defs/<name>`, that is the schema definition the section describes.

The **airchain file** that instantiates nodes is
[`airchain-spec.md`](./airchain-spec.md), which is where `spec.sources[]` /
`spec.sinks[]` and the deprecated-ref rule (validation rule 14) live.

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

- "Required" means "required by the schema." Soft conventions (every
  numeric config *should* declare a `range`) are noted as "recommended."
- Type names match JSON Schema (`string`, `integer`, `number`, `boolean`,
  `array`, `object`). `enum` rows list the allowed values in the notes.
- Short example values are inline in backticks; most come from the
  test-pattern example.
- "Closed" means `additionalProperties: false` plus the vendor-extension
  pattern `^x-[a-z0-9]+-[A-Za-z0-9_.-]+$` (for instance `x-acme-ring-size`).
  "Open" means unknown keys are allowed. The only open objects are the
  ones whose shape belongs to another specification: `media.flowDefinition`
  (IS-04 Flow), `resources.crm.requirements` / `reference_platform`
  (JT-DMF CRM), `spec.config[].items` (JSON Schema),
  `integrations.nmos.is12.controlBlocks[]` items (IS-12),
  `integrations.vendorRest` (OpenAPI), `examples[].config` and
  `spec.performance`.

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
| `metadata.version` | string | **yes** | Strict semver `MAJOR.MINOR.PATCH` with optional pre-release and build metadata. `0.2.0`. |
| `metadata.manifestVersion` | string | **yes** | Const `"0.1"`. A runtime rejects any other value. |
| `metadata.publisher` | string | **yes** | Publisher identity and registry namespace. Pattern `^[a-z0-9][a-z0-9-]*$`. Registry addressing and the canonical image ref derive from it. `mxl-examples`. |
| `metadata.ref` | string | optional | Canonical registry reference `<publisher>/<name>`; when present it MUST equal `metadata.publisher` + `/` + `metadata.name`. Pattern `^[a-z0-9][a-z0-9-]*/[a-z][a-z0-9-]*$`. `mxl-examples/test-pattern`. |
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
what the registry shows and what the acquisition gate enforces. Runtime
entitlement is `spec.license`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `kind` | enum | **yes** (object form) | `free`: anyone may pull and run. `commercial`: an entitlement from the publisher is required to pull. `unspecified`: the publisher has not declared; **this is LOCKED**, treated exactly like `commercial` by registries, runtimes and CLIs. |
| `summary` | string (max 200) | optional | One-line plaintext summary shown next to the kind badge. |
| `terms_url` | string (uri-reference) | optional | Where the operator reads the full terms. |
| `contact` | string | optional | Email, `mailto:` URI or `https://` URL for licensing inquiries. The `commercial_license_no_contact` gate requires it when `kind: commercial`. |

Closed object.

Registry treatment:

| Manifest state | Registry treatment |
|---|---|
| `metadata.license` absent | Surfaced as `kind: unspecified`, which is locked: no anonymous pull. The `license_not_set` gate blocks publish. |
| String form (SPDX or `LicenseRef-`) | Source licence only; the registry MAY infer `kind` from OSI-approved identifiers, falling back to `unspecified`. Emits `license_legacy_form`. |
| Object form | Authoritative; used verbatim. |

`airchain pull` requires a licence token for `commercial` and `unspecified`
kinds.

---

## `metadata.image`

`$defs/metadataImage`. Closed object. The registry's OCI proxy resolves
`<publisher>/<node>:<version>` through `airchain.live`; the runtime pulls
`spec.provisioning.image`, which is a different string.

| Field | Type | Required | Notes |
|---|---|---|---|
| `ref` | string | **yes** | `<publisher>/<node>:<version>`, pattern `^[a-z0-9][a-z0-9-]*\/[a-z][a-z0-9-]*:[a-zA-Z0-9-_.+]+$`. `<publisher>` matches `metadata.publisher`, `<node>` matches `metadata.name` (so it starts with a letter), `<version>` matches `metadata.version`. The `image_ref_mutable_tag` gate rejects non-semver tags (`:latest`, `:main`, `:edge`). `mxl-examples/test-pattern:0.2.0`. |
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
| `replacement` | string | **yes** | What to use instead: another ref, a ref plus configuration, or an airchain-file binding such as `spec.sources[] entry with kind: external-source, protocol: ndi`. Say `none` explicitly when nothing replaces it. |

Deprecation governs **authoring**, never execution: registries keep serving
the manifest, runtimes keep reconciling instances already deployed against
it, and `airchain publish` accepts it, since publishing is how the
deprecation reaches consumers. A new or edited airchain file that uses the
ref is refused (airchain-spec validation rule 14), and editors stop
offering it. Set
`spec.ui.badge: deprecated` alongside: this block is what tooling reads,
the badge is what a person sees. `airchain inspect` renders the block
above the description.

---

## `spec.*`

`$defs/spec`. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `spec.role` | enum | **yes** | `source`, `transform`, `sink`, `analyzer`, `control`, `utility`. `utility` is the only role that may omit `integrations.mxl`. See `spec.role`. |
| `spec.provisioning` | object | **yes** | See `spec.provisioning`. |
| `spec.runtimePackages` | array of object | optional | See `spec.runtimePackages[]`. |
| `spec.requires` | array of string | optional | See `spec.requires[]`. |
| `spec.inputs` | array of object | optional | Typed input ports; every port is an MXL flow the node reads. |
| `spec.outputs` | array of object | optional | Typed output ports; every port is an MXL flow the node writes. |
| `spec.config` | array of object | optional | Operator-facing configuration parameters. |
| `spec.resources` | object | optional | See `spec.resources`. |
| `spec.performance` | object | optional | Free-form by design. See `spec.performance`. |
| `spec.health` | object | optional | Observability contract. |
| `spec.integrations` | object | conditional | **Required for every role except `utility`, with `integrations.mxl` present and `mxl.supported` true or absent.** |
| `spec.lifecycle` | object | optional | Startup and shutdown characteristics. |
| `spec.license` | object | optional | Runtime entitlement. Absent means `entitlement.model: none`. |
| `spec.ui` | object | optional | UI hints. |
| `spec.actions` | array of object | optional | Declarative actions. |
| `spec.preview` | object | optional | Inline preview stream. |

---

## `spec.provisioning`

`$defs/provisioning`. Closed object. How the runtime brings an instance to
life.

| Field | Type | Required | Notes |
|---|---|---|---|
| `spec.provisioning.type` | enum | **yes** | `container` only. |
| `spec.provisioning.image` | string | **yes** | Wire image reference the runtime pulls (`registry/repo:tag` or `@digest`). `ghcr.io/airchainlive/test-pattern:0.2.0`. |
| `spec.provisioning.platforms` | array of string | optional | OCI platforms the image is published for, pattern `^[a-z0-9]+/[a-z0-9_]+$`, unique. Default `[linux/amd64]`. `[linux/amd64, linux/arm64]`. |
| `spec.provisioning.user` | string | optional | Numeric `uid` or `uid:gid` the image runs as, pattern `^[0-9]+(:[0-9]+)?$`. Numeric only: a named `USER` cannot be mapped to the ownership of the MXL Domain tmpfs. Non-root recommended. `"1000:1000"`. |

The container contract is normative:

- one process per container;
- SIGTERM-clean MXL writer close;
- logs to stdout;
- configuration by environment or mounted file;
- no authored MXL paths or flow ids (see `integrations.mxl.domain`).

---

## `spec.runtimePackages[]`

`$defs/runtimePackage`. Closed object; the
array is `uniqueItems`. Run-time artifacts the runtime delivers beside the
service image: model weights as an OCI image volume, a licensed library as
an init-container copy.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable identifier, pattern `^[a-z][a-z0-9-]*$`. |
| `kind` | enum | **yes** | `image-volume`: an OCI image mounted read-only as a volume (Kubernetes image volumes). `init-container`: an image whose contents are copied into a shared `emptyDir` before the service starts. |
| `ref` | string | **yes** | OCI reference of the package image. |
| `mountPath` | string | **yes** for `image-volume` | Where the package appears inside the service container. Optional for `init-container`. |
| `description` | string | optional | Free-form. |
| `optional` | boolean | optional | Default `false`. `true` when the node runs, degraded, without this package. |

---

## `spec.requires[]`

Array of string, each matching
`^[a-z][a-z0-9-]*$`, unique. Runtime features or licensed components the
node needs before it can start, declared so a runtime can refuse with a
condition instead of crash-looping and a registry can label the node.

| Value | Meaning |
|---|---|
| `st2110` | The host provides SMPTE ST 2110 networking. |
| `ptp` | A PTP clock is available to the node. |
| `gpu` | A GPU is scheduled to the node. Detail (vendor, driver, CUDA version, compute capability) goes in `spec.resources.accelerators`. |
| `npu`, `dpu`, `fpga` | An NPU, DPU or FPGA is scheduled to the node; detail as for `gpu`. |
| `fabrics` | The runtime provides mxl-fabrics cross-host replication. |
| `ndi-runtime` | The NDI runtime library is present. |
| `x-<vendor>-<feature>` | Vendor-defined feature. |

**This is not licensing.** `requires` names what the runtime must provide;
`spec.license` names what the operator or publisher must provide. A
licensed library delivered beside the image is a `runtimePackages[]` entry.

---

## `spec.inputs[]` / `spec.outputs[]`

Both arrays use `$defs/port`. Closed object. Every port is an MXL flow the
node reads (input) or writes (output).

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable, unique within the node. pattern `^[a-z][a-z0-9_-]*$`. Used in connection refs `<node>.<port>`. `video_out`. |
| `displayName` | string | optional | Editors fall back to `id`. |
| `description` | string | optional | Free-form. |
| `required` | boolean | optional | Default `false`. `true`: a chain MUST connect this port. |
| `media` | object | **yes** | What the flow carries. See `media.*`. |
| `maxConnections` | integer (min 1) | optional | Maximum concurrent connections: fan-out for outputs, fan-in for inputs. Unbounded if absent. |
| `cardinality` | object | optional | A dynamic port family: a port declared once that a chain may instantiate N times. See `cardinality`. |

### `cardinality`

`$defs/portCardinality`. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `min` | integer (min 0) | optional | Default `1`. |
| `max` | integer (min 1) | optional | Omit for unbounded. |
| `indexPattern` | string | optional | Template for the instantiated port ids; MUST contain `{index}`. `pip-video-{index}`. |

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
| `tags` | object | IS-04 tags; each value is an array of string, e.g. `urn:x-nmos:tag:grouphint/v1.0`. |

#### `media.constraints` keys

`$defs/mediaConstraints`. Closed object; a key not
listed here is rejected unless it is `x-<vendor>-*`. Constraints declare
capability; a runtime MAY propagate the upstream flow definition into a
reader's effective format.

| Key | Applies to | Type | Notes |
|---|---|---|---|
| `width`, `height` | video | array of integer (min 1) | Allowed pixel dimensions. `[1920, 1280]`, `[1080, 720]`. |
| `frameRates` | video | array of number \| rational | Each item is a number in fps (min 0) or a `{numerator, denominator}` rational for an exact match against `flowDefinition.grain_rate`. `[25, 29.97, { numerator: 30000, denominator: 1001 }]`. |
| `interlaceModes` | video | array of enum | `progressive`, `interlaced_tff`, `interlaced_bff`, `interlaced_psf`. |
| `colorspace` | video | enum \| array of enum (unique) | `BT601`, `BT709`, `BT2020`, `BT2100`; the same vocabulary as `flowDefinition.colorspace`. |
| `transfer` | video | enum \| array of enum (unique) | `SDR`, `HLG`, `PQ`; the same vocabulary as `flowDefinition.transfer_characteristic`. |
| `sampleRates` | audio | array of integer (Hz, min 1) | `[48000]`. |
| `channels` | audio | array of integer (min 1) | `[2]`. |
| `channelsMatch` | audio, inputs only | string | Bind this port's channel count to another port's resolved value (that port's `id`). |
| `did`, `sdid` | `video/smpte291` | string | ANC DID and SDID byte, hex, pattern `^0x[0-9a-fA-F]{2}$`. `0x60`. |
| `codecs` | framed vendor payloads | array of string (unique) | RFC 6381 `codecs` values, e.g. `avc1.640028`, `hvc1.1.6.L120.90`, `mp4a.40.2`, `opus`. Capability ceiling: each value means that codec and profile at that level or lower, on input and output ports alike. Never a configured setting; a running flow's exact value comes from its bitstream and flow definition. |
| `profile`, `level` | vendor data payloads | string \| array of string | Codec profile and level. |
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

`$defs/configParam`. Closed object. Also the shape of each
`spec.actions[].input[]` entry.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Stable parameter ID, unique within `spec.config`. Pattern `^[a-z][a-z0-9_]*$` (snake_case). `tone_hz`. |
| `type` | enum | **yes** | `string`, `number`, `integer`, `boolean`, `enum`, `object`, `array`, `secret-ref`, `node-ref`. |
| `displayName` | string | optional | **Recommended on every entry.** |
| `description` | string | optional | Tooltip text in editors. |
| `default` | any | optional | Default value; type matches `type`. |
| `values` | array | required when `type: enum` | Allowed enum values. `[smpte, snow, black, checkers]`. |
| `range` | array of number, exactly 2 | recommended for `number` and `integer` | `[min, max]`. `[20, 20000]`. **Separate `min` / `max` keys are not allowed**; the object is closed. |
| `unit` | string | optional | Display unit (`Hz`, `fps`, `LUFS`, `Mbps`). |
| `required` | boolean | optional | Default `false`. `true`: the runtime refuses to start without an operator-supplied value. |
| `requiresRestart` | boolean | optional | Default `false`. Changing the value restarts the node rather than applying live. |
| `items` | object | optional | JSON Schema for the elements of an `array` parameter, or for the value of an `object` parameter. Open by design. |
| `placeholder` | boolean | optional | Default `false`. Marks a rate or raster value a runtime overrides from the upstream flow definition (format propagation). Advisory. `frame_rate` in the test-pattern example. |

---

## `spec.resources`

`$defs/resources`. Closed object with four keys.

| Field | Type | Required | Notes |
|---|---|---|---|
| `requests` | object | optional | Quantities the node needs. Keys `cpu`, `memory`, `gpu`, `hugepages`, each a Kubernetes quantity string: an integer or decimal with an optional suffix `m`, `k`, `M`, `G`, `T`, `P`, `E`, `Ki`, `Mi`, `Gi`, `Ti`, `Pi` or `Ei` (`500m`, `2`, `256Mi`, `4Gi`). Closed. `{ cpu: 500m, memory: 256Mi }`. |
| `limits` | object | optional | Same keys and quantity form as `requests`; the ceiling. |
| `accelerators` | array | optional | Accelerator devices the node uses; see `spec.resources.accelerators[]` below. |
| `crm` | object | optional | JT-DMF Compute Resource Management manifest body (`apiVersion: mxl.media.fn/v1alpha1`, `kind: MxlMediaFunctionParameters`): the `requirements` and `reference_platform` objects, verbatim. Registries emit the CRM manifest from this block; orchestrators consume it unchanged. Closed at this level; both children are open. |

`requests` / `limits` stay for Kubernetes-shaped runtimes; `crm` is the
DMF-side description of the same need. The quantity pattern is
`^[0-9]+(\.[0-9]+)?(m|k|M|G|T|P|E|Ki|Mi|Gi|Ti|Pi|Ei)?$`.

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

`$defs/accelerator`. Closed. Normative text in node-manifest section 8.4.

| Field | Type | Required | Notes |
|---|---|---|---|
| `kind` | enum | **yes** | `gpu`, `npu`, `dpu`, `fpga`. |
| `use` | enum | **yes** | `required` (the node cannot start without it; `kind` MUST be in `spec.requires`) or `optional` (used when present). |
| `vendor` | string | optional | `nvidia`, `amd`, `intel`, `apple`, `any` (default), `x-<vendor>-<name>`. |
| `driver` | version range | optional | Host driver, vendor numbering. `">=580"`. |
| `memory` | quantity | optional | Minimum device memory per device. `8Gi`. |
| `apis` | array | optional | `$defs/acceleratorApi`, below. |

`$defs/acceleratorApi`. Closed.

| Field | Type | Required | Notes |
|---|---|---|---|
| `name` | string | **yes** | `cuda`, `nvenc`, `nvdec`, `nvjpeg`, `tensorrt`, `vulkan`, `opencl`, `rocm`, `hip`, `level-zero`, `oneapi`, `vaapi`, `vdpau`, `metal`, or `x-<vendor>-<api>`. |
| `version` | version range | optional | API version the host must support. For `cuda`, the CUDA runtime in the image (`">=13.0"`). |
| `computeCapability` | version range | optional | `cuda` only. GPU architectures the kernels run on (`">=7.5"`). |

A version range (`$defs/versionRange`) is a version (`13.0`), one comparator (`>=13.0`) or two bounds separated by a space (`>=13.0 <14.0`).

---

## `spec.performance`

Free-form object by design (`additionalProperties: true`); the schema
defers the conventional keys to this page. Whether it gets a schema is an
open question (node-manifest.md section 13).

| Field | Type | Notes |
|---|---|---|
| `latency.typicalMs` | number | Typical added latency. |
| `latency.maxMs` | number | Worst-case added latency. |
| `throughput.realtime` | boolean | Holds realtime under nominal load. |
| `throughput.uncompressedHd` | boolean | Sustains uncompressed HD video. |
| `throughput.maxChannels` | integer | Audio max channel count. |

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
| `id` | string | **yes** | Pattern `^[a-z][a-z0-9_]*$`. `grains_written_total`. |
| `type` | enum | **yes** | `counter`, `gauge`, `histogram`, `summary`. |
| `displayName` | string | optional | — |
| `description` | string | optional | Human-readable description. |
| `unit` | string | optional | Display unit (`LUFS`, `Mbps`, `ns`). |
| `source` | object | optional | How a runtime fetches the metric. Closed. Absent means Prometheus with the metric `id` as the metric name. |
| `source.transport` | enum | **yes** when `source` is present | `prometheus`, `json-field`, `websocket`, `grpc`. |
| `source.locator` | string | optional | Transport-specific: a Prometheus metric name; `<METHOD> <path> <dotted.field>` or `<path>#<json-pointer>` for `json-field`. `airchain_grains_written_total`. |

### `spec.health.events[]`

`$defs/event`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | **yes** | Pattern `^[a-z][a-z0-9_]*$`. `writer_restarted`. |
| `severity` | enum | **yes** | `info`, `warning`, `critical`. |
| `description` | string | optional | Human-readable description. |

---

## `spec.integrations`

`$defs/integrations`. Closed object. `mxl` and `nmos`
are schematized; `standards` and `vendorRest` are the only other named
blocks; any other integration (a GStreamer, DPDK or vendor-SDK note) is a
vendor extension named `x-<vendor>-<key>`. **Required for every role
except `utility`, with `mxl` present and `mxl.supported` true or absent.**

### `integrations.mxl`

`$defs/mxlIntegration`. Normative. Closed object.

| Field | Type | Required | Notes |
|---|---|---|---|
| `supported` | boolean | optional | Default `true`. `false` is legal only for `role: utility`; every other role must leave it true or absent. |
| `version` | string | optional | Semver range of the MXL SDK the node is built against. Default `>=1.1.0 <2.0.0`; this draft targets 1.1.0 and the Flow API is unchanged across 1.x. |
| `role` | array of enum | **yes** unless `supported: false` | One or two of `reader`, `writer`, unique. |
| `flowTypes` | array of enum | **yes** unless `supported: false` | `video`, `audio`, `ancillary`, `data`, `event`, unique. `[video, audio]`. |
| `capabilities` | object | optional | MXL features used, distinguished by minor version without ABI breaks. Closed. |
| `capabilities.fabrics` | boolean | optional | Reads or writes flows replicated across hosts by mxl-fabrics (MXL 1.1). |
| `capabilities.syncGroups` | boolean | optional | Uses Flow Synchronization Groups (MXL 1.1). |
| `capabilities.eventFlows` | boolean | optional | Reads or writes event flows (MXL 1.2; reserved until released). |
| `domain` | object | optional | How the node receives its Domain. Closed. |
| `domain.env` | string | optional | Environment variable through which the runtime hands the node its MXL Domain path. Default `MXL_DOMAIN`. |
| `domain.readsDomainDefinition` | boolean | optional | Default `false`. `true`: the node reads `domain_def.json` to learn the Domain's UUID (BCP-007-03). |
| `fabrics` | object | optional | Cross-host replication needs. Closed. |
| `fabrics.role` | enum | optional | `initiator`, `target`, `both`. |
| `fabrics.providers` | array of enum | optional | `tcp`, `verbs`, `efa`, `shm`, unique. |
| `fabrics.linuxCapabilities` | array of string | optional | Linux capabilities the container needs, e.g. `IPC_LOCK`, `SYS_RESOURCE`. |

Normative statements the block encodes:

- The Domain is **runtime-provided** and dual-identified: a path for the
  SDK, a UUID for NMOS. The node MUST NOT assume a path; it reads the
  variable named by `domain.env`.
- **Flow ids are never authored.** The node receives the ids of flows it
  reads and derives the ids of flows it writes from its own identity and
  output port.
- `version` is a semver range; the runtime matches its SDK against it.
- `capabilities` names the MXL minor-version features the node uses, so a
  runtime without them can refuse with a condition rather than fail late.
- `fabrics` describes what the node needs for cross-host replication;
  target-information exchange is a runtime concern.

### `integrations.nmos`

`$defs/nmosIntegration`. Closed object. The runtime registers the node and
is the IS-05 controller for every MXL leg.

| Field | Type | Required | Notes |
|---|---|---|---|
| `supported` | boolean | optional | Default `true`. |
| `is04.version` | string | optional | IS-04 version range; BCP-007-03 requires `>=1.3` (the default). |
| `is05.version` | string | optional | IS-05 version range; BCP-007-03 requires `>=1.2` (the default). |
| `is12.supported` | boolean | optional | Default `false`. IS-12 Control Protocol. |
| `is12.controlBlocks` | array of object | optional | IS-12 control model bound to config parameters. Each block is an open object. |
| `bcp00703` | boolean | optional | Default `true`. Implements AMWA BCP-007-03 (NMOS Support for MXL): transport `urn:x-nmos:transport:mxl`, IS-05 transport parameters `mxl_domain_id` and `mxl_flow_id`, `domain_def.json`. |
| `receiverCapabilities` | boolean | optional | Default `true`. Advertises BCP-004-01 Receiver Capabilities. |

### `integrations.standards`

An array of string naming the standards the node implements at its edges,
e.g. `["SMPTE ST 2110-30", "EBU R 128"]`.

### `integrations.vendorRest`

Vendor control API: base path and OpenAPI document, or an
`endpoints[].{path, methods, description}` list. Open by design.

### Other integration sub-objects

Any other block is rejected because `integrations` is closed. Libraries
the node uses internally (GStreamer, DPDK, MTL, an SDK) do not appear in the
manifest at all; a GPU or CUDA need goes in `spec.resources.accelerators`,
and a runtime library the host must provide goes in `spec.requires`
(`ndi-runtime`) or `spec.runtimePackages`. See node-manifest section 10 for
what a vendor key is for.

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
| `entitlement.model` | enum | **yes** | `none`: no runtime entitlement. `byol`: the operator supplies a vendor licence secret. `dsl`: the node obtains a lease from a DSL control plane the publisher names. |
| `entitlement.onMissingLicense` | enum | optional | `STOP` (default) or `DEGRADE`: what the node does when no entitlement is available at start. |
| `entitlement.byol` | object | **yes** when `model: byol` | Holds `secretRef`. |
| `entitlement.byol.secretRef.path` | string | **yes** | Secret URI: `vault://`, `env://`, `aws-sm://`, `azure-kv://`, `gcp-sm://`, or `k8s://<secret-name>`. |
| `entitlement.byol.secretRef.format` | enum | optional | `opaque` (default), `jwt`, `json`, `x509`. |
| `entitlement.byol.secretRef.envVar` | string | optional | Env var the runtime injects. Default `AIRCHAIN_LICENSE`. |
| `entitlement.dsl` | object | **yes** when `model: dsl` | DSL control-plane binding. |
| `entitlement.dsl.controlPlane` | string (uri) | **yes** | Base URL of the publisher's DSL control plane. |
| `entitlement.dsl.app` | string | **yes** | DSL application identifier. |
| `entitlement.dsl.allowedModalities` | array of enum | optional | `time`, `process`, `outcome`, `credit`, `perpetual`, unique. |
| `entitlement.dsl.dimensions[]` | array of object | optional | Each `{name (required), maxQuantity (number, min 0)}`. |
| `entitlement.dsl.defaultPolicy.renewBeforeSeconds` | number (min 0) | optional | Renew the lease this long before expiry. |
| `entitlement.dsl.defaultPolicy.offlineGraceSeconds` | number (min 0) | optional | How long the node keeps running without reaching the control plane. |
| `entitlement.dsl.defaultPolicy.onGraceExhausted` | enum | optional | `DRAIN`, `DEGRADE`, `STOP`. |
| `issuer.name` | string | optional | Display name of the licence issuer. |
| `issuer.url` | string (uri) | optional | Issuer homepage. |
| `issuer.contact` | string | optional | Email or URL for licensing inquiries. |
| `display.name` | string | optional | Operator-facing licence name. |
| `display.url` | string (uri) | optional | Licence URL. |
| `display.termsSummary` | string | optional | Plain-language summary. |
| `display.trial.available` | boolean | optional | Whether a trial is offered. |
| `display.trial.url` | string (uri) | optional | Trial signup page. |

The registry is an entitlement registry and acquisition gate: it displays
this block and gates who may pull, and it never issues leases or enforces
policy.

---

## `spec.ui`

`$defs/ui`. UI hints for registries and editors. Closed at every level.

| Field | Type | Notes |
|---|---|---|
| `displayName` | string | Falls back to `metadata.name` humanized. The `displayName_trivial` gate rejects a Title-cased copy of the slug. `Test Pattern`. |
| `shortDescription` | string (max 200) | Blurb for cards. |
| `longDescription` | string | Markdown-capable detail copy. |
| `icon` | string | URI, relative path, or `builtin:<id>`. |
| `categories` | array of string | Coarse taxonomy: `audio`, `video`, `ingress`, `egress`, `compositing`, `analysis`, `control`, `utility`. |
| `tags` | array of string | Free-form search tokens. |
| `color` | string | Hex colour `#rgb`, `#rrggbb` or `#rrggbbaa`. |
| `badge` | enum | `vendor`, `community`, `certified`, `beta`, `deprecated`. `certified` is reserved for the registry operator. |
| `config.schemaRef` | string | JSON Pointer or URI to the form's schema; conventional value `#/spec/config`. |
| `config.layout.groups[]` | array of object | Each `{id (required), title, fields[] (required), collapsed (default false)}`. Closed. |

There is no `spec.ui.custom` key; a vendor panel declaration goes under
`x-<vendor>-*`.

---

## `spec.actions[]`

`$defs/action`. Declarative node actions surfaced as buttons. Closed
object. The dispatch protocol is out
of scope: editors render the buttons, runtimes do not yet dispatch.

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

Required. `utility` is the only role
that may omit `integrations.mxl` or declare `mxl.supported: false`.

| Value | Description | Validator rule |
|---|---|---|
| `source` | Produces media. Expected zero media `inputs`. | Soft warning if media inputs are declared. |
| `transform` | Consumes and produces media. | None (advisory). |
| `sink` | Consumes media. Expected zero media `outputs`. | Soft warning if media outputs are declared. |
| `analyzer` | Consumes media; produces observations. | **Hard rule**: at least one output whose `media.flowType` is `data` or `event`, OR at least one `spec.health.metrics` entry. |
| `control` | Drives other nodes via control messages. | None (advisory). `integrations.mxl` is still required. |
| `utility` | Does not fit the above. | May omit `integrations.mxl` or set `mxl.supported: false`. |

Examples by role, from the open reference set (`catalog/mxl-examples/`) and
`docs/spec/examples/`:

- `source`: [`mxl-examples/test-pattern`](./examples/test-pattern.node.airchain.yaml),
  the exemplar; [`file-loop`](../../catalog/mxl-examples/file-loop.manifest.airchain.yaml),
  [`file-playlist`](../../catalog/mxl-examples/file-playlist.manifest.airchain.yaml).
  An ingest from outside the graph is not a source node; it is a
  `spec.sources[]` binding in the airchain file, and a publisher that
  shipped `*-ingress` nodes deprecates them with `metadata.deprecated`.
- `sink`: [`file-record`](../../catalog/mxl-examples/file-record.manifest.airchain.yaml).
- `utility`: [`hello-broadcast`](../../catalog/mxl-examples/hello-broadcast.manifest.airchain.yaml),
  [`manifest-linter`](../../catalog/mxl-examples/manifest-linter.manifest.airchain.yaml).

A `role: source` node is a media source the runtime *runs*: a generator, a
file playout node. A signal arriving from outside the graph is not a node;
it is a `spec.sources[]` binding (airchain-spec.md principle 9). Deprecated
ingress manifests may still declare `role: source`, but they are not the
pattern to copy.

---

## `spec.preview`

`$defs/preview`. Inline preview stream declaration. Closed; `transport`
and `endpoint` are required when the block is present.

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
| `name` | string | **yes** | `1080p59.94 bars, stereo`. |
| `description` | string | optional | Free-form. |
| `config` | object | optional | Values keyed by `spec.config[].id`. Open. `{ pattern: smpte, frame_rate: 59.94 }`. |

---

## Extension namespace

Every closed object accepts keys matching `^x-[a-z0-9]+-[A-Za-z0-9_.-]+$`,
that is `x-<vendor>-<key>`. A conforming validator MUST accept them
wherever they appear and MUST NOT attach meaning to them.
A bare `x-<key>` with no vendor segment does not match and is rejected.

Vendor keys are opaque to validators, registries and other runtimes;
only the runtime that defines a key under its own prefix may act on it.

---

## What is **not** in this draft

Do not author manifests that reference these.

| Feature | Status |
|---|---|
| A chain (airchain-file) validator | The CLI validates manifests only; the chain file is a reference format with a per-runtime conformance table. |
| A DSL lease issuer | The registry displays `spec.license` and gates acquisition; leases come from the publisher's control plane named in `entitlement.dsl.controlPlane`. |
| Per-node metering | `entitlement.dsl.dimensions` declares what a lease may meter; nothing in the manifest or the registry counts. |
| An `event/*` payload registry beyond the DIT reference | `event/smpte:<DIT>` points at the DIT register; `event/x-<vendor>:*` labels are vendor-defined until upstream's event-flow work settles the scheme. |
| Action dispatch wire protocol | `spec.actions[]` declares the surface; dispatch is out of scope. |

---

## Registry-side vocabulary

A registry keeps a set of fields that live
**on the registry**, not in the manifest. They show up in API responses
and on the website, and the manifest references them indirectly (a
publisher's `tier` / `visibility` is a property of the publisher, not
the node). This section pins the vocabulary so authors and integrators
agree on what each label means.

### Quality-gate codes (publish-time, airchain.live)

Layered on top of the schema. The full prose lives in
[`registry-api.md` §10](./registry-api.md#10-publish-time-quality-gates-airchainlive);
the per-code summary:

| Code | Severity | Triggered when |
|---|---|---|
| `description_too_short` | error | `metadata.description` < 80 characters. |
| `displayName_trivial` | error | No `spec.ui.displayName`, or the value is a Title-cased copy of the slug, identical to the publisher slug, or < 3 Levenshtein edits from `metadata.name`. |
| `license_not_set` | error | `metadata.license` missing OR object form's `kind` not in `{free, commercial, unspecified}`. The legacy SPDX-string form passes this gate but emits `license_legacy_form`. |
| `commercial_license_no_contact` | error | `metadata.license.kind == "commercial"` but `metadata.license.contact` empty. |
| `image_ref_mutable_tag` | error | `metadata.image.ref` set with a non-semver tag (`:latest`, `:main`, `:edge`, etc.). Pre-release tags (`-rc.1`) accepted. |
| `health_no_endpoints` | error | `spec.health` declared but with zero `probes` / `metrics` / `events`. (Absent `spec.health` triggers the warning `no_health_block` instead.) |
| `no_examples` | warning | `examples` block missing or empty. |
| `no_homepage_url` | warning | `metadata.homepage` missing. |
| `no_tags` | warning | `metadata.tags` missing or empty. |
| `no_long_description` | warning | `spec.ui.longDescription` missing. |
| `no_health_block` | warning | `spec.health` absent entirely. |
| `license_legacy_form` | warning | `metadata.license` is the SPDX-string form, which declares only the source licence. Use the object form to declare the posture. |

Errors block publish (HTTP 422 `QUALITY_GATE_FAILED`); warnings ride
along in the 201 response body. `airchain publish --strict` promotes
warnings to errors; `airchain publish --no-quality` skips the local
pre-flight (the server still applies its own gates). The gates see only
the schema keys, because `metadata` is closed.

### Publisher tier vocabulary

Stored on the `publishers` row as `tier`. Surfaced in API responses
under `publishers.tier` and rendered as a badge on detail pages.

| Value | Description |
|---|---|
| `community` | Default. Anyone can register a publisher and publish under standard rate limits and quality gates. No badge. |
| `verified` | Publisher vetted by the registry operator. Visible "Verified" badge on public surfaces. Allowed to publish commercial nodes (today the gate is advisory; the registry surfaces the publisher as trusted). Slight publish-rate-limit relax (declarative; per-tier numbers are registry policy). |
| `enterprise` | Paying or contractual relationship. All of `verified` plus private-org / per-tenant isolation where the registry offers it. Today this is a label only. |

Tier promotion is a manual operator action gated by
`SITE_ADMIN_EMAILS` on the registry; community-tier publishers
self-serve a verification request through `/publishers/<publisher>/manage`
(see [`registry-api.md` §11](./registry-api.md#11-publisher-tiers--verification)
for the endpoints).

### Publisher visibility vocabulary

Stored on the `publishers` row as `visibility`. Orthogonal to `tier`:
visibility controls *who can see* the publisher's nodes, tier controls
*what registry features* the publisher gets.

| Value | Description |
|---|---|
| `public` | Default. Anyone can browse the publisher and its nodes via the website and the JSON API. The OCI proxy still gates `commercial` and `unspecified` nodes behind a licence token. |
| `private` | Publisher and its nodes are hidden from anonymous and unauthenticated browse. Holders of an in-scope licence token (`scope_kind: publisher` or `scope_kind: catalog`) see the publisher; everyone else gets a 404. |

The open reference set publishes `mxl-examples` as `visibility: public`. Authors of new publishers default to `public` unless they have
a specific reason to hide.

---

## Cross-links

- [Node Authoring Guide](../getting-started/node-authoring-guide.md)
- [Tutorial: Build Your First Node](../getting-started/tutorial-build-your-first-node.md)
- [Node Manifest spec (prose)](./node-manifest.md) (authoritative)
- [Node Manifest schema (JSON Schema)](./node-manifest.schema.json)
- [Node Manifest example](./examples/test-pattern.node.airchain.yaml)
  (the canonical test-pattern manifest)
- [Airchain Specification](./airchain-spec.md) (file format: source and
  sink bindings, deprecated refs)
- [Registry API](./registry-api.md)
- [Media types taxonomy](./media-types.md)
- [Catalog: open reference set](../../catalog/mxl-examples/)
