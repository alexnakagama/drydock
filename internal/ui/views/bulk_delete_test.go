package views

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// Tests of the image, volume and network bulk deletes (spec "Bulk delete
// images", "Bulk delete volumes", "Bulk delete networks" and "Bulk footer
// hints").

// markImages marks the image rows with the given labels.
func (e *env) markImages(labels ...string) {
	e.t.Helper()
	for _, l := range labels {
		e.selectImage(l)
		e.press("space")
	}
	wantMarks(e.t, "marked images", e.imagesView(), len(labels), 0)
}

// openDialog presses d and waits for a dialog titled title.
func (e *env) openDialog(title string) string {
	e.t.Helper()
	e.press("d")
	e.until("dialog "+title, func() bool { return strings.Contains(e.screen(), title) })
	return e.dialogJoined()
}

// wantInDialog checks that dialog contains every want, and none of absent.
func wantInDialog(t *testing.T, dialog string, want []string, absent ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(dialog, w) {
			t.Errorf("dialog lacks %q:\n%s", w, dialog)
		}
	}
	for _, a := range absent {
		if strings.Contains(dialog, a) {
			t.Errorf("dialog has %q:\n%s", a, dialog)
		}
	}
}

// removedRefs returns the references ImageRemove was called with, in
// order, checking every call was made without force and with parents.
func removedRefs(t *testing.T, f *dockerfake.Service) []string {
	t.Helper()
	var out []string
	for _, c := range removeCalls(f) {
		out = append(out, c.Args[0].(string))
		if want := (docker.ImageRemoveOptions{Force: false, PruneChildren: true}); c.Args[1] != want {
			t.Errorf("ImageRemove%v, want %+v", c.Args, want)
		}
	}
	return out
}

func wantRemovedRefs(t *testing.T, f *dockerfake.Service, want ...string) {
	t.Helper()
	if got := removedRefs(t, f); !slices.Equal(got, want) {
		t.Errorf("ImageRemove calls for %q, want %q", got, want)
	}
}

// imageTagsOf returns the tags the fake engine has for the image id, and
// whether it exists.
func imageTagsOf(f *dockerfake.Service, id string) ([]string, bool) {
	imgs, _ := f.ImageList(context.Background())
	for _, i := range imgs {
		if i.ID == id {
			return i.RepoTags, true
		}
	}
	return nil, false
}

func TestPlanImageDelete(t *testing.T) {
	const repo = "nginx@sha256:" + "1111111111111111111111111111111111111111111111111111111111111111"
	tagged := image.Summary{ID: imgID('a'), RepoTags: []string{"nginx:1.27", "nginx:latest"}, RepoDigests: []string{repo}}
	multi := image.Summary{ID: imgID('b'), RepoDigests: []string{digestRef("x", '1'), digestRef("y", '2')}}
	dangling := image.Summary{ID: imgID('c')}

	var rows []imageRow
	rows = append(rows, imageRows(tagged)...)
	rows = append(rows, imageRows(dangling)...)
	rows = append(rows, imageRows(multi)...)
	steps := planImageDelete(rows)

	type want struct {
		ref           string
		group         int
		before, after []string
	}
	wants := []want{
		{"nginx:1.27", 0, []string{"nginx:1.27", "nginx:latest", repo}, []string{"nginx:latest", repo}},
		// The last tag of the repository takes its digest with it.
		{"nginx:latest", 0, []string{"nginx:latest", repo}, nil},
		{imgID('c'), 1, nil, nil},
		{digestRef("x", '1'), 2, []string{digestRef("x", '1'), digestRef("y", '2')}, []string{digestRef("y", '2')}},
		{digestRef("y", '2'), 2, []string{digestRef("y", '2')}, nil},
	}
	if len(steps) != len(wants) {
		t.Fatalf("%d steps, want %d: %+v", len(steps), len(wants), steps)
	}
	for i, w := range wants {
		s := steps[i]
		if s.row.ref != w.ref || s.group != w.group || !sameRefs(s.before, w.before) || !sameRefs(s.after, w.after) {
			t.Errorf("step %d = {ref %q, group %d, before %q, after %q}, want %+v", i, s.row.ref, s.group, s.before, s.after, w)
		}
	}
	if !steps[0].untagOnly() || steps[1].untagOnly() {
		t.Error("untagOnly: want the first nginx step only to untag and the second to remove")
	}

	// The plan never changes the rows it was given.
	if got := rows[0].img.RepoTags; !slices.Equal(got, []string{"nginx:1.27", "nginx:latest"}) {
		t.Errorf("rows modified: tags %q", got)
	}
}

