package views

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// networkPruneTimeout bounds a network prune, which removes the previewed
// networks one by one.
const networkPruneTimeout = 5 * time.Minute

// networkColumns are the networks view's columns. NAME is searched by the
// filter.
var networkColumns = []components.Column{
	{Title: "NAME", Width: 30, Flex: true, Filter: true},
	{Title: "DRIVER", Width: 10, Muted: true},
	{Title: "SCOPE", Width: 6, Muted: true},
	{Title: "SUBNET", Width: 18, Flex: true, Muted: true},
	{Title: "IN USE", Width: 8, Align: components.AlignRight}, // room for the sort marker
}

// Column indexes of the networks view's sortable columns, in the order of
// networksSortSettings.
const (
	networkColName = iota
	networkColInUse
)

// networkSortColumns returns the networks view's sortable columns, in the
// order `o` cycles them, given the snapshot the IN USE key counts containers
// in. Equal rows are ordered by compareNetworks.
func networkSortColumns(snap store.Snapshot) sortColumns[network.Summary] {
	return sortColumns[network.Summary]{
		networkColName: {
			title:   "NAME",
			label:   networksSortSettings[networkColName],
			setting: networksSortSettings[networkColName],
			less:    func(a, b network.Summary) int { return cmp.Compare(networkName(a), networkName(b)) },
		},
		networkColInUse: {
			title:   "IN USE",
			label:   "in use",
			setting: networksSortSettings[networkColInUse],
			desc:    true,
			less: func(a, b network.Summary) int {
				return cmp.Compare(snap.NetworkUseCount(a.ID), snap.NetworkUseCount(b.ID))
			},
		},
	}
}

// compareNetworks orders networks that compare equal on the sort column: by
// name as the NAME cell shows it, then ID. It is never reversed.
func compareNetworks(a, b network.Summary) int {
	return cmp.Or(cmp.Compare(networkName(a), networkName(b)), cmp.Compare(a.ID, b.ID))
}

// builtinNetworks are the names of the engine's predefined networks, which
// it creates itself and refuses to remove.
var builtinNetworks = []string{"bridge", "host", "none"}

// isBuiltinNetwork reports whether n is built-in: one of the engine's
// predefined networks or the Swarm ingress network. The API has no
// "predefined" field, so the predefined set is matched by name. Built-in
// networks are never deleted or pruned by drydock.
func isBuiltinNetwork(n network.Summary) bool {
	return n.Ingress || slices.Contains(builtinNetworks, n.Name)
}

// networkSubnet formats the SUBNET cell: the network's first IPv4 subnet,
// or its first subnet of any family when it has no IPv4 one, followed by
// "+N" when it has N more subnets, and "-" when it has none. IPAM entries
// without a valid subnet (the zero prefix) are ignored.
func networkSubnet(n network.Summary) string {
	var subnets []string
	first := -1
	for _, c := range n.IPAM.Config {
		p := c.Subnet
		if !p.IsValid() {
			continue
		}
		if first < 0 && p.Addr().Is4() {
			first = len(subnets)
		}
		subnets = append(subnets, p.String())
	}
	if len(subnets) == 0 {
		return "-"
	}
	if first < 0 {
		first = 0
	}
	if len(subnets) == 1 {
		return subnets[first]
	}
	return fmt.Sprintf("%s +%d", subnets[first], len(subnets)-1)
}

var (
	_ ui.Positioner    = (*networksView)(nil)
	_ ui.Marker        = (*networksView)(nil)
	_ ui.Detailer      = (*networksView)(nil)
	_ ui.Wheeler       = (*networksView)(nil)
	_ ui.LineClicker   = (*networksView)(nil)
	_ ui.HeaderClicker = (*networksView)(nil)
	_ ui.Seeker        = (*networksView)(nil)
)

// networksView lists networks and acts on the selected one.
type networksView struct {
	st    *store.Store
	snap  store.Snapshot
	prefs *Prefs // shared with the containers views it opens

	table components.Table
	// shown maps the IDs of the listed networks to their data in snap.
	shown map[string]network.Summary
}

