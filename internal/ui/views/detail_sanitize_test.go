package views

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// hostile is engine text holding an OSC title change, a bell, a screen
// clear and a line break.
const hostile = "x\x1b]0;pwned\x07\x1b[2J\ny"

// wantCleanDetail fails the test if any title, label or value of v's
// details, or the pane drawn from them, holds a control character other
// than the pane's own SGR styling.
func wantCleanDetail(t *testing.T, v ui.View) {
	t.Helper()
	title, secs, ok := detailOf(t, v)
	if !ok {
		t.Fatal("no detail for the selected row")
	}
	dirty := func(s string) bool { return strings.ContainsAny(s, "\x1b\x07\n\r") }
	if dirty(components.Clean(title)) {
		t.Errorf("title %q holds a control character once cleaned", title)
	}
	n := 0
	for _, s := range secs {
		for _, f := range s.Fields {
			for _, val := range f.Values {
				if dirty(val.Text + val.Tail) {
					t.Errorf("%s %s value %q holds a control character", s.Title, f.Label, val.Text+val.Tail)
				}
				if strings.Contains(val.Text+val.Tail, "pwned") {
					n++
				}
			}
		}
	}
	if n == 0 {
		t.Errorf("no value shows the hostile text; the test does not exercise sanitization")
	}
	for _, l := range components.RenderDetail(secs, 60, 30) {
		if dirty(ansi.Strip(l)) || strings.Contains(l, "\x1b]") || strings.Contains(l, "\x1b[2J") {
			t.Errorf("rendered line %q holds a control sequence", l)
		}
	}
}

func TestDetailSanitizedImages(t *testing.T) {
	f := dockerfake.New()
	f.AddImage(image.Summary{ID: imgID('a'), RepoTags: []string{"app:1", "evil:" + hostile}, Size: 1, Created: testNow.Unix()})
	e := imagesEnv(t, f, 160, 30)
	e.selectImage("app:1")
	wantCleanDetail(t, e.imagesView())
}

func TestDetailSanitizedVolumes(t *testing.T) {
	f := dockerfake.New()
	f.AddVolume(volume.Volume{Name: "v", Driver: "d" + hostile, Scope: "s" + hostile, Mountpoint: "/m" + hostile, CreatedAt: hostile})
	e := volumesEnv(t, f, 160, 30)
	e.selectVolume("v")
	wantCleanDetail(t, e.volumesView())
}

func TestDetailSanitizedNetworks(t *testing.T) {
	f := dockerfake.New()
	addNetwork(t, f, network.Network{Name: "n", Driver: "d" + hostile, Scope: "s" + hostile})
	e := networksEnv(t, f, 160, 30)
	e.selectNetwork("n")
	wantCleanDetail(t, e.networksView())
}

func TestDetailSanitizedProjects(t *testing.T) {
	f := dockerfake.New()
	f.AddContainer(composeCtr(0, "web", "nginx", container.StateRunning, "Up",
		dockerfake.Compose{Project: "p", Service: "svc" + hostile, WorkingDir: "/w" + hostile}))
	e := projectsEnv(t, f, 160, 30)
	e.selectProject("p")
	wantCleanDetail(t, e.projectsView())
}

func TestDetailSanitizedContainerFields(t *testing.T) {
	f := dockerfake.New()
	addNetwork(t, f, network.Network{Name: "net"})
	c := ctr(cid(0), "web", "img"+hostile, container.StateRunning, "Up"+hostile)
	ns, err := f.NetworkSettings("net")
	if err != nil {
		t.Fatal(err)
	}
	c.NetworkSettings = ns
	c.Mounts = []container.MountPoint{{Type: "volume", Name: "v" + hostile, Destination: "/d" + hostile, RW: true}}
	f.AddContainer(c)
	e := detailEnv(t, f)
	e.selectRow("web")
	wantCleanDetail(t, e.root())
}
