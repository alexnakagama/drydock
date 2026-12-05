package views

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/volume"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// volumePruneTimeout bounds a volume prune, which removes the previewed
// volumes one by one.
const volumePruneTimeout = 5 * time.Minute

// volumeColumns are the volumes view's columns. NAME is searched by the
// filter.
var volumeColumns = []components.Column{
	{Title: "NAME", Width: 30, Flex: true, Filter: true},
	{Title: "DRIVER", Width: 10, Muted: true},
	{Title: "MOUNTPOINT", Width: 40, Flex: true, Muted: true},
	{Title: "IN USE", Width: 8, Align: components.AlignRight}, // room for the sort marker
}

// Column indexes of the volumes view's sortable columns, in the order of
// volumesSortSettings.
const (
	volumeColName = iota
	volumeColInUse
)

// volumeSortColumns returns the volumes view's sortable columns, in the
// order `o` cycles them, given the snapshot the IN USE key counts containers
// in. Equal rows are ordered by compareVolumes.
func volumeSortColumns(snap store.Snapshot) sortColumns[volume.Volume] {
	return sortColumns[volume.Volume]{
		volumeColName: {
			title:   "NAME",
			label:   volumesSortSettings[volumeColName],
			setting: volumesSortSettings[volumeColName],
			less:    func(a, b volume.Volume) int { return cmp.Compare(a.Name, b.Name) },
		},
		volumeColInUse: {
			title:   "IN USE",
			label:   "in use",
			setting: volumesSortSettings[volumeColInUse],
			desc:    true,
			less: func(a, b volume.Volume) int {
				return cmp.Compare(snap.VolumeUseCount(a.Name), snap.VolumeUseCount(b.Name))
			},
		},
	}
}

// compareVolumes orders volumes that compare equal on the sort column: by
// name, then driver. It is never reversed.
func compareVolumes(a, b volume.Volume) int {
	return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Driver, b.Driver))
}

var (
	_ ui.Positioner    = (*volumesView)(nil)
	_ ui.Marker        = (*volumesView)(nil)
	_ ui.Detailer      = (*volumesView)(nil)
	_ ui.Wheeler       = (*volumesView)(nil)
	_ ui.LineClicker   = (*volumesView)(nil)
	_ ui.HeaderClicker = (*volumesView)(nil)
	_ ui.Seeker        = (*volumesView)(nil)
)

// volumesView lists volumes and acts on the selected one.
type volumesView struct {
	st    *store.Store
	snap  store.Snapshot
	prefs *Prefs // shared with the containers views it opens

	table components.Table
	// shown maps the names of the listed volumes to their data in snap.
	shown map[string]volume.Volume
	// now is the reference time for the detail pane's CREATED field; tests
	// replace it.
	now func() time.Time
}

// NewVolumes returns the volumes view. prefs are the session's settings,
// passed on to the containers views it opens; nil gives the view settings of
// its own.
func NewVolumes(st *store.Store, snap store.Snapshot, prefs *Prefs) ui.View {
	return newVolumesView(st, snap, prefs)
}

func newVolumesView(st *store.Store, snap store.Snapshot, prefs *Prefs) *volumesView {
	v := &volumesView{
		st:    st,
		snap:  snap,
		prefs: orNewPrefs(prefs),
		table: components.NewTable(volumeColumns),
		now:   time.Now,
	}
	v.applySort()
	return v
}

func (v *volumesView) Init() tea.Cmd { return nil }

func (v *volumesView) SetSize(w, h int) { v.table.SetSize(w, h) }

func (v *volumesView) View() string { return v.table.View() }

func (v *volumesView) Crumbs() []string { return []string{"volumes"} }

func (v *volumesView) Indicators() []string {
	if f := v.table.Filter(); f != "" {
		return []string{"/" + f}
	}
	return nil
}

