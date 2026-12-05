package views

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/docker"
	settings "github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
)

// Prefs holds display settings shared by every view of a session. Resources
// builds it from the settings saved by an earlier run; its zero value is
// the startup setting when nothing was saved. Views that change a
// remembered setting, and the root's detail pane and mouse toggles (see
// detailOption and mouseOption), call save, which writes the settings off the UI
// goroutine. It is read and written only on the UI goroutine.
type Prefs struct {
	// Stats shows the live CPU and MEM columns instead of PORTS in every
	// containers view.
	Stats bool
	// ContainersSort is the row order of every containers view. Invariant:
	// a CPU or MEM column implies Stats, since those orders sort on the
	// stats columns. Choosing such an order turns Stats on, and turning
	// Stats off resets a CPU or MEM order to name A→Z.
	ContainersSort sortState
	// ImagesSort, VolumesSort, NetworksSort and ProjectsSort are the row
	// orders of the other list views, each kept for the session and shared
	// by every view of its kind.
	ImagesSort, VolumesSort, NetworksSort, ProjectsSort sortState
	// ContainersAll is the `a` mode of the root containers view: true lists
	// stopped containers too. Drill-down containers views neither read nor
	// change it; they always start in all mode.
	ContainersAll bool
	// ImagesAll is the `a` mode of the images view: true lists dangling
	// images too.
	ImagesAll bool
	// HideDetail turns the root's detail pane off (`v`). It is inverted so
	// the zero value, like every other field's, is the default: pane shown.
	HideDetail bool
	// NoMouse turns the root's mouse reporting off (`m`). It is inverted so
	// the zero value is the default: mouse on.
	NoMouse bool
	// LogsWrap wraps long lines in the logs views (`w` there).
	LogsWrap bool
	// LogsTimestamps shows each log line's timestamp (`t` there).
	LogsTimestamps bool

	// saver writes the remembered settings; nil never saves.
	saver *settings.Saver
}

// prefsFrom returns the session settings that start from s, saved through
// saver (nil never saves). A CPU or MEM sort turns stats on, since those
// orders sort on the stats columns, and an unknown sort reads as name A→Z,
// not reversed.
func prefsFrom(s settings.Settings, saver *settings.Saver) *Prefs {
	p := &Prefs{
		Stats:          s.Stats,
		ContainersSort: sortFromSetting(containerSortSettings, s.Sort, s.SortReverse),
		ImagesSort:     sortFromView(imagesSortSettings, s.ImagesSort),
		VolumesSort:    sortFromView(volumesSortSettings, s.VolumesSort),
		NetworksSort:   sortFromView(networksSortSettings, s.NetworksSort),
		ProjectsSort:   sortFromView(projectsSortSettings, s.ProjectsSort),
		ContainersAll:  s.ContainersAll,
		ImagesAll:      s.ImagesAll,
		HideDetail:     s.HideDetail,
		NoMouse:        s.NoMouse,
		LogsWrap:       s.LogsWrap,
		LogsTimestamps: s.LogsTimestamps,
		saver:          saver,
	}
	if p.ContainersSort.col != containerColName {
		p.Stats = true
	}
	return p
}

// toSettings returns the remembered part of p, as it is saved.
func (p *Prefs) toSettings() settings.Settings {
	return settings.Settings{
		Stats:          p.Stats,
		Sort:           sortSetting(containerSortSettings, p.ContainersSort),
		SortReverse:    p.ContainersSort.valid(len(containerSortSettings)).reverse,
		ContainersAll:  p.ContainersAll,
		ImagesAll:      p.ImagesAll,
		ImagesSort:     viewSort(imagesSortSettings, p.ImagesSort),
		VolumesSort:    viewSort(volumesSortSettings, p.VolumesSort),
		NetworksSort:   viewSort(networksSortSettings, p.NetworksSort),
		ProjectsSort:   viewSort(projectsSortSettings, p.ProjectsSort),
		HideDetail:     p.HideDetail,
		NoMouse:        p.NoMouse,
		LogsWrap:       p.LogsWrap,
		LogsTimestamps: p.LogsTimestamps,
	}
}

// save returns the command that writes the current settings, or nil when
// they are not saved (no saver, no location, or a file from a newer
// drydock). The command reports a failed save as an error status, at most
// once per session (see settings.Saver.Prepare), and nothing on success.
// It must be called on the UI goroutine, right after the change, so saves
// are ordered as the changes were made.
func (p *Prefs) save() tea.Cmd {
	write := p.saver.Prepare(p.toSettings())
	if write == nil {
		return nil
	}
	return func() tea.Msg {
		if err := write(); err != nil {
			return ui.Error("settings not saved: " + docker.SanitizeText(err.Error()))()
		}
		return nil
	}
}