// NewNetworks returns the networks view. prefs are the session's settings,
// passed on to the containers views it opens; nil gives the view settings
// of its own.
func NewNetworks(st *store.Store, snap store.Snapshot, prefs *Prefs) ui.View {
	return newNetworksView(st, snap, prefs)
}

func newNetworksView(st *store.Store, snap store.Snapshot, prefs *Prefs) *networksView {
	v := &networksView{
		st:    st,
		snap:  snap,
		prefs: orNewPrefs(prefs),
		table: components.NewTable(networkColumns),
	}
	v.applySort()
	return v
}

func (v *networksView) Init() tea.Cmd { return nil }

func (v *networksView) SetSize(w, h int) { v.table.SetSize(w, h) }

func (v *networksView) View() string { return v.table.View() }

func (v *networksView) Crumbs() []string { return []string{"networks"} }

func (v *networksView) Indicators() []string {
	if f := v.table.Filter(); f != "" {
		return []string{"/" + f}
	}
	return nil
}

// KeyHelp returns the view's bindings in priority order, as copies: the
// row actions are disabled when no row is selected, `enter` when no
// container uses the selected network, and `d` on a built-in network. Key
// presses are still matched against keys.Networks, so a disabled hint
// never disables its key. While listed rows are marked, `d` counts the
// marked networks it would delete instead.
func (v *networksView) KeyHelp() []key.Binding {
	km := keys.Networks
	ctrs, inspect, del := km.Containers, km.Inspect, km.Delete
	n, ok := v.selected()
	switch {
	case !ok:
		disable(&ctrs, &inspect, &del)
	default:
		if v.snap.NetworkUseCount(n.ID) == 0 {
			disable(&ctrs)
		}
		if isBuiltinNetwork(n) {
			disable(&del)
		}
	}
	if marked := v.table.Marked(); len(marked) > 0 {
		targets, _ := v.bulkTargets(marked)
		del = bulkDeleteHint(km.Delete, len(targets))
	}
	sortKey := networkSortColumns(v.snap).hint(km.Sort, v.prefs.NetworksSort)
	return []key.Binding{ctrs, inspect, del, keys.Table.Filter, km.Prune, sortKey, km.Reverse}
}

// Position reports the table's selection and row counts (ui.Positioner).
func (v *networksView) Position() (selected, listed, total int, filtered bool) {
	return v.table.Position()
}

// Window reports which listed rows the table shows (ui.Windower).
func (v *networksView) Window() (first, shown, listed int) {
	return v.table.Window()
}

// Wheel moves the selection one row per vertical wheel step (ui.Wheeler).
// A list does not scroll sideways, so dx is ignored.
func (v *networksView) Wheel(dy, _ int) { wheelTable(&v.table, dy) }

// ClickLine selects the row drawn on line y and reports whether the
// selection changed (ui.LineClicker).
func (v *networksView) ClickLine(y int) bool { return clickTableLine(&v.table, y) }

// Seek selects the row at fraction f of the listed rows (ui.Seeker).
func (v *networksView) Seek(f float64) { seekTable(&v.table, f) }

// Marks reports how many networks are marked and how many of those are not
// listed (ui.Marker).
func (v *networksView) Marks() (marked, hidden int) { return v.table.MarkCounts() }

func (v *networksView) InputFocused() bool { return v.table.InputFocused() }

// Back clears the filter, or else the marks, and reports whether it did
// either; with neither, Esc goes back.
func (v *networksView) Back() bool { return v.table.Back() || v.table.ClearMarks() }

// markable reports whether the network listed in r can be marked: built-in
// networks cannot, since drydock never deletes them.
func (v *networksView) markable(r components.Row) bool {
	n, ok := v.shown[r.Key]
	return !ok || !isBuiltinNetwork(n)
}