// Spec "Untag and remove": only nginx:1.27 is marked, so it is only
// untagged, while the marked alpine:3.20 is removed.
func TestBulkDeleteImagesUntagAndRemove(t *testing.T) {
	f := imageSample()
	e := imagesEnv(t, f, 100, 20)
	e.markImages("nginx:1.27", "alpine:3.20")
	d := e.openDialog("Delete 2 images?")
	wantInDialog(t, d, []string{
		"alpine:3.20 " + "cccccccccccc", "nginx:1.27 " + "aaaaaaaaaaaa",
		"nginx:1.27 is only untagged; its image keeps other references.",
		"1 image (7.8MB) will be removed, with any untagged parent images.",
	}, "refuse")
	e.press("y")
	e.waitStatus("delete 2 images: 2 images removed")
	wantRemovedRefs(t, f, "alpine:3.20", "nginx:1.27")
	if tags, ok := imageTagsOf(f, imgID('a')); !ok || !slices.Equal(tags, []string{"nginx:latest"}) {
		t.Errorf("nginx image: tags %q (exists %v), want nginx:latest", tags, ok)
	}
	if _, ok := imageTagsOf(f, imgID('c')); ok {
		t.Error("alpine image still exists")
	}
}

// Spec "Every tag marked": both tags go, then the image, without
// reporting a change of references.
func TestBulkDeleteImagesEveryTagMarked(t *testing.T) {
	f := imageSample()
	e := imagesEnv(t, f, 100, 20)
	e.markImages("app:latest", "app:1.0")
	d := e.openDialog("Delete 2 images?")
	wantInDialog(t, d, []string{"1 image (52.3MB) will be removed, with any untagged parent images."}, "untagged;")
	e.press("y")
	e.waitStatus("delete 2 images: 2 images removed")
	wantRemovedRefs(t, f, "app:1.0", "app:latest")
	if _, ok := imageTagsOf(f, imgID('b')); ok {
		t.Error("app image still exists")
	}
}

// Every tag of an image in use is marked: the untag succeeds and the
// engine refuses the last one, as the dialog warned.
func TestBulkDeleteImagesInUse(t *testing.T) {
	f := imageSample()
	e := imagesEnv(t, f, 240, 20)
	e.markImages("nginx:1.27", "nginx:latest")
	d := e.openDialog("Delete 2 images?")
	wantInDialog(t, d, []string{
		"nginx:latest is used by a container; the engine will refuse to remove its image.",
	}, "will be removed", "untagged;")
	e.press("y")
	e.waitStatus("✗ delete 2 images: 1 removed, 1 failed (nginx:latest): nginx:latest: conflict")
	wantRemovedRefs(t, f, "nginx:1.27", "nginx:latest")
}

// Spec "Image moved meanwhile": the moved tag fails, without a removal,
// and the other marked image is still removed.
func TestBulkDeleteImagesMovedMeanwhile(t *testing.T) {
	f := dockerfake.New()
	f.AddImage(img(imgID('a'), 1000, day, "app:dev"))
	f.AddImage(img(imgID('c'), 1000, day, "alpine:3.20"))
	e := imagesEnv(t, f, 240, 20)
	e.markImages("alpine:3.20", "app:dev")
	e.openDialog("Delete 2 images?")
	// app:dev moves to another image, as a build or a pull would do.
	f.AddImage(img(imgID('a'), 1000, day))
	f.AddImage(img(imgID('b'), 1000, 0, "app:dev"))
	e.settle()
	e.press("y")
	e.waitStatus("✗ delete 2 images: 1 removed, 1 failed (app:dev): app:dev: app:dev now refers to a different image; nothing was removed, check and retry")
	wantRemovedRefs(t, f, "alpine:3.20")
	if _, ok := imageTagsOf(f, imgID('b')); !ok {
		t.Error("the image app:dev moved to was removed")
	}
}

