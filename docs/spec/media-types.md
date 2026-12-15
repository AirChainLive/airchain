# Media Types

**Status:** Draft 0.1, unreleased. This document is a short reference and is not normative. The normative text is [`node-manifest.md`](./node-manifest.md) section 4 (media types and flow definitions) and section 5 (data and event ports); the schema is [`node-manifest.schema.json`](./node-manifest.schema.json), `$defs/mediaType` and `$defs/media`.

Every port on a node declares one `media.type`. That string is one of a closed set, carries no parameters, and names the MXL flow the port reads or writes. Capability is in `media.constraints`, the default format is in `media.flowDefinition` (the IS-04 Flow template, as MXL's `flow_def.json` carries it), and the payload schema is in `media.schema`. Whether a stock MXL SDK can read the flow is in `media.requiresSdkExtension`.

## Registered MXL types

MXL v1.1.0 (GA 2026-09-09) defines exactly these grain formats. The strings are the AMWA media-types register entries for MXL (register updated 2026-09-25) and are used verbatim.

| `media.type` | `flowType` | NMOS `format` | Carries |
|---|---|---|---|
| `video/v210` | `video` | `urn:x-nmos:format:video` | 10-bit 4:2:2 video grains |
| `video/v210a` | `video` | `urn:x-nmos:format:video` | v210 fill plus key |
| `audio/float32` | `audio` | `urn:x-nmos:format:audio` | 32-bit float PCM, interleaved; `channel_count` in the flow definition |
| `video/smpte291` | `ancillary` | `urn:x-nmos:format:data` | SMPTE ST 291 ancillary packets (captions, timecode, SCTE-104 in VANC); `did` and `sdid` in `constraints` |

These four, and MXL event flows once released, are the open types: the only flows the airchain spec curates. Vendor flows are modelled but not curated: the vendor declares a vendor media type, `media.flowType`, `media.requiresSdkExtension` and any `spec.requires[]`, and registries surface those requirements (node-manifest.md section 5.0).

For a registered type `media.flowType` is derived and may be omitted. Parameters do not appear in the type string.

## Data flows are containers

A `data` MXL flow (`urn:x-nmos:format:data`) is a container, and its payload typing is not standardized. The stock SDK creates exactly one kind, `video/smpte291`. Any other payload is a vendor type and is declared as one (node-manifest.md section 5.1, the six-point rule, states the requirements):

- the type is `application/x-<vendor>-<name>` or `urn:x-<vendor>:format:<name>`;
- the port sets `media.flowType` and `media.requiresSdkExtension: <vendor>-<extension>/<major>` (the schema requires both);
- the port can also set `constraints.maxPayloadBytes`, `constraints.codecs[]` (RFC 6381 codec strings, profile and level included) and `media.schema`;
- `application/x-encoded`, `mxl:grain_payload_size` and any `mxl:`-prefixed flow-definition key are not defined and are not used; vendor flow-definition keys carry the vendor prefix (`x-<vendor>:<key>`).

Encoded essence over MXL (H.264, HEVC, AAC, CMAF) is a declared, namespaced vendor extension until upstream defines a coded-essence flow type.

## Event flows

`event/*` is reserved for MXL 1.2 event flows (`urn:x-nmos:format:event`): non-periodic, variable-size timed events, 4096-byte entries with fragmentation, deque semantics, and a data-item type label. Two forms: `event/smpte:<6 hex digits>` for a SMPTE ST 2110-41 Data Item Type register entry, and `event/x-<vendor>:<name>` for a vendor label. An event port's `flowType` is `event`; the node lists `event` in `integrations.mxl.flowTypes` and should set `capabilities.eventFlows: true`. `constraints.maxEventBytes` bounds the logical event. Event flows are the intended home for sporadic data (SCTE-35, cues, tally, analysis, telemetry) once MXL 1.2 is released; until then it travels as a declared vendor data flow (node-manifest.md section 5.3).

## Anything else

Any other string fails validation, including MIME-like strings with parameters and unregistered forms such as `video/uncompressed`, `audio/pcm`, `data/json` or `video/compressed`. A data payload names a vendor type or an event type.

## Connection compatibility

Two ports are connectable when (node-manifest.md section 5.1 point 6 and section 5.2):

1. `media.type` is equal.
2. `media.requiresSdkExtension` is compatible: both absent, or both present and identical.

A chain validator refuses a connection that fails either test. An editor can additionally check that the output's declared format (its `flowDefinition`, or the upstream flow at run time) falls inside the input's `constraints`, resolving `channelsMatch` against the port it names; that check is advisory, because a runtime can propagate the upstream flow definition into a reader (format propagation, node-manifest.md section 3.4).

## Why registered strings

A MIME-like scheme with parameters was considered, because MIME types, SDP, NMOS flow types and GStreamer caps each seemed too narrow. In practice interoperability is the point: the AMWA register, BCP-007-03 and MXL's own `flow_def.json` all use the same four strings, and IS-04 already carries every parameter such a scheme would put in the type. The spec therefore uses the registered strings and the IS-04 flow definition, and keeps a namespaced vendor form for what upstream has not defined.

## Settled questions

1. **Canonical `format` values or open strings?** The four registered strings are the set; vendor payloads are namespaced; there is no `constraints.format`, because the type string is the format.
2. **Container media types (a transport stream carrying video, audio and ancillary)?** A multiplex is a transport boundary: a crossing node demultiplexes it on ingest or multiplexes it on egress (airchain-spec.md principle 9). Inside the graph every port is one MXL flow. There is no `container/*` type.
3. **Colorimetry in the type or in configuration?** Neither. `flowDefinition.colorspace` and `transfer_characteristic` carry the template; `constraints.colorspace` and `transfer` carry capability.
4. **Timed data (timecode, captions, triggers)?** Captions and other ST 291 ancillary data are `video/smpte291`; other timed data (SCTE-35, cues, tally, analysis, telemetry) is a declared vendor data flow today and is intended for event flows once MXL 1.2 is released (this draft does not say whether it must then move, node-manifest.md section 13, "Limits of this draft"); compressed essence is a declared vendor extension until upstream defines a coded flow type.
