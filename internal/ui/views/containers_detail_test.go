package views

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// detailOf returns the top view's detail pane content, failing the test if
// the view is not a ui.Detailer.
func detailOf(t *testing.T, v ui.View) (string, []components.DetailSection, bool) {
	t.Helper()
	d, ok := v.(ui.Detailer)
	if !ok {
		t.Fatalf("%T is not a ui.Detailer", v)
	}
	return d.Detail()
}

// sectionTitles returns the titles of secs, in order.
func sectionTitles(secs []components.DetailSection) []string {
	out := make([]string, len(secs))
	for i, s := range secs {
		out[i] = s.Title
	}
	return out
}

// detailField returns the field labelled label in the section titled
// section, failing the test if there is none.
func detailField(t *testing.T, secs []components.DetailSection, section, label string) components.DetailField {
	t.Helper()
	for _, s := range secs {
		if s.Title != section {
			continue
		}
		for _, f := range s.Fields {
			if f.Label == label {
				return f
			}
		}
		t.Fatalf("section %q has no field %q: %+v", section, label, s.Fields)
	}
	t.Fatalf("no section %q in %q", section, sectionTitles(secs))
	return components.DetailField{}
}

// detailTexts returns the texts of the values of the field labelled label
// in the section titled section, each with its tail.
func detailTexts(t *testing.T, secs []components.DetailSection, section, label string) []string {
	t.Helper()
	f := detailField(t, secs, section, label)
	out := make([]string, len(f.Values))
	for i, v := range f.Values {
		out[i] = v.Text + v.Tail
	}
	return out
}

// detailTones returns the tones of the values of the field labelled label
// in the section titled section.
func detailTones(t *testing.T, secs []components.DetailSection, section, label string) []components.Tone {
	t.Helper()
	f := detailField(t, secs, section, label)
	out := make([]components.Tone, len(f.Values))
	for i, v := range f.Values {
		out[i] = v.Tone
	}
	return out
}

// wantTexts fails the test unless the field labelled label in section
// shows exactly want.
func wantTexts(t *testing.T, secs []components.DetailSection, section, label string, want ...string) {
	t.Helper()
	if got := detailTexts(t, secs, section, label); !slices.Equal(got, want) {
		t.Errorf("%s %s = %q, want %q", section, label, got, want)
	}
}

// renderedDetail draws secs as the pane would, at 60×40, without styling.
func renderedDetail(secs []components.DetailSection) string {
	return ansi.Strip(strings.Join(components.RenderDetail(secs, 60, 40), "\n"))
}

// withAddrs sets c's address on each of its networks, given as name, address
// pairs.
func withAddrs(t *testing.T, c container.Summary, pairs ...string) container.Summary {
	t.Helper()
	for i := 0; i+1 < len(pairs); i += 2 {
		ep := c.NetworkSettings.Networks[pairs[i]]
		if ep == nil {
			t.Fatalf("container %v is not attached to %s", c.Names, pairs[i])
		}
		ep.IPAddress = netip.MustParseAddr(pairs[i+1])
	}
	return c
}