// KeyHelp returns the view's bindings in priority order, as copies: the
// row actions are disabled when no row is selected, and `enter` when no
// container uses the selected volume. Key presses are still matched against
// keys.Volumes, so a disabled hint never disables its key. While listed rows
// are marked, `d` counts the marked volumes it would delete instead.
func (v *volumesView) KeyHelp() []key.Binding {
	km := keys.Volumes
	ctrs, inspect, del := km.Containers, km.Inspect, km.Delete
	vol, ok := v.selected()
	switch {
	case !ok:
		disable(&ctrs, &inspect, &del)
	case v.snap.VolumeUseCount(vol.Name) == 0:
		disable(&ctrs)
	}
	if marked := v.table.Marked(); len(marked) > 0 {
		targets, _ := v.bulkTargets(marked)
		del = bulkDeleteHint(km.Delete, len(targets))
	}
	sortKey := volumeSortColumns(v.snap).hint(km.Sort, v.prefs.VolumesSort)
	return []key.Binding{ctrs, inspect, km.Create, del, keys.Table.Filter, km.Prune, sortKey, km.Reverse}
}

// Position reports the table's selection and row counts (ui.Positioner).
func (v *volumesView) Position() (selected, listed, total int, filtered bool) {
	return v.table.Position()
}

// Window reports which listed rows the table shows (ui.Windower).
func (v *volumesView) Window() (first, shown, listed int) {
	return v.table.Window()
}

// Wheel moves the selection one row per vertical wheel step (ui.Wheeler).
// A list does not scroll sideways, so dx is ignored.
func (v *volumesView) Wheel(dy, _ int) { wheelTable(&v.table, dy) }

// ClickLine selects the row drawn on line y and reports whether the
// selection changed (ui.LineClicker).
func (v *volumesView) ClickLine(y int) bool { return clickTableLine(&v.table, y) }

// Seek selects the row at fraction f of the listed rows (ui.Seeker).
func (v *volumesView) Seek(f float64) { seekTable(&v.table, f) }

// Marks reports how many volumes are marked and how many of those are not
// listed (ui.Marker).
func (v *volumesView) Marks() (marked, hidden int) { return v.table.MarkCounts() }

func (v *volumesView) InputFocused() bool { return v.table.InputFocused() }

// Back clears the filter, or else the marks, and reports whether it did
// either; with neither, Esc goes back.
func (v *volumesView) Back() bool { return v.table.Back() || v.table.ClearMarks() }

func (v *volumesView) Close() {}

func (v *volumesView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case store.SnapshotMsg:
		v.snap = msg.Snapshot
		v.refresh()
		return nil
	case tea.PasteMsg:
		_, cmd := v.table.Update(msg)
		return cmd
	case tea.BackgroundColorMsg:
		// The palette changed: the filter input restyles itself.
		_, cmd := v.table.Update(msg)
		return cmd
	case tea.KeyPressMsg:
		return v.handleKey(msg)
	default:
		// The filter input's own messages (cursor) while it is focused.
		if v.table.InputFocused() {
			_, cmd := v.table.Update(msg)
			return cmd
		}
		return nil
	}
}

// ClickHeader sorts by the column whose title is drawn at column x of the
// title line, or reverses the order if it is the sorted one, and returns the
// command that saves it (ui.HeaderClicker).
func (v *volumesView) ClickHeader(x int) tea.Cmd {
	st, ok := clickTableTitle(&v.table, volumeColumns, volumeSortColumns(v.snap), v.prefs.VolumesSort, x)
	if !ok {
		return nil
	}
	return v.setSort(st)
}

// RowAt reports whether line y shows a row, changing nothing
// (ui.LineClicker).
func (v *volumesView) RowAt(y int) bool { return tableRowAt(&v.table, y) }

func (v *volumesView) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if ok, cmd := v.table.Update(msg); ok {
		return cmd
	}
	if ok, _ := markKey(&v.table, msg, nil); ok {
		return nil
	}
	km := keys.Volumes
	switch {
	case key.Matches(msg, km.Create):
		return ui.Prompt("Create volume (local driver)", "name; leave empty for a generated name", v.create)
	case key.Matches(msg, km.Prune):
		return v.confirmPrune()
	case key.Matches(msg, km.Sort):
		return v.setSort(volumeSortColumns(v.snap).next(v.prefs.VolumesSort))
	case key.Matches(msg, km.Reverse):
		return v.setSort(v.prefs.VolumesSort.toggleReverse())
	}
	if cmd, ok := bulkKey(&v.table, msg, bulkAction{km.Delete, v.confirmBulkDelete}); ok {
		return cmd
	}
	vol, ok := v.selected()
	if !ok {
		return nil
	}
	switch {
	case key.Matches(msg, km.Containers):
		return v.showContainers(vol.Name)
	case key.Matches(msg, km.Delete):
		return v.confirmDelete(vol)
	case key.Matches(msg, km.Inspect):
		return v.inspect(vol.Name)
	}
	return nil
}