// ClickHeader sorts by the column whose title is drawn at column x of the
// title line, or reverses the order if it is the sorted one, and returns the
// command that saves it (ui.HeaderClicker).
func (v *networksView) ClickHeader(x int) tea.Cmd {
	st, ok := clickTableTitle(&v.table, networkColumns, networkSortColumns(v.snap), v.prefs.NetworksSort, x)
	if !ok {
		return nil
	}
	return v.setSort(st)
}

// RowAt reports whether line y shows a row, changing nothing
// (ui.LineClicker).
func (v *networksView) RowAt(y int) bool { return tableRowAt(&v.table, y) }

func (v *networksView) Close() {}

func (v *networksView) Update(msg tea.Msg) tea.Cmd {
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

func (v *networksView) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if ok, cmd := v.table.Update(msg); ok {
		return cmd
	}
	// Space moves the selection, so the refused network is recorded as can
	// refuses it.
	var refusedNet network.Summary
	can := func(r components.Row) bool {
		if v.markable(r) {
			return true
		}
		refusedNet = v.shown[r.Key]
		return false
	}
	if ok, refused := markKey(&v.table, msg, can); ok {
		if refused {
			return ui.Error("built-in networks cannot be marked (" + networkName(refusedNet) + ")")
		}
		return nil
	}
	km := keys.Networks
	switch {
	case key.Matches(msg, km.Sort):
		return v.setSort(networkSortColumns(v.snap).next(v.prefs.NetworksSort))
	case key.Matches(msg, km.Reverse):
		return v.setSort(v.prefs.NetworksSort.toggleReverse())
	}
	if key.Matches(msg, km.Prune) {
		return v.confirmPrune()
	}
	if cmd, ok := bulkKey(&v.table, msg, bulkAction{km.Delete, v.confirmBulkDelete}); ok {
		return cmd
	}
	n, ok := v.selected()
	if !ok {
		return nil
	}
	switch {
	case key.Matches(msg, km.Containers):
		return v.showContainers(n)
	case key.Matches(msg, km.Delete):
		return v.confirmDelete(n)
	case key.Matches(msg, km.Inspect):
		return v.inspect(n)
	}
	return nil
}

// bulkTargets returns the networks of marked, the listed marked rows, that
// a bulk delete removes, as of the current snapshot and in the view's
// order, and how many it leaves out because docker.ValidateNetworkID
// rejects their ID. Built-in networks, which cannot be marked, are never
// among them; a row missing from shown is left out rather than acted on
// from stale data.
func (v *networksView) bulkTargets(marked []components.Row) (targets []network.Summary, invalid int) {
	for _, r := range marked {
		n, ok := v.shown[r.Key]
		switch {
		case !ok || isBuiltinNetwork(n):
		case docker.ValidateNetworkID(n.ID) != nil:
			invalid++
		default:
			targets = append(targets, n)
		}
	}
	return targets, invalid
}

// confirmBulkDelete asks once before removing the listed marked networks
// (spec "Bulk delete networks"). The dialog lists them (see bulkBody) and
// names those with containers attached: the engine refuses to remove a
// network while a running container is attached, and a network attached
// only to stopped containers is removed, leaving them unable to start
// until reconnected. Confirmed, they are removed one by one by ID without
// force (see removeNetwork), under networkPruneTimeout.
func (v *networksView) confirmBulkDelete(marked []components.Row) tea.Cmd {
	targets, invalid := v.bulkTargets(marked)
	if len(targets) == 0 {
		return ui.Error("delete: none of the marked networks can be removed")
	}
	lines := make([]string, len(targets))
	var running, stopped []string
	for i, n := range targets {
		name := networkName(n)
		lines[i] = "  " + name + "  " + docker.SanitizeText(n.Driver)
		switch users := v.snap.NetworkUsers(n.ID); {
		case len(users) == 0:
		case slices.ContainsFunc(users, func(c container.Summary) bool { return isActive(c.State) }):
			running = append(running, name)
		default:
			stopped = append(stopped, name)
		}
	}
	var notes []string
	switch len(running) {
	case 0:
	case 1:
		notes = append(notes, running[0]+" has a running container attached; the engine will refuse to remove it.")
	default:
		notes = append(notes, fmt.Sprintf("%d have running containers attached; the engine will refuse to remove them: %s.", len(running), listNames(running)))
	}
	switch len(stopped) {
	case 0:
	case 1:
		notes = append(notes, stopped[0]+" is attached to stopped containers only; they will not start until reconnected.")
	default:
		notes = append(notes, fmt.Sprintf("%d are attached to stopped containers only, which will not start until reconnected: %s.", len(stopped), listNames(stopped)))
	}
	if invalid > 0 {
		notes = append(notes, fmt.Sprintf("(%s with invalid IDs skipped)", plural(invalid, "network", "networks")))
	}
	body := bulkDialogBody(notes, lines)
	what := plural(len(targets), "network", "networks")
	return ui.Confirm("Delete "+what+"?", body,
		ui.Track("deleting "+what, v.st.ActionWith("delete "+what, networkPruneTimeout,
			func(ctx context.Context, svc docker.Service) (string, error) {
				return removeNetworks(ctx, svc, targets)
			})))
}