// detailEngine returns a fake engine with the running Compose container web
// (project shop, service db) publishing 8080->80/tcp and exposing 443/tcp,
// attached to zeta and alpha and mounting volume data read-only and a host
// path read-write, created an hour before testNow; and the exited container
// old, with no network, port or mount.
func detailEngine(t *testing.T) *dockerfake.Service {
	t.Helper()
	f := dockerfake.New()
	addNetwork(t, f, network.Network{Name: "zeta"})
	addNetwork(t, f, network.Network{Name: "alpha"})
	web := ctr(cid(0), "web", "nginx:1.27", container.StateRunning, "Up 5 minutes",
		container.PortSummary{IP: netip.MustParseAddr("0.0.0.0"), PrivatePort: 80, PublicPort: 8080, Type: "tcp"},
		container.PortSummary{PrivatePort: 443, Type: "tcp"})
	web.Created = testNow.Add(-time.Hour).Unix()
	web.Labels = dockerfake.Compose{Project: "shop", Service: "db"}.Labels()
	ns, err := f.NetworkSettings("zeta", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	web.NetworkSettings = ns
	web = withAddrs(t, web, "zeta", "172.30.0.2", "alpha", "172.31.0.5")
	web.Mounts = []container.MountPoint{
		{Type: mount.TypeVolume, Name: "data", Source: "/var/lib/docker/volumes/data/_data", Destination: "/var/lib/data", RW: false},
		{Type: mount.TypeBind, Source: "/srv/conf", Destination: "/etc/conf", RW: true},
	}
	f.AddContainer(web)
	old := ctr(cid(1), "old", "alpine", container.StateExited, "Exited (0) 2 hours ago")
	old.Created = testNow.Add(-3 * time.Hour).Unix()
	f.AddContainer(old)
	return f
}

// detailEnv starts an env listing every container, with the root view's
// clock at testNow.
func detailEnv(t *testing.T, f *dockerfake.Service) *env {
	t.Helper()
	e := newEnvPrefs(t, f, f, 160, 30, &Prefs{ContainersAll: true})
	e.root().now = func() time.Time { return testNow }
	return e
}

func TestContainerDetailRunningCompose(t *testing.T) {
	e := detailEnv(t, detailEngine(t))
	e.selectRow("web")

	title, secs, ok := detailOf(t, e.root())
	if !ok || title != "web" {
		t.Fatalf("Detail = %q, %v; want web, true", title, ok)
	}
	if got, want := sectionTitles(secs), []string{"Container", "Compose", "Network", "Mounts"}; !slices.Equal(got, want) {
		t.Errorf("sections %q, want %q (no Usage while stats are off)", got, want)
	}
	wantTexts(t, secs, "Container", "STATE", "● Up 5 minutes")
	if got := detailTones(t, secs, "Container", "STATE"); !slices.Equal(got, []components.Tone{components.ToneGood}) {
		t.Errorf("STATE tone %v, want the running tone", got)
	}
	wantTexts(t, secs, "Container", "IMAGE", "nginx:1.27")
	wantTexts(t, secs, "Container", "CREATED", "About an hour ago")
	wantTexts(t, secs, "Container", "PORTS", "8080->80/tcp", "443/tcp") // by container port, as the list
	wantTexts(t, secs, "Compose", "PROJECT", "shop")
	wantTexts(t, secs, "Compose", "SERVICE", "db")
	// Sorted by name, whatever the map order; the addresses line up.
	wantTexts(t, secs, "Network", "", "alpha 172.31.0.5", "zeta  172.30.0.2")
	// Sorted by destination; the volume is shown by name.
	wantTexts(t, secs, "Mounts", "", "/srv/conf → /etc/conf", "data → /var/lib/data (ro)")

	// The pane draws what it is given.
	out := renderedDetail(secs)
	for _, want := range []string{"── Container", "STATE    ● Up 5 minutes", "PORTS    8080->80/tcp", "         443/tcp", "alpha 172.31.0.5"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered pane lacks %q:\n%s", want, out)
		}
	}
}

func TestContainerDetailNetworkOrderIsStable(t *testing.T) {
	// Map iteration order is random: build the detail many times.
	e := detailEnv(t, detailEngine(t))
	e.selectRow("web")
	for range 50 {
		_, secs, _ := detailOf(t, e.root())
		if got := detailTexts(t, secs, "Network", ""); got[0] != "alpha 172.31.0.5" {
			t.Fatalf("networks %q, want alpha first", got)
		}
	}
}

func TestContainerDetailStopped(t *testing.T) {
	e := detailEnv(t, detailEngine(t))
	e.selectRow("old")

	title, secs, ok := detailOf(t, e.root())
	if !ok || title != "old" {
		t.Fatalf("Detail = %q, %v; want old, true", title, ok)
	}
	if got, want := sectionTitles(secs), []string{"Container", "Network", "Mounts"}; !slices.Equal(got, want) {
		t.Errorf("sections %q, want %q (no Compose section without labels)", got, want)
	}
	wantTexts(t, secs, "Container", "STATE", "○ Exited (0) 2 hours ago")
	if got := detailTones(t, secs, "Container", "STATE"); !slices.Equal(got, []components.Tone{components.ToneDim}) {
		t.Errorf("STATE tone %v, want the dim tone", got)
	}
	wantTexts(t, secs, "Container", "CREATED", "3 hours ago")
	wantTexts(t, secs, "Container", "PORTS")
	wantTexts(t, secs, "Network", "")
	wantTexts(t, secs, "Mounts", "")
	if out := renderedDetail(secs); !strings.Contains(out, "PORTS    -") {
		t.Errorf("a field without values is not drawn as -:\n%s", out)
	}
}

func TestContainerDetailFollowsSnapshot(t *testing.T) {
	f := detailEngine(t)
	e := detailEnv(t, f)
	e.selectRow("web")

	stopped := ctr(cid(0), "web", "nginx:1.27", container.StateExited, "Exited (0) 1 second ago")
	stopped.Labels = dockerfake.Compose{Project: "shop", Service: "db"}.Labels()
	f.AddContainer(stopped)
	e.until("the pane shows web stopped", func() bool {
		_, secs, ok := detailOf(t, e.root())
		return ok && slices.Equal(detailTexts(t, secs, "Container", "STATE"), []string{"○ Exited (0) 1 second ago"})
	})
}

