package dockerfake

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"

	"github.com/alexnakagama/drydock/internal/docker"
)

const (
	nginxID   = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	nginxDg   = "nginx@sha256:2222222222222222222222222222222222222222222222222222222222222222"
	mirrorDg  = "mirror.local/nginx@sha256:2222222222222222222222222222222222222222222222222222222222222222"
	unusedDg  = "nginx@sha256:3333333333333333333333333333333333333333333333333333333333333333"
	redisID   = "sha256:4444444444444444444444444444444444444444444444444444444444444444"
	redisTag  = "redis:7"
	nginxTag  = "nginx:1.27"
	createdSt = container.StateCreated
)

func createFake() *Service {
	f := New()
	f.AddImage(image.Summary{ID: nginxID, RepoTags: []string{nginxTag}, RepoDigests: []string{nginxDg}})
	f.AddImage(image.Summary{ID: redisID, RepoTags: []string{redisTag}})
	return f
}

func TestContainerCreateListsCreatedContainer(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)
	f := createFake()
	es := f.Events(ctx)

	p80 := network.MustParsePort("80/tcp")
	opts := docker.ContainerCreateOptions{
		Name:         "web",
		Image:        nginxTag,
		Env:          []string{"A=1"},
		ExposedPorts: network.PortSet{p80: {}},
		PortBindings: network.PortMap{p80: {{HostPort: "8080"}}},
		Binds:        []string{"pgdata:/data", "/srv/conf:/etc/app:ro"},
		Restart:      container.RestartPolicyUnlessStopped,
	}
	id, err := f.ContainerCreate(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if docker.ValidateContainerID(id) != nil {
		t.Fatalf("ContainerCreate returned an invalid ID %q", id)
	}

	// The named volume is created first, then the container.
	if m := nextEvent(t, es); m.Type != events.VolumeEventType || m.Action != events.ActionCreate || m.Actor.ID != "pgdata" {
		t.Errorf("first event = %s/%s %s, want volume/create pgdata", m.Type, m.Action, m.Actor.ID)
	}
	m := nextEvent(t, es)
	if m.Type != events.ContainerEventType || m.Action != events.ActionCreate || m.Actor.ID != id ||
		m.Actor.Attributes["name"] != "web" || m.Actor.Attributes["image"] != nginxTag {
		t.Errorf("event = %+v, want container/create for web", m)
	}

	// Created containers are listed with All only.
	if cs, _ := f.ContainerList(ctx, docker.ContainerListOptions{}); len(cs) != 0 {
		t.Errorf("running list = %v, want empty", names(cs))
	}
	cs := mustList(t, f)
	if len(cs) != 1 {
		t.Fatalf("list = %v, want one container", names(cs))
	}
	c := cs[0]
	if c.ID != id || !slices.Equal(c.Names, []string{"/web"}) || c.State != createdSt || c.Status != "Created" ||
		c.Image != nginxTag || c.ImageID != nginxID || c.Created == 0 {
		t.Errorf("container = %+v", c)
	}
	wantMounts := []container.MountPoint{
		{Type: mount.TypeVolume, Name: "pgdata", Source: "/var/lib/docker/volumes/pgdata/_data", Destination: "/data", Driver: "local", RW: true},
		{Type: mount.TypeBind, Source: "/srv/conf", Destination: "/etc/app", Mode: "ro"},
	}
	if !slices.Equal(c.Mounts, wantMounts) {
		t.Errorf("mounts = %+v, want %+v", c.Mounts, wantMounts)
	}
	if c.NetworkSettings == nil || len(c.NetworkSettings.Networks) != 1 || c.NetworkSettings.Networks[BridgeNetwork] == nil ||
		c.NetworkSettings.Networks[BridgeNetwork].NetworkID != "" {
		t.Errorf("network settings = %+v, want bridge without IDs", c.NetworkSettings)
	}

	// The volume now exists and is in use.
	vols, _ := f.VolumeList(ctx)
	if len(vols) != 1 || vols[0].Name != "pgdata" {
		t.Errorf("volumes = %+v, want pgdata", vols)
	}
	if err := f.VolumeRemove(ctx, "pgdata", docker.VolumeRemoveOptions{}); !docker.IsConflict(err) {
		t.Errorf("remove in-use volume: err = %v, want conflict", err)
	}

	// Inspect reports the options.
	insp, err := f.ContainerInspect(ctx, "web")
	if err != nil {
		t.Fatal(err)
	}
	if cfg := insp.Container.Config; !slices.Equal(cfg.Env, opts.Env) || !maps.Equal(cfg.ExposedPorts, opts.ExposedPorts) || cfg.Tty {
		t.Errorf("inspect Config = %+v", cfg)
	}
	hc := insp.Container.HostConfig
	if hc == nil || !slices.Equal(hc.Binds, opts.Binds) || hc.RestartPolicy.Name != opts.Restart || hc.AutoRemove ||
		!slices.Equal(hc.PortBindings[p80], opts.PortBindings[p80]) || hc.NetworkMode != BridgeNetwork {
		t.Errorf("inspect HostConfig = %+v", hc)
	}

	// The image counts the container, and the container starts.
	imgs, _ := f.ImageList(ctx)
	if i := slices.IndexFunc(imgs, func(im image.Summary) bool { return im.ID == nginxID }); i < 0 || imgs[i].Containers != 1 {
		t.Errorf("images = %+v, want nginx used by 1 container", imgs)
	}
	if err := f.ContainerStart(ctx, id); err != nil {
		t.Fatal(err)
	}
	if cs, _ := f.ContainerList(ctx, docker.ContainerListOptions{}); len(cs) != 1 || cs[0].State != container.StateRunning {
		t.Errorf("after start: %+v", cs)
	}
}

