package views

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	settings "github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/keys"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// Every resource needs a number key, and the tab strip a count.
func TestResourcesFitTabKeys(t *testing.T) {
	rs, _ := Resources(nil, settings.Settings{}, nil)
	if n, max := len(rs), len(keys.Global.TabKeys()); n > max {
		t.Errorf("%d resources but only %d number keys", n, max)
	}
	for _, r := range rs {
		if r.Count == nil {
			t.Errorf("resource %s has no Count", r.Name)
		}
	}
}

// The resources are listed in tab order, with the names and aliases the
// command bar accepts.
func TestResourcesOrder(t *testing.T) {
	var got []string
	rs, _ := Resources(nil, settings.Settings{}, nil)
	for _, r := range rs {
		got = append(got, r.Name+"/"+strings.Join(r.Aliases, ","))
	}
	want := []string{"containers/co", "images/im", "volumes/vol", "projects/pr", "networks/net"}
	if !slices.Equal(got, want) {
		t.Errorf("resources %q, want %q", got, want)
	}
}

// A fresh Resources, as after a restart, starts with stats off and in name
// order, and its views share one Prefs, so the settings are session-wide.
func TestResourcesShareSessionPrefsStartingOff(t *testing.T) {
	if (Prefs{}).Stats || (Prefs{}).Sort != sortName {
		t.Fatal("the zero Prefs has stats on or a stats sort")
	}
	st := store.New(dockerfake.New(), func(tea.Msg) {})
	rs, _ := Resources(st, settings.Settings{}, nil)
	cv := rs[0].New(store.Snapshot{}).(*containersView)
	iv := rs[1].New(store.Snapshot{}).(*imagesView)
	vv := rs[2].New(store.Snapshot{}).(*volumesView)
	pv := rs[3].New(store.Snapshot{}).(*projectsView)
	nv := rs[4].New(store.Snapshot{}).(*networksView)
	t.Cleanup(func() { cv.Close(); iv.Close(); vv.Close(); pv.Close(); nv.Close() })
	if cv.prefs.Stats || cv.statsCols {
		t.Error("a fresh containers view has stats on")
	}
	if cv.prefs.Sort != sortName || cv.sortApplied != sortName {
		t.Error("a fresh containers view is not in name order")
	}
	if cv.prefs != iv.prefs || cv.prefs != vv.prefs || cv.prefs != pv.prefs || cv.prefs != nv.prefs {
		t.Error("the resource views do not share one Prefs")
	}
	// Settings chosen in one session do not carry into the next.
	cv.prefs.Stats, cv.prefs.Sort = true, sortCPU
	rs2, _ := Resources(st, settings.Settings{}, nil)
	again := rs2[0].New(store.Snapshot{}).(*containersView)
	t.Cleanup(again.Close)
	if again.prefs == cv.prefs {
		t.Error("a new Resources reuses the previous session's Prefs")
	}
	if again.prefs.Stats || again.prefs.Sort != sortName || again.statsCols || again.sortApplied != sortName {
		t.Error("a new Resources does not start in name order with stats off")
	}
}

