package keys

import (
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

func TestSwitchHelpMatchesSwitchKeys(t *testing.T) {
	g := Global
	var matched []string
	for _, b := range append(g.TabKeys(), g.NextTab, g.PrevTab) {
		matched = append(matched, b.Keys()...)
	}
	if got := g.SwitchHelp.Keys(); !slices.Equal(got, matched) {
		t.Errorf("SwitchHelp keys %q, want the switching keys %q", got, matched)
	}
	if !g.SwitchHelp.Enabled() {
		t.Error("SwitchHelp is disabled, so the help overlay would dim it")
	}
	if !slices.ContainsFunc(g.Bindings(), func(b key.Binding) bool { return b.Help() == g.SwitchHelp.Help() }) {
		t.Error("SwitchHelp is not listed in Bindings")
	}
	for _, b := range append(g.TabKeys(), g.NextTab, g.PrevTab) {
		if b.Help().Key != "" {
			t.Errorf("switch binding %q has help; only SwitchHelp is listed", b.Keys())
		}
	}
}

// TestSwitchKeysReserved fails if a view keymap binds a key the root takes
// for switching resources, which would shadow the view's binding.
func TestSwitchKeysReserved(t *testing.T) {
	maps := map[string][]key.Binding{
		"table":      Table.Bindings(),
		"pager":      Pager.Bindings(),
		"containers": Containers.Bindings(),
		"images":     Images.Bindings(),
		"volumes":    Volumes.Bindings(),
		"projects":   Projects.Bindings(),
		"networks":   Networks.Bindings(),
		"logs":       logsBindings(),
		"global":     {Global.Command, Global.Help, Global.Menu, Global.Mouse, Global.Back, Global.Quit, Global.ForceQuit, Global.Detail},
	}
	for name, bs := range maps {
		for _, b := range bs {
			for _, k := range b.Keys() {
				if slices.Contains(switchKeys, k) {
					t.Errorf("%s binding %q uses the reserved switch key %q", name, b.Help().Key, k)
				}
			}
		}
	}
}

// TestContainersKeysDistinct fails if two bindings the containers view
// answers to share a key: its own actions, the list keys it shares with
// every list view, and the global keys the root takes before it.
func TestContainersKeysDistinct(t *testing.T) {
	bs := slices.Concat(Containers.Bindings(), Table.Bindings(),
		[]key.Binding{Global.Command, Global.Help, Global.Back, Global.Quit, Global.ForceQuit},
		Global.TabKeys(), []key.Binding{Global.NextTab, Global.PrevTab})
	owner := map[string]string{}
	for _, b := range bs {
		for _, k := range b.Keys() {
			if prev, ok := owner[k]; ok {
				t.Errorf("key %q is bound by both %q and %q", k, prev, b.Help().Desc)
				continue
			}
			owner[k] = b.Help().Desc
		}
	}
	for _, want := range []struct {
		name string
		b    key.Binding
		key  string
	}{
		{"Stats", Containers.Stats, "t"},
		{"Sort", Containers.Sort, "o"},
		{"Pause", Containers.Pause, "p"},
		{"Prune", Containers.Prune, "P"},
	} {
		if !slices.Equal(want.b.Keys(), []string{want.key}) || want.b.Help().Key != want.key {
			t.Errorf("%s binding = keys %q help %q, want %s", want.name, want.b.Keys(), want.b.Help().Key, want.key)
		}
	}
}

// TestProjectsKeysDistinct fails if two bindings the projects view answers
// to share a key, and checks the keys of its project actions, which match
// the single-container s and r.
func TestProjectsKeysDistinct(t *testing.T) {
	bs := slices.Concat(Projects.Bindings(), Table.Bindings(),
		[]key.Binding{Global.Command, Global.Help, Global.Back, Global.Quit, Global.ForceQuit},
		Global.TabKeys(), []key.Binding{Global.NextTab, Global.PrevTab})
	owner := map[string]string{}
	for _, b := range bs {
		for _, k := range b.Keys() {
			if prev, ok := owner[k]; ok {
				t.Errorf("key %q is bound by both %q and %q", k, prev, b.Help().Desc)
				continue
			}
			owner[k] = b.Help().Desc
		}
	}
	for name, want := range map[string]struct {
		b   key.Binding
		key string
	}{
		"StartStop": {Projects.StartStop, Containers.StartStop.Help().Key},
		"Restart":   {Projects.Restart, Containers.Restart.Help().Key},
	} {
		if !slices.Equal(want.b.Keys(), []string{want.key}) || want.b.Help().Key != want.key {
			t.Errorf("%s binding = keys %q help %q, want %s", name, want.b.Keys(), want.b.Help().Key, want.key)
		}
	}
}

// TestContainersBindingsListPauseAndPrune fails if p or P is bound but left
// out of Bindings, which would hide it from the footer and help.
func TestContainersBindingsListPauseAndPrune(t *testing.T) {
	var listed []string
	for _, b := range Containers.Bindings() {
		listed = append(listed, b.Keys()...)
	}
	for _, k := range []string{"p", "P"} {
		if !slices.Contains(listed, k) {
			t.Errorf("containers Bindings() does not list %q", k)
		}
	}
}

// TestFiveTabKeys fails if a number key is missing for one of the five
// resources, or if a tab key is not reserved from the views.
func TestFiveTabKeys(t *testing.T) {
	tabs := Global.TabKeys()
	want := []string{"1", "2", "3", "4", "5"}
	if len(tabs) != len(want) {
		t.Fatalf("TabKeys() has %d bindings, want %d", len(tabs), len(want))
	}
	for i, b := range tabs {
		if !slices.Equal(b.Keys(), []string{want[i]}) {
			t.Errorf("TabKeys()[%d] keys %q, want %q", i, b.Keys(), want[i])
		}
		if !slices.Contains(switchKeys, want[i]) {
			t.Errorf("tab key %q is not reserved in switchKeys", want[i])
		}
	}
	if got := Global.SwitchHelp.Help().Key; got != "1-5/tab" {
		t.Errorf("SwitchHelp help key %q, want %q", got, "1-5/tab")
	}
}

// TestNetworksKeysDistinct fails if two bindings the networks view answers
// to share a key, and checks that its actions use the keys the other list
// views use for the same actions.
func TestNetworksKeysDistinct(t *testing.T) {
	bs := slices.Concat(Networks.Bindings(), Table.Bindings(),
		[]key.Binding{Global.Command, Global.Help, Global.Back, Global.Quit, Global.ForceQuit},
		Global.TabKeys(), []key.Binding{Global.NextTab, Global.PrevTab})
	owner := map[string]string{}
	for _, b := range bs {
		for _, k := range b.Keys() {
			if prev, ok := owner[k]; ok {
				t.Errorf("key %q is bound by both %q and %q", k, prev, b.Help().Desc)
				continue
			}
			owner[k] = b.Help().Desc
		}
	}
	for name, want := range map[string]struct {
		b, like key.Binding
	}{
		"Containers": {Networks.Containers, Volumes.Containers},
		"Inspect":    {Networks.Inspect, Volumes.Inspect},
		"Delete":     {Networks.Delete, Volumes.Delete},
		"Prune":      {Networks.Prune, Volumes.Prune},
	} {
		if !slices.Equal(want.b.Keys(), want.like.Keys()) {
			t.Errorf("Networks.%s keys %q, want %q as in the volumes view", name, want.b.Keys(), want.like.Keys())
		}
	}
}

// TestMarkKeys pins the marking keys to what bubbletea v2 reports for a
// space bar and a Ctrl+A press, so a library change that renames the space
// key ("space" against " ") fails here rather than silently disabling
// marking.
func TestMarkKeys(t *testing.T) {
	space := tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	if got := space.String(); got != "space" {
		t.Errorf("space key press reports %q, want %q", got, "space")
	}
	if !key.Matches(space, Mark) {
		t.Errorf("space key press %q does not match Mark (keys %q)", space.String(), Mark.Keys())
	}
	if key.Matches(space, MarkAll) {
		t.Error("space key press matches MarkAll")
	}
	ctrlA := tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}
	if !key.Matches(ctrlA, MarkAll) {
		t.Errorf("ctrl+a key press %q does not match MarkAll (keys %q)", ctrlA.String(), MarkAll.Keys())
	}
	if key.Matches(ctrlA, Mark) {
		t.Error("ctrl+a key press matches Mark")
	}
	// A plain a is the containers and images all toggle, never mark all.
	if key.Matches(tea.KeyPressMsg{Code: 'a', Text: "a"}, MarkAll) {
		t.Error("a key press matches MarkAll")
	}
	for name, want := range map[string]struct {
		b         key.Binding
		key, desc string
	}{
		"Mark":    {Mark, "space", "mark"},
		"MarkAll": {MarkAll, "ctrl+a", "mark all"},
	} {
		if !slices.Equal(want.b.Keys(), []string{want.key}) || want.b.Help().Key != want.key || want.b.Help().Desc != want.desc {
			t.Errorf("%s = keys %q help %q %q, want %q %q", name, want.b.Keys(), want.b.Help().Key, want.b.Help().Desc, want.key, want.desc)
		}
		if !want.b.Enabled() {
			t.Errorf("%s is disabled, so the help overlay would dim it", name)
		}
	}
}

