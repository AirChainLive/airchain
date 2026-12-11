# Security policy

## Reporting a vulnerability

Please do not report security vulnerabilities through public issues, discussions or pull requests.

Report them privately through GitHub instead: open the repository's **Security** tab and choose **Report a vulnerability**, or go directly to <https://github.com/AirChainLive/airchain/security/advisories/new>.

Include as much of the following as you can:

- the affected component (CLI, reference node image, registry API spec, catalog manifest),
- the version or commit,
- steps to reproduce, or a proof of concept,
- the impact you expect an attacker could achieve.

The maintainers will acknowledge your report, work with you on a fix in a private advisory, and credit you when it is published unless you prefer to stay anonymous.

## Scope

In scope:

- the `airchain` CLI in `cli/`, including credential and license-token handling,
- the reference node images built from `docker/`,
- weaknesses in the specification itself, for example in the registry API's authentication, publishing or entitlement flows, that would affect every conforming implementation.

Vulnerabilities in a particular registry or runtime implementation belong with that implementation's maintainers. Vulnerabilities in upstream MXL belong with [dmf-mxl/mxl](https://github.com/dmf-mxl/mxl).

## Supported versions

Airchain is an unreleased draft. Security fixes are made on `main` only.
