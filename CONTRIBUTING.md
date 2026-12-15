# Contributing to airchain

Thanks for helping build an open, vendor-neutral format for MXL media functions. This repository holds the airchain specification, its JSON Schemas, the `airchain` CLI, and the open reference nodes and airchains. This guide covers how changes get into it.

By taking part you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md). Report security problems privately as described in [SECURITY.md](SECURITY.md), never in a public issue.

## Ways to contribute

- **Report a bug** in the CLI, a reference node image, the catalog or the docs, using the bug report issue form.
- **Propose a spec change** to the node manifest, the airchain file, sub-chains, the registry API, the licensing profile or the media types, using the spec change issue form.
- **Fix something**: typos, unclear wording, broken examples and CLI bugs can go straight to a pull request.
- **Add or improve a reference node or airchain** in `catalog/example/` and `docker/`.

## Before you start

**Normative spec changes start with an issue.** A change is normative if it alters what counts as a valid manifest, airchain file, sub-chain or registry response. Open a spec change proposal first and wait for agreement on the design before writing the pull request; this saves you from reworking a pull request in review. Say which section and which normative statement it concerns. Editorial changes (wording, examples, fixes that do not change meaning) do not need an issue.

Reviewers check a spec change against the [Principles](README.md#principles) in the README. The spec is an unreleased draft with one flat version, 0.1. Do not add version history, changelogs or migration notes to the spec documents.

## Branches

`main` is the current draft. Each change is made on a short-lived branch from `main`, named for its subject (for example `registry-api-errors`), and lands through a pull request.

## Development setup

The repository has three Go modules; the required Go version is in [`cli/go.mod`](cli/go.mod). Check each module in its own directory:

```sh
(cd cli && go vet ./... && go test ./... -count=1 && go build ./...)
(cd docker/settings-wrapper && go vet ./... && go test ./... -count=1)
(cd docker/settings-wrapper/gen && go vet ./... && go test ./... -count=1)
gofmt -l cli docker/settings-wrapper     # must print nothing
```

Build the CLI and validate a document:

```sh
make -C cli build
cli/bin/airchain validate catalog/example/test-pattern.manifest.airchain.yaml
```

To run the quickstart and build the reference node images, see [`examples/quickstart`](examples/quickstart/README.md) and [`docker/`](docker/README.md).

## Making a pull request

1. Create a branch from `main`, in a fork if you do not have write access.
2. Keep the pull request to one concern.
3. Spec prose, schema, [`reference.md`](docs/spec/reference.md), examples and CLI changes that belong together go in the same pull request, so the schema and the prose never disagree. The CLI carries a copy of each schema in `cli/internal/validate/schemas/`: copy a changed `docs/spec/*.schema.json` there too, or the CLI tests fail.
4. Add or update tests for CLI changes.
5. Fill in the pull request template and link the issue it resolves.

### What has to pass

`main` is protected. Every change lands through a pull request that:

- passes the **Go CLI** check (gofmt, vet, tests and build of the Go modules) and the **Validate manifests** check (the schemas parse, and every document in `catalog/` and `docs/spec/examples/` validates),
- is approved by a code owner (see [`.github/CODEOWNERS`](.github/CODEOWNERS)), with approval given after the latest push,
- has every review conversation resolved.

A change under `docker/` or `examples/quickstart/` also runs the `images` workflow, which builds and checks the reference images. A change to the publishing of the images (`docker/publish-images.sh`, `.github/workflows/publish-images.yml`) rehearses it against a registry on the runner.

CI on a pull request from an outside contributor starts after a maintainer approves the run.

Pull requests are **squash-merged**: the title becomes the commit subject on `main` and the description becomes its body, so write both to read well in `git log`.

## Developer Certificate of Origin

Every commit MUST carry a `Signed-off-by` line certifying the [Developer Certificate of Origin](https://developercertificate.org/) (DCO 1.1): that you wrote the change, or otherwise have the right to submit it under the project's licence.

Add it with `-s`:

```sh
git commit -s -m "spec: clarify resolve error codes"
```

which appends

```
Signed-off-by: Your Name <you@example.com>
```

using your `git config user.name` and `user.email`. Use a real name. To sign off commits you already made, `git rebase --signoff main` and force-push the branch. Pull requests with unsigned commits are not merged.

## Licence

Everything in this repository is licensed under the [Apache License 2.0](LICENSE), and contributions are accepted under the same licence. The licence does not grant rights to the airchain name or logo.
