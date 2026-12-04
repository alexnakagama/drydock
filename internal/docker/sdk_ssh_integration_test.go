//go:build integration && unix

package docker

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/moby/moby/api/types/events"

	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// sshHostEnv names the ssh endpoint these tests run against, for example
// ssh://me@build-box. It needs a non-interactive login (an agent or an
// unencrypted key, and a known host key) and a remote docker CLI that
// supports "docker system dial-stdio". Without it the tests skip.
const sshHostEnv = "DRYDOCK_TEST_SSH_HOST"

func newSSHIntegrationService(t *testing.T) *SDKService {
	t.Helper()
	raw := os.Getenv(sshHostEnv)
	if raw == "" {
		t.Skipf("%s is not set", sshHostEnv)
	}
	target, err := dockerctx.ParseSSHEndpoint(raw)
	if err != nil {
		t.Fatalf("%s: %v", sshHostEnv, err)
	}
	svc, err := NewSDKService("drydock-integration-test", dockerctx.Endpoint{Context: "ssh-it", SSH: target})
	if err != nil {
		t.Fatalf("NewSDKService: %v", err)
	}
	t.Cleanup(func() {
		_ = svc.Close()
		if n := svc.ssh.liveConns(); n != 0 {
			t.Errorf("%d ssh connection(s) alive after Close", n)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if _, err := svc.Ping(ctx); err != nil {
		t.Fatalf("Ping %s: %v", svc.Host(), err)
	}
	return svc
}

func TestIntegrationSSHPingAndList(t *testing.T) {
	svc := newSSHIntegrationService(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	ping, err := svc.Ping(ctx)
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if ping.APIVersion == "" || ping.OSType == "" {
		t.Errorf("Ping = %+v", ping)
	}
	if _, err := svc.ContainerList(ctx, ContainerListOptions{All: true}); err != nil {
		t.Errorf("ContainerList: %v", err)
	}
	if _, err := svc.ImageList(ctx); err != nil {
		t.Errorf("ImageList: %v", err)
	}
}

func TestIntegrationSSHEvents(t *testing.T) {
	svc := newSSHIntegrationService(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	name := testVolumeName(t)
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer ccancel()
		if err := svc.VolumeRemove(cctx, name, VolumeRemoveOptions{}); err != nil && !IsNotFound(err) {
			t.Errorf("cleanup: remove volume %s: %v", name, err)
		}
	})

	evctx, evcancel := context.WithCancel(ctx)
	defer evcancel()
	es := svc.Events(evctx)

	if _, err := svc.VolumeCreate(ctx, name); err != nil {
		t.Fatalf("VolumeCreate: %v", err)
	}
	waitForEvent(t, es, events.VolumeEventType, events.ActionCreate, name)
	if err := svc.VolumeRemove(ctx, name, VolumeRemoveOptions{}); err != nil {
		t.Fatalf("VolumeRemove: %v", err)
	}
	waitForEvent(t, es, events.VolumeEventType, events.ActionDestroy, name)

	evcancel()
	select {
	case err := <-es.Err:
		if err == nil {
			t.Error("event stream ended without an error")
		}
	case <-time.After(10 * time.Second):
		t.Error("event stream did not end after cancel")
	}
}