func TestContainerCreateRecordsCall(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)
	f := createFake()
	env := []string{"A=1"}
	opts := docker.ContainerCreateOptions{Image: redisTag, Env: env, AutoRemove: true}
	if _, err := f.ContainerCreate(ctx, opts); err != nil {
		t.Fatal(err)
	}
	env[0] = "A=mutated"
	calls := f.CallsTo(MethodContainerCreate)
	if len(calls) != 1 {
		t.Fatalf("calls = %+v, want one", calls)
	}
	got, ok := calls[0].Args[0].(docker.ContainerCreateOptions)
	if !ok || got.Image != redisTag || !got.AutoRemove || !slices.Equal(got.Env, []string{"A=1"}) {
		t.Errorf("recorded %+v, want the options as passed", calls[0].Args)
	}
}

func TestContainerCreateGeneratesName(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)
	f := createFake()
	f.AddContainer(exited("fake_container_1", redisTag, redisID))
	seen := map[string]bool{"/fake_container_1": true}
	for range 3 {
		id, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Image: redisTag})
		if err != nil {
			t.Fatal(err)
		}
		insp, err := f.ContainerInspect(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		name := insp.Container.Name
		if seen[name] || docker.ValidateContainerName(strings.TrimPrefix(name, "/")) != nil {
			t.Errorf("generated name %q is invalid or reused (seen %v)", name, seen)
		}
		seen[name] = true
	}
}

func TestContainerCreateNameConflict(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)
	f := createFake()
	webID := f.AddContainer(exited("web", redisTag, redisID))
	f.ResetCalls()

	_, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Name: "web", Image: nginxTag, Binds: []string{"newvol:/data"}})
	if !docker.IsConflict(err) || !strings.Contains(err.Error(), `"/web" is already in use`) || !strings.Contains(err.Error(), webID) {
		t.Errorf("err = %v, want a name conflict naming %s", err, webID)
	}
	if cs := mustList(t, f); len(cs) != 1 {
		t.Errorf("containers = %v, want only the existing one", names(cs))
	}
	if vols, _ := f.VolumeList(ctx); len(vols) != 0 {
		t.Errorf("a refused create left volumes behind: %+v", vols)
	}

	// Once the old container is gone, the name is free again.
	if err := f.ContainerRemove(ctx, webID, docker.ContainerRemoveOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Name: "web", Image: nginxTag}); err != nil {
		t.Errorf("create after removal: %v", err)
	}
}

func TestContainerCreateResolvesImage(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)
	tests := []struct {
		ref    string
		wantID string
	}{
		{nginxTag, nginxID},
		{"docker.io/library/nginx:1.27", nginxID},
		{nginxDg, nginxID},
		{"docker.io/library/" + nginxDg, nginxID},
		{nginxID, nginxID},
		{strings.TrimPrefix(nginxID, "sha256:")[:12], nginxID},
		{"redis:7", redisID},
	}
	for _, tt := range tests {
		f := createFake()
		id, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Image: tt.ref})
		if err != nil {
			t.Errorf("create from %q: %v", tt.ref, err)
			continue
		}
		cs := mustList(t, f)
		if len(cs) != 1 || cs[0].ID != id || cs[0].ImageID != tt.wantID || cs[0].Image != tt.ref {
			t.Errorf("create from %q: containers = %+v, want Image %q and ImageID %s", tt.ref, cs, tt.ref, tt.wantID)
		}
	}
}