// bulkTargets returns the volumes of marked, the listed marked rows, that a
// bulk delete removes, as of the current snapshot and in the view's order,
// and how many it leaves out because drydock cannot address their names
// (see unsupportedName). A row missing from shown is left out rather than
// acted on from stale data.
func (v *volumesView) bulkTargets(marked []components.Row) (targets []volume.Volume, unsupported int) {
	for _, r := range marked {
		vol, ok := v.shown[r.Key]
		switch {
		case !ok:
		case unsupportedName(vol.Name) != nil:
			unsupported++
		default:
			targets = append(targets, vol)
		}
	}
	return targets, unsupported
}

// confirmBulkDelete asks once before removing the listed marked volumes
// (spec "Bulk delete volumes"). The dialog lists them (see bulkBody) and
// names those a container mounts, which the engine will refuse to remove.
// Confirmed, they are removed one by one without force, each checked
// against the snapshot first (see removeVolume), under volumePruneTimeout.
func (v *volumesView) confirmBulkDelete(marked []components.Row) tea.Cmd {
	targets, unsupported := v.bulkTargets(marked)
	if len(targets) == 0 {
		if unsupported > 0 {
			return ui.Error("delete: drydock cannot address the marked volumes: their names are not supported")
		}
		return ui.Error("delete: the marked volumes are no longer listed")
	}
	lines := make([]string, len(targets))
	var inUse []string
	for i, vol := range targets {
		lines[i] = "  " + vol.Name + "  " + vol.Driver
		if v.snap.VolumeUseCount(vol.Name) > 0 {
			inUse = append(inUse, vol.Name)
		}
	}
	var notes []string
	switch len(inUse) {
	case 0:
	case 1:
		notes = append(notes, inUse[0]+" is mounted by a container; the engine will refuse to remove it.")
	default:
		notes = append(notes, fmt.Sprintf("%d are mounted by containers; the engine will refuse to remove them: %s.", len(inUse), listNames(inUse)))
	}
	if len(targets) == 1 {
		notes = append(notes, "The volume and all its data will be removed.")
	} else {
		notes = append(notes, "The volumes and all their data will be removed.")
	}
	if unsupported > 0 {
		notes = append(notes, fmt.Sprintf("(%s with unsupported names skipped)", plural(unsupported, "volume", "volumes")))
	}
	body := bulkDialogBody(notes, lines)
	what := plural(len(targets), "volume", "volumes")
	return ui.Confirm("Delete "+what+"?", body,
		ui.Track("deleting "+what, v.st.ActionWith("delete "+what, volumePruneTimeout,
			func(ctx context.Context, svc docker.Service) (string, error) {
				return removeVolumes(ctx, svc, targets)
			})))
}

// selected returns the selected volume as of the current snapshot.
func (v *volumesView) selected() (volume.Volume, bool) {
	r, ok := v.table.Selected()
	if !ok {
		return volume.Volume{}, false
	}
	vol, ok := v.shown[r.Key]
	return vol, ok
}

// Detail describes the selected volume for the detail pane (ui.Detailer):
// its driver, scope, mountpoint and age, and the containers that mount it,
// by name, each with its state glyph.
func (v *volumesView) Detail() (string, []components.DetailSection, bool) {
	vol, ok := v.selected()
	if !ok {
		return "", nil, false
	}
	return vol.Name, []components.DetailSection{
		{Title: "Volume", Fields: []components.DetailField{
			field("DRIVER", vol.Driver),
			field("SCOPE", vol.Scope),
			field("MOUNTPOINT", vol.Mountpoint),
			field("CREATED", volumeAge(vol.CreatedAt, v.now())),
		}},
		{Title: "Used by", Fields: []components.DetailField{{Values: containerValues(v.snap.VolumeUsers(vol.Name))}}},
	}, true
}