// The settings-file value of each sortable column of a view, in the order
// of the view's columns (see sortColumns): index i is column i. The
// first is always the name column. Each view's sortColumns table must list
// its columns in this order.
//
// These are settings-file values, not display text: footer hints and help
// take their wording from sortColumn.label (the two differ for "inuse").
// Each view's task must add a test that its table matches its list here.
var (
	containerSortSettings = []string{settings.SortName, settings.SortCPU, settings.SortMEM}
	imagesSortSettings    = []string{settings.SortName, settings.SortSize, settings.SortCreated, settings.SortInUse}
	volumesSortSettings   = []string{settings.SortName, settings.SortInUse}
	networksSortSettings  = []string{settings.SortName, settings.SortInUse}
	projectsSortSettings  = []string{settings.SortName, settings.SortState}
)

// Column indexes of the containers view's sortable columns.
const (
	containerColName = iota
	containerColCPU
	containerColMem
)

// sortFromSetting returns the order the settings file names by value and
// reverse, for a view whose columns are named by names. An empty or unknown
// value reads as the first column, A→Z: reverse then does not apply.
func sortFromSetting(names []string, value string, reverse bool) sortState {
	if value == "" {
		value = names[0]
	}
	i := slices.Index(names, value)
	if i < 0 {
		return sortState{}
	}
	return sortState{col: i, reverse: reverse}
}

// sortFromView is sortFromSetting for the remembered order of a view.
func sortFromView(names []string, v settings.ViewSort) sortState {
	return sortFromSetting(names, v.Sort, v.Reverse)
}

// sortSetting returns the settings-file value of st's column. An unknown
// column is saved as the first, name.
func sortSetting(names []string, st sortState) string {
	return names[st.valid(len(names)).col]
}

// viewSort returns st as the remembered order of a view, in the form Load
// reports it: the name column is spelled "" (see settings.ViewSort).
func viewSort(names []string, st sortState) settings.ViewSort {
	st = st.valid(len(names))
	if st.col == 0 {
		return settings.ViewSort{Reverse: st.reverse}
	}
	return settings.ViewSort{Sort: names[st.col], Reverse: st.reverse}
}

// detailOption returns the root option that starts the detail pane as p
// says and, each time `v` toggles it, records the choice in p and saves it.
// The root calls the callback on the UI goroutine, inside Update, as Prefs
// requires.
func (p *Prefs) detailOption() ui.Option {
	return ui.WithDetailPane(!p.HideDetail, func(on bool) tea.Cmd {
		p.HideDetail = !on
		return p.save()
	})
}

// mouseOption returns the root option that starts mouse reporting as p says
// and, each time `m` toggles it, records the choice in p and saves it. The
// root calls the callback on the UI goroutine, inside Update, as Prefs
// requires.
func (p *Prefs) mouseOption() ui.Option {
	return ui.WithMouse(!p.NoMouse, func(on bool) tea.Cmd {
		p.NoMouse = !on
		return p.save()
	})
}

// Resources returns the root views the command bar and the resource tabs
// can switch to, in tab order, backed by st, and the root options that wire
// the detail pane's `v` toggle and the mouse's `m` toggle to the same
// settings. The views share one Prefs, starting from initial, so a setting
// changed in one applies to all of them, drill-downs included, for the rest
// of the session; a reopened root view starts from the session's settings.
// Changes to remembered settings are saved through saver; nil never saves.
func Resources(st *store.Store, initial settings.Settings, saver *settings.Saver) ([]ui.Resource, []ui.Option) {
	prefs := prefsFrom(initial, saver)
	return []ui.Resource{
		{
			Name: "containers", Aliases: []string{"co"},
			New:   func(snap store.Snapshot) ui.View { return NewContainers(st, snap, prefs) },
			Count: store.Snapshot.NumContainers,
		},
		{
			Name: "images", Aliases: []string{"im"},
			New:   func(snap store.Snapshot) ui.View { return NewImages(st, snap, prefs) },
			Count: store.Snapshot.NumImages,
		},
		{
			Name: "volumes", Aliases: []string{"vol"},
			New:   func(snap store.Snapshot) ui.View { return NewVolumes(st, snap, prefs) },
			Count: store.Snapshot.NumVolumes,
		},
		{
			Name: "projects", Aliases: []string{"pr"},
			New:   func(snap store.Snapshot) ui.View { return NewProjects(st, snap, prefs) },
			Count: store.Snapshot.NumProjects,
		},
		{
			Name: "networks", Aliases: []string{"net"},
			New:   func(snap store.Snapshot) ui.View { return NewNetworks(st, snap, prefs) },
			Count: store.Snapshot.NumNetworks,
		},
	}, []ui.Option{prefs.detailOption(), prefs.mouseOption()}
}

// orNewPrefs returns p, or new private settings when p is nil, so a view
// built without shared settings still works on its own.
func orNewPrefs(p *Prefs) *Prefs {
	if p == nil {
		return &Prefs{}
	}
	return p
}