func TestContainerCreateErrors(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)
	tests := []struct {
		name  string
		opts  docker.ContainerCreateOptions
		check func(error) bool
	}{
		{"missing tag", docker.ContainerCreateOptions{Image: "nginx:9"}, docker.IsNotFound},
		{"missing digest", docker.ContainerCreateOptions{Image: unusedDg}, docker.IsNotFound},
		{"invalid image", docker.ContainerCreateOptions{Image: "../x"}, docker.IsInvalidArgument},
		{"empty image", docker.ContainerCreateOptions{}, docker.IsInvalidArgument},
		{"one-character name", docker.ContainerCreateOptions{Name: "a", Image: nginxTag}, docker.IsInvalidArgument},
		{"name with a slash", docker.ContainerCreateOptions{Name: "a/b", Image: nginxTag}, docker.IsInvalidArgument},
		{"relative target", docker.ContainerCreateOptions{Image: nginxTag, Binds: []string{"v1:data"}}, docker.IsInvalidArgument},
		{"bad mode", docker.ContainerCreateOptions{Image: nginxTag, Binds: []string{"v1:/data:rx"}}, docker.IsInvalidArgument},
		{"invalid volume name", docker.ContainerCreateOptions{Image: nginxTag, Binds: []string{"a?b:/data"}}, docker.IsInvalidArgument},
	}
	for _, tt := range tests {
		f := createFake()
		id, err := f.ContainerCreate(ctx, tt.opts)
		if id != "" || !tt.check(err) {
			t.Errorf("%s: ContainerCreate = %q, %v", tt.name, id, err)
		}
		if cs := mustList(t, f); len(cs) != 0 {
			t.Errorf("%s: containers = %v, want none", tt.name, names(cs))
		}
		if vols, _ := f.VolumeList(ctx); len(vols) != 0 {
			t.Errorf("%s: volumes = %+v, want none", tt.name, vols)
		}
	}
}

func TestContainerCreateInjectedErrors(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)
	f := createFake()
	boom := errors.New("boom")
	f.FailNext(MethodContainerCreate, boom)
	if _, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Image: nginxTag}); !errors.Is(err, boom) {
		t.Errorf("err = %v, want injected error", err)
	}
	if cs := mustList(t, f); len(cs) != 0 {
		t.Errorf("containers = %v, want none", names(cs))
	}

	// A start failure is injected with FailNext, since the ID is unknown
	// before create.
	f.FailNext(MethodContainerStart, boom)
	id, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Name: "web", Image: nginxTag})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.ContainerStart(ctx, id); !errors.Is(err, boom) {
		t.Errorf("start: err = %v, want injected error", err)
	}
	if cs := mustList(t, f); len(cs) != 1 || cs[0].State != createdSt {
		t.Errorf("after failed start: %+v, want web still created", cs)
	}
	if err := f.ContainerRemove(ctx, id, docker.ContainerRemoveOptions{Force: true, RemoveVolumes: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ContainerInspect(ctx, id); !docker.IsNotFound(err) {
		t.Errorf("inspect removed container: err = %v, want not found", err)
	}

	f.Disconnect(nil)
	if _, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Image: nginxTag}); err == nil {
		t.Error("create while disconnected succeeded")
	}
}