// TestMarkKeysDistinct fails if a marking key is also bound by a view that
// supports marking, by the list keys, by the global keys or by the reserved
// resource-switching keys, any of which would take the key first or be
// shadowed by it.
func TestMarkKeysDistinct(t *testing.T) {
	others := map[string][]key.Binding{
		"containers": Containers.Bindings(),
		"images":     Images.Bindings(),
		"volumes":    Volumes.Bindings(),
		"networks":   Networks.Bindings(),
		"table":      Table.Bindings(),
		"global":     {Global.Command, Global.Help, Global.Menu, Global.Mouse, Global.Back, Global.Quit, Global.ForceQuit, Global.Detail},
		"switching":  slices.Concat(Global.TabKeys(), []key.Binding{Global.NextTab, Global.PrevTab}),
	}
	for _, m := range []key.Binding{Mark, MarkAll} {
		for _, k := range m.Keys() {
			if slices.Contains(switchKeys, k) {
				t.Errorf("marking key %q is a reserved switch key", k)
			}
			for name, bs := range others {
				for _, b := range bs {
					if slices.Contains(b.Keys(), k) {
						t.Errorf("marking key %q is also bound by %s binding %q", k, name, b.Help().Desc)
					}
				}
			}
		}
	}
	if slices.ContainsFunc(Mark.Keys(), func(k string) bool { return slices.Contains(MarkAll.Keys(), k) }) {
		t.Error("Mark and MarkAll share a key")
	}
}

