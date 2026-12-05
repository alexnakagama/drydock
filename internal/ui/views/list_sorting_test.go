package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/image"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	settings "github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// Each list view's sortable columns must line up with the settings values
// the view saves, name the table column the marker attaches to, and leave
// room for the marker in a fixed-width column ("Column width includes the
// marker"), so the column does not jump when the order changes.
func TestListSortColumnTables(t *testing.T) {
	check := func(t *testing.T, title string, names []string, cols []components.Column, labels, settingsVals, titles []string) {
		t.Helper()
		if !slices.Equal(settingsVals, names) {
			t.Errorf("%s: column settings %q, want %q", title, settingsVals, names)
		}
		if len(labels) != len(names) {
			t.Fatalf("%s: %d sort columns, want %d", title, len(labels), len(names))
		}
		for i, ct := range titles {
			ci := slices.IndexFunc(cols, func(c components.Column) bool { return c.Title == ct })
			if ci < 0 {
				t.Errorf("%s: sort column %d title %q is not a table column", title, i, ct)
				continue
			}
			if c := cols[ci]; !c.Flex && c.Width < len(ct)+2 {
				t.Errorf("%s: fixed column %q is %d wide, want %d for the marker", title, ct, c.Width, len(ct)+2)
			}
		}
	}
	fields := func(n int, f func(i int) (label, setting, title string)) (labels, sets, titles []string) {
		for i := range n {
			l, s, ti := f(i)
			labels, sets, titles = append(labels, l), append(sets, s), append(titles, ti)
		}
		return
	}

	e := newEnv(t, dockerfake.New(), 100, 10)
	snap := e.root().snap

	ic := imageSortColumns(snap)
	l, s, ti := fields(len(ic), func(i int) (string, string, string) { return ic[i].label, ic[i].setting, ic[i].title })
	check(t, "images", imagesSortSettings, imageColumns, l, s, ti)
	if want := []string{"name", "size", "created", "in use"}; !slices.Equal(l, want) {
		t.Errorf("images labels %q, want %q", l, want)
	}

	vc := volumeSortColumns(snap)
	l, s, ti = fields(len(vc), func(i int) (string, string, string) { return vc[i].label, vc[i].setting, vc[i].title })
	check(t, "volumes", volumesSortSettings, volumeColumns, l, s, ti)

	nc := networkSortColumns(snap)
	l, s, ti = fields(len(nc), func(i int) (string, string, string) { return nc[i].label, nc[i].setting, nc[i].title })
	check(t, "networks", networksSortSettings, networkColumns, l, s, ti)

	pc := projectSortColumns
	l, s, ti = fields(len(pc), func(i int) (string, string, string) { return pc[i].label, pc[i].setting, pc[i].title })
	check(t, "projects", projectsSortSettings, projectColumns, l, s, ti)
	if want := []string{"name", "state"}; !slices.Equal(l, want) {
		t.Errorf("projects labels %q, want %q", l, want)
	}
}

// ---- images

