package views

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/volume"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// Tests of the convention the confirmation dialog colors its body by
// (components.isItem, design risk §1): an entry that lists an affected item
// is indented by two spaces, a note is not, and the one indented note is
// the "… and N more" count a bulk delete adds.

// recordConfirm records the body of msg when it is a confirmation request
// (ui.Confirm). The request type is unexported, so its body is read by
// reflection; the test fails if the type no longer has a body of strings,
// rather than silently checking nothing. A request is recorded before the
// model decides whether to open it, so openConfirmBody also waits for the
// dialog on screen.
func (e *env) recordConfirm(msg tea.Msg) {
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Struct || v.Type().Name() != "confirmMsg" || !strings.HasSuffix(v.Type().PkgPath(), "/internal/ui") {
		return
	}
	f := v.FieldByName("body")
	if !f.IsValid() || f.Kind() != reflect.Slice || f.Type().Elem().Kind() != reflect.String {
		e.t.Fatalf("ui.confirmMsg has no []string body field; update recordConfirm")
	}
	body := make([]string, f.Len())
	for i := range body {
		body[i] = f.Index(i).String()
	}
	e.confirmBodies = append(e.confirmBodies, body)
}

// openConfirmBody presses keys, waits for the confirmation titled title
// and returns its body as the view built it, each entry cleaned as the
// dialog cleans it before classifying it.
func (e *env) openConfirmBody(title string, keys ...string) []string {
	e.t.Helper()
	n := len(e.confirmBodies)
	e.press(keys...)
	e.until("confirmation "+title+" (if the dialog shows, check recordConfirm still recognizes ui.Confirm's request)", func() bool {
		return len(e.confirmBodies) > n && strings.Contains(e.screen(), title)
	})
	raw := e.confirmBodies[len(e.confirmBodies)-1]
	e.press("esc")
	e.until("confirmation closed", func() bool { return !strings.Contains(e.screen(), "⚠ confirm") })
	body := make([]string, len(raw))
	for i, entry := range raw {
		body[i] = components.Clean(entry)
	}
	return body
}

// isCountLine reports whether entry counts the targets a bulk delete left
// out of its list, as bulkBody writes it.
func isCountLine(entry string) bool {
	return strings.HasPrefix(strings.TrimLeft(entry, " "), "… and ")
}

// listsItem reports whether entry, with its indent removed, has the shape
// of a line listing one of names: the name alone, the name followed by
// columns separated by two spaces ("old  exited"), or the name followed by
// a state in parentheses ("web (running)", as containerLines writes it).
// A note naming an item ("web (exited) will be removed.") goes on after
// the name and does not match.
func listsItem(entry string, names []string) bool {
	text := strings.TrimLeft(entry, " ")
	for _, n := range names {
		rest, ok := strings.CutPrefix(text, n)
		if !ok {
			continue
		}
		if rest == "" || strings.HasPrefix(rest, "  ") {
			return true
		}
		if in, ok := strings.CutPrefix(rest, " ("); ok && strings.HasSuffix(in, ")") && !strings.Contains(in, " ") {
			return true
		}
	}
	return false
}

// isNoteShaped reports whether an unindented entry reads as a note: a
// sentence or clause ending in punctuation, or a remark in parentheses
// ("(2 volumes with unsupported names skipped)"). An item line of any
// format ends with a name or a column value, so an item whose indent was
// dropped is caught here even when listsItem does not know its shape.
func isNoteShaped(entry string) bool {
	if strings.HasPrefix(entry, "(") && strings.HasSuffix(entry, ")") {
		return true
	}
	return strings.HasSuffix(entry, ".") || strings.HasSuffix(entry, ":") || strings.HasSuffix(entry, ";")
}