// When a step of an image fails, the image's later steps are skipped:
// they were planned on what that step was meant to leave.
func TestBulkDeleteImagesGroupStopsAfterFailure(t *testing.T) {
	f := dockerfake.New()
	f.AddImage(img(imgID('a'), 1000, day, "app:1", "app:2"))
	f.AddImage(img(imgID('c'), 1000, day, "alpine:3.20"))
	e := imagesEnv(t, f, 240, 20)
	e.markImages("alpine:3.20", "app:1", "app:2")
	e.openDialog("Delete 3 images?")
	// Another client tags the image meanwhile: app:1 is no longer the
	// untag the dialog described before app:2 removes the image.
	f.AddImage(img(imgID('a'), 1000, day, "app:1", "app:2", "app:3"))
	e.settle()
	e.press("y")
	e.waitStatus("✗ delete 3 images: 1 removed, 1 failed (app:1), 1 not attempted: app:1: the references of app:1 changed; nothing was removed, check and retry")
	wantRemovedRefs(t, f, "alpine:3.20")
	if tags, _ := imageTagsOf(f, imgID('a')); len(tags) != 3 {
		t.Errorf("app image tags %q, want all 3 kept", tags)
	}
}

// A dangling image is removed by ID, after checking it still has no
// reference.
func TestBulkDeleteDanglingImageByID(t *testing.T) {
	f := imageSample()
	e := imagesEnv(t, f, 100, 20)
	e.press("a")
	for _, id := range []string{imgID('d'), imgID('e')} {
		if !e.imagesView().table.Select(imageRow{img: image.Summary{ID: id}, ref: id}.key()) {
			t.Fatalf("no dangling row %s", id)
		}
		e.press("space")
	}
	d := e.openDialog("Delete 2 images?")
	wantInDialog(t, d, []string{"2 images (450MB) will be removed, with any untagged parent images."})
	e.press("y")
	e.waitStatus("delete 2 images: 2 images removed")
	wantRemovedRefs(t, f, imgID('d'), imgID('e'))
	var inspected []string
	for _, c := range f.CallsTo(dockerfake.MethodImageInspect) {
		inspected = append(inspected, c.Args[0].(string))
	}
	if !slices.Equal(inspected, []string{imgID('d'), imgID('e')}) {
		t.Errorf("ImageInspect calls for %q, want both IDs", inspected)
	}
}

// pruningService removes parent from the fake engine when child is
// removed, as the engine prunes an untagged parent image.
type pruningService struct {
	*dockerfake.Service
	child, parent string
}

func (s *pruningService) ImageRemove(ctx context.Context, ref string, opts docker.ImageRemoveOptions) ([]image.DeleteResponse, error) {
	resp, err := s.Service.ImageRemove(ctx, ref, opts)
	if err == nil && ref == s.child {
		s.RemoveImage(s.parent)
	}
	return resp, err
}

// A parent image pruned by an earlier group's removal counts as already
// gone, not as failed.
func TestBulkDeleteImagesParentPrunedEarlier(t *testing.T) {
	f := imageSample()
	svc := &pruningService{Service: f, child: "alpine:3.20", parent: imgID('d')}
	e := newEnvOn(t, svc, f, 100, 20)
	e.command("images")
	e.press("a")
	e.markImages("alpine:3.20")
	if !e.imagesView().table.Select(imageRow{img: image.Summary{ID: imgID('d')}, ref: imgID('d')}.key()) {
		t.Fatal("no dangling row")
	}
	e.press("space")
	e.openDialog("Delete 2 images?")
	e.press("y")
	e.waitStatus("delete 2 images: 1 image removed, 1 already gone")
	wantRemovedRefs(t, f, "alpine:3.20")
}

