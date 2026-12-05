package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// localVolumeDriver is the engine's built-in volume driver.
const localVolumeDriver = "local"

// SDKService implements Service with the Docker Engine Go SDK.
type SDKService struct {
	cli *client.Client
	ep  dockerctx.Endpoint
	// ssh is the dialer of an ssh:// endpoint, nil for every other one. It
	// owns the ssh processes, which Close must end.
	ssh *sshDialer
}

var _ Service = (*SDKService)(nil)

// NewSDKService creates a service for the engine of the resolved Docker
// context ep. No connection is made until a method is called. Unless
// DOCKER_API_VERSION pins it, the API version is negotiated with the engine
// on the first request.
//
// The default context (including the zero Endpoint) is configured by the
// environment, as the docker CLI does: DOCKER_HOST (default: the platform's
// local socket), DOCKER_TLS_VERIFY and DOCKER_CERT_PATH for TLS, and
// DOCKER_API_VERSION.
//
// A named context uses only ep's host and TLS settings; DOCKER_HOST and the
// TLS environment variables are ignored, and DOCKER_API_VERSION still pins
// the version. An empty ep.Host means the platform's default socket. With
// ep.TLS, the pem files named by ep are loaded now, so a missing or invalid
// file is reported here, naming it.
//
// An endpoint with ep.SSH set (a named context, or the default context with
// an ssh:// DOCKER_HOST, already validated by dockerctx.Resolve) is reached
// through the ssh program; DOCKER_HOST and the TLS settings are ignored.
func NewSDKService(userAgent string, ep dockerctx.Endpoint) (*SDKService, error) {
	var opts []client.Opt
	var dialer *sshDialer
	switch {
	case !ep.SSH.IsZero():
		dialer = newSSHDialer(sshProgram, ep.SSH)
		opts = append(opts, sshOpts(dialer)...)
	case ep.IsDefault():
		opts = append(opts, client.FromEnv)
	default:
		named, err := namedContextOpts(ep)
		if err != nil {
			return nil, fmt.Errorf("configure Docker client for context %q: %w", ep.Context, err)
		}
		opts = append(opts, named...)
	}
	if userAgent != "" {
		opts = append(opts, client.WithUserAgent(userAgent))
	}
	cli, err := client.New(opts...)
	if err != nil {
		return nil, fmt.Errorf("configure Docker client: %w", err)
	}
	return &SDKService{cli: cli, ep: ep, ssh: dialer}, nil
}

// sshPlaceholderHost is the host the Moby client is given for an ssh
// endpoint. It is never dialed: the ssh dialer replaces the dialer that
// WithHost installs. A unix host is used because WithHost then leaves the
// transport without a proxy, so HTTP_PROXY can never capture the request,
// and the client sends a fixed Host header.
const sshPlaceholderHost = "unix:///drydock-ssh-placeholder"

// sshOpts returns the client options for an ssh endpoint, in the order they
// must apply: our own transport first (WithHost configures whatever
// transport is current), then the placeholder host, then the ssh dialer,
// which replaces the dialer WithHost set.
func sshOpts(d *sshDialer) []client.Opt {
	return []client.Opt{
		client.WithHTTPClient(&http.Client{
			Transport: &http.Transport{
				// No Proxy: the request goes to ssh, not to HTTP_PROXY.
				// A dialer is set already because a transport without one
				// gets HTTP/2 set up when cloned, which gives it a TLS
				// config and would make the client speak https.
				DialContext:     d.DialContext,
				MaxIdleConns:    6,
				IdleConnTimeout: 30 * time.Second,
			},
			CheckRedirect: client.CheckRedirect,
		}),
		client.WithHost(sshPlaceholderHost),
		client.WithDialContext(d.DialContext),
		client.WithScheme("http"),
		client.WithAPIVersionFromEnv(),
	}
}

// defaultSocket is the platform's default engine endpoint. It is a
// variable so tests can point it at a temporary socket.
var defaultSocket = client.DefaultDockerHost

// tlsHandshakeTimeout bounds a stalled TLS handshake, as the SDK's own
// transport does for environment-configured TLS.
const tlsHandshakeTimeout = 10 * time.Second

