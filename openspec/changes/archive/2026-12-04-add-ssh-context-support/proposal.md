# Proposal

## Why

Many Docker engines run on another machine, and the usual way to reach them is `docker context create --docker host=ssh://user@host` or `DOCKER_HOST=ssh://...`. drydock refuses both today (exit 1, "ssh:// endpoints are not supported yet"), so anyone who works with a remote engine cannot use it without setting up a manual `ssh -L` socket forward.

## What Changes

- drydock connects to `ssh://` engines the way the `docker` CLI does: it starts the user's `ssh` binary running `docker system dial-stdio` on the remote host and speaks the engine API over that process's stdin and stdout. This applies to a named context whose docker endpoint is `ssh://` and to the default context when `DOCKER_HOST` is `ssh://`.
- The user's own ssh setup applies unchanged (`~/.ssh/config`, ssh-agent, keys, `known_hosts`, `ProxyJump`, `ControlMaster`). drydock links no SSH library and keeps cgo disabled.
- ssh runs non-interactively (`BatchMode=yes`, no controlling terminal) because the terminal belongs to the UI. A host that would need a password, passphrase or host-key confirmation fails with an error that says to run `ssh <host>` once to set it up. A dead network is detected by ssh keepalives.
- Because they are passed on the command line, `BatchMode`, `ConnectTimeout` and the keepalive options override the same options in the user's `~/.ssh/config`; this is documented.
- Startup and reconnection errors for ssh endpoints classify the failure (ssh not installed, authentication failed, host key not trusted, remote `docker` missing, timeout) and name the endpoint with its credentials redacted.
- Opening a shell with `x` works against an ssh engine, because the `docker` CLI is pointed at the same endpoint.
- **BREAKING**: the "ssh endpoint is not supported" exit path and its message are removed. A context that failed to start before now connects, or fails with a connection error.
- The README's context section and requirements are updated: ssh is supported, with the `ssh` binary on `PATH` and the remote `docker` CLI as new requirements.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `docker-connection`: engine endpoint resolution covers `ssh://` endpoints, connection failures for ssh endpoints are classified, and the "ssh endpoint is not supported" failure is removed from context resolution failures.
- `container-management`: the shell requirement covers an ssh engine, so the `docker` CLI reaches the same remote engine drydock uses.

## Impact

- `internal/docker/dockerctx`: `readContext` stops rejecting ssh; `ErrSSHUnsupported` is removed; ssh URL parsing and validation is added; `Endpoint` gains a comparable `SSH` target filled for named contexts and for a default context whose `DOCKER_HOST` is `ssh://`.
- `internal/docker`: new ssh dialer (with a typed error and a registry of live connections) used by `NewSDKService`, `ClassifyConnectError` and `ConnectErrorMessage` for ssh failures, a longer startup timeout for ssh endpoints, and removal of the unsupported-ssh message.
- `internal/ui/views/exec.go`: passes `Service.Host()` unredacted and drops `DOCKER_TLS`, `DOCKER_TLS_VERIFY` and `DOCKER_CERT_PATH` for a default ssh endpoint (they make the CLI fail); tests added.
- `cmd/drydock`: no flag changes.
- Dependencies: none new. Requires `ssh` on `PATH` for ssh endpoints, and a `docker` CLI (18.09 or newer) on the remote host.
- Docs: README (Requirements, Docker contexts) and `SECURITY.md` scope.