// volumeAge formats a volume's CreatedAt, an RFC 3339 time, relative to now
// (see humanAge). A time that does not parse is returned as it is, and an
// empty one, which some plugin drivers report, or one not after the Unix
// epoch (a zero time) as "": the engine does not know when it was created.
func volumeAge(createdAt string, now time.Time) string {
	if createdAt == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, createdAt)
	switch {
	case err != nil:
		return createdAt
	case t.Unix() <= 0:
		return ""
	}
	return humanAge(t.Unix(), now)
}

// setSort makes st the volumes order of the session, shows it, and saves it.
func (v *volumesView) setSort(st sortState) tea.Cmd {
	v.prefs.VolumesSort = st
	v.applySort()
	return v.prefs.save()
}

// applySort shows the session's volumes order: the marker on the sorted
// column's title, and the rows in that order, keeping the selection and the
// marks. SetColumns drops the rows, so refresh must follow.
func (v *volumesView) applySort() {
	v.table.SetColumns(volumeSortColumns(v.snap).titleWith(volumeColumns, v.prefs.VolumesSort))
	v.refresh()
}

// refresh rebuilds the rows from the snapshot. Rows are keyed by volume
// name, which the engine keeps unique. Every volume is listed, so marks are
// kept for the listed volumes and dropped for the others. Names can be
// reused, so a mark is also dropped when the volume under its name was
// replaced since the last snapshot (see sameVolume): a mark must never pass
// to a volume the user did not mark.
func (v *volumesView) refresh() {
	vols := v.snap.Volumes()
	sortRows(vols, volumeSortColumns(v.snap), v.prefs.VolumesSort, compareVolumes)
	prev := v.shown
	v.shown = make(map[string]volume.Volume, len(vols))
	rows := make([]components.Row, 0, len(vols))
	for _, vol := range vols {
		if _, dup := v.shown[vol.Name]; dup || vol.Name == "" {
			continue
		}
		v.shown[vol.Name] = vol
		users := v.snap.VolumeUseCount(vol.Name)
		tone := components.ToneDefault
		if users == 0 {
			tone = components.ToneDim
		}
		rows = append(rows, components.Row{Key: vol.Name, Tone: tone, Cells: []string{
			vol.Name,
			vol.Driver,
			vol.Mountpoint,
			fmt.Sprint(users),
		}})
	}
	keep := make(map[string]struct{}, len(v.shown))
	for name, vol := range v.shown {
		if old, ok := prev[name]; !ok || sameVolume(old, vol) {
			keep[name] = struct{}{}
		}
	}
	keepMarksIn(&v.table, v.snap, keep)
	if v.snap.Loaded() {
		v.table.SetEmptyText("No volumes.")
	} else {
		v.table.SetEmptyText("Loading volumes…")
	}
	v.table.SetRows(rows)
}

// create creates a volume named name with the local driver, or with an
// engine-generated name if name is empty.
//
// The engine treats creating an existing name as a no-op that returns the
// existing volume, which would report success without creating anything.
// So an existing name is refused: first against the snapshot, then, since
// the snapshot may lag, by inspecting the name on the engine right before
// creating it. A volume another client creates in the short window between
// that inspection and the create is still reported as created; it is left
// unchanged either way.
func (v *volumesView) create(name string) tea.Cmd {
	if name == "" {
		return ui.Track("creating volume", v.st.ActionWith("create volume", 0,
			func(ctx context.Context, svc docker.Service) (string, error) {
				vol, err := svc.VolumeCreate(ctx, "")
				if err != nil {
					return "", err
				}
				return "created " + vol.Name, nil
			}))
	}
	if err := docker.ValidateVolumeName(name); err != nil {
		return ui.Error("create volume: " + err.Error())
	}
	if _, ok := v.shown[name]; ok {
		return ui.Error(volumeExists(name).Error())
	}
	label := "create volume " + name
	return ui.Track("creating volume "+name, v.st.ActionWith(label, 0,
		func(ctx context.Context, svc docker.Service) (string, error) {
			_, err := svc.VolumeInspect(ctx, name)
			switch {
			case err == nil:
				return "", volumeExists(name)
			case !cerrdefs.IsNotFound(err):
				return "", err
			}
			if _, err := svc.VolumeCreate(ctx, name); err != nil {
				return "", err
			}
			return "created", nil
		}))
}