// checkConfirmBody checks body against the convention: every entry listing
// one of names is indented by exactly two spaces, every other entry is a
// note-shaped, unindented entry, and exactly wantItems entries list an
// item (any number when wantItems is negative, for a list shortened to what
// fits), so an item whose shape changed is not silently taken for a note.
// When listed is positive, the body must end with the count line, counting
// the listed targets the items left out; otherwise it has no count line.
func checkConfirmBody(t *testing.T, name string, body, names []string, wantItems, listed int) {
	t.Helper()
	items, counts := 0, 0
	for _, entry := range body {
		switch {
		case isCountLine(entry):
			counts++
			if !strings.HasPrefix(entry, "  ") || strings.HasPrefix(entry, "   ") {
				t.Errorf("%s: count line %q is not indented like the items it follows", name, entry)
			}
		case listsItem(entry, names):
			items++
			if !strings.HasPrefix(entry, "  ") || strings.HasPrefix(entry, "   ") {
				t.Errorf("%s: item entry %q is not indented by exactly two spaces", name, entry)
			}
		case strings.HasPrefix(entry, " "):
			t.Errorf("%s: note %q starts with a space, so it would be drawn as an item", name, entry)
		case !isNoteShaped(entry):
			t.Errorf("%s: entry %q is neither a known item nor note-shaped; an unindented item would be drawn muted", name, entry)
		}
	}
	dump := strings.Join(body, "\n")
	if wantItems >= 0 && items != wantItems {
		t.Errorf("%s: %d item entries, want %d; body:\n%s", name, items, wantItems, dump)
	}
	if listed <= 0 {
		if counts != 0 {
			t.Errorf("%s: %d count lines, want none; body:\n%s", name, counts, dump)
		}
		return
	}
	if counts != 1 || len(body) == 0 || !isCountLine(body[len(body)-1]) {
		t.Fatalf("%s: want one count line, ending the body; body:\n%s", name, dump)
	}
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(body[len(body)-1]), "… and %d more", &n); err != nil {
		t.Fatalf("%s: count line %q: %v", name, body[len(body)-1], err)
	}
	if items == 0 || n != listed-items {
		t.Errorf("%s: %d items listed and %q, want the %d targets in all", name, items, body[len(body)-1], listed)
	}
}

// markRows marks the named rows, each selected with sel.
func (e *env) markRows(sel func(string), names ...string) {
	e.t.Helper()
	for _, n := range names {
		sel(n)
		e.press("space")
	}
}