func TestImageDigestReferences(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)

	t.Run("inspect", func(t *testing.T) {
		f := createFake()
		res, err := f.ImageInspect(ctx, nginxDg)
		if err != nil || res.Image.ID != nginxID {
			t.Errorf("ImageInspect(%s) = %s, %v; want %s", nginxDg, res.Image.ID, err, nginxID)
		}
		if _, err := f.ImageInspect(ctx, unusedDg); !docker.IsNotFound(err) {
			t.Errorf("unknown digest: err = %v, want not found", err)
		}
	})

	t.Run("remove a digest the image has other references for", func(t *testing.T) {
		f := New()
		f.AddImage(image.Summary{ID: nginxID, RepoDigests: []string{nginxDg, mirrorDg}})
		f.AddContainer(running("web", nginxDg, nginxID))
		resp, err := f.ImageRemove(ctx, nginxDg, docker.ImageRemoveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if want := []image.DeleteResponse{{Untagged: nginxDg}}; !slices.Equal(resp, want) {
			t.Errorf("resp = %+v, want %+v", resp, want)
		}
		imgs, _ := f.ImageList(ctx)
		if len(imgs) != 1 || !slices.Equal(imgs[0].RepoDigests, []string{mirrorDg}) {
			t.Errorf("images = %+v, want only the mirror digest left", imgs)
		}
	})

	t.Run("remove the last reference", func(t *testing.T) {
		f := New()
		f.AddImage(image.Summary{ID: nginxID, RepoDigests: []string{nginxDg}})
		resp, err := f.ImageRemove(ctx, nginxDg, docker.ImageRemoveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp) == 0 || resp[len(resp)-1].Deleted != nginxID {
			t.Errorf("resp = %+v, want the image deleted", resp)
		}
		if imgs, _ := f.ImageList(ctx); len(imgs) != 0 {
			t.Errorf("images left: %+v", imgs)
		}
	})
}

func TestContainerCreateAutoRemove(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)

	t.Run("failed start removes it", func(t *testing.T) {
		f := createFake()
		id, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Name: "web", Image: nginxTag, AutoRemove: true})
		if err != nil {
			t.Fatal(err)
		}
		boom := errors.New("port is already allocated")
		f.FailNext(MethodContainerStart, boom)
		if err := f.ContainerStart(ctx, id); !errors.Is(err, boom) {
			t.Fatalf("start: err = %v, want injected error", err)
		}
		if cs := mustList(t, f); len(cs) != 0 {
			t.Errorf("containers = %v, want the auto-remove container gone", names(cs))
		}
		// The cleanup that follows finds it gone, as against the engine.
		err = f.ContainerRemove(ctx, id, docker.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		if !docker.IsRemovedOrRemoving(err) {
			t.Errorf("cleanup: err = %v, want not found", err)
		}
	})

	t.Run("failed start while disconnected keeps it", func(t *testing.T) {
		f := createFake()
		id, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Image: nginxTag, AutoRemove: true})
		if err != nil {
			t.Fatal(err)
		}
		f.Disconnect(nil)
		if err := f.ContainerStart(ctx, id); err == nil {
			t.Fatal("start while disconnected succeeded")
		}
		f.Reconnect()
		if cs := mustList(t, f); len(cs) != 1 {
			t.Errorf("containers = %v, want the container kept", names(cs))
		}
	})

	t.Run("stop removes it with its anonymous volumes", func(t *testing.T) {
		f := createFake()
		id, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Image: nginxTag, AutoRemove: true, Binds: []string{"named:/data"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.ContainerStart(ctx, id); err != nil {
			t.Fatal(err)
		}
		if err := f.ContainerStop(ctx, id); err != nil {
			t.Fatal(err)
		}
		if cs := mustList(t, f); len(cs) != 0 {
			t.Errorf("containers = %v, want none after stop", names(cs))
		}
		// A named volume is never removed with the container.
		if vols, _ := f.VolumeList(ctx); len(vols) != 1 || vols[0].Name != "named" {
			t.Errorf("volumes = %+v, want the named volume kept", vols)
		}
	})

	t.Run("without AutoRemove a failed start keeps it", func(t *testing.T) {
		f := createFake()
		id, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Image: nginxTag})
		if err != nil {
			t.Fatal(err)
		}
		f.FailNext(MethodContainerStart, errors.New("boom"))
		_ = f.ContainerStart(ctx, id)
		if err := f.ContainerStop(ctx, id); err != nil {
			t.Fatal(err)
		}
		if cs := mustList(t, f); len(cs) != 1 {
			t.Errorf("containers = %v, want the container kept", names(cs))
		}
	})
}

func TestContainerCreateInspectDefaultRestart(t *testing.T) {
	t.Parallel()
	ctx := ctxT(t)
	f := createFake()
	id, err := f.ContainerCreate(ctx, docker.ContainerCreateOptions{Image: redisTag})
	if err != nil {
		t.Fatal(err)
	}
	insp, err := f.ContainerInspect(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if hc := insp.Container.HostConfig; hc == nil || hc.RestartPolicy.Name != container.RestartPolicyDisabled {
		t.Errorf("HostConfig = %+v, want restart policy %q, as the engine reports", hc, container.RestartPolicyDisabled)
	}
}
