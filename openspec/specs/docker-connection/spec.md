# docker-connection Specification

## Purpose

Defines how drydock connects to the Docker engine, how it behaves when the engine is unavailable, and how it keeps the displayed resource state current without manual refresh.

## Requirements

### Requirement: Engine endpoint resolution
The application SHALL connect to the engine of the active Docker context, negotiating a compatible API version with the engine. The `default` context SHALL use `DOCKER_HOST` (with `DOCKER_TLS_VERIFY` and `DOCKER_CERT_PATH`) when set, and otherwise the platform's default local socket. Any other context SHALL use the docker endpoint, TLS material and TLS verification setting stored for it in the CLI's context store. An `ssh://` endpoint SHALL be reached through the user's `ssh` program, as the `docker` CLI does.

#### Scenario: Default socket
- **WHEN** `DOCKER_HOST` and `DOCKER_CONTEXT` are unset, no `-context` flag is given, the CLI config sets no current context, and the engine listens on the default local socket
- **THEN** drydock connects to it and displays the containers view

#### Scenario: DOCKER_HOST override
- **WHEN** `DOCKER_HOST` is set to `unix:///run/user/1000/docker.sock` and neither `DOCKER_CONTEXT` nor `-context` is given
- **THEN** drydock connects to that socket instead of the default, even if the CLI config sets a current context

#### Scenario: Context with TLS
- **WHEN** the active context has a TCP endpoint and stored CA, certificate and key files
- **THEN** drydock connects over TLS with those files, verifying the engine's certificate unless the context is set to skip verification

#### Scenario: Engine API version older than the client
- **WHEN** the engine supports an older API version than the client library's default
- **THEN** drydock negotiates down to the engine's version and operates normally

#### Scenario: Context with an ssh endpoint
- **WHEN** the active context's docker endpoint is `ssh://me@build-box`, the user's ssh configuration can authenticate to `build-box` without prompting, and the host has a running engine and a `docker` CLI
- **THEN** drydock connects to that remote engine and displays the containers view, with live updates

#### Scenario: DOCKER_HOST with an ssh endpoint
- **WHEN** `DOCKER_HOST` is `ssh://me@build-box:2222` and neither `DOCKER_CONTEXT` nor `-context` is given
- **THEN** drydock connects to the engine on `build-box` through ssh port 2222 as `me`

#### Scenario: User's ssh configuration applies
- **WHEN** the endpoint is `ssh://build-box` and `~/.ssh/config` defines `build-box` with its own `HostName`, `User`, `IdentityFile` and `ProxyJump`
- **THEN** drydock reaches the engine through those settings

#### Scenario: ssh never prompts on the terminal
- **WHEN** reaching the host would need a password, a key passphrase or confirmation of an unknown host key
- **THEN** drydock does not show or read any ssh prompt, the connection fails, and the error explains how to make it work non-interactively

### Requirement: Startup failure when the engine is unreachable
The application SHALL verify the engine is reachable at startup and, if it is not, exit with a non-zero status and a human-readable message naming the endpoint it tried, the active context when it is not `default`, and the underlying error, without leaving the terminal in an altered state. The endpoint shown SHALL have its credentials (the user of an `ssh://` endpoint) removed. For an `ssh://` endpoint the startup wait SHALL be long enough for an ssh handshake, and a timeout SHALL include whatever ssh reported before it.

#### Scenario: Daemon not running
- **WHEN** drydock starts and nothing is listening on the resolved endpoint
- **THEN** it prints an error naming the endpoint and suggesting the engine may not be running, and exits with a non-zero status

#### Scenario: Permission denied on socket
- **WHEN** drydock starts and the user lacks permission to access the socket
- **THEN** it prints an error stating that permission was denied for the endpoint, suggesting the docker group, `DOCKER_HOST` or a Docker context that points at an accessible socket, and exits with a non-zero status

#### Scenario: Unreachable engine of a named context
- **WHEN** the active context is `colima` and nothing listens on its endpoint
- **THEN** the error names both the context `colima` and its endpoint

#### Scenario: ssh program not installed
- **WHEN** the active endpoint is `ssh://` and no `ssh` program is on `PATH`
- **THEN** drydock prints that `ssh` is required for ssh endpoints and was not found, and exits with a non-zero status