// Detail describes the selected network for the detail pane (ui.Detailer):
// its short ID, driver, scope and whether it is internal, a SUBNET and a
// GATEWAY field for each of its IPAM configurations, and the containers
// attached to it, by name, each with its state glyph.
func (v *networksView) Detail() (string, []components.DetailSection, bool) {
	n, ok := v.selected()
	if !ok {
		return "", nil, false
	}
	internal := "no"
	if n.Internal {
		internal = "yes"
	}
	fields := []components.DetailField{
		field("ID", store.ShortID(n.ID)),
		field("DRIVER", n.Driver),
		field("SCOPE", n.Scope),
		field("INTERNAL", internal),
	}
	fields = append(fields, ipamFields(n.IPAM.Config)...)
	return networkName(n), []components.DetailSection{
		{Title: "Network", Fields: fields},
		{Title: "Attached", Fields: []components.DetailField{{Values: containerValues(v.snap.NetworkUsers(n.ID))}}},
	}, true
}

// ipamFields returns a SUBNET and a GATEWAY field for each IPAM
// configuration, in the engine's order, "-" standing for a part that is not
// set; a configuration with neither is left out. With none left, a single
// SUBNET field shows "-".
func ipamFields(cfgs []network.IPAMConfig) []components.DetailField {
	var fields []components.DetailField
	for _, c := range cfgs {
		if !c.Subnet.IsValid() && !c.Gateway.IsValid() {
			continue
		}
		var subnet, gateway string
		if c.Subnet.IsValid() {
			subnet = c.Subnet.String()
		}
		if c.Gateway.IsValid() {
			gateway = c.Gateway.String()
		}
		fields = append(fields, field("SUBNET", subnet), field("GATEWAY", gateway))
	}
	if len(fields) == 0 {
		return []components.DetailField{field("SUBNET")}
	}
	return fields
}

// selected returns the selected network as of the current snapshot.
func (v *networksView) selected() (network.Summary, bool) {
	r, ok := v.table.Selected()
	if !ok {
		return network.Summary{}, false
	}
	n, ok := v.shown[r.Key]
	return n, ok
}

// setSort makes st the networks order of the session, shows it, and saves
// it.
func (v *networksView) setSort(st sortState) tea.Cmd {
	v.prefs.NetworksSort = st
	v.applySort()
	return v.prefs.save()
}

// applySort shows the session's networks order: the marker on the sorted
// column's title, and the rows in that order, keeping the selection and the
// marks. SetColumns drops the rows, so refresh must follow.
func (v *networksView) applySort() {
	v.table.SetColumns(networkSortColumns(v.snap).titleWith(networkColumns, v.prefs.NetworksSort))
	v.refresh()
}