func volumeExists(name string) error {
	return fmt.Errorf("volume %s already exists", name)
}

// unsupportedName returns an error if drydock cannot address the volume in
// an engine request (see docker.ValidateVolumeName). Such volumes, which
// only plugin drivers can create, are listed but cannot be acted on.
func unsupportedName(name string) error {
	if err := docker.ValidateVolumeName(name); err != nil {
		return fmt.Errorf("drydock cannot address volume %q: its name is not supported", name)
	}
	return nil
}

// confirmDelete asks before removing the volume. Removal is never forced:
// the engine refuses to remove a volume that a container, running or
// stopped, mounts.
func (v *volumesView) confirmDelete(vol volume.Volume) tea.Cmd {
	name := vol.Name
	if err := unsupportedName(name); err != nil {
		return ui.Error("delete: " + err.Error())
	}
	var body []string
	if users := v.snap.VolumeUsers(name); len(users) > 0 {
		body = append(body, fmt.Sprintf("%s is mounted by %s;", name, plural(len(users), "container", "containers")),
			"the engine will refuse to remove it:")
		body = append(body, containerLines(users)...)
	} else {
		body = append(body, fmt.Sprintf("Volume %s (%s driver) and all its data will be removed.", name, vol.Driver))
	}
	return ui.Confirm("Delete volume "+name+"?", body,
		ui.Track("deleting volume "+name, v.st.ActionWith("delete volume "+name, 0,
			func(ctx context.Context, svc docker.Service) (string, error) {
				switch err := removeVolume(ctx, svc, vol); {
				case errors.Is(err, errVolumeGone):
					return "already removed", nil
				case err != nil:
					return "", err
				}
				return "", nil
			})))
}

// errVolumeGone reports that a volume no longer exists.
var errVolumeGone = errors.New("volume no longer exists")

// removeVolume removes the volume described by want, a volume from the
// snapshot that the user confirmed, without force.
//
// Volumes are addressed by name, and a name can be reused: if the volume
// was removed and another created under its name since the snapshot,
// removing by name would destroy a volume the user never saw. So the volume
// is inspected first, and is not removed if its driver, creation time or
// labels differ from the snapshot's. It returns errVolumeGone (wrapped) if
// the volume does not exist any more.
//
// The check is best-effort: creation times have one-second precision (and
// some plugin drivers report none), so a replacement with the same driver
// and labels made within the same second goes unnoticed, and a volume can
// still be replaced between the inspection and the removal. Removal is
// never forced, so a replacement that is in use is refused by the engine.
func removeVolume(ctx context.Context, svc docker.Service, want volume.Volume) error {
	cur, err := svc.VolumeInspect(ctx, want.Name)
	if cerrdefs.IsNotFound(err) {
		return fmt.Errorf("%w: %w", errVolumeGone, err)
	}
	if err != nil {
		return err
	}
	if !sameVolume(cur.Volume, want) {
		return fmt.Errorf("volume %s was replaced since it was listed; nothing was removed, check and retry", want.Name)
	}
	err = svc.VolumeRemove(ctx, want.Name, docker.VolumeRemoveOptions{Force: false})
	if cerrdefs.IsNotFound(err) {
		return fmt.Errorf("%w: %w", errVolumeGone, err)
	}
	return err
}

// sameVolume reports whether a and b, two volumes of one name, look like the
// same volume: same driver, creation time and labels. It is the best-effort
// identity check removeVolume describes.
func sameVolume(a, b volume.Volume) bool {
	return a.Driver == b.Driver && a.CreatedAt == b.CreatedAt && maps.Equal(a.Labels, b.Labels)
}

