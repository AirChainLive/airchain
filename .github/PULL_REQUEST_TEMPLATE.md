## What and why

<!-- What does this change, and why? Link the issue it resolves, e.g. "Closes #12". -->

## Kind of change

- [ ] Spec, normative (changes what a valid manifest, airchain file, sub-chain or registry response is; needs an agreed issue first)
- [ ] Spec, editorial (wording, examples, typos; no change in meaning)
- [ ] CLI
- [ ] Catalog or reference node image
- [ ] Docs, CI or tooling

## Checklist

- [ ] `cd cli && make test vet` passes and `gofmt -l .` prints nothing (CLI changes)
- [ ] Changed manifests, airchains and sub-chains pass `airchain validate` (catalog and spec example changes)
- [ ] Schema, prose spec, `reference.md` and examples agree with each other (spec changes)
- [ ] Docs updated for any user-visible change
- [ ] Every commit is signed off (`git commit -s`)
