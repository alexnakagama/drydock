# Tasks

## 1. Endpoint parsing and validation (`internal/docker/dockerctx`)

- [x] 1.1 Add an ssh endpoint parser returning a comparable `SSHTarget` (user, host, port) from the decoded `url.Hostname()`, `User.Username()` and `Port()`. Reject: missing host, a password, a path other than empty or `/`, a query, a fragment, a non-numeric or out-of-range port, whitespace or control characters, and a user or host starting with `-`. Verify: table-driven unit tests for each rejection (using `ssh://-oProxyCommand=x`, `ssh://-oProxyCommand=x@host`, `ssh://me@-ohost`) and for `ssh://host`, `ssh://me@host`, `ssh://me@host:2222` and an IPv6 host.
- [x] 1.2 Add `Endpoint.SSH SSHTarget`. Stop returning `ErrSSHUnsupported` from `readContext`; parse ssh endpoints there instead, wrapping failures in `ContextError`. Remove `ErrSSHUnsupported`. Verify: `dockerctx_test` covers a valid ssh context (target filled, `TLS` ignored), a malformed one, and that `Endpoint` stays comparable with `==`.
- [x] 1.3 In `Resolve`, parse `DOCKER_HOST` (through `Inputs.Getenv`) for the default context; when it is `ssh://`, fill `SSH` and keep `Host == ""`; an invalid ssh value fails before connecting with a bare error that names `DOCKER_HOST`. Verify: unit tests with valid and invalid `DOCKER_HOST`, and `-context default` honoring it.
- [x] 1.4 Update `dockerctx/doc.go`, `errors.go` and the `Resolve` comment. Verify: `go vet ./...` and `grep -rn ErrSSHUnsupported` finds nothing.

## 2. ssh dialer (`internal/docker`)

- [x] 2.1 Implement the dialer: argv `-T -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=15 -o ServerAliveCountMax=3 [-l user] [-p port] -- host docker system dial-stdio`; stdin and stdout as the `net.Conn`; stderr into a bounded tail buffer; `Setsid`; `SSH_ASKPASS_REQUIRE=never` and empty `DISPLAY`; `WaitDelay` of 2 seconds; the `ssh` path injectable. Verify: unit tests against a fake `ssh` script that echoes (argv checked exactly, data round trip) and one that tries to open `/dev/tty`.
- [x] 2.2 `Linux` backstop: `Pdeathsig = SIGKILL` in a build-tagged file, with a no-op for other platforms. Verify: builds for linux and darwin (`GOOS=darwin go vet ./internal/docker/`).
- [x] 2.3 Teardown: `Close` closes stdin, waits, kills if needed and waits again; a cancelled dial context kills a process that has not started. Verify: tests with a fake ssh that hangs, one that backgrounds a child holding stderr (the `ControlPersist` case, `Close` must return within the `WaitDelay`), and a goroutine-leak check.
- [x] 2.4 Return `*SSHError{Kind, ExitCode, Stderr, Endpoint}` when the process exits before the first read, or `ssh` is missing: not a `net.Error`, not wrapping `os.ErrPermission` or `os.ErrNotExist`. Verify: tests with fake scripts that exit 255 with `Permission denied (publickey)`, exit 127, and a missing binary; `errors.As` finds the error after the SDK wraps it.
- [x] 2.5 Build the client in `NewSDKService` for an ssh endpoint (named or default): `WithHTTPClient` with our own transport (ssh `DialContext`, no proxy), then `WithHost("http://docker.example.com")`, `WithAPIVersionFromEnv`, then after `client.New` reset `Proxy = nil` and `DialContext` on the transport. Store the real endpoint and make `Host()` return it; review every `DaemonHost()` user. Verify: unit tests that `Host()` reports the ssh URL, that TLS settings are ignored, that a non-ssh context is unchanged, and that a request still reaches the fake ssh with `HTTP_PROXY` and `HTTPS_PROXY` set.
- [x] 2.6 Registry: the service tracks live ssh connections, and `SDKService.Close` closes and reaps all of them. Verify: a leak test that counts ssh child processes after normal close, after request cancellation (including a dial that finishes after cancel) and after `Close` with streams in flight.
- [x] 2.7 Dead-connection detection: confirm a stalled stream ends. Verify: a fake ssh that stops answering is detected within a bounded time in a test that substitutes a short keepalive.