// namedContextOpts returns the client options for a named context, in the
// order they must apply: the TLS HTTP client first, because WithHost
// configures the dialer of whatever transport is current and WithHTTPClient
// replaces the transport.
func namedContextOpts(ep dockerctx.Endpoint) ([]client.Opt, error) {
	var opts []client.Opt
	host := ep.Host
	if ep.TLS {
		cfg, err := tlsClientConfig(ep)
		if err != nil {
			return nil, err
		}
		opts = append(opts, client.WithHTTPClient(&http.Client{
			Transport: &http.Transport{
				TLSClientConfig:     cfg,
				TLSHandshakeTimeout: tlsHandshakeTimeout,
			},
			CheckRedirect: client.CheckRedirect,
		}))
		// The replacement transport has no dialer for the default socket
		// yet, so it is configured explicitly. This is the SDK's built-in
		// default, not DOCKER_HOST.
		if host == "" {
			host = defaultSocket
		}
	}
	// WithHost("") fails to parse; without WithHost the client keeps its
	// built-in default socket.
	if host != "" {
		opts = append(opts, client.WithHost(host))
	}
	return append(opts, client.WithAPIVersionFromEnv()), nil
}

// Endpoint implements Service.
func (s *SDKService) Endpoint() dockerctx.Endpoint { return s.ep }

// Host implements Service. For an ssh endpoint it is the ssh:// URL, not
// the placeholder the Moby client holds.
func (s *SDKService) Host() string {
	if !s.ep.SSH.IsZero() {
		return s.ep.SSH.String()
	}
	return s.cli.DaemonHost()
}

// sshCause returns the *SSHError that ssh recorded since seq, in place of
// err. The SDK replaces a transport error with its own message (without
// the cause) when the text contains "connection refused" or "dial unix",
// and the remote docker's stderr, which our error carries, may contain
// both. err is returned unchanged when there is no such failure or it
// already carries one.
func (s *SDKService) sshCause(seq uint64, err error) error {
	if s.ssh == nil {
		return err
	}
	var se *SSHError
	if errors.As(err, &se) {
		return err
	}
	if rec := s.ssh.failureSince(seq); rec != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return rec
	}
	return err
}

// sshTimeout returns, for a ping that ran out of time on an ssh endpoint, an
// *SSHError holding what ssh had reported by then (a banner, a warning, the
// last step of the handshake), which the plain deadline error would drop. It
// returns err unchanged for any other failure, including a cancellation.
func (s *SDKService) sshTimeout(mark uint64, ctx context.Context, err error) error {
	if s.ssh == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return err
	}
	var se *SSHError
	if errors.As(err, &se) {
		return err
	}
	return &SSHError{
		Kind:     SSHFailureTimeout,
		ExitCode: -1,
		Stderr:   s.ssh.stderrSince(mark),
		Endpoint: s.ssh.endpoint,
	}
}

// APIVersion implements Service.
func (s *SDKService) APIVersion() string { return s.cli.ClientVersion() }

// Close implements Service. It releases idle connections and, for an ssh
// endpoint, closes every ssh process the service started, including those
// of streams still in flight.
func (s *SDKService) Close() error {
	// The ssh connections first: they are closed in parallel, whereas the
	// client closes idle connections one after another.
	var sshErr error
	if s.ssh != nil {
		sshErr = s.ssh.Close()
	}
	return errors.Join(s.cli.Close(), sshErr)
}

// Ping implements Service.
func (s *SDKService) Ping(ctx context.Context) (PingResult, error) {
	var seq, mark uint64
	if s.ssh != nil {
		seq, mark = s.ssh.failureSeq(), s.ssh.connMark()
	}
	res, err := s.cli.Ping(ctx, client.PingOptions{NegotiateAPIVersion: true})
	if err != nil {
		return PingResult{}, s.sshTimeout(mark, ctx, s.sshCause(seq, err))
	}
	return PingResult{APIVersion: res.APIVersion, OSType: res.OSType}, nil
}

// ContainerList implements Service.
func (s *SDKService) ContainerList(ctx context.Context, opts ContainerListOptions) ([]container.Summary, error) {
	res, err := s.cli.ContainerList(ctx, client.ContainerListOptions{All: opts.All})
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

// ContainerInspect implements Service.
func (s *SDKService) ContainerInspect(ctx context.Context, id string) (ContainerInspectResult, error) {
	if err := ValidateContainerID(id); err != nil {
		return ContainerInspectResult{}, err
	}
	res, err := s.cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return ContainerInspectResult{}, err
	}
	return ContainerInspectResult{Container: res.Container, Raw: res.Raw}, nil
}