func TestContainerDetailStats(t *testing.T) {
	f := detailEngine(t)
	e := detailEnv(t, f)
	e.selectRow("web")

	e.press("t")
	e.waitStreams(1)
	f.SetStats(cid(0), statsSample(12.5, 64*mib, 512*mib))
	e.until("stats values", func() bool { cpu, _ := e.statsCellsOf("web"); return cpu != noStats })

	_, secs, _ := detailOf(t, e.root())
	if got, want := sectionTitles(secs), []string{"Container", "Compose", "Network", "Mounts", "Usage"}; !slices.Equal(got, want) {
		t.Fatalf("sections %q, want %q", got, want)
	}
	cpu, mem := e.statsCellsOf("web")
	wantTexts(t, secs, "Usage", "CPU", cpu)
	wantTexts(t, secs, "Usage", "MEM", mem, components.Bar(0.125, detailMeterWidth))
	if cpu != "12.5%" || mem != "64MiB / 512MiB" {
		t.Errorf("list cells %q %q", cpu, mem)
	}
	// Below the warning level, the text keeps the row tone and the meter is
	// drawn in it, as the table draws them.
	if got := detailTones(t, secs, "Usage", "MEM"); !slices.Equal(got, []components.Tone{components.ToneDefault, components.ToneGood}) {
		t.Errorf("MEM tones %v", got)
	}

	// A container that is not running shows the list's placeholders, and no
	// meter.
	e.selectRow("old")
	_, secs, _ = detailOf(t, e.root())
	wantTexts(t, secs, "Usage", "CPU", noStats)
	wantTexts(t, secs, "Usage", "MEM", noStats)

	// Usage near the limit takes the list's warning tones.
	e.selectRow("web")
	f.SetStats(cid(0), statsSample(12.5, 500*mib, 512*mib))
	e.until("high memory", func() bool { _, mem := e.statsCellsOf("web"); return strings.HasPrefix(mem, "500MiB") })
	_, secs, _ = detailOf(t, e.root())
	if got := detailTones(t, secs, "Usage", "MEM"); !slices.Equal(got, []components.Tone{components.ToneBad, components.ToneBad}) {
		t.Errorf("MEM tones near the limit %v, want bad", got)
	}

	e.press("t")
	_, secs, _ = detailOf(t, e.root())
	if slices.Contains(sectionTitles(secs), "Usage") {
		t.Errorf("Usage still shown with stats off: %q", sectionTitles(secs))
	}
}

func TestContainerDetailNoSelection(t *testing.T) {
	e := detailEnv(t, dockerfake.New())
	if title, secs, ok := detailOf(t, e.root()); ok || title != "" || secs != nil {
		t.Errorf("Detail with no containers = %q, %v, %v; want nothing", title, secs, ok)
	}

	// A filter that matches nothing leaves no row selected either.
	e = detailEnv(t, detailEngine(t))
	e.press("/")
	e.typeText("nomatch")
	if _, _, ok := detailOf(t, e.root()); ok {
		t.Errorf("Detail reports a selection while the filter matches nothing")
	}
}

func TestContainerDetailSanitized(t *testing.T) {
	f := dockerfake.New()
	c := ctr(cid(0), "web", "nginx:1.27", container.StateRunning, "Up 5 minutes")
	c.Labels = dockerfake.Compose{Project: "shop\x1b]0;pwned\x07\x1b[2J", Service: "db\nx"}.Labels()
	c.Mounts = []container.MountPoint{{Type: mount.TypeBind, Source: "/srv/\x1b[31mred", Destination: "/data", RW: true}}
	f.AddContainer(c)
	e := detailEnv(t, f)
	e.selectRow("web")

	_, secs, _ := detailOf(t, e.root())
	for _, s := range secs {
		for _, fl := range s.Fields {
			for _, v := range fl.Values {
				if strings.ContainsAny(v.Text+v.Tail, "\x1b\x07\n") {
					t.Errorf("%s %s value %q holds a control character", s.Title, fl.Label, v.Text+v.Tail)
				}
			}
		}
	}
	project := detailTexts(t, secs, "Compose", "PROJECT")[0]
	if !strings.HasPrefix(project, "shop") || !strings.Contains(project, "pwned") {
		t.Errorf("PROJECT %q does not keep the label's printable text", project)
	}
	// Drawn, the only escape sequences are the pane's own styling.
	for _, l := range components.RenderDetail(secs, 60, 20) {
		if strings.Contains(l, "\x07") || strings.Contains(l, "\x1b]") || strings.Contains(l, "\x1b[2J") {
			t.Errorf("rendered line %q holds the label's control sequence", l)
		}
	}
}