// logsBindings returns every binding of the logs view, in help order.
func logsBindings() []key.Binding {
	return []key.Binding{Logs.Follow, Logs.Search, Logs.Next, Logs.Prev, Logs.MatchesOnly, Logs.Wrap, Logs.Timestamps, Logs.Reopen}
}

// TestLogsKeysDistinct fails if two keys the logs view answers to share a
// key: its own keys, the pager's scrolling keys and the global keys the root
// takes before the view sees them.
func TestLogsKeysDistinct(t *testing.T) {
	want := map[string]string{"n": "next match", "N": "previous match", "f": "matches only", "w": "wrap", "t": "timestamps"}
	for k, desc := range want {
		var found bool
		for _, b := range logsBindings() {
			if slices.Equal(b.Keys(), []string{k}) && b.Help().Key == k && b.Help().Desc == desc {
				found = true
			}
		}
		if !found {
			t.Errorf("no logs binding with key %q and help %q", k, desc)
		}
	}
	bs := slices.Concat(logsBindings(), Pager.Bindings(), Global.Bindings(), []key.Binding{Global.Detail})
	seen := map[string]string{}
	for _, b := range bs {
		for _, k := range b.Keys() {
			if slices.Contains(switchKeys, k) {
				continue // checked by TestSwitchKeysReserved
			}
			// Follow and Bottom share G and end by design: the logs view
			// reports Follow in place of Bottom.
			if prev, ok := seen[k]; ok && k != "G" && k != "end" {
				t.Errorf("key %q is bound by both %q and %q", k, prev, b.Help().Desc)
			}
			seen[k] = b.Help().Desc
		}
	}
}