func TestConfirmBodiesIndentItems(t *testing.T) {
	t.Run("containers", func(t *testing.T) {
		f := dockerfake.New()
		f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up 5 minutes"))
		f.AddContainer(ctr(cid(1), "old", "nginx", container.StateExited, "Exited (0)"))
		f.AddContainer(ctr(cid(2), "tmp", "alpine", container.StateExited, "Exited (1)"))
		f.AddContainer(ctr(cid(3), "fresh", "alpine", container.StateCreated, "Created"))
		var many []string
		for i := range 14 {
			n := fmt.Sprintf("batch%02d", i)
			many = append(many, n)
			f.AddContainer(ctr(cid(4+i), n, "alpine", container.StateExited, "Exited (0)"))
		}
		names := append([]string{"web", "old", "tmp", "fresh"}, many...)
		e := newEnv(t, f, 100, 40)
		e.press("a") // list stopped containers too
		e.until("all containers listed", func() bool { return slices.Contains(e.pills(), "all") })

		e.selectRow("web")
		checkConfirmBody(t, "delete", e.openConfirmBody("Delete container web?", "d"), names, 0, 0)

		e.markRows(e.selectRow, "web", "old")
		checkConfirmBody(t, "bulk delete", e.openConfirmBody("Delete 2 containers?", "d"), names, 2, 0)
		e.markRows(e.selectRow, "web", "old") // unmark

		e.markRows(e.selectRow, many...)
		checkConfirmBody(t, "long bulk delete", e.openConfirmBody("Delete 14 containers?", "d"), names, -1, len(many))
		e.markRows(e.selectRow, many...)

		checkConfirmBody(t, "prune", e.openConfirmBody("Prune stopped containers?", "P"), names, 3+len(many), 0)
	})

	t.Run("images", func(t *testing.T) {
		f := imageSample()
		// An image with a single tag, so deleting it removes the image
		// and the dialog lists the containers using it.
		f.AddImage(img(imgID('7'), 40_000_000, day, "redis:7"))
		f.AddContainer(user(3, "cache", "redis:7", imgID('7'), container.StateRunning))
		f.AddContainer(user(4, "queue", "redis:7", imgID('7'), container.StateExited))
		e := imagesEnv(t, f, 120, 40)
		names := []string{"nginx:1.27", "nginx:latest", "app:latest", "app:1.0", "alpine:3.20", "redis:7",
			"web", "old", "builder", "cache", "queue"}
		for _, d := range []byte("abcdef7") {
			names = append(names, store.ShortID(imgID(d)))
		}

		e.selectImage("nginx:1.27")
		checkConfirmBody(t, "delete tag", e.openConfirmBody("Delete image nginx:1.27?", "d"), names, 0, 0)

		e.selectImage("redis:7")
		checkConfirmBody(t, "delete", e.openConfirmBody("Delete image redis:7?", "d"), names, 2, 0)

		e.markRows(e.selectImage, "nginx:1.27", "alpine:3.20")
		checkConfirmBody(t, "bulk delete", e.openConfirmBody("Delete 2 images?", "d"), names, 2, 0)
		e.markRows(e.selectImage, "nginx:1.27", "alpine:3.20")

		checkConfirmBody(t, "prune", e.openConfirmBody("Prune dangling images?", "P"), names, 2, 0)
	})

	t.Run("volumes", func(t *testing.T) {
		e := volumesEnv(t, volumeSample(), 120, 40)
		names := []string{"pgdata", "shared", "tmp1", "cache-data", anonVolume, "db", "web"}

		e.selectVolume("shared")
		checkConfirmBody(t, "delete", e.openConfirmBody("Delete volume shared?", "d"), names, 2, 0)

		e.markRows(e.selectVolume, "pgdata", "tmp1")
		checkConfirmBody(t, "bulk delete", e.openConfirmBody("Delete 2 volumes?", "d"), names, 2, 0)
		e.markRows(e.selectVolume, "pgdata", "tmp1")

		checkConfirmBody(t, "prune", e.openConfirmBody("Prune unused volumes?", "P"), names, 3, 0)
	})

	t.Run("volumes long bulk", func(t *testing.T) {
		f := volumeSample()
		names := []string{"pgdata", "shared", "tmp1", "cache-data", anonVolume, "db", "web"}
		for i := range 12 {
			n := fmt.Sprintf("v%02d", i)
			names = append(names, n)
			f.AddVolume(volume.Volume{Name: n})
		}
		e := volumesEnv(t, f, 120, 40)
		e.press("ctrl+a")
		checkConfirmBody(t, "long bulk delete", e.openConfirmBody("Delete 17 volumes?", "d"), names, -1, 17)
	})

	t.Run("networks", func(t *testing.T) {
		e := networksEnv(t, networkSample(t), 120, 40)
		names := []string{"myapp_default", "dual", "batch_net", "old-net", "tmp-net", "web", "db", "job"}

		e.selectNetwork("batch_net")
		checkConfirmBody(t, "delete", e.openConfirmBody("Delete network batch_net?", "d"), names, 1, 0)

		e.markRows(e.selectNetwork, "old-net", "batch_net")
		checkConfirmBody(t, "bulk delete", e.openConfirmBody("Delete 2 networks?", "d"), names, 2, 0)
		e.markRows(e.selectNetwork, "old-net", "batch_net")

		checkConfirmBody(t, "prune", e.openConfirmBody("Prune unused networks?", "P"), names, 2, 0)
	})
}