// Spec "Volume in use": the dialog warns about pgdata, cache-data is
// removed and pgdata is reported as failed.
func TestBulkDeleteVolumesInUse(t *testing.T) {
	f := volumeSample()
	e := volumesEnv(t, f, 240, 20)
	for _, n := range []string{"cache-data", "pgdata"} {
		e.selectVolume(n)
		e.press("space")
	}
	d := e.openDialog("Delete 2 volumes?")
	wantInDialog(t, d, []string{
		"cache-data local", "pgdata local",
		"pgdata is mounted by a container; the engine will refuse to remove it.",
		"The volumes and all their data will be removed.",
	})
	e.press("y")
	e.waitStatus("✗ delete 2 volumes: 1 removed, 1 failed (pgdata): pgdata: remove pgdata: volume is in use")
	wantVolumeRemoves(t, f, "cache-data", "pgdata")
	e.until("cache-data mark dropped", func() bool { m, _ := e.volumesView().Marks(); return m == 1 })
	e.wantMarked("after delete", "pgdata")
}

// A volume replaced under its name after the dialog opened fails the
// identity check and is not removed; the others still are.
func TestBulkDeleteVolumesReplaced(t *testing.T) {
	f := dockerfake.New()
	f.AddVolume(volume.Volume{Name: "data", Driver: "local", CreatedAt: "2026-11-01T10:00:00Z"})
	f.AddVolume(volume.Volume{Name: "tmp1", Driver: "local", CreatedAt: "2026-11-01T10:00:00Z"})
	f.AddVolume(volume.Volume{Name: "tmp2", Driver: "local", CreatedAt: "2026-11-01T10:00:00Z"})
	e := volumesEnv(t, f, 240, 20)
	e.press("ctrl+a")
	e.openDialog("Delete 3 volumes?")
	f.AddVolume(volume.Volume{Name: "data", Driver: "local", CreatedAt: "2026-11-29T09:00:00Z"})
	f.RemoveVolume("tmp2")
	e.settle()
	e.press("y")
	e.waitStatus("✗ delete 3 volumes: 1 removed, 1 already gone, 1 failed (data): data: volume data was replaced since it was listed; nothing was removed, check and retry")
	wantVolumeRemoves(t, f, "tmp1")
}

// Spec "Network with running container", and a network attached only to
// stopped containers.
func TestBulkDeleteNetworksInUse(t *testing.T) {
	f := networkSample(t)
	e := networksEnv(t, f, 240, 24)
	for _, n := range []string{"batch_net", "myapp_default", "old-net"} {
		e.selectNetwork(n)
		e.press("space")
	}
	d := e.openDialog("Delete 3 networks?")
	wantInDialog(t, d, []string{
		"batch_net bridge", "myapp_default bridge", "old-net bridge",
		"myapp_default has a running container attached; the engine will refuse to remove it.",
		"batch_net is attached to stopped containers only; they will not start until reconnected.",
	})
	e.press("y")
	e.waitStatus("✗ delete 3 networks: 2 removed, 1 failed (myapp_default): myapp_default: error while removing network")
	left := make(map[string]bool)
	for _, name := range networkIDs(t, f) {
		left[name] = true
	}
	if !left["myapp_default"] {
		t.Error("myapp_default removed")
	}
	for _, gone := range []string{"batch_net", "old-net"} {
		if left[gone] {
			t.Errorf("%s not removed", gone)
		}
	}
}

// A network removed by another client after the dialog opened is counted
// as already gone.
func TestBulkDeleteNetworksAlreadyGone(t *testing.T) {
	f := networkSample(t)
	e := networksEnv(t, f, 120, 24)
	ids := networkIDs(t, f)
	tmpNet, ok := f.NetworkID("tmp-net")
	if !ok {
		t.Fatal("no tmp-net")
	}
	for _, n := range []string{"old-net", "tmp-net"} {
		e.selectNetwork(n)
		e.press("space")
	}
	d := e.openDialog("Delete 2 networks?")
	wantInDialog(t, d, nil, "refuse", "reconnected")
	if !f.RemoveNetwork(tmpNet) {
		t.Fatal("tmp-net not removed")
	}
	e.settle()
	e.press("y")
	e.waitStatus("delete 2 networks: 1 network removed, 1 already gone")
	wantNetworkRemoves(t, f, ids, "old-net", "tmp-net")
}

