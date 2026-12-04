# Security policy

## Supported versions

drydock is pre-1.0. Security fixes are made on `master` and released in the
next version. Only the latest release is supported.

## Reporting a vulnerability

Please do not report security problems in public issues, discussions or pull
requests.

Report them privately through GitHub's
[private vulnerability reporting](https://github.com/alexnakagama/drydock/security/advisories/new)
("Security" tab, then "Report a vulnerability").

Include:

- the drydock version (`drydock -version`), OS and Docker engine;
- a description of the problem and its impact;
- steps to reproduce, or a proof of concept.

You can expect an acknowledgement within a few days. drydock is maintained
by one person in their spare time, so fixes are made on a best-effort basis.
Reports are credited in the release notes unless you prefer otherwise.

## Scope

In scope:

- terminal escape or control-sequence injection through engine data (names,
  labels, log output, context names) shown by the UI;
- reading or writing files outside the intended locations (Docker context
  store, CLI config, saved preferences);
- ssh option or command injection through an `ssh://` endpoint (from
  `DOCKER_HOST` or a Docker context), such as a user or host that ssh would
  parse as an option, or a password or credential leaking into the process
  arguments or the UI;
- mishandling of TLS settings or certificates for Docker contexts;
- flaws in the release process or artifacts, such as a published binary that
  does not match its checksum.

Out of scope:

- Docker's own security model. drydock acts with the permissions of the
  user running it. Access to the Docker socket (for example through the
  `docker` group) is equivalent to root on the host, and drydock cannot and
  does not limit it.
- Actions the user deliberately performs in the UI, such as deleting or
  pruning resources.
- Vulnerabilities in Docker, its Go SDK or other dependencies with no
  drydock-specific impact; report those upstream.

## Verifying downloads

Release archives come with a `checksums.txt` of SHA-256 sums. The checksums
detect corruption or a tampered download, but they are published next to the
archives and the binaries are not signed, so they do not prove who built a
release. See the [README](README.md#prebuilt-binaries) for the install steps.