// ContainerCreate implements Service.
func (s *SDKService) ContainerCreate(ctx context.Context, opts ContainerCreateOptions) (string, error) {
	if opts.Name != "" {
		if err := ValidateContainerName(opts.Name); err != nil {
			return "", err
		}
	}
	if err := ValidateImageRef(opts.Image); err != nil {
		return "", err
	}
	restart := opts.Restart
	if restart == "" {
		restart = container.RestartPolicyDisabled
	}
	res, err := s.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: opts.Name,
		// No Tty, OpenStdin or Attach*: the container runs detached, and
		// everything not set here comes from the image.
		Config: &container.Config{
			Image:        opts.Image,
			Env:          slices.Clone(opts.Env),
			ExposedPorts: maps.Clone(opts.ExposedPorts),
		},
		HostConfig: &container.HostConfig{
			PortBindings:  maps.Clone(opts.PortBindings),
			Binds:         slices.Clone(opts.Binds),
			RestartPolicy: container.RestartPolicy{Name: restart},
			AutoRemove:    opts.AutoRemove,
		},
	})
	if err != nil {
		return "", err
	}
	if res.ID == "" {
		return "", errors.New("docker: the engine created a container but returned no ID")
	}
	return res.ID, nil
}

// ContainerStart implements Service.
func (s *SDKService) ContainerStart(ctx context.Context, id string) error {
	if err := ValidateContainerID(id); err != nil {
		return err
	}
	_, err := s.cli.ContainerStart(ctx, id, client.ContainerStartOptions{})
	return err
}

// ContainerStop implements Service.
func (s *SDKService) ContainerStop(ctx context.Context, id string) error {
	if err := ValidateContainerID(id); err != nil {
		return err
	}
	_, err := s.cli.ContainerStop(ctx, id, client.ContainerStopOptions{})
	return err
}

// ContainerRestart implements Service.
func (s *SDKService) ContainerRestart(ctx context.Context, id string) error {
	if err := ValidateContainerID(id); err != nil {
		return err
	}
	_, err := s.cli.ContainerRestart(ctx, id, client.ContainerRestartOptions{})
	return err
}

// ContainerPause implements Service.
func (s *SDKService) ContainerPause(ctx context.Context, id string) error {
	if err := ValidateContainerID(id); err != nil {
		return err
	}
	_, err := s.cli.ContainerPause(ctx, id, client.ContainerPauseOptions{})
	return err
}

// ContainerUnpause implements Service.
func (s *SDKService) ContainerUnpause(ctx context.Context, id string) error {
	if err := ValidateContainerID(id); err != nil {
		return err
	}
	_, err := s.cli.ContainerUnpause(ctx, id, client.ContainerUnpauseOptions{})
	return err
}

// ContainerRemove implements Service.
func (s *SDKService) ContainerRemove(ctx context.Context, id string, opts ContainerRemoveOptions) error {
	if err := ValidateContainerID(id); err != nil {
		return err
	}
	_, err := s.cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{
		Force:         opts.Force,
		RemoveVolumes: opts.RemoveVolumes,
	})
	return err
}

// ContainerLogs implements Service.
func (s *SDKService) ContainerLogs(ctx context.Context, id string, opts LogsOptions) (io.ReadCloser, error) {
	if err := ValidateContainerID(id); err != nil {
		return nil, err
	}
	stdout, stderr := opts.Stdout, opts.Stderr
	if !stdout && !stderr {
		stdout, stderr = true, true
	}
	tail := "all"
	if opts.Tail > 0 {
		tail = strconv.Itoa(opts.Tail)
	}
	return s.cli.ContainerLogs(ctx, id, client.ContainerLogsOptions{
		ShowStdout: stdout,
		ShowStderr: stderr,
		Follow:     opts.Follow,
		Tail:       tail,
		Timestamps: opts.Timestamps,
	})
}

// ContainerStats implements Service.
func (s *SDKService) ContainerStats(ctx context.Context, id string) (StatsStream, error) {
	if err := ValidateContainerID(id); err != nil {
		return nil, err
	}
	res, err := s.cli.ContainerStats(ctx, id, client.ContainerStatsOptions{Stream: true})
	if err != nil {
		return nil, err
	}
	return &sdkStatsStream{body: res.Body}, nil
}