// refresh rebuilds the rows from the snapshot in the session's order. Rows
// are keyed by network ID, which the engine never reuses, so the selection
// follows a network across snapshots and never moves to a network
// recreated under the same name. A network without an ID cannot be
// addressed and is not listed. Every network is listed, so marks are kept
// for the listed networks that can be marked and dropped for the others.
func (v *networksView) refresh() {
	nets := v.snap.Networks()
	sortRows(nets, networkSortColumns(v.snap), v.prefs.NetworksSort, compareNetworks)
	v.shown = make(map[string]network.Summary, len(nets))
	rows := make([]components.Row, 0, len(nets))
	for _, n := range nets {
		if _, dup := v.shown[n.ID]; dup || n.ID == "" {
			continue
		}
		v.shown[n.ID] = n
		users := v.snap.NetworkUseCount(n.ID)
		tone := components.ToneDefault
		if users == 0 {
			tone = components.ToneDim
		}
		rows = append(rows, components.Row{Key: n.ID, Tone: tone, Cells: []string{
			networkName(n),
			docker.SanitizeText(n.Driver),
			docker.SanitizeText(n.Scope),
			networkSubnet(n),
			fmt.Sprint(users),
		}})
	}
	markable := make(map[string]struct{}, len(v.shown))
	for id, n := range v.shown {
		if !isBuiltinNetwork(n) {
			markable[id] = struct{}{}
		}
	}
	keepMarksIn(&v.table, v.snap, markable)
	if v.snap.Loaded() {
		v.table.SetEmptyText("No networks.")
	} else {
		v.table.SetEmptyText("Loading networks…")
	}
	v.table.SetRows(rows)
}

// networkName returns the network's name, safe to display, or its short
// ID if it has no name.
func networkName(n network.Summary) string {
	if n.Name != "" {
		return docker.SanitizeText(n.Name)
	}
	return docker.SanitizeText(store.ShortID(n.ID))
}

// errNetworkGone reports that a network no longer exists.
var errNetworkGone = errors.New("network no longer exists")

// removeNetwork removes the network by ID, without force: the engine
// refuses to remove a network a running container is attached to. Network
// IDs are never reused, so unlike volumes no identity check is needed. An
// ID that docker.ValidateNetworkID rejects is refused without a request,
// whatever the Service implementation. It returns errNetworkGone (wrapped)
// if the network does not exist any more.
func removeNetwork(ctx context.Context, svc docker.Service, n network.Summary) error {
	if err := docker.ValidateNetworkID(n.ID); err != nil {
		return err
	}
	err := svc.NetworkRemove(ctx, n.ID)
	if docker.IsNotFound(err) {
		return fmt.Errorf("%w: %w", errNetworkGone, err)
	}
	return err
}

// confirmDelete asks before removing the network. Built-in networks are
// refused without a request. When containers are attached, the
// confirmation names them and says what the engine will do: it refuses
// removal while a running container is attached, and otherwise removes the
// network, leaving the stopped containers unable to start until they are
// reconnected.
func (v *networksView) confirmDelete(n network.Summary) tea.Cmd {
	name := networkName(n)
	if isBuiltinNetwork(n) {
		return ui.Error("delete: " + name + " is a built-in network and cannot be removed")
	}
	if err := docker.ValidateNetworkID(n.ID); err != nil {
		return ui.Error("delete " + name + ": invalid network ID")
	}
	var body []string
	switch users := v.snap.NetworkUsers(n.ID); {
	case len(users) == 0:
		body = []string{fmt.Sprintf("Network %s (%s driver) will be removed.", name, docker.SanitizeText(n.Driver))}
	case slices.ContainsFunc(users, func(c container.Summary) bool { return isActive(c.State) }):
		body = append(body, fmt.Sprintf("%s is attached to %s;", name, plural(len(users), "container", "containers")),
			"the engine will refuse to remove it while a running one is attached:")
		body = append(body, containerLines(users)...)
	default:
		they := "they"
		if len(users) == 1 {
			they = "it"
		}
		body = append(body, fmt.Sprintf("%s is attached to %s, all stopped:", name, plural(len(users), "container", "containers")))
		body = append(body, containerLines(users)...)
		body = append(body, fmt.Sprintf("The network will be removed and %s will not start until reconnected.", they))
	}
	return ui.Confirm("Delete network "+name+"?", body,
		ui.Track("deleting network "+name, v.st.ActionWith("delete network "+name, 0,
			func(ctx context.Context, svc docker.Service) (string, error) {
				switch err := removeNetwork(ctx, svc, n); {
				case errors.Is(err, errNetworkGone):
					return "already removed", nil
				case err != nil:
					return "", err
				}
				return "", nil
			})))
}

