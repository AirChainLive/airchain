#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
"""Licence texts and the notices index of the reference node images.

docker/Dockerfile runs this script inside the RUN that builds each stage,
while that stage's dependency data is still on disk, and once more in the
notices stage, which merges what the stages collected:

  notices.py vcpkg     the vcpkg ports compiled into libmxl and mxl-info
  notices.py conan     the Conan packages libnvnmos is linked against
  notices.py cargo     the crates compiled into the Rust binaries
  notices.py rust      the Rust standard library
  notices.py project   an upstream project the image builds (MXL, NvNmos)
  notices.py assemble  the licence tree and THIRD-PARTY-NOTICES.txt

Each collecting command copies licence texts to <out>/licenses/<group>/ and
adds its components to <out>/components.json. A component is a dict:

  group, name, version, license   what it is
  files                           the shipped files that contain its code
  source                          where its source comes from
  texts                           its directory under /usr/share/licenses
  linked                          how its code reaches the files
  build                           for the LGPL and GPL paragraphs

Python standard library only.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import textwrap
from pathlib import Path

LICENSES = "/usr/share/licenses"
INDEX = "THIRD-PARTY-NOTICES.txt"
AIRCHAIN = "https://github.com/AirChainLive/airchain"

# The note on a component whose package carries no licence file;
# check-image.sh fails on it.
NO_TEXTS = "Its package carries no licence file."

# Top-level files of a source tree or package that hold licence material.
LICENCE_FILE = re.compile(
    r"^(licen[cs]e|copying|copyright|notice|unlicense|patents|authors)", re.I
)


def fail(message: str) -> None:
    sys.exit(f"notices.py: {message}")


def run(*args: str, cwd: str | None = None, env: dict | None = None) -> str:
    return subprocess.run(
        args, cwd=cwd, env=env, check=True, text=True, stdout=subprocess.PIPE
    ).stdout


def add_components(out: Path, components: list[dict]) -> None:
    path = out / "components.json"
    existing = json.loads(path.read_text()) if path.exists() else []
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(existing + components, indent=1, sort_keys=True) + "\n")


def copy_licence_files(source_dir: Path, dest: Path, extra: list[Path] = ()) -> list[str]:
    """Copies the top-level licence files (and a LICENSES/ directory) of
    source_dir, and the extra files, to dest. Returns the names copied."""
    copied = []
    candidates = list(extra)
    if source_dir.is_dir():
        for entry in sorted(source_dir.iterdir()):
            if entry.is_file() and LICENCE_FILE.match(entry.name):
                candidates.append(entry)
            elif entry.is_dir() and entry.name in ("LICENSES", "licenses"):
                candidates.append(entry)
    for entry in candidates:
        if not entry.exists():
            continue
        dest.mkdir(parents=True, exist_ok=True)
        target = dest / entry.name
        if target.exists():
            if entry.is_file() and target.read_bytes() == entry.read_bytes():
                continue
            target = dest / f"{entry.parent.name}-{entry.name}"
        if entry.is_dir():
            shutil.copytree(entry, target, dirs_exist_ok=True)
        else:
            shutil.copyfile(entry, target)
        copied.append(target.name)
    return copied


def file_map(values: list[str]) -> dict[str, str]:
    """Parses NAME=SHIPPED-PATH arguments."""
    pairs = {}
    for value in values:
        name, sep, shipped = value.partition("=")
        if not sep:
            fail(f"expected NAME=PATH, got {value!r}")
        pairs[name] = shipped
    return pairs


def declared(license_: str | None) -> str | None:
    if not license_ or license_ in ("NOASSERTION", "NONE") or license_.startswith("LicenseRef-vcpkg-null"):
        return None
    return license_


# ---------------------------------------------------------------------------
# vcpkg: the ports libmxl and mxl-info were compiled or linked with, from
# ninja's dependency log and vcpkg's list of the files each port installed.
# ---------------------------------------------------------------------------


def ninja_query(build: str, target: str) -> tuple[str, list[str]]:
    """The rule and the explicit and implicit inputs of a ninja target."""
    rule, inputs, section = "", [], None
    for line in run("ninja", "-C", build, "-t", "query", target).splitlines():
        stripped = line.strip()
        if line.startswith("  input: "):
            rule, section = stripped.split(": ", 1)[1], "input"
        elif line.startswith("  outputs:"):
            section = None
        elif section == "input" and line.startswith("    "):
            if stripped.startswith("||"):
                continue  # order-only: not linked
            inputs.append(stripped.lstrip("| ").strip())
    return rule, inputs


def ninja_deps(build: str, objects: list[str]) -> list[str]:
    if not objects:
        return []
    deps = []
    for line in run("ninja", "-C", build, "-t", "deps", *objects).splitlines():
        if line.startswith("    "):
            deps.append(line.strip())
    return deps


# Licence texts shorter than this, in bytes, are a pointer to another file.
SHORT_TEXTS = 600


def header_comments(headers: list[str], dest: Path) -> bool:
    """Writes the leading comment block of each header to dest, once per
    distinct comment. Returns whether it wrote one."""
    blocks = []
    for header in headers:
        if not header.endswith((".h", ".hpp", ".hh")):
            continue
        text = Path(header).read_text(errors="replace").lstrip()
        if text.startswith("/*") and "*/" in text:
            block = text[: text.index("*/") + 2]
        else:
            lines = []
            for line in text.splitlines():
                if not line.startswith("//"):
                    break
                lines.append(line)
            block = "\n".join(lines)
        if block and block not in (b for _, b in blocks):
            blocks.append((os.path.basename(header), block))
    if not blocks:
        return False
    dest.write_text("".join(f"== {name}\n{block}\n\n" for name, block in blocks))
    return True


def vcpkg_status(installed: Path) -> dict[str, str]:
    versions = {}
    for paragraph in (installed / "vcpkg" / "status").read_text().split("\n\n"):
        fields = dict(
            line.split(": ", 1) for line in paragraph.splitlines() if ": " in line
        )
        if "Package" in fields and "Feature" not in fields and "Version" in fields:
            version = fields["Version"]
            if fields.get("Port-Version", "0") != "0":
                version += "#" + fields["Port-Version"]
            versions[fields["Package"]] = version
    return versions


def cmd_vcpkg(args) -> None:
    build = os.path.abspath(args.build)
    installed = Path(build) / "vcpkg_installed"
    triplets = [d for d in installed.iterdir() if d.is_dir() and d.name != "vcpkg"]
    if len(triplets) != 1:
        fail(f"expected one triplet in {installed}, found {[d.name for d in triplets]}")
    triplet = triplets[0]

    owner = {}
    for listing in sorted((installed / "vcpkg" / "info").glob("*.list")):
        port = listing.name.split("_", 1)[0]
        for line in listing.read_text().splitlines():
            if line and not line.endswith("/"):
                owner[os.path.normpath(installed / line)] = port
    versions = vcpkg_status(installed)

    used: dict[str, set[str]] = {}
    used_files: dict[str, set[str]] = {}
    for target, shipped in file_map(args.target).items():
        rule, inputs = ninja_query(build, target)
        while rule == "CMAKE_SYMLINK_LIBRARY":
            target = inputs[0]
            rule, inputs = ninja_query(build, target)
        paths = inputs + ninja_deps(build, [p for p in inputs if p.endswith(".o")])
        ports = set()
        for path in (os.path.normpath(os.path.join(build, q)) for q in paths):
            if path in owner:
                ports.add(owner[path])
                used_files.setdefault(owner[path], set()).add(path)
        if not ports:
            fail(f"no vcpkg port found in the inputs of {target}")
        for port in ports:
            used.setdefault(port, set()).add(shipped)

    out = Path(args.out)
    components = []
    for port in sorted(set(versions)):
        spdx_path = triplet / "share" / port / "vcpkg.spdx.json"
        spdx = json.loads(spdx_path.read_text()) if spdx_path.exists() else {"packages": []}
        recipe = next((p for p in spdx["packages"] if p["SPDXID"] == "SPDXRef-port"), {})
        resources = [
            p["downloadLocation"]
            for p in spdx["packages"]
            if p["SPDXID"].startswith("SPDXRef-resource")
        ]
        component = {
            "group": "vcpkg",
            "name": port,
            "version": versions[port],
            "license": declared(recipe.get("licenseConcluded")),
            "files": sorted(used.get(port, ())),
            "source": ", ".join(resources) or recipe.get("homepage") or "",
            "texts": None,
        }
        if port in used:
            dest = out / "licenses" / "vcpkg" / port
            copied = copy_licence_files(
                Path("/nonexistent"), dest, [triplet / "share" / port / "copyright"]
            )
            for src in sorted((Path(args.buildtrees) / port / "src").glob("*")):
                copied += copy_licence_files(src, dest)
            if copied and sum(f.stat().st_size for f in dest.rglob("*") if f.is_file()) < SHORT_TEXTS:
                # The copyright file only points to a licence text that the
                # port's source does not hold; the licence is in the comment
                # at the top of its headers.
                if header_comments(sorted(used_files.get(port, ())), dest / "header-comments.txt"):
                    copied.append("header-comments.txt")
            if copied:
                component["texts"] = f"vcpkg/{port}"
            else:
                component["note"] = NO_TEXTS
        components.append(component)
    add_components(out, components)


# ---------------------------------------------------------------------------
# Conan: the host packages of NvNmos's graph, and which of their static
# libraries the linker took object files from (the link map of libnvnmos).
# A package that libnvnmos loads as a shared library is in none of its
# files; assemble names the Debian libraries that provide it.
# ---------------------------------------------------------------------------


def needed_libraries(path: str) -> list[str]:
    """The shared libraries that an ELF file loads, by soname."""
    return re.findall(r"\(NEEDED\).*\[(.+)\]", run("readelf", "-d", path))


def as_list(value) -> list:
    if value is None:
        return []
    return list(value) if isinstance(value, (list, tuple)) else [value]


def conan_licence(value) -> str | None:
    licences = [str(v) for v in as_list(value)]
    if not licences:
        return None
    return licences[0] if len(licences) == 1 else ", ".join(licences) + " (as the recipe lists them)"


def conan_source(node: dict) -> tuple[str, str | None]:
    """The source archive URLs of a Conan package, and the SHA-256 of the
    archive when there is one."""
    sources = (node.get("conandata") or {}).get("sources", {}).get(node["version"])
    urls, sha = [], None

    def walk(value):
        nonlocal sha
        if isinstance(value, dict):
            if "url" in value:
                urls.append(as_list(value["url"])[0])
                sha = sha or value.get("sha256")
            else:
                for item in value.values():
                    walk(item)
        elif isinstance(value, list):
            for item in value:
                walk(item)

    walk(sources)
    text = ", ".join(urls) if urls else (node.get("homepage") or "")
    return text, (sha if len(urls) == 1 else None)


def cmd_conan(args) -> None:
    graph = json.loads(Path(args.graph).read_text())["graph"]
    nodes = graph["nodes"]
    root = nodes["0"]
    link_map = Path(args.map).read_text(errors="replace")
    members = set(re.findall(r"(/[^\s()]+\.a)\(([^)\s]+)\)", link_map))
    needed = needed_libraries(args.library)

    host = {}
    for node_id, trait in root["dependencies"].items():
        if trait.get("build"):
            continue
        host[node_id] = nodes[node_id]
    if not host:
        fail("no host packages in the Conan graph")

    dependants: dict[str, list[str]] = {}
    for node_id, node in host.items():
        for dep_id, trait in node["dependencies"].items():
            if not trait.get("build") and trait.get("direct") and dep_id in host:
                dependants.setdefault(dep_id, []).append(node["name"])

    out = Path(args.out)
    components = []
    matched = set()
    for node_id, node in sorted(host.items(), key=lambda item: item[1]["name"]):
        folder = node.get("package_folder")
        source, sha256 = conan_source(node)
        component = {
            "group": "conan",
            "name": node["name"],
            "version": node["version"],
            "license": conan_licence(node.get("license")),
            "files": [],
            "source": source,
            "sha256": sha256,
            "texts": None,
        }
        if not folder or node.get("binary") == "Skip":
            components.append(component)  # Conan needs no binary of it
            continue
        prefix = os.path.realpath(folder) + os.sep
        archives = set()
        for archive, _ in members:
            if os.path.realpath(archive).startswith(prefix):
                archives.add(os.path.basename(archive))
                matched.add(archive)
        users = ", ".join(sorted(dependants.get(node_id, []))) or "NvNmos"
        header_only = node.get("package_type") == "header-library"
        shared = [name for name in needed if (Path(folder) / "lib" / name).exists()]
        if shared and archives:
            fail(f"{args.file} loads {node['name']} and holds its object files too")
        if archives:
            linked = "object files from " + ", ".join(sorted(archives))
        elif header_only:
            linked = f"header-only library, compiled in through the sources of {users}"
        else:
            linked = f"no object file of its libraries is in the link map; required by {users}"
        licences = Path(folder) / "licenses"
        has_texts = licences.is_dir() and any(licences.iterdir())
        if has_texts:
            shutil.copytree(licences, out / "licenses" / "conan" / node["name"], dirs_exist_ok=True)
        patches = (node.get("conandata") or {}).get("patches", {}).get(node["version"]) or []
        component.update(
            {
                "files": [args.file],
                "texts": f"conan/{node['name']}" if has_texts else None,
                "note": None if has_texts else NO_TEXTS,
                "linked": linked,
                "objects": bool(archives) or header_only,
                "recipe": f"Conan Center {node['ref']}",
                "patches": len(patches),
                "build": {
                    "project": f"NvNmos at commit {args.ref} ({args.repo})",
                    "pins": f"its src/conan.lock pins {node['ref']}",
                    "stage": args.stage,
                },
            }
        )
        if shared:
            component.update({"files": [], "needed": shared, "loader": args.file})
        components.append(component)
    others = sorted({os.path.basename(a) for a, _ in members if a not in matched})
    print(f"notices.py: archives in the link map outside the Conan graph: {', '.join(others) or 'none'}",
          file=sys.stderr)
    add_components(out, components)


# ---------------------------------------------------------------------------
# Cargo: the crates that cargo tree lists as normal dependencies of the
# package that builds each file, on this platform, without proc-macros and
# build-time dependencies, which run during the build and are not linked.
# ---------------------------------------------------------------------------


TREE_LINE = re.compile(r"^(\d+)(\S+) v(\S+)")

# cargo metadata reads the manifest of every package in Cargo.lock, for
# every platform, so it downloads the crates that cargo build left out;
# --locked keeps both commands to the versions in Cargo.lock.


def cmd_cargo(args) -> None:
    packages = file_map(args.package)
    host = re.search(r"^host: (\S+)", run("rustc", "-vV"), re.M).group(1)
    metadata = json.loads(
        run(
            "cargo", "metadata", "--format-version", "1", "--locked",
            "--manifest-path", args.manifest_path,
        )
    )
    members = set(metadata["workspace_members"])
    by_name_version = {}
    for package in metadata["packages"]:
        by_name_version.setdefault((package["name"], package["version"]), []).append(package)

    tree = ["cargo", "tree", "--manifest-path", args.manifest_path, "--locked",
            "--edges", "normal,no-proc-macro", "--target", host,
            "--prefix", "depth", "--no-dedupe", "--format", "{p}"]
    for name in packages:
        tree += ["--package", name]

    crates: dict[tuple[str, str], set[str]] = {}
    root = None
    for line in run(*tree).splitlines():
        match = TREE_LINE.match(line)
        if not match:
            continue
        depth, name, version = int(match.group(1)), match.group(2), match.group(3)
        if depth == 0:
            if name not in packages:
                fail(f"unexpected root {name} in cargo tree")
            root = name
            continue
        crates.setdefault((name, version), set()).add(packages[root])

    out = Path(args.out)
    components = []
    for (name, version), files in sorted(crates.items()):
        candidates = by_name_version.get((name, version), [])
        if not candidates:
            fail(f"cargo metadata does not list {name} {version}")
        package = candidates[0]
        if package["id"] in members:
            continue  # the project's own crates
        crate_dir = Path(package["manifest_path"]).parent
        dest = out / "licenses" / "cargo" / f"{name}-{version}"
        extra = [crate_dir / package["license_file"]] if package.get("license_file") else []
        copied = copy_licence_files(crate_dir, dest, extra)
        source = package.get("source") or ""
        if source.startswith("registry+https://github.com/rust-lang/crates.io-index"):
            source = f"https://crates.io/crates/{name}/{version}"
        if package.get("repository"):
            source += f" (repository {package['repository']})"
        component = {
            "group": "cargo",
            "name": name,
            "version": version,
            "license": re.sub(r"\s*/\s*", " OR ", package.get("license") or "") or None,
            "files": sorted(files),
            "source": source,
            "texts": f"cargo/{name}-{version}" if copied else None,
        }
        if not copied:
            component["note"] = NO_TEXTS
        components.append(component)
    add_components(out, components)


def cmd_rust(args) -> None:
    info = run("rustc", "-vV")
    release = re.search(r"^release: (\S+)", info, re.M).group(1)
    commit = re.search(r"^commit-hash: (\S+)", info, re.M).group(1)
    sysroot = Path(run("rustc", "--print", "sysroot").strip())
    doc = sysroot / "share" / "doc" / "rust"
    # COPYRIGHT-library.html covers the standard library; COPYRIGHT.html
    # covers the compiler, which no image ships.
    dest = Path(args.out) / "licenses" / "rust"
    dest.mkdir(parents=True, exist_ok=True)
    if not (doc / "COPYRIGHT-library.html").is_file() or not (doc / "licenses").is_dir():
        fail(f"no COPYRIGHT-library.html or licenses/ in {doc}")
    shutil.copyfile(doc / "COPYRIGHT-library.html", dest / "COPYRIGHT-library.html")
    shutil.copytree(doc / "licenses", dest / "licenses", dirs_exist_ok=True)
    add_components(
        Path(args.out),
        [
            {
                "group": "runtime",
                "name": "Rust standard library",
                "version": release,
                "license": "MIT OR Apache-2.0",
                "files": args.file,
                "source": f"https://github.com/rust-lang/rust at commit {commit}",
                "texts": "rust",
            }
        ],
    )


def cmd_project(args) -> None:
    if not args.version:
        fail(f"no version for {args.name}")
    dest = Path(args.out) / "licenses" / args.texts
    copied = copy_licence_files(Path(args.source_dir), dest)
    if not copied:
        fail(f"no licence files in {args.source_dir}")
    add_components(
        Path(args.out),
        [
            {
                "group": "upstream",
                "name": args.name,
                "version": args.version,
                "license": args.license,
                "files": args.file,
                "source": f"{args.repo} at commit {args.ref}",
                "texts": args.texts,
            }
        ],
    )


# ---------------------------------------------------------------------------
# assemble: one licence tree and the index.
# ---------------------------------------------------------------------------


SECTIONS = [
    ("upstream", "Upstream projects",
     "The projects whose code the image builds from source. Their own files "
     "carry SPDX tags; LICENSES/ in each directory holds the texts those tags name."),
    ("vcpkg", "vcpkg ports in libmxl and mxl-info",
     "MXL's build installs these ports with vcpkg and links them into the "
     "files statically. A port is listed with a file when ninja's dependency "
     "log shows that the file was compiled with the port's headers or linked "
     "with its libraries."),
    ("conan", "Conan packages in libnvnmos",
     "NvNmos's build installs these packages with Conan, as its "
     "src/conan.lock pins them, and links libnvnmos against them, statically "
     "unless \"Linked\" names a shared library. They are the host packages "
     "of the Conan graph. \"Linked\" says which static libraries of the "
     "package the linker took object files from, as the link map of "
     "libnvnmos records it, or which shared library libnvnmos loads, and the "
     "Debian packages that provide it."),
    ("cargo", "Rust crates",
     "The crates that cargo tree lists as normal dependencies of the "
     "package that builds the file, on this platform. Build scripts, "
     "proc-macros and their dependencies run during the build and are not "
     "linked into the file, so they are not listed."),
    ("runtime", "Language runtimes",
     "The standard libraries that the Rust and Go compilers link into "
     "every binary they build."),
]


def entry(component: dict) -> str:
    lines = [f"{component['name']} {component['version']}".rstrip()]

    def field(label: str, value: str | None) -> None:
        if value:
            wrapped = textwrap.wrap(value, width=66, break_long_words=False, break_on_hyphens=False)
            lines.append(f"    {label:<9} {wrapped[0]}")
            lines.extend(f"    {'':<9} {more}" for more in wrapped[1:])

    field("Licence:", component.get("license") or "not declared by the package; see the texts")
    linked_in = component["group"] != "conan" or component.get("objects") or component.get("needed")
    field("In:", ", ".join(component["files"]) if linked_in else "no file of the image")
    field("Linked:", component.get("linked"))
    field("Source:", component.get("source"))
    field("SHA-256:", component.get("sha256"))
    recipe = component.get("recipe")
    if recipe and component.get("patches"):
        recipe += f", with the {component['patches']} patch{'es' if component['patches'] > 1 else ''} in the recipe"
    field("Recipe:", recipe)
    field("Texts:", f"{LICENSES}/{component['texts']}/" if component.get("texts") else None)
    field("Note:", component.get("note"))
    return "\n".join(lines)


def paragraph(text: str, indent: str = "") -> str:
    return textwrap.fill(text, width=76, initial_indent=indent, subsequent_indent=indent,
                         break_long_words=False, break_on_hyphens=False)


def is_gpl_family(component: dict) -> bool:
    return "GPL" in (component.get("license") or "")


def merge_tree(source: Path, dest: Path) -> None:
    """Copies the files of source into dest as plain 0644 files. Two stages
    collect the same crate or toolchain texts; a file that dest holds with
    the same content stays as it is."""
    for path in sorted(source.rglob("*")):
        if not path.is_file():
            continue
        target = dest / path.relative_to(source)
        if target.exists():
            if target.read_bytes() == path.read_bytes():
                continue
            fail(f"{target} differs between two stages")
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(path, target)
        target.chmod(0o644)


def debian_library(component: dict) -> None:
    """Fills in a component that a file of the image loads as a shared
    library: the Debian packages that provide it, with the libraries of the
    same Debian source package that it loads in turn."""
    source, files, packages = None, [], set()
    queue, seen = list(component["needed"]), set()
    while queue:
        soname = queue.pop(0)
        if soname in seen:
            continue
        seen.add(soname)
        # dpkg-query also prints the diversions of a path, such as libc6's
        # of the dynamic loader.
        owner = next(line for line in run("dpkg-query", "-S", f"*/{soname}").splitlines()
                     if not line.startswith(("diversion by ", "local diversion ")))
        package, _, path = owner.rpartition(": ")
        name, *origin = run(
            "dpkg-query", "-W", "-f", "${Package}\t${source:Package}\t${source:Version}", package
        ).split("\t")
        source = source or origin
        if origin != source:
            continue
        files.append(path)
        packages.add(name)
        queue += needed_libraries(path)
    source_name, version = source
    component.update(
        {
            "version": version,
            "files": sorted(files),
            "source": f"Debian source package {source_name} {version} "
                      f"(https://snapshot.debian.org/package/{source_name}/{version}/)",
            "sha256": None,
            "recipe": None,
            "packages": sorted(packages),
            "linked": f"shared library: {component['loader']} loads "
                      f"{', '.join(component['needed'])} at run time, from the Debian "
                      f"packages {', '.join(sorted(packages))}",
        }
    )


def cmd_assemble(args) -> None:
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    merged: dict[tuple, dict] = {}
    for source in args.inputs:
        source = Path(source)
        if (source / "licenses").is_dir():
            merge_tree(source / "licenses", out)
        if (source / "components.json").exists():
            for component in json.loads((source / "components.json").read_text()):
                if component.get("needed"):
                    debian_library(component)
                key = (component["group"], component["name"], component["version"])
                if key in merged:
                    merged[key]["files"] = sorted(set(merged[key]["files"]) | set(component["files"]))
                else:
                    merged[key] = component
    shipped = [c for c in merged.values() if c["files"]]
    unshipped = [c for c in merged.values() if not c["files"]]
    for component in shipped:
        if component.get("texts") and not (out / component["texts"]).is_dir():
            fail(f"{component['name']}: {out / component['texts']} is missing")

    own = out / "airchain"
    own.mkdir(exist_ok=True)
    shutil.copyfile(args.own_license, own / "LICENSE")

    text = []
    text.append("THIRD-PARTY NOTICES")
    text.append(paragraph(
        "This image is an airchain reference node image, built by "
        f"docker/Dockerfile in {AIRCHAIN}. This file lists the code in the "
        "image's own files that others wrote: the upstream projects the image "
        "builds from source, and every component those builds link in "
        "statically or load as a shared library. Each entry names the files "
        "that contain the component, and the directory under "
        f"{LICENSES}/ that holds its licence texts. "
        "The build generates this file from the dependency data of vcpkg, "
        "Conan, Cargo and Go, so each version is the one in the image."))
    text.append(paragraph(
        "The image's Debian packages are not in this list, except where an "
        "entry names one that provides a shared library. dpkg-query -W lists "
        "them with their versions, and each package's copyright file is "
        "/usr/share/doc/<package>/copyright."))

    text.append("== airchain")
    text.append(paragraph(
        "settings-wrapper (/usr/local/bin/settings-wrapper) and, in the "
        "file-loop and file-playlist images, file-player "
        "(/usr/local/bin/file-player) are airchain's own code, under the "
        f"Apache License 2.0: {LICENSES}/airchain/LICENSE, the same text as "
        f"/usr/share/common-licenses/Apache-2.0. Source: {AIRCHAIN}, docker/."))

    counts = []
    for group, title, intro in SECTIONS:
        members = sorted(
            (c for c in shipped if c["group"] == group),
            key=lambda c: (c["name"].lower(), c["version"]),
        )
        if not members:
            fail(f"no components in the group {group}")
        counts.append(f"{group}: {len(members)}")
        text.append(f"== {title}")
        text.append(paragraph(intro))
        text.extend(entry(c) for c in members)
        others = sorted(f"{c['name']} {c['version']}" for c in unshipped if c["group"] == group)
        if others:
            text.append(paragraph(
                "Also installed for the build, and in no file of the image: "
                + ", ".join(others) + "."))

    gpl = sorted(
        (c for c in shipped if is_gpl_family(c)),
        key=lambda c: (c["name"].lower(), c["version"]),
    )
    text.append("== Components under the LGPL or the GPL")
    if not gpl:
        text.append(paragraph("No component above names the LGPL or the GPL."))
    for component in gpl:
        files = ", ".join(component["files"])
        build = component.get("build") or {}
        lines = []
        if component.get("needed"):
            lines.append(
                f"{component['loader']} holds no object file of {component['name']}. It "
                f"loads {', '.join(component['needed'])} at run time, from the Debian "
                f"packages {', '.join(component['packages'])}, whose files are {files}.")
            lines.append(f"Their source: {component['source']}.")
        elif component["group"] == "conan" and not component.get("objects"):
            lines.append(
                f"NvNmos's Conan graph holds {component['name']}, and no object "
                f"file of its static libraries is in the link map of {files}.")
        elif build:
            patches = component.get("patches", 0)
            lines.append(f"Linked statically into {files}: {component['linked']}.")
            lines.append(
                f"The complete source of {files} is {build['project']}; "
                f"{build['pins']}. Conan Center's recipe builds "
                f"{component['name']} from {component['source']}"
                + (f" (SHA-256 {component['sha256']})" if component.get("sha256") else "")
                + (f" and applies the {patches} patch{'es' if patches > 1 else ''} in the recipe" if patches else "")
                + ".")
            lines.append(
                f"The stage {build['stage']} of docker/Dockerfile in {AIRCHAIN} "
                f"is the build recipe that reproduces {files}.")
        else:
            lines.append(f"Compiled into {files}. Its source: {component['source']}.")
        text.append(f"{component['name']} {component['version']} ({component['license']})\n"
                    + paragraph(" ".join(lines), indent="    "))

    (out / INDEX).write_text("\n\n".join(text) + "\n")
    print("notices.py: " + ", ".join(counts) + f", LGPL or GPL: {len(gpl)}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command", required=True)

    p = sub.add_parser("vcpkg")
    p.add_argument("--build", required=True, help="the CMake build directory")
    p.add_argument("--buildtrees", required=True, help="vcpkg's buildtrees directory")
    p.add_argument("--target", action="append", required=True, help="NINJA-TARGET=SHIPPED-PATH")
    p.add_argument("--out", required=True)
    p.set_defaults(func=cmd_vcpkg)

    p = sub.add_parser("conan")
    p.add_argument("--graph", required=True, help="the JSON of conan install --format=json")
    p.add_argument("--map", required=True, help="the linker map of the shipped file")
    p.add_argument("--library", required=True, help="that file, as the build wrote it")
    p.add_argument("--file", required=True, help="the shipped path of that file")
    p.add_argument("--repo", required=True)
    p.add_argument("--ref", required=True)
    p.add_argument("--stage", required=True)
    p.add_argument("--out", required=True)
    p.set_defaults(func=cmd_conan)

    p = sub.add_parser("cargo")
    p.add_argument("--manifest-path", required=True)
    p.add_argument("--package", action="append", required=True, help="PACKAGE=SHIPPED-PATH")
    p.add_argument("--out", required=True)
    p.set_defaults(func=cmd_cargo)

    p = sub.add_parser("rust")
    p.add_argument("--file", action="append", required=True)
    p.add_argument("--out", required=True)
    p.set_defaults(func=cmd_rust)

    p = sub.add_parser("project")
    p.add_argument("--name", required=True)
    p.add_argument("--version", required=True)
    p.add_argument("--license", required=True)
    p.add_argument("--repo", required=True)
    p.add_argument("--ref", required=True)
    p.add_argument("--source-dir", required=True)
    p.add_argument("--texts", required=True)
    p.add_argument("--file", action="append", required=True)
    p.add_argument("--out", required=True)
    p.set_defaults(func=cmd_project)

    p = sub.add_parser("assemble")
    p.add_argument("--own-license", required=True, help="the Apache-2.0 text")
    p.add_argument("--out", required=True)
    p.add_argument("inputs", nargs="+", help="the directories the stages wrote")
    p.set_defaults(func=cmd_assemble)

    args = parser.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
