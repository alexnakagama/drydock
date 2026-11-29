package views

import (
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// Tests of the bulk key dispatch (spec "Bulk keys act on listed marked
// rows", "Every marked row hidden" and "Keys that ignore marks").

// dispatchTable returns a table listing rows a, b and c, filterable on
// their single column.
func dispatchTable() *components.Table {
	t := components.NewTable([]components.Column{{Title: "NAME", Width: 10, Flex: true, Filter: true}})
	t.SetSize(40, 10)
	t.SetRows([]components.Row{
		{Key: "a", Cells: []string{"alpha"}},
		{Key: "b", Cells: []string{"bravo"}},
		{Key: "c", Cells: []string{"charlie"}},
	})
	return &t
}

// mark marks the rows with the given keys.
func mark(t *testing.T, tb *components.Table, rowKeys ...string) {
	t.Helper()
	for _, k := range rowKeys {
		if !tb.Select(k) {
			t.Fatalf("no row %q", k)
		}
		tb.ToggleMark(nil)
	}
}

// filter applies text as the table's filter.
func filter(tb *components.Table, text string) {
	tb.Update(uitest.KeyPress("/"))
	for _, r := range text {
		tb.Update(uitest.KeyPress(string(r)))
	}
	tb.Update(uitest.KeyPress("enter"))
}

// recorder is a bulk action's run that records the rows it is called with.
type recorder struct {
	calls [][]string
}

func (r *recorder) run(marked []components.Row) tea.Cmd {
	ks := make([]string, len(marked))
	for i, row := range marked {
		ks[i] = row.Key
	}
	r.calls = append(r.calls, ks)
	return func() tea.Msg { return "ran" }
}

func TestBulkKeyDispatch(t *testing.T) {
	del := key.NewBinding(key.WithKeys("d"))
	stop := key.NewBinding(key.WithKeys("s"))
	for _, tc := range []struct {
		name    string
		marks   []string
		filter  string
		press   string
		handled bool
		// ran is the rows the matching action ran on, nil if it did not run.
		ran []string
	}{
		{name: "no marks falls through", press: "d"},
		{name: "no marks, filtered, falls through", filter: "bravo", press: "d"},
		{name: "listed marks in view order", marks: []string{"c", "a"}, press: "d", handled: true, ran: []string{"a", "c"}},
		{name: "second action", marks: []string{"b"}, press: "s", handled: true, ran: []string{"b"}},
		{name: "hidden marks left out", marks: []string{"a", "c"}, filter: "alpha", press: "d", handled: true, ran: []string{"a"}},
		{name: "every mark hidden", marks: []string{"a", "c"}, filter: "bravo", press: "d", handled: true},
		{name: "every mark hidden, nothing listed", marks: []string{"a"}, filter: "zzz", press: "s", handled: true},
		{name: "other key with marks", marks: []string{"a"}, press: "l"},
		{name: "other key with hidden marks", marks: []string{"a"}, filter: "bravo", press: "enter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tb := dispatchTable()
			mark(t, tb, tc.marks...)
			if tc.filter != "" {
				filter(tb, tc.filter)
			}
			var dr, sr recorder
			cmd, handled := bulkKey(tb, uitest.KeyPress(tc.press),
				bulkAction{del, dr.run},
				bulkAction{stop, sr.run},
			)
			if handled != tc.handled {
				t.Fatalf("handled = %v, want %v", handled, tc.handled)
			}
			if !handled && cmd != nil {
				t.Error("an unhandled key returned a command")
			}
			if handled && cmd == nil {
				t.Error("a handled key returned no command: the user gets no feedback")
			}
			calls := slices.Concat(dr.calls, sr.calls)
			switch {
			case tc.ran == nil && len(calls) > 0:
				t.Errorf("ran on %q, want no call", calls)
			case tc.ran != nil && (len(calls) != 1 || !slices.Equal(calls[0], tc.ran)):
				t.Errorf("ran on %q, want one call on %q", calls, tc.ran)
			}
			if tc.handled && tc.ran == nil && cmd != nil {
				if msg := cmd(); msg == "ran" {
					t.Error("every mark hidden, but the action ran")
				}
			}
			// Dispatch never changes the marks.
			if m, _ := tb.MarkCounts(); m != len(tc.marks) {
				t.Errorf("%d marks after dispatch, want %d", m, len(tc.marks))
			}
		})
	}
}

func TestHiddenMarksError(t *testing.T) {
	for n, want := range map[int]string{
		1:  "1 marked row is hidden; press esc to clear the filter or the marks",
		2:  "2 marked rows are hidden; press esc to clear the filter or the marks",
		15: "15 marked rows are hidden; press esc to clear the filter or the marks",
	} {
		if got := hiddenMarksError(n); got != want {
			t.Errorf("hiddenMarksError(%d) = %q, want %q", n, got, want)
		}
	}
}