// inspect pushes the inspect view for the named volume.
func (v *volumesView) inspect(name string) tea.Cmd {
	if err := unsupportedName(name); err != nil {
		return ui.Error("inspect: " + err.Error())
	}
	return ui.Push(newInspectView(v.st, name, func(ctx context.Context, svc docker.Service) (json.RawMessage, error) {
		res, err := svc.VolumeInspect(ctx, name)
		return res.Raw, err
	}))
}

// showContainers pushes a containers view listing the containers, running
// or stopped, that mount the named volume.
func (v *volumesView) showContainers(name string) tea.Cmd {
	return ui.Push(NewFilteredContainers(v.st, v.snap, v.prefs, []string{name, "containers"},
		"No containers mount "+name+".", func(c container.Summary) bool { return mountsVolume(c, name) }))
}

// mountsVolume reports whether c mounts the named volume, following the
// same rule as the snapshot's usage index.
func mountsVolume(c container.Summary, name string) bool {
	return slices.ContainsFunc(c.Mounts, func(m container.MountPoint) bool {
		return m.Type == mount.TypeVolume && m.Name == name
	})
}

// confirmPrune previews the volumes no container mounts, running or
// stopped, named and anonymous alike, and asks before removing them.
//
// The engine's own prune removes only anonymous volumes unless asked for
// all, and judges usage at the time it runs, so what it removes could
// differ from the preview. Instead exactly the previewed volumes are
// removed, one by one and without force (see removeVolume): one that became
// in use meanwhile is refused by the engine and reported.
func (v *volumesView) confirmPrune() tea.Cmd {
	if !v.snap.Loaded() {
		return ui.Error("prune: volumes are still loading")
	}
	var cands []volume.Volume
	unsupported := 0
	for name, vol := range v.shown {
		if v.snap.VolumeUseCount(name) > 0 {
			continue
		}
		if unsupportedName(name) != nil {
			unsupported++
			continue
		}
		cands = append(cands, vol)
	}
	if len(cands) == 0 {
		if unsupported > 0 {
			return ui.Success(fmt.Sprintf("nothing to prune: %s skipped (unsupported names)",
				plural(unsupported, "unused volume", "unused volumes")))
		}
		return ui.Success("nothing to prune: every volume is in use")
	}
	slices.SortFunc(cands, func(a, b volume.Volume) int { return cmp.Compare(a.Name, b.Name) })
	what := plural(len(cands), "unused volume", "unused volumes") + " and all their data"
	if len(cands) == 1 {
		what = "1 unused volume and all its data"
	}
	body := []string{what + " will be removed:"}
	for _, vol := range cands {
		body = append(body, "  "+vol.Name)
	}
	if unsupported > 0 {
		body = append(body, fmt.Sprintf("(%s with unsupported names skipped)", plural(unsupported, "volume", "volumes")))
	}
	return ui.Confirm("Prune unused volumes?", body,
		ui.Track("pruning unused volumes", v.st.ActionWith("prune unused volumes", volumePruneTimeout,
			func(ctx context.Context, svc docker.Service) (string, error) {
				return removeVolumes(ctx, svc, cands)
			})))
}

// volumeRemoval removes volumes one by one with removeVolume.
func volumeRemoval(svc docker.Service) removal[volume.Volume] {
	return removal[volume.Volume]{
		name: func(vol volume.Volume) string { return vol.Name },
		remove: func(ctx context.Context, vol volume.Volume) error {
			return removeVolume(ctx, svc, vol)
		},
		gone: errVolumeGone,
		noun: [2]string{"volume", "volumes"},
	}
}

// removeVolumes removes the given volumes one by one (see removeVolume),
// carrying on past failures, and returns a summary such as "2 volumes
// removed, 1 already gone". If any removal failed, or ctx ended before all
// were done, it returns an error summarizing the outcome instead (see
// removal.run).
func removeVolumes(ctx context.Context, svc docker.Service, vols []volume.Volume) (string, error) {
	return volumeRemoval(svc).run(ctx, vols)
}
