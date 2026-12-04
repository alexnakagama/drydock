# Design

## Context

See proposal.md for motivation. Today:

- `dockerctx.readContext` returns `ErrSSHUnsupported` for an `ssh://` docker endpoint; `cmd/drydock` turns that into exit 1 with a message from `docker.ContextErrorMessage`.
- `NewSDKService` builds the Moby client from `client.FromEnv` (default context) or `namedContextOpts` (named context). `client.WithHost` parses the host and calls `sockets.ConfigureTransport`, which for any protocol other than unix or npipe sets `Proxy = http.ProxyFromEnvironment` and a plain TCP dialer. There is no `ssh` transport, and `ParseHostURL` cannot take an `ssh://` URL as a client host.
- `Resolve` returns `DefaultEndpoint()` (empty `Host`) for the default context and never reads the value of `DOCKER_HOST`; `NewSDKService` reads it through `client.FromEnv`. So `DOCKER_HOST=ssh://...` is also unsupported today.
- The SDK rewrites some transport errors in `doRequest`: a permission error becomes a "permission denied" message built from the client's host, and a timeout or a "connection refused" `net.Error` becomes "Cannot connect to the Docker daemon at <client host>", dropping the cause.
- `ClassifyConnectError` already maps text containing `permission denied` to `FailurePermission` and `connection refused` or `no such file or directory` to `FailureNotRunning`, with advice about local sockets and the docker group.
- The store keeps long-lived streams (events, logs, stats) next to short requests, and reconnection after loss is already handled above `Service`. `SDKService.Close` only releases idle connections. `checkConnection` bounds the startup ping (5 seconds) and replaces the error with `context.DeadlineExceeded` on a timeout.
- `Service.Host()` and `Endpoint()` feed display (redacted with `RedactHost` at display time only) and the exec-shell environment (`execEnviron` writes `Host()` unredacted to `DOCKER_HOST` for the default context, and uses `--context` plus `DOCKER_CONFIG` for named ones).
- Release binaries are built with cgo off. Windows is unsupported.

## Goals / Non-Goals

**Goals:**
- `ssh://` works for named contexts and for `DOCKER_HOST`, honoring the user's ssh setup.
- No new Go dependency, cgo stays off.
- The ssh process never touches the terminal and never outlives drydock.
- A silent network loss is noticed; failures are specific enough to act on.

**Non-Goals:**
- A pure-Go SSH client, or reading `~/.ssh/config`, keys or `known_hosts` ourselves.
- Interactive ssh authentication inside the TUI (password, passphrase, host-key confirmation).
- Connection multiplexing beyond what the user's own `ControlMaster` provides.
- Switching context while drydock runs (still selected once, at startup).
- Windows support.
- `ssh://` endpoints with a path (a custom remote socket), which the `docker` CLI rejects too.

## Decisions

### 1. Shell out to `ssh ... docker system dial-stdio`, as the docker CLI does
The dialer starts `ssh` and returns a `net.Conn` made of the process's stdin and stdout; the HTTP transport speaks to the remote engine through it. The command is:

```
ssh -T -o BatchMode=yes -o ConnectTimeout=10 \
    -o ServerAliveInterval=15 -o ServerAliveCountMax=3 \
    [-l <user>] [-p <port>] -- <host> docker system dial-stdio
```

`<user>`, `<port>` and `<host>` come from the parsed endpoint, each as its own argument. `-T` disables pseudo-terminal allocation so a `RequestTTY force` in the user's config cannot corrupt the byte stream.

*Why:* it reuses everything the user configured (`~/.ssh/config`, agent, `ProxyJump`, `ControlMaster`, hardware keys) and matches the `docker` CLI's approach, so a context that works with `docker` works with drydock. No dependency, no cgo.

*Alternatives:* `golang.org/x/crypto/ssh` adds a dependency and forces us to reimplement config parsing, agent use and `known_hosts` trust, each a security risk. Dialing the remote unix socket over SSH stream-local forwarding avoids needing the remote `docker` CLI but needs the same SSH client work, and many servers disable it. Both rejected.

### 2. Deliberate overrides of the user's ssh configuration
Options given with `-o` on the command line always win over `~/.ssh/config`. So the options above override the user's own `BatchMode`, `ConnectTimeout`, `ServerAliveInterval` and `ServerAliveCountMax` for drydock's connections only. This is intended: an interactive prompt would corrupt the UI, a longer `ConnectTimeout` than ours would stall reconnection, and without keepalives a half-open connection is never noticed (decision 5). The README lists these overrides. Probing the config with `ssh -G` to leave user values alone was rejected as an extra process and extra failure modes.