// The saved settings map onto Prefs and back: every field round-trips, an
// unknown sort reads as name, and a CPU or MEM sort saved with stats off
// starts with stats on (spec "Inconsistent saved settings").
func TestPrefsFromSettings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		in   settings.Settings
		want Prefs
		back settings.Settings
	}{
		{
			name: "zero settings",
			in:   settings.Settings{},
			want: Prefs{},
			back: settings.Defaults(),
		},
		{
			name: "defaults",
			in:   settings.Defaults(),
			want: Prefs{},
			back: settings.Defaults(),
		},
		{
			name: "every field",
			in:   settings.Settings{Stats: true, Sort: settings.SortMEM, ContainersAll: true, ImagesAll: true},
			want: Prefs{Stats: true, Sort: sortMem, ContainersAll: true, ImagesAll: true},
			back: settings.Settings{Stats: true, Sort: settings.SortMEM, ContainersAll: true, ImagesAll: true},
		},
		{
			name: "pane hidden",
			in:   settings.Settings{Sort: settings.SortName, HideDetail: true},
			want: Prefs{HideDetail: true},
			back: settings.Settings{Sort: settings.SortName, HideDetail: true},
		},
		{
			name: "every field, pane hidden",
			in:   settings.Settings{Stats: true, Sort: settings.SortCPU, ContainersAll: true, ImagesAll: true, HideDetail: true},
			want: Prefs{Stats: true, Sort: sortCPU, ContainersAll: true, ImagesAll: true, HideDetail: true},
			back: settings.Settings{Stats: true, Sort: settings.SortCPU, ContainersAll: true, ImagesAll: true, HideDetail: true},
		},
		{
			name: "mouse off",
			in:   settings.Settings{Sort: settings.SortName, NoMouse: true},
			want: Prefs{NoMouse: true},
			back: settings.Settings{Sort: settings.SortName, NoMouse: true},
		},
		{
			name: "every field, pane hidden, mouse off",
			in:   settings.Settings{Stats: true, Sort: settings.SortMEM, ContainersAll: true, ImagesAll: true, HideDetail: true, NoMouse: true},
			want: Prefs{Stats: true, Sort: sortMem, ContainersAll: true, ImagesAll: true, HideDetail: true, NoMouse: true},
			back: settings.Settings{Stats: true, Sort: settings.SortMEM, ContainersAll: true, ImagesAll: true, HideDetail: true, NoMouse: true},
		},
		{
			name: "log settings",
			in:   settings.Settings{Sort: settings.SortName, LogsWrap: true, LogsTimestamps: true},
			want: Prefs{LogsWrap: true, LogsTimestamps: true},
			back: settings.Settings{Sort: settings.SortName, LogsWrap: true, LogsTimestamps: true},
		},
		{
			name: "wrap only",
			in:   settings.Settings{Sort: settings.SortName, LogsWrap: true},
			want: Prefs{LogsWrap: true},
			back: settings.Settings{Sort: settings.SortName, LogsWrap: true},
		},
		{
			name: "timestamps only",
			in:   settings.Settings{Sort: settings.SortName, LogsTimestamps: true},
			want: Prefs{LogsTimestamps: true},
			back: settings.Settings{Sort: settings.SortName, LogsTimestamps: true},
		},
		{
			name: "stats on, name order",
			in:   settings.Settings{Stats: true, Sort: settings.SortName},
			want: Prefs{Stats: true},
			back: settings.Settings{Stats: true, Sort: settings.SortName},
		},
		{
			name: "inconsistent: cpu sort with stats off",
			in:   settings.Settings{Sort: settings.SortCPU},
			want: Prefs{Stats: true, Sort: sortCPU},
			back: settings.Settings{Stats: true, Sort: settings.SortCPU},
		},
		{
			name: "inconsistent: mem sort with stats off",
			in:   settings.Settings{Sort: settings.SortMEM, ImagesAll: true},
			want: Prefs{Stats: true, Sort: sortMem, ImagesAll: true},
			back: settings.Settings{Stats: true, Sort: settings.SortMEM, ImagesAll: true},
		},
		{
			name: "unknown sort reads as name",
			in:   settings.Settings{Stats: true, Sort: "disk", ContainersAll: true},
			want: Prefs{Stats: true, ContainersAll: true},
			back: settings.Settings{Stats: true, Sort: settings.SortName, ContainersAll: true},
		},
		{
			name: "sort names are case sensitive",
			in:   settings.Settings{Sort: "CPU"},
			want: Prefs{},
			back: settings.Defaults(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := prefsFrom(tc.in, nil)
			if *p != tc.want {
				t.Errorf("prefsFrom(%+v) = %+v, want %+v", tc.in, *p, tc.want)
			}
			if got := p.toSettings(); got != tc.back {
				t.Errorf("toSettings() = %+v, want %+v", got, tc.back)
			}
		})
	}
}