// inspect pushes the inspect view for the network. It inspects by ID, so a
// network recreated under the same name meanwhile is not shown instead.
func (v *networksView) inspect(n network.Summary) tea.Cmd {
	name, id := networkName(n), n.ID
	if err := docker.ValidateNetworkID(id); err != nil {
		return ui.Error("inspect " + name + ": invalid network ID")
	}
	return ui.Push(newInspectView(v.st, name, func(ctx context.Context, svc docker.Service) (json.RawMessage, error) {
		res, err := svc.NetworkInspect(ctx, id)
		return res.Raw, err
	}))
}

// showContainers pushes a containers view listing the containers, running
// or stopped, attached to the network. The predicate captures the
// network's ID and raw name and applies store.AttachedToNetwork, the rule
// behind Snapshot.NetworkUsers, so the drill-down lists exactly the
// containers counted in IN USE: by ID, or by name for an endpoint without
// a NetworkID (a container created but never started). The breadcrumb
// uses the sanitized name.
func (v *networksView) showContainers(n network.Summary) tea.Cmd {
	name, id, raw := networkName(n), n.ID, n.Name
	return ui.Push(NewFilteredContainers(v.st, v.snap, v.prefs, []string{name, "containers"},
		"No containers are attached to "+name+".", func(c container.Summary) bool {
			return store.AttachedToNetwork(c, id, raw)
		}))
}

// confirmPrune previews the networks that are not built-in and that no
// container uses, running or stopped, and asks before removing them.
//
// The engine's own prune removes every network without active endpoints,
// which includes the networks of stopped containers (for example a stopped
// Compose project's default network), so those containers could not start
// again. Instead exactly the previewed networks are removed, one by one by
// ID and without force: one that a container joined meanwhile is refused
// by the engine and reported.
func (v *networksView) confirmPrune() tea.Cmd {
	if !v.snap.Loaded() {
		return ui.Error("prune: networks are still loading")
	}
	var cands []network.Summary
	for id, n := range v.shown {
		if isBuiltinNetwork(n) || v.snap.NetworkUseCount(id) > 0 {
			continue
		}
		cands = append(cands, n)
	}
	if len(cands) == 0 {
		return ui.Success("nothing to prune: every network that is not built-in is in use")
	}
	slices.SortFunc(cands, func(a, b network.Summary) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	what := plural(len(cands), "network", "networks") + " not used by any container, running or stopped, will be removed:"
	body := []string{what}
	for _, n := range cands {
		body = append(body, "  "+networkName(n))
	}
	body = append(body, "Networks used only by stopped containers are kept.")
	return ui.Confirm("Prune unused networks?", body,
		ui.Track("pruning unused networks", v.st.ActionWith("prune unused networks", networkPruneTimeout,
			func(ctx context.Context, svc docker.Service) (string, error) {
				return removeNetworks(ctx, svc, cands)
			})))
}

// networkRemoval removes networks one by one with removeNetwork.
func networkRemoval(svc docker.Service) removal[network.Summary] {
	return removal[network.Summary]{
		name: networkName,
		remove: func(ctx context.Context, n network.Summary) error {
			return removeNetwork(ctx, svc, n)
		},
		gone: errNetworkGone,
		noun: [2]string{"network", "networks"},
	}
}

// removeNetworks removes the given networks one by one (see
// removeNetwork), carrying on past failures, and returns a summary such as
// "2 networks removed, 1 already gone". If any removal failed, or ctx ended
// before all were done, it returns an error summarizing the outcome instead
// (see removal.run).
func removeNetworks(ctx context.Context, svc docker.Service, nets []network.Summary) (string, error) {
	return networkRemoval(svc).run(ctx, nets)
}
