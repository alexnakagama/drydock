package views

import (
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
	// Sort is the row order of every containers view. Invariant: a Sort
	// other than sortName implies Stats, since the CPU and MEM orders sort
	// on the stats columns. Choosing such an order turns Stats on, and
	// turning Stats off resets Sort to sortName.
	Sort sortOrder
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
// orders sort on the stats columns, and an unknown sort reads as name.
func prefsFrom(s settings.Settings, saver *settings.Saver) *Prefs {
	p := &Prefs{
		Stats:          s.Stats,
		Sort:           sortFromSetting(s.Sort),
		ContainersAll:  s.ContainersAll,
		ImagesAll:      s.ImagesAll,
		HideDetail:     s.HideDetail,
		NoMouse:        s.NoMouse,
		LogsWrap:       s.LogsWrap,
		LogsTimestamps: s.LogsTimestamps,
		saver:          saver,
	}
	if p.Sort != sortName {
		p.Stats = true
	}
	return p
}

// toSettings returns the remembered part of p, as it is saved.
func (p *Prefs) toSettings() settings.Settings {
	return settings.Settings{
		Stats:          p.Stats,
		Sort:           p.Sort.setting(),
		ContainersAll:  p.ContainersAll,
		ImagesAll:      p.ImagesAll,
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

// sortOrder is a containers-view row order. The zero value, sortName, is the
// startup order.
type sortOrder int

const (
	// sortName orders rows by name, then ID.
	sortName sortOrder = iota
	// sortCPU orders rows by the CPU value shown, largest first, with rows
	// showing no value last.
	sortCPU
	// sortMem orders rows by memory usage, largest first, with rows showing
	// no value last.
	sortMem
)

// next returns the order `o` switches to from o: name, CPU, MEM, then name
// again. An unknown order goes back to name.
func (o sortOrder) next() sortOrder {
	switch o {
	case sortName:
		return sortCPU
	case sortCPU:
		return sortMem
	default:
		return sortName
	}
}

// label names o as the header and the footer show it: "name", "cpu" or
// "mem". An unknown order reads as name, which is how it sorts.
func (o sortOrder) label() string {
	switch o {
	case sortCPU:
		return "cpu"
	case sortMem:
		return "mem"
	default:
		return "name"
	}
}

// setting returns o as the settings file names it. An unknown order is
// saved as name, which is how it sorts.
func (o sortOrder) setting() string {
	switch o {
	case sortCPU:
		return settings.SortCPU
	case sortMem:
		return settings.SortMEM
	default:
		return settings.SortName
	}
}

// sortFromSetting returns the order the settings file names s; an unknown
// or empty name reads as sortName.
func sortFromSetting(s string) sortOrder {
	switch s {
	case settings.SortCPU:
		return sortCPU
	case settings.SortMEM:
		return sortMem
	default:
		return sortName
	}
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