// TestKindOf pins the help overlay's grouping of every binding a view can
// report, so a new or rebound key that lands in the wrong section fails
// here. LogsMap has no Bindings method, so its bindings and the marking keys
// are listed explicitly.
func TestKindOf(t *testing.T) {
	const (
		A = KindAction
		T = KindToggle
		N = KindNavigation
	)
	cases := []struct {
		name string
		bs   []key.Binding
		want []Kind
	}{
		{"global", Global.Bindings(), []Kind{A, A, A, A, A, A, A, A}},
		{"table", Table.Bindings(), []Kind{N, N, N, N, N, N, A}},
		{"pager", Pager.Bindings(), []Kind{N, N, N, N, N, N, N, N}},
		{"containers", Containers.Bindings(), []Kind{A, A, A, A, A, A, A, T, A, T, T, T}},
		{"images", Images.Bindings(), []Kind{A, A, A, A, A, A, T, T, T}},
		{"volumes", Volumes.Bindings(), []Kind{A, A, A, A, A, T, T}},
		{"networks", Networks.Bindings(), []Kind{A, A, A, A, T, T}},
		{"projects", Projects.Bindings(), []Kind{A, A, A, T, T}},
		{"logs", logsBindings(), []Kind{T, A, A, A, T, T, T, A}},
		{"marking", []key.Binding{Mark, MarkAll}, []Kind{A, A}},
		{"detail", []key.Binding{Global.Detail}, []Kind{T}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if len(c.bs) != len(c.want) {
				t.Fatalf("%d bindings, want %d: a binding was added or removed, so classify it here", len(c.bs), len(c.want))
			}
			for i, b := range c.bs {
				if got := KindOf(b); got != c.want[i] {
					t.Errorf("KindOf(%q %q) = %v, want %v", b.Keys(), b.Help().Desc, got, c.want[i])
				}
			}
		})
	}
}

// TestKindOfIgnoresHelpAndEnabled fails if a view's relabeled or disabled
// copy of a binding is grouped differently from the original.
func TestKindOfIgnoresHelpAndEnabled(t *testing.T) {
	bs := slices.Concat(Global.Bindings(), Table.Bindings(), Pager.Bindings(),
		Containers.Bindings(), Images.Bindings(), Volumes.Bindings(),
		Networks.Bindings(), Projects.Bindings(),
		append(logsBindings(), Mark, MarkAll, Global.Detail))
	for _, b := range bs {
		c := b
		// The G/end overlap is resolved by the help description, which no
		// view relabels (TestKindOfFollowBottomOverlap), so relabel only
		// the help key there.
		desc := "something else"
		if slices.Equal(b.Keys(), Logs.Follow.Keys()) {
			desc = b.Help().Desc
		}
		c.SetHelp("relabeled", desc)
		c.SetEnabled(false)
		if got, want := KindOf(c), KindOf(b); got != want {
			t.Errorf("KindOf(disabled, relabeled %q) = %v, want %v as the original", b.Keys(), got, want)
		}
	}
}

// TestKindOfNoKeys fails if a binding without keys is not an action.
func TestKindOfNoKeys(t *testing.T) {
	if got := KindOf(key.NewBinding(key.WithHelp("x", "y"))); got != KindAction {
		t.Errorf("KindOf(no keys) = %v, want %v", got, KindAction)
	}
}