#### Scenario: ssh authentication fails
- **WHEN** the active endpoint is `ssh://me@build-box` and ssh is refused (`Permission denied`)
- **THEN** drydock prints that authentication to the endpoint failed, suggesting loading the key into ssh-agent or checking that `ssh` to the host works without prompts, and exits with a non-zero status, without suggesting the docker group or a local socket

#### Scenario: ssh host key not trusted
- **WHEN** the host's key is not in `known_hosts` or has changed
- **THEN** drydock prints that the host key could not be verified, suggesting running `ssh` to the host once to check and accept it, and exits with a non-zero status

#### Scenario: Remote docker CLI missing
- **WHEN** ssh connects but the remote host has no `docker` command, or its `docker` is too old to have `system dial-stdio`
- **THEN** drydock prints that `docker system dial-stdio` could not run on the remote host, and exits with a non-zero status

#### Scenario: ssh connection times out
- **WHEN** the remote host does not answer within the startup timeout
- **THEN** drydock stops the ssh process it started, prints a timeout error naming the endpoint and including any text ssh had already reported, and exits with a non-zero status

#### Scenario: Unreachable remote host
- **WHEN** ssh cannot resolve or reach the host (name resolution failure, connection refused, no route)
- **THEN** drydock prints an error naming the endpoint and the reason ssh reported, and exits with a non-zero status

### Requirement: Live updates from engine events
The application SHALL subscribe to the engine's event stream for container, image, and volume events and update the affected resource lists automatically, so changes made outside drydock (for example via the `docker` CLI) appear without user action.

#### Scenario: Container started externally
- **WHEN** a container is started with the `docker` CLI while drydock shows the containers view
- **THEN** the container's row appears or updates to a running status within 2 seconds, without user input

#### Scenario: Volume removed externally
- **WHEN** a volume is removed with the `docker` CLI while drydock shows the volumes view
- **THEN** the volume's row disappears within 2 seconds

### Requirement: Recovery from lost engine connection
The application SHALL detect when the event stream or engine connection is lost while running, indicate a disconnected state in the header, retry the connection periodically, and on reconnect reload all resource lists and resume live updates.

#### Scenario: Engine restarts while drydock is open
- **WHEN** the Docker engine is restarted while drydock is running
- **THEN** the header shows a disconnected indicator while the engine is down, and once the engine is back the indicator clears and the lists reflect current engine state

#### Scenario: Actions while disconnected
- **WHEN** the user triggers an action while disconnected
- **THEN** the status area shows an error stating the engine is not connected, and no action is attempted

### Requirement: ssh connection lifecycle
For an `ssh://` endpoint the application SHALL keep working through the same loss-and-recovery behavior as other endpoints: a lost connection (the ssh process exiting, a dropped network) SHALL show the disconnected indicator and be retried periodically, and a retry SHALL start a new ssh process. The application SHALL NOT leave ssh processes running after it exits, after a connection is closed, or after a request is cancelled, and SHALL NOT let ssh write to the terminal.

#### Scenario: Network drops and returns
- **WHEN** the network to an ssh engine is lost while drydock is open and returns later
- **THEN** the header shows the disconnected indicator, then clears it once a new ssh connection succeeds and the lists reflect current engine state

#### Scenario: Quitting leaves no ssh process
- **WHEN** the user quits drydock while connected to an ssh engine
- **THEN** every ssh process drydock started has exited when drydock does

#### Scenario: Silent network loss
- **WHEN** the network to an ssh engine stops delivering packets without closing the connection
- **THEN** within about a minute the connection is considered lost and the disconnected indicator is shown

#### Scenario: ssh cannot use the terminal
- **WHEN** ssh would ask for input on the controlling terminal, or the user's configuration requests a pseudo-terminal or runs commands that print
- **THEN** the screen is not altered and the engine stream is not corrupted

#### Scenario: ssh diagnostics stay off the screen
- **WHEN** ssh writes warnings to its standard error while the UI is shown
- **THEN** the screen is not altered, and the text is shown only as part of a connection error message, with control characters removed