// Every sort order has a name in the settings file that maps back to it.
func TestSortOrderSettingRoundTrip(t *testing.T) {
	t.Parallel()
	for _, o := range []sortOrder{sortName, sortCPU, sortMem} {
		if got := sortFromSetting(o.setting()); got != o {
			t.Errorf("sortFromSetting(%q) = %v, want %v", o.setting(), got, o)
		}
		if o.setting() != o.label() {
			t.Errorf("order %v is saved as %q but labelled %q", o, o.setting(), o.label())
		}
	}
	if got := sortOrder(99).setting(); got != settings.SortName {
		t.Errorf("unknown order saved as %q, want %q", got, settings.SortName)
	}
}

// Without a saver, a change to a remembered setting returns no command.
func TestPrefsSaveWithoutSaver(t *testing.T) {
	t.Parallel()
	if cmd := prefsFrom(settings.Settings{Stats: true}, nil).save(); cmd != nil {
		t.Error("save with no saver returned a command")
	}
	if cmd := (&Prefs{}).save(); cmd != nil {
		t.Error("save on the zero Prefs returned a command")
	}
}

// The options Resources returns are wired to the views' shared settings: it
// starts the pane as the saved settings say (shown by default), and `v`
// records the new choice in the Prefs every view reads.
func TestResourcesDetailOption(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved settings.Settings
		shown bool
	}{
		{"defaults", settings.Settings{}, true},
		{"hidden", settings.Settings{Sort: settings.SortName, HideDetail: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := store.New(dockerfake.New(), func(tea.Msg) {})
			rs, opts := Resources(st, tc.saved, nil)
			if len(opts) == 0 {
				t.Fatal("Resources returned no root options")
			}
			m := ui.New(rs, "containers", opts...)
			t.Cleanup(m.Close)
			m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
			if got := paneOnScreen(m); got != tc.shown {
				t.Fatalf("pane drawn %v, want %v; screen:\n%s", got, tc.shown, ansi.Strip(m.View().Content))
			}
			cv := rs[0].New(store.Snapshot{}).(*containersView)
			t.Cleanup(cv.Close)
			if _, cmd := m.Update(uitest.KeyPress("v")); cmd != nil {
				t.Error("toggling without a saver returned a command")
			}
			if paneOnScreen(m) == tc.shown {
				t.Error("v did not toggle the pane")
			}
			if cv.prefs.HideDetail != tc.shown {
				t.Errorf("shared HideDetail = %v after v, want %v", cv.prefs.HideDetail, tc.shown)
			}
		})
	}
}

// The options Resources returns also wire the mouse to the views' shared
// settings: reporting starts as the saved settings say (on by default), and
// `m` records the new choice in the Prefs every view reads.
func TestResourcesMouseOption(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved settings.Settings
		on    bool
	}{
		{"defaults", settings.Settings{}, true},
		{"off", settings.Settings{Sort: settings.SortName, NoMouse: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := store.New(dockerfake.New(), func(tea.Msg) {})
			rs, opts := Resources(st, tc.saved, nil)
			m := ui.New(rs, "containers", opts...)
			t.Cleanup(m.Close)
			m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
			if got := m.View().MouseMode == tea.MouseModeCellMotion; got != tc.on {
				t.Fatalf("mouse on %v, want %v (MouseMode %v)", got, tc.on, m.View().MouseMode)
			}
			cv := rs[0].New(store.Snapshot{}).(*containersView)
			t.Cleanup(cv.Close)
			m.Update(uitest.KeyPress("m"))
			if got := m.View().MouseMode == tea.MouseModeCellMotion; got == tc.on {
				t.Error("m did not toggle the mouse")
			}
			if cv.prefs.NoMouse != tc.on {
				t.Errorf("shared NoMouse = %v after m, want %v", cv.prefs.NoMouse, tc.on)
			}
		})
	}
}

// paneOnScreen reports whether m's frame is split by the detail pane.
func paneOnScreen(m *ui.Model) bool {
	ls := strings.Split(ansi.Strip(m.View().Content), "\n")
	return len(ls) > 3 && strings.Contains(ls[2], "┬")
}