// TestActionKeysDistinctFromKinds fails if an action binding has the exact
// key list of a toggle or navigation binding, which KindOf would then
// misfile. The one documented overlap is Logs.Follow (a toggle) and
// Table.Bottom (navigation), which no view reports together.
func TestActionKeysDistinctFromKinds(t *testing.T) {
	actions := slices.Concat(Global.Bindings(), []key.Binding{Table.Filter},
		Containers.Bindings(), Images.Bindings(), Volumes.Bindings(),
		Networks.Bindings(), Projects.Bindings(),
		[]key.Binding{Logs.Search, Logs.Next, Logs.Prev, Logs.Reopen, Mark, MarkAll})
	kinds := slices.Concat(toggleBindings(), navigationBindings())
	// Skip the toggles themselves (Containers and Images report them among
	// their bindings) by identity, not by KindOf: an action rebound onto a
	// toggle's or navigation binding's keys would be misfiled by KindOf, so
	// KindOf cannot be what decides which bindings to check.
	isListed := func(b key.Binding) bool {
		return slices.ContainsFunc(kinds, func(o key.Binding) bool {
			return slices.Equal(b.Keys(), o.Keys()) && b.Help() == o.Help()
		})
	}
	for _, a := range actions {
		if isListed(a) {
			continue
		}
		for _, o := range kinds {
			if slices.Equal(a.Keys(), o.Keys()) {
				t.Errorf("action %q %q has the keys of %q %q", a.Keys(), a.Help().Desc, o.Keys(), o.Help().Desc)
			}
		}
	}
	for _, tg := range toggleBindings() {
		for _, n := range navigationBindings() {
			documented := tg.Help() == Logs.Follow.Help() && n.Help() == Table.Bottom.Help()
			if slices.Equal(tg.Keys(), n.Keys()) && !documented {
				t.Errorf("toggle %q and navigation %q share keys %q; only Logs.Follow and Table.Bottom may", tg.Help().Desc, n.Help().Desc, tg.Keys())
			}
		}
	}
	if !slices.Equal(Logs.Follow.Keys(), Table.Bottom.Keys()) {
		t.Errorf("Logs.Follow keys %q no longer equal Table.Bottom's %q: update KindOf's doc comment", Logs.Follow.Keys(), Table.Bottom.Keys())
	}
}

// TestListNavigation pins the list navigation keys and their order.
func TestListNavigation(t *testing.T) {
	want := []key.Binding{Table.Up, Table.Down, Table.Top, Table.Bottom, Table.PageUp, Table.PageDown}
	got := ListNavigation()
	if len(got) != len(want) {
		t.Fatalf("ListNavigation() has %d bindings, want %d", len(got), len(want))
	}
	for i := range want {
		if !slices.Equal(got[i].Keys(), want[i].Keys()) || got[i].Help() != want[i].Help() {
			t.Errorf("ListNavigation()[%d] = %q %v, want %q %v", i, got[i].Keys(), got[i].Help(), want[i].Keys(), want[i].Help())
		}
		if KindOf(got[i]) != KindNavigation {
			t.Errorf("ListNavigation()[%d] %q is %v, want navigation", i, got[i].Keys(), KindOf(got[i]))
		}
	}
	// The returned slice is the caller's: changing it must not change the
	// next call's result.
	got[0] = key.Binding{}
	if !slices.Equal(ListNavigation()[0].Keys(), Table.Up.Keys()) {
		t.Error("ListNavigation shares its backing array between calls")
	}
}

// TestKindOfFollowBottomOverlap pins how KindOf tells Logs.Follow from
// Table.Bottom, which share their keys: by the help description.
func TestKindOfFollowBottomOverlap(t *testing.T) {
	if got := Logs.Follow.Help().Desc; got != "follow" {
		t.Errorf("Logs.Follow help desc %q, want %q: KindOf tells it from Bottom by it", got, "follow")
	}
	if got := Table.Bottom.Help().Desc; got != "bottom" {
		t.Errorf("Table.Bottom help desc %q, want %q", got, "bottom")
	}
	for name, c := range map[string]struct {
		b    key.Binding
		want Kind
	}{
		"Logs.Follow":  {Logs.Follow, KindToggle},
		"Table.Bottom": {Table.Bottom, KindNavigation},
		"Pager.Bottom": {Pager.Bottom, KindNavigation},
	} {
		if got := KindOf(c.b); got != c.want {
			t.Errorf("KindOf(%s) = %v, want %v", name, got, c.want)
		}
	}
	// The accepted limitation: on the overlap, the description decides, so
	// relabeling either binding's description would move it.
	follow, bottom := Logs.Follow, Table.Bottom
	follow.SetHelp("G", "x")
	bottom.SetHelp("G", "follow")
	if got := KindOf(follow); got != KindNavigation {
		t.Errorf("KindOf(Follow relabeled x) = %v, want navigation", got)
	}
	if got := KindOf(bottom); got != KindToggle {
		t.Errorf("KindOf(Bottom relabeled follow) = %v, want toggle", got)
	}
}

