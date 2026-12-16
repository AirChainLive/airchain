# airchain quickstart

Run an airchain graph locally with one command. No registry account, no
broadcast hardware, no Kubernetes. Two media functions share an MXL
Domain, a small platform service takes them live over NMOS, and a playable
MP4 lands on disk.

What you're running:

```
   test-pattern        mxl-domain          file-record
   ┌────────────┐     ┌─────────┐     ┌──────────────┐
   │ SMPTE bars │ ──> │   MXL   │ ──> │  H.264 + AAC │ ──> recordings/output.mp4
   │ + tone     │     │ shmem   │     │   mp4mux     │
   └────────────┘     └─────────┘     └──────────────┘
       (writer)         (fabric)          (reader)
          ▲                                  ▲
          └──────── platform (IS-05) ────────┘
```

The same graph is in the catalog as an airchain file:
[`catalog/example/quickstart.airchain`](../../catalog/example/quickstart.airchain),
published as `example/quickstart`. It names the two nodes by ref,
connects the video flow and the audio flow, and carries the settings in
`settings/`. The compose file here stands in for a runtime and runs that
graph by hand. See [The same graph as an airchain](#the-same-graph-as-an-airchain).

Each node is a container with two HTTP interfaces, both for the platform:

- its settings endpoint, `GET` and `PUT` `/settings` on port 8080
  ([node-manifest.md, section 8.2](../../docs/spec/node-manifest.md));
- its NMOS APIs on port 3212: the IS-04 Node API, which lists the node's
  Senders and Receivers, and the IS-05 Connection API, which takes each
  flow live ([node-manifest.md, section 6](../../docs/spec/node-manifest.md)).

## Prerequisites

* **Docker with Compose v2.** That's it for the headline demo.
* On macOS, Docker Desktop.

The MXL Domain is the directory `/dev/shm/airchain-quickstart` of the
Docker host: shared memory, which every service mounts at `/mxl-domain`.
On a Linux host it is the host's own `/dev/shm`. With Docker Desktop it is
inside Docker's Linux VM. The nodes remove their flows when they stop. The
directory and its `domain_def.json` stay until you remove them or the host
restarts.

The images of the two nodes come from `airchain.live`, where they are
published for linux/amd64 and linux/arm64, about 300 MB each. The
`platform` service runs the script `go-live.py` in a third image,
`python:3.12-alpine` from Docker Hub. Docker pulls all three on the first
run, without a login.

## Run it

```bash
git clone https://github.com/AirChainLive/airchain.git
cd airchain/examples/quickstart
docker compose up
```

The two nodes start and wait for their settings. Then the `platform`
service does a platform's job, in this order, and prints each step. Your
Domain and flow ids differ; the NMOS ids of the nodes are the same on
every run, because each derives from the node's host name and port:

```
[platform] gave /mxl-domain to uid 1000
[platform] wrote /mxl-domain/domain_def.json
[platform] MXL Domain /mxl-domain, id c52d31c8-508c-41a4-ae37-52eb9d3f4e0f
[platform] test-pattern settings in force: {"frame_rate": 59.94, "height": 1080, "pattern": 0, "width": 1920}
[platform] file-record settings in force: {"audio_bitrate_kbps": 192, ..., "width": 1920}
[platform] test-pattern.audio_out is 0e823b2f-f3a7-572b-b80f-1e517024f154 (test-pattern:audio_out)
[platform] test-pattern.video_out is 0baaab34-2ba9-5ff4-b9d7-2050a8bbd9c4 (test-pattern:video_out)
[platform] file-record.audio_in is 80b3a52f-b775-53a1-8bad-214979e55da1 (file-record:audio_in)
[platform] file-record.video_in is b6537e74-8b94-554d-a536-3b6b89c16956 (file-record:video_in)
[platform] test-pattern.video_out is active, writing flow bc6f62c4-5e1f-4113-9229-a127f5ff8538
[platform] file-record.video_in is active, reading flow bc6f62c4-5e1f-4113-9229-a127f5ff8538
[platform] test-pattern.audio_out is active, writing flow 8c52417c-5299-40e2-8d58-665c78142d03
[platform] file-record.audio_in is active, reading flow 8c52417c-5299-40e2-8d58-665c78142d03
[platform] the nodes are live
```

1. It gives the Domain directory to uid 1000, the user the nodes run as,
   and writes the Domain's identity, `domain_def.json` with a new `id`,
   into the MXL Domain.
2. It sends each node the complete set of its settings with one `PUT`.
   Each node starts its pipeline, and its Senders or Receivers appear in
   its Node API.
3. It matches each Sender and Receiver to a port of the node's manifest by
   its group hint: `test-pattern:video_out` is the port `video_out`.
4. It stages `"auto"` on each Sender and activates it, reads the flow id
   the node chose from the Sender's `/active`, stages that flow id on the
   matching Receiver and activates it.

`./recordings/output.mp4` grows from then on. Stop the stack with
**Ctrl-C**: `file-record` ends its stream and writes the end of the file,
so it plays in any media player (VLC, mpv, QuickTime, &c.):

```bash
mpv ./recordings/output.mp4
```

You should see SMPTE colour bars and hear a 1 kHz tone at -18 dBFS on both
channels.

## Watch a flow

On a Linux host the Domain is in the host's own shared memory, so a tool
on the host reads the flows where the nodes write them. With `mxl-info`
and the MXL GStreamer plugin on the host
([MXL, getting started](https://github.com/dmf-mxl/mxl#getting-started)),
the `airchain` CLI lists the flows and opens a window on one while the
stack is up:

```bash
airchain preview --domain /dev/shm/airchain-quickstart --list
airchain preview --domain /dev/shm/airchain-quickstart <id of video_out>
```

The list names each flow by its port:

```
test-pattern: mxl:///dev/shm/airchain-quickstart?id=9bdbcbff-4e44-4c75-b7bd-ef54da6d9b8a&id=7a7d33d0-9af9-42dc-8aa3-5827b9d3800c
	audio_out : 9bdbcbff-4e44-4c75-b7bd-ef54da6d9b8a - audio_out
	video_out : 7a7d33d0-9af9-42dc-8aa3-5827b9d3800c - video_out
```

The directory and the flows in it belong to uid 1000.

With Docker Desktop the Domain is out of the host's reach. Stop the stack
and play the recording.

## Build the images yourself

`docker-compose.build.yaml` builds the two images from
[`../../docker`](../../docker/) on this machine and runs the quickstart
with them, under the names `airchain-test-pattern:dev` and
`airchain-file-record:dev`:

```bash
docker compose -f docker-compose.yaml -f docker-compose.build.yaml up --build
```

The first build is slow (about 30 minutes on 8 cores): Docker compiles the MXL
SDK, its GStreamer plugin and the NMOS libraries from source. Later runs
take seconds.

## Check it in one command

`check-quickstart.sh` runs the same graph and
checks it end to end: it starts the two nodes, runs the platform and
checks that it reports "the nodes are live", on a Linux host checks that
the host sees the two flows in the Domain, checks that
`recordings/output.mp4` grows, stops the stack, and plays the finished
file's video and audio streams with `gst-launch-1.0`. Then
it removes the recording, the containers and the Domain. It builds
nothing, and it stops when `recordings/output.mp4` exists.

```bash
QUICKSTART_IMAGES=published ./check-quickstart.sh   # the images from airchain.live
./check-quickstart.sh                               # the images built on this machine
RUN_SECONDS=30 ./check-quickstart.sh                # watches the recording for 30 s, not 10
```

With `QUICKSTART_IMAGES=published` it pulls an image this machine lacks.
Without it, it stops when a built image is missing.

The continuous integration of the images runs it on linux/amd64 and
linux/arm64 ([`../../docker/README.md`](../../docker/README.md)). On a
Linux host, the containers write the recording as uid 1000, so
`recordings/` must be writable for that uid.

## Look at the nodes

While the stack is up, from a second terminal. The settings in force:

```bash
curl -s http://127.0.0.1:8080/settings
```

```
{"frame_rate":59.94,"height":1080,"pattern":0,"width":1920}
```

The test pattern's Senders, with the port each one writes:

```bash
curl -s http://127.0.0.1:3212/x-nmos/node/v1.3/senders/ \
  | jq '.[] | {id, transport, port: .tags["urn:x-nmos:tag:grouphint/v1.0"][0]}'
```

The flow a Sender writes, from its IS-05 `/active`:

```bash
curl -s http://127.0.0.1:3212/x-nmos/connection/v1.2/single/senders/<sender id>/active
```

`file-record` serves the same on ports 8081 and 3213. The flows in the
Domain, from inside a node:

```bash
docker compose exec test-pattern mxl-info -d /mxl-domain -l
```

## Off air and on air

A node reads or writes a flow only while its Receiver or Sender is
active. Take the recorder's video input off air, and the recording stops
growing:

```bash
curl -s -X PATCH -H 'Content-Type: application/json' \
  -d '{"master_enable": false, "activation": {"mode": "activate_immediate"}}' \
  http://127.0.0.1:3213/x-nmos/connection/v1.2/single/receivers/<receiver id>/staged
```

To take everything live again, run the platform again:

```bash
docker compose run --rm platform
```

## Settings

The files in `settings/` are the sets the platform sends. Each is a
complete set: the values a chain file would carry, and the manifest's
defaults for the rest. `file-record` has `width`, `height` and
`frame_rate` too: its video Receiver accepts that one format, so they
match the test pattern's.

To change a setting, edit the file and send the set again. Set
`"pattern": 18` in `settings/test-pattern.json` for a moving ball, then:

```bash
curl -s -X PUT -H 'Content-Type: application/json' \
  --data-binary @settings/test-pattern.json http://127.0.0.1:8080/settings
```

```
{"frame_rate":59.94,"height":1080,"pattern":18,"width":1920}
```

Every setting of the two nodes is `requiresRestart: true` in its
manifest. The node stops its pipeline and starts it with the new values.
The container keeps running, and `docker compose logs test-pattern` shows
the change:

```
[settings-wrapper] a setting changed; restarting the tool
[settings-wrapper] stopping the tool with SIGINT
```

The node's Senders come back with the same ids, inactive, so the
recording stops growing. Run the platform again to take them live:
`docker compose run --rm platform`.

A node refuses a set it cannot apply. It answers `422`, gives the reason
for each refused value and changes nothing. The same set with a `width`
of 100 gets this answer:

```
{"errors":{"width":"must be between 320 and 3840"}}
```

## What's in this directory

| File | What it is |
|---|---|
| `docker-compose.yaml` | The two nodes, `test-pattern` and `file-record`, with their images from `airchain.live`, the shared MXL Domain, and the one-shot `platform` service, with `python:3.12-alpine` from Docker Hub. |
| `docker-compose.build.yaml` | Added to the first file, it builds the two images on this machine. |
| `go-live.py` | The platform: writes the Domain's `domain_def.json`, pushes the settings, matches Senders and Receivers to ports by their group hints, and activates them over IS-05. Python standard library only. |
| `check-quickstart.sh` | Runs the graph with the built or the published images and checks that the flows go live and the recording grows and plays. |
| `settings/test-pattern.json` | The settings sent to `test-pattern`: 1080p59.94 SMPTE bars. |
| `settings/file-record.json` | The settings sent to `file-record`: MP4 at 4000 kbit/s, from 1080p59.94 video. |
| `recordings/` | Bind-mount target for `file-record`'s output. Gitignored. |
| `../../catalog/example/quickstart.airchain` | The same graph as an airchain file, in the catalog. |

No file here holds a flow id. The nodes get every flow id over IS-05: the
test pattern chooses each one when the platform stages `"auto"`, and the
platform hands it to the recorder.

The images of the two nodes are built from `../../docker/Dockerfile`, one
target each. See [`../../docker/README.md`](../../docker/README.md) for
what runs inside them.

## The same graph as an airchain

[`catalog/example/quickstart.airchain`](../../catalog/example/quickstart.airchain)
declares what this directory runs. Its nodes and connections, without
the comments and the display names:

```yaml
nodes:
  - id: test-pattern
    ref: example/test-pattern@0.1.0
    config: { width: 1920, height: 1080, frame_rate: 59.94, pattern: 0 }
  - id: file-record
    ref: example/file-record@0.1.0
    config:
      output_file: /recordings/output.mp4
      container_format: mp4
      video_bitrate_kbps: 4000
      video_preset: veryfast
      audio_bitrate_kbps: 192
      width: 1920
      height: 1080
      frame_rate: 59.94
connections:
  - { from: test-pattern.video_out, to: file-record.video_in }
  - { from: test-pattern.audio_out, to: file-record.audio_in }
```

Each `config` is the set in `settings/<node>.json`, and each node id is
the name of its service in `docker-compose.yaml`. Each connection is a
pair of ports, and `go-live.py` connects the Sender of the one to the
Receiver of the other. The file names no flow id, no MXL Domain and no
host path: the compose file supplies those here, as a runtime does.

With the airchain CLI, from the repository root:

```bash
airchain validate --quality catalog/example/quickstart.airchain
airchain inspect example/quickstart
airchain publish --dry-run catalog/example/quickstart.airchain
```

An airchain is published to a registry, found there and pulled from it,
as a node manifest is. `airchain pull example/quickstart` fetches the
file from a registry that holds it.
[`catalog/example/file-playout.airchain`](../../catalog/example/file-playout.airchain)
is a second one: `file-loop` into `file-record`.

## Swap pieces

* **A source in place of test-pattern.** Try `file-loop` (loops the video
  of a file) or `file-playlist` (plays a list of files). Both are targets
  of `../../docker/Dockerfile`. Mount your media at `/media`, name the
  file in the node's settings (`input_file` or `playlist_file`), and match
  `file-record`'s `width`, `height` and `frame_rate` to the source's
  output. Each writes one video flow and no audio flow, so connect only
  `video_out` to `video_in`: the recorder's audio Receiver stays inactive.
* **A different sink.** Any NMOS controller can read the test pattern's
  Senders and connect them to Receivers of its own.
* **Run on real broadcast IO.** Every crossing between MXL and the
  outside world is a node: an NDI, OMT, SRT or ST 2110 receive node
  writes MXL, and a send node reads it, from whichever vendor's registry
  entries you use. The flows on the MXL domain are the wire; everything
  else composes. An input fed from outside the file needs a source linked
  to it: see principle 9 and "Open inputs" in
  [`docs/spec/airchain-spec.md`](../../docs/spec/airchain-spec.md).

## Troubleshooting

* **The platform gives up waiting for a node's Senders or Receivers.**
  The node did not start its pipeline. `docker compose logs <node>` shows
  why; a node that refuses its settings answers `422`, and the platform
  prints that answer.
* **`./recordings/output.mp4` is 0 bytes after Ctrl-C.** The platform did
  not activate the recorder's Receivers. Look for "the nodes are live" in
  its output.
* **The recording stopped after a settings change.** A change restarts
  the node's pipeline, and its Senders and Receivers are inactive again.
  Run `docker compose run --rm platform`.
* **Building the images takes forever.** The build compiles libmxl
  (CMake and vcpkg), the MXL GStreamer plugin, and the NMOS libraries
  (Conan) from source. The four images share their build stages, so the
  next image takes seconds. `docker compose up` builds nothing: it pulls
  the images of the two nodes from `airchain.live` and
  `python:3.12-alpine` from Docker Hub.

## What's next

You've just run an airchain composition end to end. From here:

* Browse the catalog at <https://airchain.live>: pick a different
  source or sink node, drop its image ref into a service.
* Read [`quickstart.airchain`](../../catalog/example/quickstart.airchain),
  this graph as a file, and write your own. An airchain is published to
  a registry and pulled from it like a node.
* Read the spec at <https://airchain.live/spec> to see the manifest
  format these images declare against.
* Try `airchain validate` against your own manifest.
* To run airchains in Kubernetes with proper scheduling, pipeline
  composition, and observability, use a runtime that materializes
  airchain chain files.