// ImageList implements Service.
func (s *SDKService) ImageList(ctx context.Context) ([]image.Summary, error) {
	res, err := s.cli.ImageList(ctx, client.ImageListOptions{})
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

// ImageInspect implements Service.
func (s *SDKService) ImageInspect(ctx context.Context, ref string) (ImageInspectResult, error) {
	if err := ValidateImageRef(ref); err != nil {
		return ImageInspectResult{}, err
	}
	var raw bytes.Buffer
	res, err := s.cli.ImageInspect(ctx, ref, client.ImageInspectWithRawResponse(&raw))
	if err != nil {
		return ImageInspectResult{}, err
	}
	return ImageInspectResult{Image: res.InspectResponse, Raw: raw.Bytes()}, nil
}

// ImagePull implements Service. No registry credentials are sent.
func (s *SDKService) ImagePull(ctx context.Context, ref string) (PullStream, error) {
	if err := ValidateImageRef(ref); err != nil {
		return nil, err
	}
	res, err := s.cli.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return nil, err
	}
	return sdkPullStream{res}, nil
}

// ImageRemove implements Service.
func (s *SDKService) ImageRemove(ctx context.Context, ref string, opts ImageRemoveOptions) ([]image.DeleteResponse, error) {
	if err := ValidateImageRef(ref); err != nil {
		return nil, err
	}
	res, err := s.cli.ImageRemove(ctx, ref, client.ImageRemoveOptions{
		Force:         opts.Force,
		PruneChildren: opts.PruneChildren,
	})
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

// ImagePruneDangling implements Service.
func (s *SDKService) ImagePruneDangling(ctx context.Context) (image.PruneReport, error) {
	res, err := s.cli.ImagePrune(ctx, client.ImagePruneOptions{
		Filters: make(client.Filters).Add("dangling", "true"),
	})
	if err != nil {
		return image.PruneReport{}, err
	}
	return res.Report, nil
}

// VolumeList implements Service.
func (s *SDKService) VolumeList(ctx context.Context) ([]volume.Volume, error) {
	res, err := s.cli.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

// VolumeInspect implements Service.
func (s *SDKService) VolumeInspect(ctx context.Context, name string) (VolumeInspectResult, error) {
	if err := ValidateVolumeName(name); err != nil {
		return VolumeInspectResult{}, err
	}
	res, err := s.cli.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if err != nil {
		return VolumeInspectResult{}, err
	}
	return VolumeInspectResult{Volume: res.Volume, Raw: res.Raw}, nil
}

// VolumeCreate implements Service.
func (s *SDKService) VolumeCreate(ctx context.Context, name string) (volume.Volume, error) {
	if name != "" {
		if err := ValidateVolumeName(name); err != nil {
			return volume.Volume{}, err
		}
	}
	res, err := s.cli.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Driver: localVolumeDriver})
	if err != nil {
		return volume.Volume{}, err
	}
	return res.Volume, nil
}

// VolumeRemove implements Service.
func (s *SDKService) VolumeRemove(ctx context.Context, name string, opts VolumeRemoveOptions) error {
	if err := ValidateVolumeName(name); err != nil {
		return err
	}
	_, err := s.cli.VolumeRemove(ctx, name, client.VolumeRemoveOptions{Force: opts.Force})
	return err
}