// fieldBindings returns every key.Binding field of the keymap struct m,
// keyed by field name, so a binding a keymap holds but leaves out of its
// Bindings method is still checked. Keymaps hold only exported key.Binding
// fields; any other field (unexported, a pointer, a slice, an embedded
// struct) fails the test rather than hide a binding from it.
func fieldBindings(t *testing.T, m any) map[string]key.Binding {
	t.Helper()
	v := reflect.ValueOf(m)
	if v.Kind() != reflect.Struct {
		t.Fatalf("fieldBindings(%T): not a struct", m)
	}
	bt := reflect.TypeFor[key.Binding]()
	out := map[string]key.Binding{}
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.Type != bt || !f.IsExported() || f.Anonymous {
			t.Fatalf("fieldBindings(%T): field %s (%s) is not an exported key.Binding; teach fieldBindings to read it", m, f.Name, f.Type)
		}
		out[f.Name] = v.Field(i).Interface().(key.Binding)
	}
	if len(out) == 0 {
		t.Fatalf("fieldBindings(%T): no key.Binding fields", m)
	}
	return out
}

// TestDetailKeyReserved fails if any key the root takes to toggle the detail
// pane is also bound by a view keymap, by the marking keys or by another
// global binding: the root matches it before a list view sees it, so such a
// binding would be shadowed there. Every binding field of every keymap is
// checked, not only those listed by a Bindings method.
func TestDetailKeyReserved(t *testing.T) {
	d := Global.Detail
	if !slices.Equal(d.Keys(), []string{"v"}) || d.Help().Key != "v" || d.Help().Desc != "details" {
		t.Errorf("Global.Detail = keys %q help %q %q, want \"v\" \"v\" \"details\"", d.Keys(), d.Help().Key, d.Help().Desc)
	}
	if !d.Enabled() {
		t.Error("Global.Detail is disabled, so the help overlay would dim it")
	}
	if got := KindOf(d); got != KindToggle {
		t.Errorf("KindOf(Global.Detail) = %v, want toggle: the help overlay lists it under Toggles", got)
	}
	if slices.ContainsFunc(Global.Bindings(), func(b key.Binding) bool { return slices.Equal(b.Keys(), d.Keys()) }) {
		t.Error("Global.Detail is listed in Global.Bindings, so the footer would show it")
	}

	maps := map[string]any{
		"table":      Table,
		"pager":      Pager,
		"containers": Containers,
		"images":     Images,
		"volumes":    Volumes,
		"networks":   Networks,
		"projects":   Projects,
		"logs":       Logs,
	}
	others := map[string]key.Binding{"Mark": Mark, "MarkAll": MarkAll}
	for name, m := range maps {
		for field, b := range fieldBindings(t, m) {
			others[name+"."+field] = b
		}
	}
	for field, b := range fieldBindings(t, Global) {
		if field != "Detail" {
			others["global."+field] = b
		}
	}
	for _, k := range d.Keys() {
		if slices.Contains(switchKeys, k) {
			t.Errorf("detail key %q is a reserved switch key", k)
		}
		for name, b := range others {
			if slices.Contains(b.Keys(), k) {
				t.Errorf("detail key %q is also bound by %s (%q %q)", k, name, b.Help().Key, b.Help().Desc)
			}
		}
	}
}