// Spec "Cycling the sort column" and "Natural direction" for images: o goes
// REPOSITORY:TAG, SIZE, CREATED, IN USE and back, each in its natural
// direction, and the hint names the next column.
func TestImagesSortCycle(t *testing.T) {
	e := imagesEnv(t, imageSample(), 200, 16)
	e.wantMarker("default", "REPOSITORY:TAG", markerAsc)
	e.wantOrder("name", "alpine:3.20", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest")
	e.wantHint("o  sort size")

	e.press("o")
	e.wantOrder("size, largest first", "nginx:1.27", "nginx:latest", "app:1.0", "app:latest", "alpine:3.20")
	e.wantMarker("size", "SIZE", markerDesc)
	e.wantHint("o  sort created")

	e.press("o")
	e.wantOrder("created, newest first", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest", "alpine:3.20")
	e.wantMarker("created", "CREATED", markerDesc)
	e.wantHint("o  sort in use")

	e.press("o")
	e.wantOrder("in use, most used first", "nginx:1.27", "nginx:latest", "alpine:3.20", "app:1.0", "app:latest")
	e.wantMarker("in use", "IN USE", markerDesc)
	e.wantHint("o  sort name")

	e.press("o")
	e.wantOrder("back to name", "alpine:3.20", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest")
	e.wantMarker("name again", "REPOSITORY:TAG", markerAsc)
}

// Spec "Reversing the order": O twice is the natural order again, and o
// after O starts the next column in its natural direction.
func TestImagesReverse(t *testing.T) {
	e := imagesEnv(t, imageSample(), 140, 16)
	e.press("o", "O")
	e.wantOrder("smallest first", "alpine:3.20", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest")
	e.wantMarker("reversed size", "SIZE", markerAsc)
	e.press("O")
	e.wantOrder("largest first again", "nginx:1.27", "nginx:latest", "app:1.0", "app:latest", "alpine:3.20")
	e.wantMarker("reverse twice", "SIZE", markerDesc)

	e.press("O", "o")
	e.wantOrder("created resets the direction", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest", "alpine:3.20")
	e.wantMarker("created", "CREATED", markerDesc)
}

// Spec "Dangling images under the default column" and "Dangling by size".
func TestImagesSortDangling(t *testing.T) {
	e := imagesEnv(t, imageSample(), 140, 16)
	e.press("a")
	e.wantOrder("name A to Z, dangling last",
		"alpine:3.20", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest", "<none>:<none>", "<none>:<none>", "<none>:<none>")

	e.press("O")
	e.wantOrder("name Z to A, dangling still last",
		"nginx:latest", "nginx:1.27", "app:latest", "app:1.0", "alpine:3.20", "<none>:<none>", "<none>:<none>", "<none>:<none>")

	// 300MB dangling, 187MB nginx, 150MB dangling, 90MB dangling, 52MB app...
	e.press("o")
	e.wantOrder("size: dangling like any other",
		"<none>:<none>", "nginx:1.27", "nginx:latest", "<none>:<none>", "<none>:<none>", "app:1.0", "app:latest", "alpine:3.20")
}

// Spec "Re-sorting keeps the selection" and "Filter kept" for images.
func TestImagesSortKeepsSelectionAndFilter(t *testing.T) {
	e := imagesEnv(t, imageSample(), 140, 16)
	e.selectImage("nginx:1.27")
	e.press("o")
	if r, _ := e.imagesView().selected(); r.label != "nginx:1.27" {
		t.Errorf("selected %q after sorting, want nginx:1.27", r.label)
	}
	e.press("space")
	e.press("o", "o")
	for _, step := range []string{"o", "O"} {
		got := e.imagesView().table.Marked()
		if len(got) != 1 || !strings.HasPrefix(got[0].Key, imgID('a')) || got[0].Cells[0] != "nginx:1.27" {
			t.Errorf("marked rows %v, want only nginx:1.27", got)
		}
		e.press(step)
	}

	e.press("/")
	e.typeText("app")
	e.press("enter")
	e.press("o")
	e.wantOrder("filter kept", "app:1.0", "app:latest")
}

// Spec "Order kept per view" and saved-preferences: an images order chosen
// with o and O survives switching views and a restart.
func TestImagesSortKeptAndSaved(t *testing.T) {
	path := stateFile(t)
	f := imageSample()
	e, saver := startSaved(t, f, 140, 16, path)
	e.command("images")
	e.press("o", "O")
	want := settings.Defaults()
	want.ImagesSort = settings.ViewSort{Sort: settings.SortSize, Reverse: true}
	e.waitSaved(path, want)

	e.command("vol")
	e.press("1")
	e.press("2")
	e.wantMarker("after switching back", "SIZE", markerAsc)
	e.quitSaved(saver)

	e2, _ := startSaved(t, f, 140, 16, path)
	e2.command("images")
	e2.wantOrder("after a restart", "alpine:3.20", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest")
	e2.wantMarker("after a restart", "SIZE", markerAsc)
}

// ---- volumes

// Spec "Unused volumes first", "Ties keep name order when reversed" and
// "First run".
func TestVolumesSort(t *testing.T) {
	e := volumesEnv(t, volumeSample(), 100, 14)
	e.wantMarker("first run", "NAME", markerAsc)
	e.wantOrder("name", anonShown, "cache-data", "pgdata", "shared", "tmp1")

	e.press("o")
	e.wantOrder("in use, most first", "shared", "pgdata", anonShown, "cache-data", "tmp1")
	e.wantMarker("in use", "IN USE", markerDesc)

	e.press("O")
	e.wantOrder("unused first, ties still by name", anonShown, "cache-data", "tmp1", "pgdata", "shared")
	e.wantMarker("reversed in use", "IN USE", markerAsc)

	e.press("o")
	e.wantOrder("name again", anonShown, "cache-data", "pgdata", "shared", "tmp1")
	e.wantMarker("name", "NAME", markerAsc)
}

// Spec "Cycling the sort column" and "Narrow footer": the hints follow the
// order, O is the last view hint, and the footer drops it first.
func TestVolumesSortHints(t *testing.T) {
	e := volumesEnv(t, volumeSample(), 200, 14)
	e.wantHint("P  prune unused   o  sort in use   O  reverse")
	e.press("o")
	e.wantHint("o  sort name   O  reverse")

	// While the footer is narrowing, O goes before every other view hint,
	// and o before every hint but O.
	others := []string{"i  inspect", "c  create", "d  delete", "/  filter", "P  prune unused"}
	var sawNoReverse bool
	for w := 200; w >= 50; w-- {
		e.resize(w, 14)
		ft := e.footer()
		hasO, haso := strings.Contains(ft, "O  reverse"), strings.Contains(ft, "o  sort")
		if !hasO {
			sawNoReverse = sawNoReverse || haso
		}
		for _, h := range others {
			if strings.Contains(ft, h) {
				continue
			}
			if hasO || haso {
				t.Fatalf("width %d: footer %q lacks %q but still shows a sort hint", w, ft, h)
			}
		}
		if hasO && !haso {
			t.Fatalf("width %d: footer %q shows O without o", w, ft)
		}
	}
	if !sawNoReverse {
		t.Error("no width showed the footer with o but without O")
	}
}

// Spec "Empty list": o changes the order and the empty message stays.
func TestVolumesSortEmpty(t *testing.T) {
	e := volumesEnv(t, dockerfake.New(), 100, 8)
	e.press("o")
	e.wantMarker("empty", "IN USE", markerDesc)
	if !strings.Contains(e.screen(), "No volumes.") {
		t.Errorf("empty-list message missing:\n%s", e.screen())
	}
}

// Spec "Live change of IN USE": a container mounting pgdata re-sorts the
// list without input, and the selection stays on the volume that moved.
func TestVolumesSortLiveInUse(t *testing.T) {
	f := volumeSample()
	e := volumesEnv(t, f, 100, 14)
	e.press("o")
	e.wantOrder("before", "shared", "pgdata", anonShown, "cache-data", "tmp1")
	e.selectVolume("tmp1")

	f.AddContainer(mounting(5, "x1", "running", "tmp1"))
	f.AddContainer(mounting(6, "x2", "running", "tmp1"))
	f.AddContainer(mounting(7, "x3", "running", "tmp1"))
	e.until("tmp1 moved to the top", func() bool {
		return slices.Equal(e.rowNames(), []string{"tmp1", "shared", "pgdata", anonShown, "cache-data"})
	})
	if vol, ok := e.volumesView().selected(); !ok || vol.Name != "tmp1" {
		t.Errorf("selected %q, want tmp1 to stay selected", vol.Name)
	}
}

// Spec "Independent views" and saved-preferences for volumes.
func TestVolumesSortSaved(t *testing.T) {
	path := stateFile(t)
	f := volumeSample()
	e, saver := startSaved(t, f, 120, 14, path)
	e.command("vol")
	e.press("o", "O")
	want := settings.Defaults()
	want.VolumesSort = settings.ViewSort{Sort: settings.SortInUse, Reverse: true}
	e.waitSaved(path, want)
	e.quitSaved(saver)

	e2, _ := startSaved(t, f, 120, 14, path)
	e2.command("vol")
	e2.wantMarker("after a restart", "IN USE", markerAsc)
	e2.command("networks")
	e2.wantMarker("independent view", "NAME", markerAsc)
}

// ---- networks

// Spec "Sorted by use", "Reverse names" and the drill-down returning with
// the order kept.
func TestNetworksSort(t *testing.T) {
	e := networksEnv(t, networkSample(t), 140, 14)
	e.wantMarker("default", "NAME", markerAsc)
	e.wantOrder("name", "batch_net", "bridge", "dual", "host", "myapp_default", "none", "old-net", "tmp-net")

	e.press("o")
	e.wantOrder("in use", "myapp_default", "batch_net", "dual", "bridge", "host", "none", "old-net", "tmp-net")
	e.wantMarker("in use", "IN USE", markerDesc)

	e.selectNetwork("dual")
	e.press("enter")
	e.press("esc")
	e.wantOrder("order kept after the drill-down", "myapp_default", "batch_net", "dual", "bridge", "host", "none", "old-net", "tmp-net")
	e.wantMarker("after the drill-down", "IN USE", markerDesc)

	e.press("o", "O")
	e.wantOrder("names Z to A", "tmp-net", "old-net", "none", "myapp_default", "host", "dual", "bridge", "batch_net")
	e.wantMarker("reversed names", "NAME", markerDesc)
}

// ---- projects

// Spec "Projects by state": running, partial, exited, with ties by name.
func TestProjectsSortByState(t *testing.T) {
	f := projectSample()
	e := projectsEnv(t, f, 120, 12)
	e.wantMarker("default", "PROJECT", markerAsc)
	e.wantOrder("name", "blog", "myapp", "shop", "tools")
	e.wantHint("o  sort state")

	e.press("o")
	e.wantOrder("most active first", "myapp", "shop", "blog", "tools")
	e.wantMarker("state", "STATE", markerDesc)

	e.press("O")
	e.wantOrder("exited first", "blog", "tools", "myapp", "shop")
	e.wantMarker("reversed state", "STATE", markerAsc)

	e.press("O")
	e.wantOrder("natural again", "myapp", "shop", "blog", "tools")
}

// Spec "Live re-sort by state": a project whose state changes moves, and the
// selection follows it.
func TestProjectsSortLiveState(t *testing.T) {
	f := projectSample()
	e := projectsEnv(t, f, 120, 12)
	e.press("o")
	e.wantOrder("before", "myapp", "shop", "blog", "tools")
	e.selectProject("myapp")

	// Stopping myapp's running services leaves every service exited.
	for _, n := range []int{0, 1} {
		if err := f.ContainerStop(t.Context(), cid(n)); err != nil {
			t.Fatal(err)
		}
	}
	e.until("myapp moved below shop", func() bool {
		return slices.Equal(e.rowNames(), []string{"shop", "blog", "myapp", "tools"})
	})
	if p, ok := e.projectsView().selected(); !ok || p.Name != "myapp" {
		t.Errorf("selected %q, want myapp to stay selected", p.Name)
	}
}

func TestProjectsSortSaved(t *testing.T) {
	path := stateFile(t)
	f := projectSample()
	e, saver := startSaved(t, f, 120, 12, path)
	e.command("projects")
	e.press("o", "O")
	want := settings.Defaults()
	want.ProjectsSort = settings.ViewSort{Sort: settings.SortState, Reverse: true}
	e.waitSaved(path, want)
	e.quitSaved(saver)

	e2, _ := startSaved(t, f, 120, 12, path)
	e2.command("projects")
	e2.wantMarker("after a restart", "STATE", markerAsc)
	e2.wantOrder("after a restart", "blog", "tools", "myapp", "shop")
}

// ---- helpers

// wantOrder checks that the rows listed are named as want, top to bottom.
func (e *env) wantOrder(what string, want ...string) {
	e.t.Helper()
	if got := e.rowNames(); !slices.Equal(got, want) {
		e.t.Errorf("%s: rows %q, want %q", what, got, want)
	}
}

// wantHint checks that the footer shows hint.
func (e *env) wantHint(hint string) {
	e.t.Helper()
	if ft := e.footer(); !strings.Contains(ft, hint) {
		e.t.Errorf("footer %q, want hint %q", ft, hint)
	}
}

// Spec "Ties and rows without a value" for images: sizes and ages the engine
// does not report show N/A and come last, in either direction.
func TestImagesSortNoValueLast(t *testing.T) {
	f := dockerfake.New()
	f.AddImage(img(imgID('a'), 100, 1*day, "a:1"))
	f.AddImage(img(imgID('b'), 300, 2*day, "b:1"))
	f.AddImage(img(imgID('c'), -1, 3*day, "c:1"))
	f.AddImage(image.Summary{ID: imgID('d'), RepoTags: []string{"d:1"}, Size: 200})
	e := imagesEnv(t, f, 140, 12)

	e.press("o")
	e.wantOrder("size", "b:1", "d:1", "a:1", "c:1")
	e.press("O")
	e.wantOrder("size reversed", "a:1", "d:1", "b:1", "c:1")

	e.press("o")
	e.wantOrder("created", "a:1", "b:1", "c:1", "d:1")
	e.press("O")
	e.wantOrder("created reversed", "c:1", "b:1", "a:1", "d:1")
}

// Spec "Re-sorting keeps the selection", "Empty list" and the help overlay
// for the views that the images tests do not cover.
func TestNetworksProjectsSortKeepSelection(t *testing.T) {
	e := networksEnv(t, networkSample(t), 140, 14)
	e.selectNetwork("dual")
	e.press("o", "O", "o")
	if n, ok := e.networksView().selected(); !ok || n.Name != "dual" {
		t.Errorf("selected network %q, want dual", n.Name)
	}
	e.press("O")
	if n, ok := e.networksView().selected(); !ok || n.Name != "dual" {
		t.Errorf("selected network %q after O, want dual", n.Name)
	}

	p := projectsEnv(t, projectSample(), 120, 12)
	p.selectProject("shop")
	p.press("o", "O", "O")
	if pr, ok := p.projectsView().selected(); !ok || pr.Name != "shop" {
		t.Errorf("selected project %q, want shop", pr.Name)
	}

	// The engine always lists its built-in networks, so only projects can
	// be empty.
	empty := projectsEnv(t, dockerfake.New(), 100, 8)
	empty.press("o")
	if !strings.Contains(empty.screen(), "No Compose projects.") {
		t.Errorf("empty-list message missing:\n%s", empty.screen())
	}
}