// NetworkList implements Service.
func (s *SDKService) NetworkList(ctx context.Context) ([]network.Summary, error) {
	res, err := s.cli.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

// NetworkInspect implements Service.
func (s *SDKService) NetworkInspect(ctx context.Context, id string) (NetworkInspectResult, error) {
	if err := ValidateNetworkID(id); err != nil {
		return NetworkInspectResult{}, err
	}
	res, err := s.cli.NetworkInspect(ctx, id, client.NetworkInspectOptions{})
	if err != nil {
		return NetworkInspectResult{}, err
	}
	return NetworkInspectResult{Network: res.Network, Raw: res.Raw}, nil
}

// NetworkRemove implements Service.
func (s *SDKService) NetworkRemove(ctx context.Context, id string) error {
	if err := ValidateNetworkID(id); err != nil {
		return err
	}
	_, err := s.cli.NetworkRemove(ctx, id, client.NetworkRemoveOptions{})
	return err
}

// ExecCreate implements Service.
func (s *SDKService) ExecCreate(ctx context.Context, containerID string, cmd []string) (string, error) {
	if err := ValidateContainerID(containerID); err != nil {
		return "", err
	}
	if len(cmd) == 0 {
		return "", fmt.Errorf("exec: empty command")
	}
	res, err := s.cli.ExecCreate(ctx, containerID, client.ExecCreateOptions{Cmd: cmd})
	if err != nil {
		return "", err
	}
	return res.ID, nil
}

// ExecStart implements Service.
func (s *SDKService) ExecStart(ctx context.Context, execID string) error {
	if err := ValidateExecID(execID); err != nil {
		return err
	}
	_, err := s.cli.ExecStart(ctx, execID, client.ExecStartOptions{Detach: true})
	return err
}

// ExecInspect implements Service.
func (s *SDKService) ExecInspect(ctx context.Context, execID string) (ExecInspectResult, error) {
	if err := ValidateExecID(execID); err != nil {
		return ExecInspectResult{}, err
	}
	res, err := s.cli.ExecInspect(ctx, execID, client.ExecInspectOptions{})
	if err != nil {
		return ExecInspectResult{}, err
	}
	return ExecInspectResult{Running: res.Running, ExitCode: res.ExitCode, Pid: res.PID}, nil
}

// eventTypes are the event types Events subscribes to.
var eventTypes = []string{
	string(events.ContainerEventType),
	string(events.ImageEventType),
	string(events.VolumeEventType),
	string(events.NetworkEventType),
}

// eventsOptions returns the options of the Events subscription.
func eventsOptions() client.EventsListOptions {
	return client.EventsListOptions{Filters: make(client.Filters).Add("type", eventTypes...)}
}

// Events implements Service.
func (s *SDKService) Events(ctx context.Context) EventStream {
	res := s.cli.Events(ctx, eventsOptions())
	return EventStream{Messages: res.Messages, Err: res.Err}
}

// sdkPullStream adapts the SDK's pull response to PullStream.
type sdkPullStream struct {
	res client.ImagePullResponse
}

func (p sdkPullStream) Messages(ctx context.Context) iter.Seq2[jsonstream.Message, error] {
	return p.res.JSONMessages(ctx)
}

func (p sdkPullStream) Close() error { return p.res.Close() }

// maxStatsRecord bounds the bytes read while decoding one stats record, on
// top of what the decoder already buffered, so that a misbehaving endpoint
// cannot make the decoder buffer without limit. A real record is a few
// kilobytes.
const maxStatsRecord = 1 << 20

// errStatsRecordTooLarge ends a stats stream whose record exceeds
// maxStatsRecord.
var errStatsRecordTooLarge = errors.New("docker: stats record too large")

// sdkStatsStream decodes the engine's stats JSON sequence.
type sdkStatsStream struct {
	body io.ReadCloser

	once     sync.Once
	closed   atomic.Bool
	closeErr error
}

func (st *sdkStatsStream) Samples(ctx context.Context) iter.Seq2[container.StatsResponse, error] {
	return func(yield func(container.StatsResponse, error) bool) {
		defer func() { _ = st.Close() }()
		if err := ctx.Err(); err != nil {
			yield(container.StatsResponse{}, err)
			return
		}
		if st.closed.Load() {
			yield(container.StatsResponse{}, ErrStatsStreamClosed)
			return
		}
		// Closing the body unblocks a pending read when ctx is cancelled.
		stop := context.AfterFunc(ctx, func() { _ = st.Close() })
		defer stop()

		src := &recordLimitReader{r: st.body}
		dec := json.NewDecoder(src)
		for {
			src.remaining = maxStatsRecord
			var sample container.StatsResponse
			if err := dec.Decode(&sample); err != nil {
				if cerr := ctx.Err(); cerr != nil {
					err = cerr
				} else if st.closed.Load() {
					err = ErrStatsStreamClosed
				} else if errors.Is(err, io.EOF) {
					return // the engine ended the stream: the container stopped
				}
				yield(container.StatsResponse{}, err)
				return
			}
			if !yield(sample, nil) {
				return
			}
		}
	}
}

func (st *sdkStatsStream) Close() error {
	st.once.Do(func() {
		st.closed.Store(true) // before the body closes, so a failing read sees it
		st.closeErr = st.body.Close()
	})
	return st.closeErr
}

// recordLimitReader fails reads once remaining bytes are used up. The
// caller resets remaining before decoding each record.
type recordLimitReader struct {
	r         io.Reader
	remaining int64
}

func (l *recordLimitReader) Read(p []byte) (int, error) {
	if l.remaining <= 0 {
		return 0, errStatsRecordTooLarge
	}
	if int64(len(p)) > l.remaining {
		p = p[:l.remaining]
	}
	n, err := l.r.Read(p)
	l.remaining -= int64(n)
	return n, err
}