### 3. Option injection is closed in two places
The endpoint is parsed and validated when it is resolved, on the decoded values (`url.Hostname()`, `User.Username()`, `Port()`): scheme `ssh`, non-empty host, no password, no path other than empty or `/`, no query or fragment, a numeric port in 1-65535, no whitespace or control characters, and neither user nor host starting with `-`. The dialer then always passes `--` before the host and `-l <user>` for the user. A host such as `-oProxyCommand=...` is thereby never read as an option; validation gives a clear error and `--` is the backstop. Tests use endpoints that survive `url.Parse` (for example `ssh://-oProxyCommand=x`), since a percent-encoded space is rejected by the parser before the check runs.

### 4. The ssh child gets no terminal, no environment prompt helper, and a bounded stderr
- ssh reads passphrases and confirmations from `/dev/tty`, not only stdin, so `BatchMode` alone is not enough against a user config that runs `ProxyCommand` or `Match exec` helpers. The child is started in its own session (`Setsid`), so it has no controlling terminal and any `/dev/tty` open fails instead of drawing on the screen. `SSH_ASKPASS_REQUIRE=never` and an empty `DISPLAY` are set so no graphical askpass is launched. A consequence is that Ctrl+C no longer reaches ssh; the connection's `Close` is what ends it.
- stdin and stdout are the connection. stderr is a bounded ring that keeps the last few KB (the tail, since the useful line is the last one) and is never inherited.
- `cmd.WaitDelay` (2 seconds) is set. With a `ControlPersist` master, a backgrounded ssh inherits stderr and holds the pipe open after our client has exited; without `WaitDelay`, `Wait` would block until the master exits. `WaitDelay` closes the pipe and returns.
- On Linux, `Pdeathsig = SIGKILL` is set as a backstop so a crashed drydock cannot leave clients behind (the platform file is build-tagged; macOS relies on the registry in decision 6).

### 5. Dead connections are detected by ssh itself
`ServerAliveInterval=15` and `ServerAliveCountMax=3` make ssh exit after about 45 seconds without a reply. The exit closes the stream, the events stream ends, and the existing recovery path shows the disconnected indicator and retries. No application-level idle timeout is added.

### 6. One ssh process per connection; the service owns them all
`Dial` returns a connection whose `Close` closes stdin, waits up to the `WaitDelay`, then kills the process and waits. The dialer registers each live connection in the `SDKService`, and `SDKService.Close` closes every registered connection, not only idle ones, so quitting never leaves ssh clients behind even when streams are mid-flight or a dial finished after its request was cancelled. A cancelled dial context kills a process that has not finished starting. The code does not rely on the HTTP transport to cancel in-flight dials.

*Why:* the transport opens several connections (events, stats per container, logs), each its own ssh process unless the user enables `ControlMaster`. A single long-lived ssh with a multiplexing proxy was rejected as more states than this feature justifies; `ControlMaster` gives the same effect with no code.

### 7. Build the client on our own transport, with a placeholder host
`WithHost` cannot take `ssh://`, and `WithHost("http://...")` would install `ProxyFromEnvironment`, which would send the placeholder host's request, in proxy form, to whatever `HTTP_PROXY` names through our dialer. So the client is built as follows, in this order:

