package ui

import (
	"reflect"
	"strconv"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/ui/keys"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// keymapBindings returns every key.Binding field of the keymap struct m,
// named by field, so a binding a keymap holds but leaves out of its Bindings
// method is still checked.
func keymapBindings(t *testing.T, name string, m any) map[string]key.Binding {
	t.Helper()
	v := reflect.ValueOf(m)
	if v.Kind() != reflect.Struct {
		t.Fatalf("keymapBindings(%s): %T is not a struct", name, m)
	}
	bt := reflect.TypeFor[key.Binding]()
	out := map[string]key.Binding{}
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.Type != bt || !f.IsExported() {
			t.Fatalf("keymapBindings(%s): field %s (%s) is not an exported key.Binding; teach keymapBindings to read it", name, f.Name, f.Type)
		}
		out[name+"."+f.Name] = v.Field(i).Interface().(key.Binding)
	}
	return out
}

// TestKeyPressCoversEveryBinding fails if a key drydock binds cannot be
// produced by keyPress, which would leave its footer hint dead to clicks.
// It walks every binding boundKeys returns.
func TestKeyPressCoversEveryBinding(t *testing.T) {
	for name, b := range boundKeys(t) {
		if len(b.Keys()) == 0 {
			t.Errorf("%s has no keys", name)
		}
		for _, k := range b.Keys() {
			msg := keyPress(k)
			if got := msg.String(); got != k {
				t.Errorf("%s: keyPress(%q).String() = %q, want %q", name, k, got, k)
			}
			if !key.Matches(msg, b) {
				t.Errorf("%s: keyPress(%q) does not match the binding (keys %q)", name, k, b.Keys())
			}
		}
	}
}

// TestKeyPressAgreesWithUitest fails if keyPress and the tests' own
// uitest.KeyPress build different messages for a key drydock binds, so a
// test that presses a key and a footer click on that key's hint cannot
// drift apart.
func TestKeyPressAgreesWithUitest(t *testing.T) {
	for name, b := range boundKeys(t) {
		for _, k := range b.Keys() {
			if got, want := keyPress(k), uitest.KeyPress(k); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: keyPress(%q) = %#v, uitest.KeyPress gives %#v", name, k, got, want)
			}
		}
	}
}

// boundKeys returns, by name, every binding listed by a keymap's Bindings
// method, the bindings the footer shows that have none (Input.Submit,
// Input.Cancel), the logs and marking keys, and, so that a binding missing
// from a Bindings method is not missed, every binding field of every keymap.
func boundKeys(t *testing.T) map[string]key.Binding {
	t.Helper()
	bs := map[string]key.Binding{
		"Input.Submit": keys.Input.Submit,
		"Input.Cancel": keys.Input.Cancel,
		"Logs.Follow":  keys.Logs.Follow,
		"Logs.Search":  keys.Logs.Search,
		"Logs.Reopen":  keys.Logs.Reopen,
		"Mark":         keys.Mark,
		"MarkAll":      keys.MarkAll,
	}
	listed := map[string][]key.Binding{
		"Global":     keys.Global.Bindings(),
		"Table":      keys.Table.Bindings(),
		"Pager":      keys.Pager.Bindings(),
		"Containers": keys.Containers.Bindings(),
		"Images":     keys.Images.Bindings(),
		"Volumes":    keys.Volumes.Bindings(),
		"Networks":   keys.Networks.Bindings(),
		"Projects":   keys.Projects.Bindings(),
		"RunForm":    keys.RunForm.Bindings(),
	}
	for name, l := range listed {
		if len(l) == 0 {
			t.Errorf("%s.Bindings() is empty", name)
		}
		for i, b := range l {
			bs[name+".Bindings()["+strconv.Itoa(i)+"]"] = b
		}
	}
	for name, m := range map[string]any{
		"Global":     keys.Global,
		"Table":      keys.Table,
		"Pager":      keys.Pager,
		"Containers": keys.Containers,
		"Images":     keys.Images,
		"Volumes":    keys.Volumes,
		"Networks":   keys.Networks,
		"Projects":   keys.Projects,
		"Logs":       keys.Logs,
		"RunForm":    keys.RunForm,
		"Input":      keys.Input,
		"Confirm":    keys.Confirm,
	} {
		for n, b := range keymapBindings(t, name, m) {
			bs[n] = b
		}
	}
	return bs
}

// TestKeyPressFields pins the messages keyPress builds: a printable key
// carries its text so a focused input types it, a modified key does not,
// and space reports "space" while carrying the text " ".
func TestKeyPressFields(t *testing.T) {
	for _, c := range []struct {
		s    string
		want tea.KeyPressMsg
	}{
		{"d", tea.KeyPressMsg{Code: 'd', Text: "d"}},
		{"G", tea.KeyPressMsg{Code: 'G', Text: "G"}},
		{"?", tea.KeyPressMsg{Code: '?', Text: "?"}},
		{"+", tea.KeyPressMsg{Code: '+', Text: "+"}},
		{"é", tea.KeyPressMsg{Code: 'é', Text: "é"}},
		{"space", tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}},
		{"enter", tea.KeyPressMsg{Code: tea.KeyEnter}},
		{"esc", tea.KeyPressMsg{Code: tea.KeyEscape}},
		{"pgdown", tea.KeyPressMsg{Code: tea.KeyPgDown}},
		{"shift+tab", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}},
		{"ctrl+a", tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}},
		{"ctrl+space", tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}},
		{"ctrl+alt+x", tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl | tea.ModAlt}},
		{"ctrl++", tea.KeyPressMsg{Code: '+', Mod: tea.ModCtrl}},
	} {
		got := keyPress(c.s)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("keyPress(%q) = %#v, want %#v", c.s, got, c.want)
		}
		if got.String() != c.s {
			t.Errorf("keyPress(%q).String() = %q", c.s, got.String())
		}
	}
	// The space-bar press keyPress builds is the one TestMarkKeys pins as
	// what bubbletea reports.
	if !key.Matches(keyPress("space"), keys.Mark) {
		t.Error(`keyPress("space") does not match Mark`)
	}
}

// TestKeyPressUnsupported fails if a string keyPress cannot express yields
// a message that some binding could match.
func TestKeyPressUnsupported(t *testing.T) {
	for _, s := range []string{"", " ", "f1", "backspace", "ctrl+", "shift+", "ab", "alt+ctrl+x", "ctrl+f1", "ctrl+ctrl+x", "shift+ ", "ctrl+ab", "\x00", "\xff"} {
		if got := keyPress(s); !reflect.DeepEqual(got, tea.KeyPressMsg{}) {
			t.Errorf("keyPress(%q) = %#v, want the zero KeyPressMsg", s, got)
		}
	}
}