// actionCalls are the engine calls that change a container, image, volume
// or network: no bulk key may make one while every mark is hidden.
var actionCalls = []dockerfake.Method{
	dockerfake.MethodContainerStart, dockerfake.MethodContainerStop,
	dockerfake.MethodContainerRestart, dockerfake.MethodContainerPause,
	dockerfake.MethodContainerUnpause, dockerfake.MethodContainerRemove,
	dockerfake.MethodImageRemove, dockerfake.MethodVolumeRemove,
	dockerfake.MethodNetworkRemove,
}

// wantNoActions checks that f recorded none of actionCalls.
func wantNoActions(t *testing.T, what string, f *dockerfake.Service) {
	t.Helper()
	for _, m := range actionCalls {
		if n := len(f.CallsTo(m)); n > 0 {
			t.Errorf("%s: %d %s calls, want none", what, n, m)
		}
	}
}

// Spec "All marks hidden" in the containers view: no bulk key acts on any
// row, the selected one included, whether the filter lists other rows or
// none.
func TestBulkContainersAllMarksHidden(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 12)
	e.selectRow("web")
	e.press("space")
	e.selectRow("db")
	e.press("space")
	wantMarks(t, "marked", e.root(), 2, 0)

	for _, filterText := range []string{"frozen", "nothing-matches"} {
		e.applyFilter(filterText)
		wantMarks(t, "filtered "+filterText, e.root(), 2, 2)
		for _, k := range []string{"s", "p", "r", "d"} {
			// Replace the status first, so the error waited for below is the
			// one this key showed, not the previous key's.
			e.run(ui.Success("before " + k))
			e.waitStatus("before " + k)
			e.press(k)
			e.waitStatus("2 marked rows are hidden; press esc to clear the filter or the marks")
			if strings.Contains(e.screen(), "y confirm") {
				t.Fatalf("filter %q, %s: a dialog opened; screen:\n%s", filterText, k, e.screen())
			}
		}
		e.settle()
		wantNoActions(t, "filter "+filterText, f)
		e.press("esc") // clear the filter, keeping the marks
		wantMarks(t, "filter cleared", e.root(), 2, 0)
	}
}

// Spec "All marks hidden" in the images, volumes and networks views.
func TestBulkDeleteAllMarksHidden(t *testing.T) {
	for _, tc := range []struct {
		name   string
		env    func(t *testing.T) (*env, *dockerfake.Service)
		mark   func(e *env)
		filter string
	}{
		{
			name: "images",
			env: func(t *testing.T) (*env, *dockerfake.Service) {
				f := imageSample()
				return imagesEnv(t, f, 100, 14), f
			},
			mark:   func(e *env) { e.selectImage("app:1.0"); e.press("space") },
			filter: "nginx",
		},
		{
			name: "volumes",
			env: func(t *testing.T) (*env, *dockerfake.Service) {
				f := volumeSample()
				return volumesEnv(t, f, 120, 12), f
			},
			mark:   func(e *env) { e.selectVolume("cache-data"); e.press("space") },
			filter: "tmp",
		},
		{
			name: "networks",
			env: func(t *testing.T) (*env, *dockerfake.Service) {
				f := networkSample(t)
				return networksEnv(t, f, 100, 14), f
			},
			mark:   func(e *env) { e.selectNetwork("old-net"); e.press("space") },
			filter: "bridge",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, f := tc.env(t)
			tc.mark(e)
			e.applyFilter(tc.filter)
			e.press("d")
			e.waitStatus("1 marked row is hidden; press esc to clear the filter or the marks")
			if strings.Contains(e.screen(), "y confirm") {
				t.Fatalf("a dialog opened; screen:\n%s", e.screen())
			}
			e.settle()
			wantNoActions(t, tc.name, f)
		})
	}
}