// Built-in networks never reach a bulk delete, even if a row were marked
// by other means.
func TestNetworksBulkTargetsSkipBuiltin(t *testing.T) {
	e := networksEnv(t, networkSample(t), 120, 24)
	v := e.networksView()
	var marked []components.Row
	for id := range v.shown {
		marked = append(marked, components.Row{Key: id})
	}
	var targets []string
	got, invalid := v.bulkTargets(marked)
	if invalid != 0 {
		t.Errorf("%d invalid IDs, want 0", invalid)
	}
	for _, n := range got {
		targets = append(targets, n.Name)
	}
	slices.Sort(targets)
	if want := []string{"batch_net", "dual", "myapp_default", "old-net", "tmp-net"}; !slices.Equal(targets, want) {
		t.Errorf("bulk targets %q, want %q", targets, want)
	}
}

// Spec "Bulk footer hints" for the images, volumes and networks views: d
// counts the rows it would delete, and follows the selected row again
// once the marks are cleared.
func TestBulkDeleteFooterHints(t *testing.T) {
	t.Run("images", func(t *testing.T) {
		e := imagesEnv(t, imageSample(), 100, 20)
		e.markImages("app:1.0", "alpine:3.20")
		if got := findHelp(t, e.imagesView().KeyHelp(), "d"); !got.Enabled() || got.Help().Desc != "delete 2" {
			t.Errorf("d hint %+v enabled=%v, want delete 2", got.Help(), got.Enabled())
		}
		e.press("esc")
		if got := findHelp(t, e.imagesView().KeyHelp(), "d").Help().Desc; got != "delete" {
			t.Errorf("d hint %q after esc, want delete", got)
		}
	})
	t.Run("volumes", func(t *testing.T) {
		e := volumesEnv(t, volumeSample(), 120, 20)
		e.press("ctrl+a")
		if got := findHelp(t, e.volumesView().KeyHelp(), "d").Help().Desc; got != "delete 5" {
			t.Errorf("d hint %q, want delete 5", got)
		}
		if f := e.footer(); !strings.Contains(f, " d  delete 5") {
			t.Errorf("footer %q lacks d delete 5", f)
		}
	})
	t.Run("networks", func(t *testing.T) {
		e := networksEnv(t, networkSample(t), 120, 20)
		e.selectNetwork("old-net")
		e.press("space")
		e.selectNetwork("bridge") // a built-in selected row must not hide the hint
		if got := findHelp(t, e.networksView().KeyHelp(), "d"); !got.Enabled() || got.Help().Desc != "delete 1" {
			t.Errorf("d hint %+v enabled=%v, want delete 1", got.Help(), got.Enabled())
		}
	})
}

// Spec "Marking keys in help": each view that supports marking lists
// space and ctrl+a in its help; the projects view does not.
func TestMarkingKeysInHelp(t *testing.T) {
	space := regexp.MustCompile(`space +mark\b`)
	all := regexp.MustCompile(`ctrl\+a +mark all\b`)
	for _, tc := range []struct {
		name, command string
		marking       bool
	}{
		{"containers", "", true},
		{"images", "images", true},
		{"volumes", "vol", true},
		{"networks", "networks", true},
		{"projects", "projects", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var f *dockerfake.Service
			switch tc.name {
			case "networks":
				f = networkSample(t)
			case "projects":
				f = projectSample()
			default:
				f = dockerfake.New()
				f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
			}
			e := newEnv(t, f, 120, 50)
			if tc.command != "" {
				e.command(tc.command)
			}
			footer := e.footer()
			e.press("?")
			s := e.screen()
			if got := space.MatchString(s) && all.MatchString(s); got != tc.marking {
				t.Errorf("help lists the marking keys: %v, want %v:\n%s", got, tc.marking, s)
			}
			if strings.Contains(footer, "mark") {
				t.Errorf("footer %q has a marking hint", footer)
			}
		})
	}
}