// TestDetailersAreListViews checks that only the five list views describe
// a selection for the detail pane: the root draws no pane over logs or
// inspect (exec runs outside the UI and has no view).
func TestDetailersAreListViews(t *testing.T) {
	t.Parallel()
	for _, v := range []any{(*containersView)(nil), (*imagesView)(nil), (*volumesView)(nil), (*networksView)(nil), (*projectsView)(nil)} {
		if _, ok := v.(ui.Detailer); !ok {
			t.Errorf("%T is not a ui.Detailer", v)
		}
	}
	for _, v := range []any{(*logsView)(nil), (*inspectView)(nil)} {
		if _, ok := v.(ui.Detailer); ok {
			t.Errorf("%T is a ui.Detailer", v)
		}
	}
}

func TestMountValuesKeepDestinationInView(t *testing.T) {
	t.Parallel()
	anon := strings.Repeat("ab", 32)
	longName := "a_very_long_named_volume_for_the_database"
	got := mountValues([]container.MountPoint{
		{Type: mount.TypeVolume, Name: anon, Source: "/var/lib/docker/volumes/" + anon + "/_data", Destination: "/a", RW: false},
		{Type: mount.TypeVolume, Name: longName, Destination: "/b", RW: true},
		{Type: mount.TypeBind, Source: "/home/me/projects/some/deeply/nested/config", Destination: "/c", RW: false},
		{Type: mount.TypeTmpfs, Destination: "/d", RW: true},
		{Type: mount.TypeVolume, Name: "data", Destination: "/e", RW: true},
	})
	want := []string{
		anon[:12] + " → /a (ro)",
		"a_very_long_named_volum… → /b",
		"…me/deeply/nested/config → /c (ro)",
		"- → /d",
		"data → /e",
	}
	for i, v := range got {
		if i < len(want) && v.Text+v.Tail != want[i] {
			t.Errorf("mount %d = %q, want %q", i, v.Text+v.Tail, want[i])
		}
	}
	for i, v := range got[:3] {
		if src, _, _ := strings.Cut(v.Text, " → "); ansi.StringWidth(src) > maxMountSource {
			t.Errorf("mount %d source %q is wider than %d cells", i, src, maxMountSource)
		}
	}
}

func TestContainerDetailLongNetworkNameKeepsAddress(t *testing.T) {
	f := dockerfake.New()
	long := "myproject_some_long_network_default"
	addNetwork(t, f, network.Network{Name: long})
	addNetwork(t, f, network.Network{Name: "bridge2"})
	c := ctr(cid(0), "web", "nginx", container.StateRunning, "Up")
	ns, err := f.NetworkSettings(long, "bridge2")
	if err != nil {
		t.Fatal(err)
	}
	c.NetworkSettings = ns
	f.AddContainer(withAddrs(t, c, long, "172.30.0.2", "bridge2", "172.31.0.9"))
	e := detailEnv(t, f)
	e.selectRow("web")

	_, secs, _ := detailOf(t, e.root())
	wantTexts(t, secs, "Network", "",
		"bridge2                  172.31.0.9",
		"myproject_some_long_net… 172.30.0.2")
}

// In the narrowest pane (38 columns), a cut mount line keeps its read-only
// marker and a cut network line keeps its address: the name or path before
// them is cut instead.
func TestContainerDetailNarrowPaneKeepsTails(t *testing.T) {
	const paneWidth = 38 // minPaneWidth
	mounts := mountValues([]container.MountPoint{{
		Type: mount.TypeVolume, Name: "myproject_postgres_data", Destination: "/var/lib/postgresql/data", RW: false,
	}})
	c := container.Summary{NetworkSettings: &container.NetworkSettingsSummary{Networks: map[string]*network.EndpointSettings{
		"myproject_some_long_network_default": {IPAddress: netip.MustParseAddr("172.30.100.200")},
		"v6net":                               {GlobalIPv6Address: netip.MustParseAddr("2001:db8::1")},
	}}}
	secs := []components.DetailSection{
		{Title: "Network", Fields: []components.DetailField{{Values: networkValues(c)}}},
		{Title: "Mounts", Fields: []components.DetailField{{Values: mounts}}},
	}
	var lines []string
	for _, l := range components.RenderDetail(secs, paneWidth, 10) {
		if n := ansi.StringWidth(l); n != paneWidth {
			t.Errorf("line %q is %d cells, want %d", ansi.Strip(l), n, paneWidth)
		}
		lines = append(lines, strings.TrimRight(ansi.Strip(l), " "))
	}
	for _, want := range []string{
		" myproject_some_long_… 172.30.100.200",
		" v6net                    2001:db8::1",
		" myproject_postgres_data → /var… (ro)",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("no line %q in %q", want, lines)
		}
	}
}
