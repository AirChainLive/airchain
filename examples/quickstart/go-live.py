# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
"""
The quickstart's platform: it takes the two nodes live, as a platform does
(docs/spec/node-manifest.md, section 6.4). Python standard library only.

  1. The Domain. It gives the Domain directory to the user the nodes run
     as, and writes domain_def.json, with a new id, a label and a
     description, into the MXL Domain, unless the Domain has one. That id
     is the Domain's NMOS identity (mxl_domain_id).
  2. Settings. It sends each node the complete set of its settings with one
     PUT to its settings endpoint: the files in settings/.
  3. Match. It reads each node's Senders and Receivers from its NMOS Node
     API, and matches each one to a manifest port by the role in its group
     hint: "test-pattern:video_out" is the port video_out.
  4. Stage and activate. For each connection it stages "auto" for the
     Domain and the flow id on the Sender and activates it, reads the flow
     id the node chose from the Sender's /active, then stages the Domain id
     and that flow id on the Receiver and activates it.

The connections are the ones catalog/example/quickstart.airchain declares.
Run again, it takes the nodes live again: a node that restarted is
inactive until its Senders and Receivers are activated anew.
"""

from __future__ import annotations

import json
import os
import sys
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path

DOMAIN = Path(os.environ.get("MXL_DOMAIN", "/mxl-domain"))
SETTINGS = Path(os.environ.get("SETTINGS_DIR", "/platform/settings"))

# The user the nodes run as (docker/README.md). A node writes its flows
# into the Domain directory, so the directory is theirs.
NODE_UID = NODE_GID = 1000

# Each node's settings endpoint and NMOS APIs, at the address the platform
# gave it (its service name) and the ports its manifest declares.
NODES = ["test-pattern", "file-record"]
SETTINGS_URL = "http://{node}:8080/settings"
NODE_API = "http://{node}:3212/x-nmos/node/v1.3"
CONNECTION_API = "http://{node}:3212/x-nmos/connection/v1.2/single"

# from (node, output port) to (node, input port)
CONNECTIONS = [
    (("test-pattern", "video_out"), ("file-record", "video_in")),
    (("test-pattern", "audio_out"), ("file-record", "audio_in")),
]

GROUP_HINT = "urn:x-nmos:tag:grouphint/v1.0"
ACTIVATE_IMMEDIATELY = {"mode": "activate_immediate", "requested_time": None}


def say(message: str) -> None:
    print(f"[platform] {message}", flush=True)


def request(method: str, url: str, body: object | None = None) -> object:
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(url, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    with urllib.request.urlopen(req, timeout=10) as response:
        return json.loads(response.read() or b"null")


def retry(what: str, attempt, seconds: float = 60.0):
    """Calls attempt until it returns a value other than None."""
    deadline = time.monotonic() + seconds
    while True:
        try:
            result = attempt()
            if result is not None:
                return result
        except (urllib.error.URLError, ConnectionError, TimeoutError) as exc:
            # A node that answers is not retried: its answer stands.
            if isinstance(exc, urllib.error.HTTPError):
                raise
        if time.monotonic() > deadline:
            sys.exit(f"[platform] gave up waiting for {what}")
        time.sleep(1)


def own_domain() -> None:
    """Gives the Domain directory to the user the nodes run as. Docker
    creates the directory for root."""
    status = DOMAIN.stat()
    if (status.st_uid, status.st_gid) == (NODE_UID, NODE_GID):
        return
    try:
        os.chown(DOMAIN, NODE_UID, NODE_GID)
    except PermissionError:
        sys.exit(f"[platform] {DOMAIN} is not writable for uid {NODE_UID}, "
                 "and the platform may not change its owner")
    say(f"gave {DOMAIN} to uid {NODE_UID}")


def domain_id() -> str:
    path = DOMAIN / "domain_def.json"
    if not path.exists():
        definition = {
            "id": str(uuid.uuid4()),
            "label": "airchain quickstart",
            "description": "The MXL Domain of the airchain quickstart",
        }
        path.write_text(json.dumps(definition) + "\n")
        say(f"wrote {path}")
    return json.loads(path.read_text())["id"]


def push_settings(node: str) -> None:
    values = json.loads((SETTINGS / f"{node}.json").read_text())
    try:
        answer = retry(f"{node}'s settings endpoint",
                       lambda: request("PUT", SETTINGS_URL.format(node=node), values))
    except urllib.error.HTTPError as exc:
        sys.exit(f"[platform] {node} refused its settings: {exc.code} {exc.read().decode()}")
    say(f"{node} settings in force: {json.dumps(answer, sort_keys=True)}")


def role(resource: dict) -> str | None:
    """The port a Sender or Receiver belongs to: the role in its first group hint."""
    hints = resource.get("tags", {}).get(GROUP_HINT, [])
    if not hints:
        return None
    parts = hints[0].split(":")
    return parts[1] if len(parts) >= 2 else None


def ports(node: str, kind: str, wanted: set[str]) -> dict[str, dict]:
    """Waits until the node exposes a Sender or Receiver for every wanted
    port, and returns them by port."""
    def attempt():
        found = {}
        for resource in request("GET", NODE_API.format(node=node) + f"/{kind}/"):
            if role(resource) in wanted:
                found[role(resource)] = resource
        return found if set(found) == wanted else None
    return retry(f"{node}'s {kind} for {sorted(wanted)}", attempt)


def activate(node: str, kind: str, resource_id: str, params: dict, sender_id: str | None = None) -> dict:
    """Stages the transport parameters with master_enable true, activates
    them at once, and returns the resource's /active."""
    url = f"{CONNECTION_API.format(node=node)}/{kind}/{resource_id}"
    body = {"master_enable": True, "activation": ACTIVATE_IMMEDIATELY, "transport_params": [params]}
    if kind == "receivers":
        body["sender_id"] = sender_id
    try:
        request("PATCH", url + "/staged", body)
    except urllib.error.HTTPError as exc:
        sys.exit(f"[platform] {node} refused the activation of {kind[:-1]} {resource_id}: "
                 f"{exc.code} {exc.read().decode()}")
    return request("GET", url + "/active")


def main() -> int:
    own_domain()
    domain = domain_id()
    say(f"MXL Domain {DOMAIN}, id {domain}")

    for node in NODES:
        push_settings(node)

    outputs: dict[str, set[str]] = {}
    inputs: dict[str, set[str]] = {}
    for (writer, output), (reader, input_) in CONNECTIONS:
        outputs.setdefault(writer, set()).add(output)
        inputs.setdefault(reader, set()).add(input_)
    senders = {node: ports(node, "senders", wanted) for node, wanted in outputs.items()}
    receivers = {node: ports(node, "receivers", wanted) for node, wanted in inputs.items()}
    for node, found in {**senders, **receivers}.items():
        for port, resource in sorted(found.items()):
            say(f"{node}.{port} is {resource['id']} ({resource['tags'][GROUP_HINT][0]})")

    for (writer, output), (reader, input_) in CONNECTIONS:
        sender = senders[writer][output]
        active = activate(writer, "senders", sender["id"], {"mxl_domain_id": "auto", "mxl_flow_id": "auto"})
        flow = active["transport_params"][0]["mxl_flow_id"]
        say(f"{writer}.{output} is active, writing flow {flow}")

        receiver = receivers[reader][input_]
        activate(reader, "receivers", receiver["id"],
                 {"mxl_domain_id": domain, "mxl_flow_id": flow}, sender_id=sender["id"])
        say(f"{reader}.{input_} is active, reading flow {flow}")

    say("the nodes are live")
    return 0


if __name__ == "__main__":
    sys.exit(main())
