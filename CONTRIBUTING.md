# Contributing to airchain

Thanks for helping build an open, vendor-neutral format for MXL media functions. This guide covers how changes get into the repository.

By taking part you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md). Report security problems privately as described in [SECURITY.md](SECURITY.md), never in a public issue.

## Ways to contribute

- **Report a bug** in the CLI, a reference node image, the catalog or the docs, using the bug report issue form.
- **Propose a spec change** to the node manifest, the airchain file, the registry API or the media types, using the spec change issue form.
- **Fix something**: typos, unclear wording, broken examples and CLI bugs can go straight to a pull request.
- **Add or improve a reference node** in `catalog/mxl-examples/` and `docker/`.

## Before you start

**Normative spec changes start with an issue.** A change is normative if it alters what counts as a valid manifest, airchain file or registry response. Open a spec change proposal first and wait for agreement on the design before writing the pull request; this saves you from reworking a PR in review. Editorial changes (wording, examples, fixes that do not change meaning) do not need an issue.

The spec follows a few rules that reviewers will check against (see [Principles](README.md#principles) in the README):

- A node is an MXL node and nothing more. Transport boundaries (ST 2110, AES67, NDI, SRT, ...) are platform bindings, not nodes.
- Contracts the ecosystem already defines (MXL, EBU DMF RA v2, AMWA media types, BCP-007-03, the CRM manifest, IAMT DSL) are adopted verbatim. Airchain adds only what nobody defines, and any divergence is declared.
- The spec is an unreleased Draft 0.1 with a single version: there are no changelogs, migration notes or compatibility shims until the first release.

## Development setup

The CLI is Go; the required version is in [`cli/go.mod`](cli/go.mod).

```sh
cd cli
make build          # builds bin/airchain
make test           # go test ./...
make vet            # go vet ./...
gofmt -l .          # must print nothing
```

Validate node manifests from the repository root, so the CLI finds `docs/spec/node-manifest.schema.json`:

```sh
cli/bin/airchain validate catalog/mxl-examples/test-pattern.manifest.airchain.yaml
```

To run the quickstart and build the reference node images, see [`examples/quickstart`](examples/quickstart/README.md) and [`docker/`](docker/README.md).

## Making a pull request

1. Fork the repository and create a branch from `main`.
2. Keep the pull request to one logical change. Separate unrelated fixes into separate PRs.
3. For spec changes, keep the JSON schema, the prose spec, [`reference.md`](docs/spec/reference.md) and the examples in agreement with each other in the same PR.
4. Add or update tests for CLI changes. Golden files live in `cli/internal/*/testdata/`.
5. Fill in the pull request template and link the issue it resolves.

### What has to pass

`main` is protected. Nobody pushes to it directly; every change lands through a pull request that:

- passes the **Go CLI** check (gofmt, vet, tests, build) and the **Validate manifests** check (schemas parse, every node manifest in `catalog/` and `docs/spec/examples/` validates),
- is approved by a code owner (see [`.github/CODEOWNERS`](.github/CODEOWNERS)), with approval given after the latest push,
- has every review conversation resolved.

CI on pull requests from first-time and outside contributors starts after a maintainer approves the run.

Pull requests are **squash-merged**: the PR title becomes the commit subject on `main` and the PR description becomes its body, so write both to read well in `git log`.

## License

Airchain is licensed under the [Apache License 2.0](LICENSE). Under section 5 of that license, any contribution you submit for inclusion is licensed under the same terms, without additional conditions.