// TestMouseKeyReserved fails if any key the root takes to toggle the mouse
// is also bound by a view keymap, by the marking keys or by another global
// binding: the root matches it before the top view sees it, so such a
// binding would be shadowed. Every binding field of every keymap is checked,
// not only those listed by a Bindings method. It also pins the binding
// itself and its place in Global.Bindings: the order is Help, Menu, Mouse.
func TestMouseKeyReserved(t *testing.T) {
	mk := Global.Mouse
	if !slices.Equal(mk.Keys(), []string{"m"}) || mk.Help().Key != "m" || mk.Help().Desc != "mouse" {
		t.Errorf("Global.Mouse = keys %q help %q %q, want \"m\" \"m\" \"mouse\"", mk.Keys(), mk.Help().Key, mk.Help().Desc)
	}
	if !mk.Enabled() {
		t.Error("Global.Mouse is disabled, so the help overlay would dim it")
	}
	bs := Global.Bindings()
	i := slices.IndexFunc(bs, func(b key.Binding) bool { return b.Help() == Global.Help.Help() })
	if i < 0 || i+2 >= len(bs) ||
		!slices.Equal(bs[i+1].Keys(), Global.Menu.Keys()) || bs[i+1].Help() != Global.Menu.Help() ||
		!slices.Equal(bs[i+2].Keys(), mk.Keys()) || bs[i+2].Help() != mk.Help() {
		t.Errorf("Global.Bindings() does not list Help, Menu, Mouse in that order")
	}

	maps := map[string]any{
		"table":      Table,
		"pager":      Pager,
		"containers": Containers,
		"images":     Images,
		"volumes":    Volumes,
		"networks":   Networks,
		"projects":   Projects,
		"logs":       Logs,
	}
	others := map[string]key.Binding{"Mark": Mark, "MarkAll": MarkAll}
	for name, m := range maps {
		for field, b := range fieldBindings(t, m) {
			others[name+"."+field] = b
		}
	}
	for field, b := range fieldBindings(t, Global) {
		if field != "Mouse" {
			others["global."+field] = b
		}
	}
	for _, k := range mk.Keys() {
		if slices.Contains(switchKeys, k) {
			t.Errorf("mouse key %q is a reserved switch key", k)
		}
		for name, b := range others {
			if slices.Contains(b.Keys(), k) {
				t.Errorf("mouse key %q is also bound by %s (%q %q)", k, name, b.Help().Key, b.Help().Desc)
			}
		}
	}
}

// TestMenuKeyReserved fails if any key the root takes to open the action
// menu is also bound by a view keymap, by the marking keys, by the run form
// or by another global binding: the root matches it before the top view sees
// it, so such a binding would be shadowed. Every binding field of every
// keymap is checked, not only those listed by a Bindings method. It also
// pins the binding itself and its place in Global.Bindings.
func TestMenuKeyReserved(t *testing.T) {
	mk := Global.Menu
	if !slices.Equal(mk.Keys(), []string{"."}) || mk.Help().Key != "." || mk.Help().Desc != "actions" {
		t.Errorf("Global.Menu = keys %q help %q %q, want \".\" \".\" \"actions\"", mk.Keys(), mk.Help().Key, mk.Help().Desc)
	}
	if !mk.Enabled() {
		t.Error("Global.Menu is disabled, so the help overlay would dim it")
	}
	bs := Global.Bindings()
	i := slices.IndexFunc(bs, func(b key.Binding) bool { return b.Help() == Global.Help.Help() })
	if i < 0 || i+1 >= len(bs) || !slices.Equal(bs[i+1].Keys(), mk.Keys()) || bs[i+1].Help() != mk.Help() {
		t.Errorf("Global.Bindings() does not list Global.Menu right after Help")
	}

	maps := map[string]any{
		"table":      Table,
		"pager":      Pager,
		"containers": Containers,
		"images":     Images,
		"volumes":    Volumes,
		"networks":   Networks,
		"projects":   Projects,
		"logs":       Logs,
		"runform":    RunForm,
	}
	others := map[string]key.Binding{"Mark": Mark, "MarkAll": MarkAll}
	for name, m := range maps {
		for field, b := range fieldBindings(t, m) {
			others[name+"."+field] = b
		}
	}
	for field, b := range fieldBindings(t, Global) {
		if field != "Menu" {
			others["global."+field] = b
		}
	}
	for _, k := range mk.Keys() {
		if slices.Contains(switchKeys, k) {
			t.Errorf("menu key %q is a reserved switch key", k)
		}
		for name, b := range others {
			if slices.Contains(b.Keys(), k) {
				t.Errorf("menu key %q is also bound by %s (%q %q)", k, name, b.Help().Key, b.Help().Desc)
			}
		}
	}
}