### Requirement: Active context selection
The application SHALL select the active Docker context with the same precedence as the `docker` CLI: the `-context` flag; the `DOCKER_CONTEXT` environment variable; `default` when `DOCKER_HOST` is set; the `currentContext` of the CLI config file in `$DOCKER_CONFIG` (default `~/.docker`); otherwise `default`. The context is selected once, at startup.

#### Scenario: Current context from the CLI config
- **WHEN** the CLI config's current context is `colima`, whose docker endpoint is `unix:///Users/me/.colima/default/docker.sock`, and no flag or environment variable selects a context or host
- **THEN** drydock connects to `unix:///Users/me/.colima/default/docker.sock`

#### Scenario: DOCKER_CONTEXT selects a context
- **WHEN** `DOCKER_CONTEXT` is `remote` and the CLI config's current context is `colima`
- **THEN** drydock connects to the endpoint of `remote`

#### Scenario: DOCKER_CONTEXT takes precedence over DOCKER_HOST
- **WHEN** `DOCKER_CONTEXT` is `colima` and `DOCKER_HOST` is also set
- **THEN** drydock connects to the endpoint of `colima`, as the `docker` CLI does

#### Scenario: Flag takes precedence over the environment
- **WHEN** drydock is started with `-context remote` while `DOCKER_CONTEXT` is `colima`
- **THEN** drydock connects to the endpoint of `remote`

#### Scenario: Explicit default context
- **WHEN** drydock is started with `-context default` and `DOCKER_HOST` is set
- **THEN** drydock connects to `DOCKER_HOST`, ignoring the CLI config's current context

#### Scenario: Custom config directory
- **WHEN** `DOCKER_CONFIG` is `/tmp/dcfg` and its config file's current context is `colima`
- **THEN** drydock reads the config file and context store under `/tmp/dcfg`, not under `~/.docker`

### Requirement: Context resolution failures
When the active context cannot be used, the application SHALL exit with status 1 before connecting and print a message naming the context (or `DOCKER_HOST`) and the reason, and SHALL NOT fall back to another context or endpoint. This covers an unknown context, an unreadable or malformed CLI config or context file (naming the file), and a context or `DOCKER_HOST` whose `ssh://` endpoint is malformed: a missing host, a password, a path, a query or fragment, or a user or host that begins with `-`.

#### Scenario: Unknown context
- **WHEN** drydock is started with `-context nope` and no context named `nope` exists
- **THEN** it prints that context `nope` was not found, suggests `docker context ls`, and exits with status 1

#### Scenario: Malformed CLI config
- **WHEN** no flag or environment variable selects a context or host and the CLI config file is not valid JSON
- **THEN** drydock prints an error naming the config file and the parse error, and exits with status 1 without connecting to the default socket

#### Scenario: Malformed context metadata
- **WHEN** the active context's stored metadata cannot be read or parsed
- **THEN** drydock prints an error naming the context and the file, and exits with status 1

#### Scenario: ssh endpoint
- **WHEN** the active context's docker endpoint is the well-formed `ssh://me@build-box`
- **THEN** context resolution succeeds and drydock goes on to connect, instead of exiting with a "not supported" message

#### Scenario: Malformed ssh endpoint
- **WHEN** the active context's docker endpoint is `ssh://me:secret@build-box`, `ssh://build-box/var/run/docker.sock`, `ssh://build-box:notaport`, or contains whitespace or control characters
- **THEN** drydock prints that the ssh endpoint is invalid and why, without echoing the password, and exits with status 1 without starting ssh

#### Scenario: Endpoint that ssh would read as an option
- **WHEN** the active endpoint is `ssh://-oProxyCommand=x`, `ssh://-oProxyCommand=x@host`, or `ssh://me@-ohost`
- **THEN** drydock rejects the endpoint, exits with status 1, and does not start ssh

### Requirement: Informational flags do not read the context store
The `-version` and `-h` flags SHALL work without reading the CLI config file or the context store, so they succeed even when those files are broken.

#### Scenario: Version with a broken config
- **WHEN** the CLI config file is malformed and drydock is started with `-version`
- **THEN** it prints its version and exits with status 0