// Spec "Keys that ignore marks" in the containers view: logs, inspect,
// shell and prune follow the selected row or their own scope with rows
// marked, as without marks.
func TestBulkContainersKeysIgnoreMarks(t *testing.T) {
	f, ids := sample()
	f.SetShells(ids["web"], "/bin/sh")
	e := newEnv(t, f, 100, 40)
	e.selectRow("db")
	e.press("space")
	e.selectRow("frozen")
	e.press("space")
	e.selectRow("web")

	// Spec "Logs with marks".
	e.press("l")
	e.until("logs of web", func() bool { return strings.Contains(e.header(), "web > logs") })
	e.press("esc")
	e.until("back to the containers", func() bool { return strings.HasPrefix(e.header(), "drydock > containers") })

	e.press("i")
	e.until("inspect of web", func() bool { return strings.Contains(e.header(), "web > inspect") })
	e.press("esc")
	e.until("back to the containers", func() bool { return strings.HasPrefix(e.header(), "drydock > containers") })

	e.selectRow("web")
	e.press("x")
	e.until("shell started", func() bool { return len(e.shells()) == 1 })
	if args := e.shells()[0].Args; !slices.Contains(args, ids["web"]) {
		t.Errorf("shell args %q, want web's ID", args)
	}
	wantMarks(t, "after l, i and x", e.root(), 2, 0)

	// Spec "Prune with marks": one stopped container marked, the preview
	// lists every stopped container in scope.
	f.AddContainer(ctr(cid(7), "older", "alpine", container.StateExited, "Exited (1) 1 day ago"))
	e.press("a")
	e.until("older listed", func() bool { return slices.Contains(e.rowNames(), "older") })
	e.selectRow("old")
	e.press("space")
	e.openPrune()
	if got, want := e.pruneListed(), []string{"old exited", "older exited"}; !slices.Equal(got, want) {
		t.Errorf("prune lists %q, want %q", got, want)
	}
	e.press("n")
	e.settle()
	wantNoActions(t, "keys that ignore marks", f)
	wantMarks(t, "after prune cancelled", e.root(), 3, 0)
}

// Spec "Keys that ignore marks" in the images view: Enter opens the
// containers of the selected image, not of a marked one.
func TestBulkImagesEnterIgnoresMarks(t *testing.T) {
	e := imagesEnv(t, imageSample(), 100, 14)
	e.selectImage("app:1.0")
	e.press("space")
	e.selectImage("nginx:1.27")
	e.press("enter")
	e.until("drill-down of nginx:1.27", func() bool { return strings.Contains(e.header(), "nginx:1.27 > containers") })
}

// Spec "Keys that ignore marks" in the images, volumes and networks views,
// driven through each view: with another row marked, Enter and `i` open the
// selected row's drill-down and inspect view, and `P` opens the prune
// preview, never a bulk action.
func TestBulkDeleteViewsKeysIgnoreMarks(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  func(t *testing.T) (*env, *dockerfake.Service)
		// mark marks a row other than the one sel selects.
		mark, sel func(e *env)
		selected  string
	}{
		{
			name: "images",
			env: func(t *testing.T) (*env, *dockerfake.Service) {
				f := imageSample()
				return imagesEnv(t, f, 100, 40), f
			},
			mark:     func(e *env) { e.selectImage("app:1.0"); e.press("space") },
			sel:      func(e *env) { e.selectImage("nginx:1.27") },
			selected: "nginx:1.27",
		},
		{
			name: "volumes",
			env: func(t *testing.T) (*env, *dockerfake.Service) {
				f := volumeSample()
				return volumesEnv(t, f, 120, 40), f
			},
			mark:     func(e *env) { e.selectVolume("tmp1"); e.press("space") },
			sel:      func(e *env) { e.selectVolume("cache-data") },
			selected: "cache-data",
		},
		{
			name: "networks",
			env: func(t *testing.T) (*env, *dockerfake.Service) {
				f := networkSample(t)
				return networksEnv(t, f, 100, 40), f
			},
			mark:     func(e *env) { e.selectNetwork("old-net"); e.press("space") },
			sel:      func(e *env) { e.selectNetwork("myapp_default") },
			selected: "myapp_default",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, f := tc.env(t)
			tc.mark(e)
			root := "drydock > " + tc.name
			back := func() {
				e.press("esc")
				e.until("back to "+tc.name, func() bool {
					return strings.HasPrefix(e.header(), root) && !strings.Contains(e.header(), " > "+tc.selected)
				})
			}

			tc.sel(e)
			e.press("enter")
			e.until("drill-down of "+tc.selected, func() bool { return strings.Contains(e.header(), tc.selected+" > containers") })
			back()

			tc.sel(e)
			e.press("i")
			e.until("inspect of "+tc.selected, func() bool { return strings.Contains(e.header(), tc.selected+" > inspect") })
			back()

			e.press("P")
			e.until("prune preview", func() bool { return strings.Contains(e.dialog(), "Prune") })
			e.press("n")
			e.settle()

			if st := e.statusLine(); strings.Contains(st, "marked") {
				t.Errorf("a key that ignores marks acted on them: status %q", st)
			}
			wantNoActions(t, tc.name, f)
		})
	}
}