1. `WithHTTPClient` with our own `*http.Transport` (`DialContext` set to the ssh dialer, no proxy, `MaxIdleConns` 6, `IdleConnTimeout` 30 seconds, `CheckRedirect` as the SDK's);
2. `WithHost("http://docker.example.com")` (a placeholder; it configures the transport we passed);
3. after `client.New` returns, the transport's `Proxy` is set to nil and its `DialContext` re-set to the ssh dialer, because step 2 overwrote both. A test sets `HTTP_PROXY` and asserts the request reaches the fake ssh.

`WithAPIVersionFromEnv` is kept. `SDKService` stores the real ssh endpoint, and `Host()` returns it (the Moby client's `DaemonHost()` would return the placeholder). Every other user of `DaemonHost()` is checked.

### 8. `Endpoint` carries the parsed ssh target
`Endpoint` gains `SSH SSHTarget`, a comparable struct (`User`, `Host`, `Port`) so `recheckContext`'s `got != ep` comparison still works. `Resolve` fills it for a named context with an ssh endpoint and for the default context when `DOCKER_HOST` (read through `Inputs.Getenv`) is `ssh://`, so parsing happens once and `NewSDKService` never reads the environment for ssh. The default context's `Host` stays `""`. `Host()` rebuilds the `ssh://[user@]host[:port]` string from the target.

### 9. A typed error, classified before any text matching
The dialer returns `*SSHError{Kind, ExitCode, Stderr, Endpoint}`. It does not implement `net.Error` and wraps neither `os.ErrPermission` nor `os.ErrNotExist` (an `exec.ErrNotFound` for a missing `ssh` is mapped to `Kind` ssh-not-found, not wrapped), so the SDK's `doRequest` falls through to its generic `error during connect: %w`, keeping our error reachable with `errors.As`. `ClassifyConnectError` checks `errors.As(err, &sshErr)` first and returns the ssh kinds; only without one does it use the existing text matching. Kinds and rules:

- ssh not found: `exec.ErrNotFound` from `LookPath`.
- authentication: stderr contains `Permission denied`.
- host key: `Host key verification failed`, `REMOTE HOST IDENTIFICATION HAS CHANGED`.
- remote docker missing: exit status 127, or stderr matching `docker: (command )?not found`, or `'dial-stdio' is not a docker command` (an old remote CLI). The bare phrase "not found" is not enough.
- unreachable: `Could not resolve hostname`, `Connection refused`, `No route to host`, `Connection timed out`, `Network is unreachable`.
- anything else: the generic message with the sanitized stderr tail.

The wording is OpenSSH's; unknown wording degrades to the generic message, never a wrong specific one. A test runs the whole SDK path with a fake ssh and asserts the placeholder host never appears in an error.

### 10. Startup timeout for ssh is longer, and keeps ssh's output
The startup ping is 5 seconds today, too short for key exchange plus authentication (a hardware key touch or a `ProxyJump` often exceeds it). For an ssh endpoint the startup timeout is 30 seconds (the non-ssh value is unchanged). When it fires, `checkConnection` does not discard the cause: the message includes the captured ssh stderr tail, obtained from the typed error or from the dialer's last capture on the service.

### 11. Exec shell
For the default context `execEnviron` writes `Service.Host()` unredacted into `DOCKER_HOST`, and decision 7 makes `Host()` the real `ssh://user@host:port`; when `Host()` is empty for an ssh endpoint it is rebuilt from `Endpoint.SSH`, so the shell never falls back to the CLI's local engine. Redaction only happens at display time. Named contexts keep working through `--context` and `DOCKER_CONFIG`. Tests pin that the user and port reach `DOCKER_HOST`. Confirmed against docker CLI 29.x: with `DOCKER_HOST=ssh://...` and `DOCKER_TLS` or `DOCKER_TLS_VERIFY` set, the CLI fails with "unable to resolve docker endpoint: open ca.pem" before starting ssh (`DOCKER_CERT_PATH` alone is harmless, but is dropped with the others). The SDK ignores TLS settings for ssh, so `execEnviron` drops `DOCKER_TLS`, `DOCKER_TLS_VERIFY` and `DOCKER_CERT_PATH` for a default ssh endpoint.

## Risks / Trade-offs

- [ssh wording differs between OpenSSH versions or other clients] → typed kinds plus generic fallback with the sanitized stderr tail; only well-known strings give specific advice.
- [Many ssh processes for stats and logs on a slow link] → documented; `ControlMaster auto` and `ControlPersist` in `~/.ssh/config` collapses them. Not enabled by drydock so the user's ssh behavior is not changed. With `ControlPersist`, `WaitDelay` keeps teardown from hanging.
- [Remote `PATH` lacks the `docker` CLI in a non-interactive shell] → the error says `docker system dial-stdio` could not run; the README states the requirement. The `docker` CLI has the same limit.
- [BatchMode excludes password-only hosts] → explicit error and README guidance; an in-UI passphrase prompt could be a later change.
- [Command-line options override the user's config] → documented in decision 2.
- [Hostile context metadata] → validation on decoded values, `--` and `-l`, rejection of passwords, sanitized stderr.
- [The ssh stderr can contain a user name from `~/.ssh/config`] → the URL-based redaction cannot remove it, so the specs promise only that the endpoint shown has its credentials removed, not that no user name appears in ssh's own words.
- [Leaked ssh processes] → registry closed by `SDKService.Close`, `Pdeathsig` on Linux, and a test that counts child processes after close, cancel and quit.
- [CI has no sshd] → the ssh program is injectable (path to a fake script) for dialer, classification and lifecycle tests; the real-ssh path gets an opt-in integration test skipped unless a target is provided.
- [Setsid means Ctrl+C does not reach ssh] → `Close` and the registry end it; Pdeathsig covers crashes.

## Migration Plan

No data migration. Contexts that exited with "ssh not supported" now connect. The README's behavior-change note is updated, and `SECURITY.md` scope gains the ssh option-injection class. Rollback is reverting the change; users can return to `ssh -L` forwarding.

## Open Questions

- Whether the docker CLI passes `ConnectTimeout` itself was not verified; the design does not depend on it.
- Whether Go's transport cancels an in-flight dial when its request is cancelled depends on the Go version; the design does not depend on it (decision 6), and the leak test covers it.