// TestRunFormKeys pins the run form's keys and help texts, and checks that
// no two of its bindings share a key. The form is input-focused, so the root
// hands it every key: its keys may overlap the reserved switch keys, but not
// each other.
func TestRunFormKeys(t *testing.T) {
	for name, want := range map[string]struct {
		b    key.Binding
		keys []string
		desc string
	}{
		"Submit":    {RunForm.Submit, []string{"enter"}, "run"},
		"Next":      {RunForm.Next, []string{"tab", "down"}, "next field"},
		"Prev":      {RunForm.Prev, []string{"shift+tab", "up"}, "previous field"},
		"Cancel":    {RunForm.Cancel, []string{"esc"}, "cancel"},
		"CycleNext": {RunForm.CycleNext, []string{"space", "right"}, "next value"},
		"CyclePrev": {RunForm.CyclePrev, []string{"left"}, "previous value"},
	} {
		if !slices.Equal(want.b.Keys(), want.keys) || want.b.Help().Desc != want.desc {
			t.Errorf("RunForm.%s = keys %q desc %q, want %q %q", name, want.b.Keys(), want.b.Help().Desc, want.keys, want.desc)
		}
		if !want.b.Enabled() || want.b.Help().Key == "" {
			t.Errorf("RunForm.%s is disabled or has no help key", name)
		}
	}
	if n := len(RunForm.Bindings()); n != 6 {
		t.Errorf("RunForm.Bindings() has %d bindings, want 6", n)
	}
	// Apart from space, no form key may be printable: the text fields must
	// type every other character, including the global keys : ? m q v.
	owner := map[string]string{}
	for _, b := range RunForm.Bindings() {
		for _, k := range b.Keys() {
			if prev, ok := owner[k]; ok {
				t.Errorf("run form key %q is bound by both %q and %q", k, prev, b.Help().Desc)
			}
			owner[k] = b.Help().Desc
			if k != "space" && utf8.RuneCountInString(k) == 1 {
				t.Errorf("run form key %q is a printable character a text field must type", k)
			}
		}
	}
}

// TestImagesRunKey pins the images view's run binding and checks that it
// is an action listed after inspect.
func TestImagesRunKey(t *testing.T) {
	r := Images.Run
	if !slices.Equal(r.Keys(), []string{"r"}) || r.Help().Key != "r" || r.Help().Desc != "run" || !r.Enabled() {
		t.Errorf("Images.Run = keys %q help %q %q, want \"r\" \"r\" \"run\"", r.Keys(), r.Help().Key, r.Help().Desc)
	}
	if got := KindOf(r); got != KindAction {
		t.Errorf("KindOf(Images.Run) = %v, want action", got)
	}
	bs := Images.Bindings()
	i := slices.IndexFunc(bs, func(b key.Binding) bool { return b.Help() == Images.Inspect.Help() })
	if i < 0 || i+1 >= len(bs) || bs[i+1].Help() != r.Help() {
		t.Error("Images.Bindings() does not list Run right after Inspect")
	}
}

// Reverse (O) is a toggle in the containers view, grouped with Sort, so help
// lists it under Toggles and the action menu offers it.
func TestContainersReverseIsToggle(t *testing.T) {
	if got := KindOf(Containers.Reverse); got != KindToggle {
		t.Errorf("KindOf(Reverse) = %v, want KindToggle", got)
	}
	if got := Containers.Reverse.Keys(); !slices.Equal(got, []string{"O"}) {
		t.Errorf("Reverse keys %q, want [O]", got)
	}
	if got := Containers.Reverse.Help().Desc; got != "reverse" {
		t.Errorf("Reverse help %q, want reverse", got)
	}
}

// TestSortKeysShared fails if a list view's sort keys differ from the
// containers view's, which every list view must answer to alike, or if their
// help text is not what the views start from.
func TestSortKeysShared(t *testing.T) {
	for name, b := range map[string]key.Binding{
		"Images": Images.Sort, "Volumes": Volumes.Sort, "Networks": Networks.Sort, "Projects": Projects.Sort,
	} {
		if !slices.Equal(b.Keys(), Containers.Sort.Keys()) || b.Help().Key != "o" {
			t.Errorf("%s.Sort = keys %q help %q, want o", name, b.Keys(), b.Help().Key)
		}
	}
	for name, b := range map[string]key.Binding{
		"Images": Images.Reverse, "Volumes": Volumes.Reverse, "Networks": Networks.Reverse, "Projects": Projects.Reverse,
	} {
		if !slices.Equal(b.Keys(), Containers.Reverse.Keys()) || b.Help().Key != "O" || b.Help().Desc != "reverse" {
			t.Errorf("%s.Reverse = keys %q help %q %q, want O reverse", name, b.Keys(), b.Help().Key, b.Help().Desc)
		}
	}
}
