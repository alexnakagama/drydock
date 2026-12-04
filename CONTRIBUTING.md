# Contributing to drydock

Thanks for your interest in drydock. Bug reports, feature ideas and pull
requests are welcome.

## Before you start

- **Bugs:** open an issue with your drydock version (`drydock -version`),
  OS, Docker engine and context, terminal, and the steps to reproduce.
- **Features:** open an issue first to discuss the idea, especially for
  anything that adds or changes key bindings. drydock is pre-1.0, but
  behavior changes are still documented and deliberate.
- **Security problems:** do not open a public issue. See
  [SECURITY.md](SECURITY.md).

## Development setup

You need Go 1.27 or newer and, for the integration tests, a running Docker
engine.

```sh
git clone https://github.com/alexnakagama/drydock
cd drydock
go run ./cmd/drydock
```

Before opening a pull request, run what CI runs:

```sh
go build ./...
gofmt -l .                    # must print nothing
go vet ./...
golangci-lint run ./...       # use the version pinned in .github/workflows/ci.yml
go test -race ./...
```

Integration tests run against a real engine and are opt-in behind the
`integration` build tag. They create labeled test resources and remove them
afterwards:

```sh
go vet -tags integration ./...
golangci-lint run --build-tags integration ./...
go test -tags integration ./...
```

The ssh tests in that set run only when `DRYDOCK_TEST_SSH_HOST` is set to an
`ssh://[user@]host[:port]` endpoint, for example
`DRYDOCK_TEST_SSH_HOST=ssh://me@localhost go test -tags integration ./internal/docker/`.
The login must work without prompts (an agent or an unencrypted key, and a
host key already in `known_hosts`), and the remote side needs a `docker` CLI
that supports `docker system dial-stdio`. Without the variable they skip.

The README's [Development](README.md#development) section has more detail.

## Project layout

| Path | Purpose |
| --- | --- |
| `cmd/drydock` | Entry point, flags and startup checks |
| `internal/docker` | Engine access behind the `Service` interface, plus Docker context resolution (`dockerctx`) and an in-memory fake (`dockerfake`) |
| `internal/store` | Engine state, snapshots and the live event stream |
| `internal/ui` | The terminal UI: model, key handling, rendering, mouse |
| `internal/ui/components` | Reusable widgets (table, detail pane, prompt, pager) |
| `internal/ui/keys` | Key bindings |
| `internal/prefs` | Remembered settings |
| `openspec/` | Specifications and change history (see below) |

Most behavior can be tested without Docker by using `dockerfake`. Add tests
for new behavior, and put engine-dependent checks behind the `integration`
tag.

## Specs with OpenSpec

Behavior is specified in `openspec/specs/`, one capability per directory,
and non-trivial changes go through an [OpenSpec](https://github.com/Fission-AI/OpenSpec)
change under `openspec/changes/`. For a feature or a behavior change:

1. Propose it (`/opsx:propose` in Claude Code, or write the proposal, design,
   delta specs and tasks by hand).
2. Implement the tasks.
3. Archive the change so the delta specs merge into `openspec/specs/`.

Small fixes, typos and refactors that change no behavior do not need a
change.

## Code and docs

- Follow the existing style. `gofmt` and the linters in `.golangci.yml`
  are enforced by CI.
- Keep the UI usable without color (`NO_COLOR`) and on small terminals.
  Never write untrusted engine data (names, labels, log lines) to the
  terminal without sanitizing control characters.
- Document user-visible changes in the README, including new keys, which
  must also appear in the `?` help and the footer hints where relevant.
- Do not add dependencies without a good reason, and keep the release
  binaries buildable with cgo disabled.

## Pull requests

- Branch from `master`, and keep each pull request focused on one change.
- Write commit messages in the imperative mood, with a short summary line.
- CI must pass: lint, tests on Linux and macOS, integration tests and the
  release cross-compile.
- Describe what changed and why, and how you tested it. Mention the engine
  and OS if you ran it against a real one.

## Releases

Maintainers cut releases by pushing a semver tag. See
[Releasing](README.md#releasing).

## License

By contributing, you agree that your contributions are licensed under the
[MIT License](LICENSE).
