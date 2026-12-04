package docker

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// TestContainerCreateRejectsInvalidInput checks that an invalid name or
// image never reaches the engine.
func TestContainerCreateRejectsInvalidInput(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	setStrayDockerEnv(t)
	svc := newTestService(t, dockerctx.Endpoint{Context: "test", Host: "tcp://" + srv.Listener.Addr().String()})

	tests := []struct {
		name string
		opts ContainerCreateOptions
	}{
		{"one-character name", ContainerCreateOptions{Name: "a", Image: "nginx"}},
		{"name with a slash", ContainerCreateOptions{Name: "../images/x", Image: "nginx"}},
		{"name with a query", ContainerCreateOptions{Name: "web?force=1", Image: "nginx"}},
		{"name starting with a dash", ContainerCreateOptions{Name: "-web", Image: "nginx"}},
		{"empty image", ContainerCreateOptions{Name: "web"}},
		{"invalid image", ContainerCreateOptions{Image: "Nginx:latest"}},
		{"image with spaces", ContainerCreateOptions{Image: "nginx latest"}},
	}
	for _, tt := range tests {
		id, err := svc.ContainerCreate(t.Context(), tt.opts)
		if !IsInvalidArgument(err) {
			t.Errorf("%s: ContainerCreate(%+v) = %q, %v; want invalid argument", tt.name, tt.opts, id, err)
		}
		if id != "" {
			t.Errorf("%s: ContainerCreate returned ID %q with an error", tt.name, id)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("the engine received %d requests, want 0", n)
	}
}

// createServer serves _ping and /containers/create, answering a create with
// reply (status and body) and handing the request's name and decoded body
// to the test.
type createServer struct {
	status int
	reply  string

	gotName chan string
	gotBody chan container.CreateRequest
}

func newCreateServer(t *testing.T, status int, reply string) (*createServer, *SDKService) {
	t.Helper()
	cs := &createServer{
		status:  status,
		reply:   reply,
		gotName: make(chan string, 1),
		gotBody: make(chan container.CreateRequest, 1),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Header().Set("Api-Version", "1.47")
			_, _ = io.WriteString(w, "OK")
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/containers/create"):
			var body container.CreateRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode create body: %v", err)
			}
			q := r.URL.Query()
			name := q.Get("name")
			if !q.Has("name") {
				name = "<absent>"
			}
			cs.gotName <- name
			cs.gotBody <- body
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(cs.status)
			_, _ = io.WriteString(w, cs.reply)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	setStrayDockerEnv(t)
	return cs, newTestService(t, dockerctx.Endpoint{Context: "test", Host: "tcp://" + srv.Listener.Addr().String()})
}

func TestContainerCreateSendsOptions(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cs, svc := newCreateServer(t, http.StatusCreated, `{"Id":"`+id+`","Warnings":[]}`)

	p80 := network.MustParsePort("80/tcp")
	p53 := network.MustParsePort("53/udp")
	opts := ContainerCreateOptions{
		Name:         "web",
		Image:        "nginx:1.27",
		Env:          []string{"JAVA_OPTS=-Xmx1g -Xms256m", "DEBUG=1"},
		ExposedPorts: network.PortSet{p80: {}, p53: {}},
		PortBindings: network.PortMap{
			p80: {{HostPort: "8080"}, {HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: "8081"}},
			p53: {{}},
		},
		Binds:      []string{"pgdata:/var/lib/postgresql/data", "/srv/conf:/etc/app:ro"},
		Restart:    container.RestartPolicyOnFailure,
		AutoRemove: false,
	}
	got, err := svc.ContainerCreate(t.Context(), opts)
	if err != nil {
		t.Fatalf("ContainerCreate: %v", err)
	}
	if got != id {
		t.Errorf("ContainerCreate = %q, want %q", got, id)
	}
	if name := <-cs.gotName; name != "web" {
		t.Errorf("name query = %q, want %q", name, "web")
	}
	body := <-cs.gotBody
	cfg, hc := body.Config, body.HostConfig
	if cfg == nil || hc == nil {
		t.Fatalf("create body without Config or HostConfig: %+v", body)
	}
	if cfg.Image != "nginx:1.27" {
		t.Errorf("Config.Image = %q, want nginx:1.27", cfg.Image)
	}
	if !slices.Equal(cfg.Env, opts.Env) {
		t.Errorf("Config.Env = %q, want %q", cfg.Env, opts.Env)
	}
	if !maps.Equal(cfg.ExposedPorts, opts.ExposedPorts) {
		t.Errorf("Config.ExposedPorts = %v, want %v", cfg.ExposedPorts, opts.ExposedPorts)
	}
	if !reflect.DeepEqual(hc.PortBindings, opts.PortBindings) {
		t.Errorf("HostConfig.PortBindings = %+v, want %+v", hc.PortBindings, opts.PortBindings)
	}
	if !slices.Equal(hc.Binds, opts.Binds) {
		t.Errorf("HostConfig.Binds = %q, want %q", hc.Binds, opts.Binds)
	}
	if want := (container.RestartPolicy{Name: container.RestartPolicyOnFailure}); hc.RestartPolicy != want {
		t.Errorf("HostConfig.RestartPolicy = %+v, want %+v", hc.RestartPolicy, want)
	}
	if hc.AutoRemove {
		t.Error("HostConfig.AutoRemove = true, want false")
	}
	// Nothing the image configures is overridden, and nothing is attached.
	if cfg.Tty || cfg.OpenStdin || cfg.StdinOnce || cfg.AttachStdin || cfg.AttachStdout || cfg.AttachStderr {
		t.Errorf("Config attaches or allocates a TTY: %+v", cfg)
	}
	if len(cfg.Cmd) != 0 || len(cfg.Entrypoint) != 0 || cfg.WorkingDir != "" || cfg.User != "" || cfg.Healthcheck != nil {
		t.Errorf("Config overrides the image's configuration: %+v", cfg)
	}
	if body.NetworkingConfig != nil && len(body.NetworkingConfig.EndpointsConfig) != 0 {
		t.Errorf("NetworkingConfig = %+v, want none", body.NetworkingConfig)
	}
}

func TestContainerCreateDefaults(t *testing.T) {
	cs, svc := newCreateServer(t, http.StatusCreated, `{"Id":"abc123","Warnings":null}`)
	got, err := svc.ContainerCreate(t.Context(), ContainerCreateOptions{Image: "redis:7", AutoRemove: true})
	if err != nil || got != "abc123" {
		t.Fatalf("ContainerCreate = %q, %v; want abc123, nil", got, err)
	}
	// An empty name is left out, so the engine generates one.
	if name := <-cs.gotName; name != "<absent>" {
		t.Errorf("name query = %q, want no name parameter", name)
	}
	body := <-cs.gotBody
	if body.Config == nil || body.Config.Image != "redis:7" || len(body.Config.Env) != 0 || len(body.Config.ExposedPorts) != 0 {
		t.Errorf("Config = %+v, want only Image redis:7", body.Config)
	}
	hc := body.HostConfig
	if hc == nil {
		t.Fatal("create body without HostConfig")
	}
	if len(hc.PortBindings) != 0 || len(hc.Binds) != 0 {
		t.Errorf("HostConfig publishes or mounts: %+v", hc)
	}
	if want := (container.RestartPolicy{Name: container.RestartPolicyDisabled}); hc.RestartPolicy != want {
		t.Errorf("HostConfig.RestartPolicy = %+v, want %+v", hc.RestartPolicy, want)
	}
	if !hc.AutoRemove {
		t.Error("HostConfig.AutoRemove = false, want true")
	}
}

func TestContainerCreateEngineErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		reply  string
		check  func(error) bool
	}{
		{"name conflict", http.StatusConflict,
			`{"message":"Conflict. The container name \"/web\" is already in use by container \"abc\"."}`,
			func(err error) bool {
				return cerrdefs.IsConflict(err) && strings.Contains(err.Error(), "already in use")
			}},
		{"missing image", http.StatusNotFound, `{"message":"No such image: nginx:9"}`,
			func(err error) bool {
				return cerrdefs.IsNotFound(err) && strings.Contains(err.Error(), "No such image")
			}},
		{"no ID", http.StatusCreated, `{"Warnings":[]}`,
			func(err error) bool { return err != nil && strings.Contains(err.Error(), "no ID") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, svc := newCreateServer(t, tt.status, tt.reply)
			id, err := svc.ContainerCreate(t.Context(), ContainerCreateOptions{Name: "web", Image: "nginx:9"})
			if id != "" || !tt.check(err) {
				t.Errorf("ContainerCreate = %q, %v", id, err)
			}
		})
	}
}

func TestIsRemovedOrRemoving(t *testing.T) {
	t.Parallel()
	tests := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{cerrdefs.ErrNotFound.WithMessage("No such container: abc"), true},
		{cerrdefs.ErrConflict.WithMessage("removal of container abc is already in progress"), true},
		{cerrdefs.ErrInvalidArgument.WithMessage("removal of container abc is already in progress"), true},
		{cerrdefs.ErrConflict.WithMessage("cannot remove container \"/web\": container is running"), false},
		{errors.New("Cannot connect to the Docker daemon"), false},
	}
	for _, tt := range tests {
		if got := IsRemovedOrRemoving(tt.err); got != tt.want {
			t.Errorf("IsRemovedOrRemoving(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}