## 3. Errors and messages

- [x] 3.1 Extend `ClassifyConnectError` and `ConnectErrorMessage`: check `errors.As(*SSHError)` before the text matching; kinds for ssh-not-found, authentication, host key, remote docker missing (exit 127, or `docker: (command )?not found`, or `'dial-stdio' is not a docker command`), and unreachable host. Each names the redacted endpoint and the next step, and none suggests the docker group or a local socket. Verify: table tests per OpenSSH message including the unknown-wording fallback, and a full-SDK-path test asserting the output never contains `docker.example.com`.
- [x] 3.2 Use a 30-second startup timeout for ssh endpoints, leave others at 5 seconds, and include the ssh stderr tail in the timeout message. Verify: `main_test.go` cases with a stubbed service for both timeouts and the message content.
- [x] 3.3 Remove the unsupported-ssh branch from `ContextErrorMessage` (and the existing cases in `docker_test.go` and `main_test.go`); add messages for an invalid ssh endpoint that name the context or `DOCKER_HOST` and never echo a password. Verify: updated tests.
- [x] 3.4 Pass every ssh-derived string shown to the user through `SanitizeText`. Verify: a test with stderr containing escape sequences.

## 4. Exec shell

- [x] 4.1 Add tests that `execEnviron` writes the unredacted `ssh://me@build-box:2222` to `DOCKER_HOST` for a default ssh context, and that a named ssh context uses `--context` and `DOCKER_CONFIG`. Confirm what the docker CLI does with `DOCKER_TLS_VERIFY` and `DOCKER_CERT_PATH` when `DOCKER_HOST` is `ssh://`, and drop them from the CLI environment if they change its behavior. Verify: new cases in `exec_test.go`.

## 5. Lifecycle and integration

- [x] 5.1 Verify recovery: a fake ssh that dies shows disconnected and a retry starts a new process. Verify: test through the real SDK service with the fake ssh.
- [x] 5.2 Add an opt-in integration test (build tag `integration`, skipped unless `DRYDOCK_TEST_SSH_HOST` is set) that pings, lists containers and streams events through real ssh. Verify: it skips cleanly in CI and passes against a local sshd with Docker.
- [x] 5.3 Check `cmd/drydock` end to end: an ssh endpoint succeeds, and each failure exits 1 with the new messages and an unaltered terminal. Verify: `main_test.go` cases with a stubbed service.

## 6. Docs and specs

- [ ] 6.1 README: update Requirements (`ssh` on `PATH`, a remote `docker` CLI of 18.09 or newer, non-interactive auth), the Docker contexts section (remove the ssh exit case and the `ssh -L` advice at lines 125-126), the behavior-change note, and a list of the ssh options drydock sets and that they override `~/.ssh/config`, with `ControlMaster` and `ControlPersist` advice. Verify: `grep -n ssh README.md` shows no stale statement.
- [ ] 6.2 Add the ssh option-injection class to the `SECURITY.md` scope. Verify: file reads correctly.
- [ ] 6.3 Run the full checks. Verify: `go build ./...`, `gofmt -l .` prints nothing, `go vet ./...` and `go vet -tags integration ./...`, `golangci-lint run ./...`, `go test -race ./...`, and `openspec validate add-ssh-context-support` all pass.

## Workflow follow-up

- Archive the change after merge so the delta specs sync into `openspec/specs/docker-connection` and `openspec/specs/container-management`.
