package keys

import (
	"slices"
	"testing"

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
		"logs":       {Logs.Follow, Logs.Search, Logs.Reopen},
		"global":     {Global.Command, Global.Help, Global.Back, Global.Quit, Global.ForceQuit},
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
		"global":     {Global.Command, Global.Help, Global.Back, Global.Quit, Global.ForceQuit},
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