func TestBulkDialogBody(t *testing.T) {
	targets := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("  t%02d", i)
		}
		return out
	}
	for _, tc := range []struct {
		name         string
		notes, lines int
		listed       int  // target lines shown
		more         bool // "… and N more" shown
	}{
		{"few targets", 2, 5, 5, false},
		{"spec long list", 1, 25, 10, true},
		{"no notes", 0, 25, 10, true},
		{"notes take room", 3, 25, 8, true},
		{"exactly fits", 3, 9, 9, false},
		{"one over", 3, 10, 8, true},
		{"notes fill the dialog", 15, 4, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			notes := slices.Repeat([]string{"note"}, tc.notes)
			got := bulkDialogBody(notes, targets(tc.lines))
			if !slices.Equal(got[:tc.notes], notes) {
				t.Fatalf("body %q does not start with the notes", got)
			}
			rest := got[tc.notes:]
			more := len(rest) > 0 && strings.Contains(rest[len(rest)-1], "more")
			listed := len(rest)
			if more {
				listed--
			}
			if listed != tc.listed || more != tc.more {
				t.Errorf("listed %d (more %v), want %d (more %v): %q", listed, more, tc.listed, tc.more, rest)
			}
			if tc.notes < components.MaxConfirmLines && len(got) > components.MaxConfirmLines {
				t.Errorf("%d body lines, over the dialog's %d", len(got), components.MaxConfirmLines)
			}
		})
	}
}

// With many marked rows, the warnings are still shown in the dialog: the
// list is what gets shortened (review finding: warnings after a 10-line
// list fell past the dialog's line cap).
func TestBulkDialogWarningsShownWithLongList(t *testing.T) {
	t.Run("volumes", func(t *testing.T) {
		f := volumeSample()
		for i := range 12 {
			f.AddVolume(volume.Volume{Name: fmt.Sprintf("v%02d", i)})
		}
		e := volumesEnv(t, f, 120, 40)
		e.press("ctrl+a")
		d := e.openDialog("Delete 17 volumes?")
		wantInDialog(t, d, []string{
			"2 are mounted by containers; the engine will refuse to remove them: pgdata, shared.",
			"The volumes and all their data will be removed.",
		})
		// The list fits under the wrapped notes, so its own count is the
		// only one shown, and it is exact.
		if !regexp.MustCompile(`local … and \d+ more y confirm`).MatchString(d) {
			t.Errorf("list not ended by its own count:\n%s", d)
		}
		listed := strings.Count(d, " local")
		if want := fmt.Sprintf("… and %d more", 17-listed); !strings.Contains(d, want) {
			t.Errorf("dialog lists %d volumes but lacks %q:\n%s", listed, want, d)
		}
	})
	t.Run("containers", func(t *testing.T) {
		f := dockerfake.New()
		for i := range 20 {
			f.AddContainer(ctr(fmt.Sprintf("%064x", i+1), fmt.Sprintf("c%02d", i), "alpine", container.StateRunning, "Up"))
		}
		e := newEnv(t, f, 120, 40)
		e.press("ctrl+a")
		d := e.openDialog("Delete 20 containers?")
		wantInDialog(t, d, []string{"20 are running, paused or restarting and will be force-removed", "Their volumes are kept."})
	})
	t.Run("networks with invalid IDs", func(t *testing.T) {
		e := networksEnv(t, networkSample(t), 120, 30)
		v := e.networksView()
		// A row whose ID drydock would refuse to send to the engine.
		bad := network.Summary{Network: network.Network{ID: "../bad", Name: "bad"}}
		v.shown[bad.ID] = bad
		targets, invalid := v.bulkTargets([]components.Row{{Key: bad.ID}, {Key: networkIDOf(t, v, "old-net")}})
		if invalid != 1 || len(targets) != 1 || targets[0].Name != "old-net" {
			t.Errorf("bulkTargets = %v, %d invalid; want old-net and 1 invalid", targets, invalid)
		}
	})
}

// networkIDOf returns the ID of the listed network called name.
func networkIDOf(t *testing.T, v *networksView, name string) string {
	t.Helper()
	for id, n := range v.shown {
		if n.Name == name {
			return id
		}
	}
	t.Fatalf("no network %s", name)
	return ""
}
