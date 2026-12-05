package prefs

import "path/filepath"

// Sort orders accepted in the settings and in the file. Each view accepts
// its own subset: containers SortName, SortCPU and SortMEM; images SortName,
// SortSize, SortCreated and SortInUse; volumes and networks SortName and
// SortInUse; projects SortName and SortState.
const (
	SortName    = "name"
	SortCPU     = "cpu"
	SortMEM     = "mem"
	SortSize    = "size"
	SortCreated = "created"
	SortInUse   = "inuse"
	SortState   = "state"
)

// ViewSort is the remembered order of a list view: the sort column and
// whether its direction is reversed from the column's natural one. The zero
// value, and any unrecognized Sort, mean the name column A→Z: Load never
// returns SortName here (it returns ""), and writing an unrecognized Sort
// writes SortName without Reverse.
type ViewSort struct {
	Sort    string
	Reverse bool
}

// Settings are the remembered values. Sort is one of SortName, SortCPU or
// SortMEM; any other value is treated as SortName when written. Load does
// not apply the views' sort-implies-stats rule: the caller does.
type Settings struct {
	Stats bool
	Sort  string
	// SortReverse reverses the containers order. It is ignored (and
	// cleared by Load) when Sort is not a known value.
	SortReverse   bool
	ContainersAll bool
	ImagesAll     bool
	// ImagesSort, VolumesSort, NetworksSort and ProjectsSort are the orders
	// of the other list views. The zero value is name A→Z.
	ImagesSort   ViewSort
	VolumesSort  ViewSort
	NetworksSort ViewSort
	ProjectsSort ViewSort
	// HideDetail turns the detail pane off. It is stored inverted so the
	// zero value means the default, pane shown; the file records the
	// positive "layout.detail" instead.
	HideDetail bool
	// NoMouse turns mouse reporting off. It is stored inverted so the zero
	// value means the default, mouse on; the file records the positive
	// "input.mouse" instead.
	NoMouse bool
	// LogsWrap wraps long log lines (`w` in a logs view). The zero value,
	// off, is the default.
	LogsWrap bool
	// LogsTimestamps shows each log line's timestamp (`t` in a logs view).
	// The zero value, off, is the default.
	LogsTimestamps bool
}

// Defaults returns the settings used when nothing has been saved: stats off,
// sorted by name, running containers only, dangling images hidden, detail
// pane shown, mouse on, log lines neither wrapped nor timestamped.
func Defaults() Settings {
	return Settings{Sort: SortName}
}

// validSort reports whether s is a sort order this version knows.
func validSort(s string) bool {
	switch s {
	case SortName, SortCPU, SortMEM:
		return true
	}
	return false
}

func validImagesSort(s string) bool {
	switch s {
	case SortName, SortSize, SortCreated, SortInUse:
		return true
	}
	return false
}

func validUseSort(s string) bool { return s == SortName || s == SortInUse }

func validProjectsSort(s string) bool { return s == SortName || s == SortState }

// canonical returns v as Load reports it and encode writes it: an
// unrecognized column becomes the zero value (name A→Z, not reversed), and
// SortName is spelled "".
func (v ViewSort) canonical(valid func(string) bool) ViewSort {
	if v.Sort == SortName {
		v.Sort = ""
	}
	if v.Sort != "" && !valid(v.Sort) {
		return ViewSort{}
	}
	return v
}

// Env is the part of the process environment Path depends on. Both functions
// are injected so tests never read the real environment or user database; a
// nil function behaves as one returning "".
type Env struct {
	// Getenv returns an environment variable, "" when unset.
	Getenv func(string) string
	// LookupHome returns the current user's home directory from the user
	// database, "" when unknown. It is called only when HOME is unset.
	LookupHome func() string
}

// Path returns the settings file location: $XDG_STATE_HOME/drydock/state.json
// when XDG_STATE_HOME is an absolute path, otherwise
// <home>/.local/state/drydock/state.json, where home is $HOME when set and
// LookupHome() otherwise. It returns false when no absolute location can be
// determined (an empty or relative home), in which case nothing is saved.
func Path(env Env) (string, bool) {
	getenv := env.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if dir := getenv("XDG_STATE_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "drydock", "state.json"), true
	}
	home := getenv("HOME")
	if home == "" && env.LookupHome != nil {
		home = env.LookupHome()
	}
	if !filepath.IsAbs(home) {
		return "", false
	}
	return filepath.Join(home, ".local", "state", "drydock", "state.json"), true
}
