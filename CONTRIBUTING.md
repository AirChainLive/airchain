# Contributing to airchain

Thanks for helping. This repository holds the airchain specification, its JSON Schemas, the `airchain` CLI, and the open reference nodes and airchains. Everything in it is licensed under the Apache License 2.0 ([LICENSE](LICENSE)), and contributions are accepted under the same licence.

## How changes happen

1. **Open an issue** for anything beyond a typo: a spec gap, a schema bug, a CLI defect, a new reference node or airchain. Say what is wrong or missing and, for spec changes, which section and which normative statement.
2. **Open a pull request** that references the issue. Keep one concern per pull request. Spec prose, schema and CLI changes that belong together go in the same pull request, so the schema and the prose never disagree. The CLI carries a copy of each schema in `cli/internal/validate/schemas/`: copy a changed `docs/spec/*.schema.json` there too, or the CLI tests fail.
3. **Run the checks** before asking for review. The repository has three Go modules, and each is checked in its own directory:

   ```sh
   (cd cli && go build ./... && go test ./... -count=1)
   (cd docker/settings-wrapper && go vet ./... && go test ./... -count=1)
   (cd docker/settings-wrapper/gen && go vet ./... && go test ./... -count=1)
   ```
4. **Review.** A maintainer reviews and merges. A governance charter (multi-vendor merge authority) is planned as part of the standardization track.

The spec is an unreleased draft with one flat version, 0.1. Do not add version history, changelogs or migration notes to the spec documents.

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

## Trademarks

The Apache License 2.0 does not grant rights to the airchain name or logo.
