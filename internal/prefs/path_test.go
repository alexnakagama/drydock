package prefs

import "testing"

// env returns a Getenv backed by m, so no test reads the real environment.
func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	t.Parallel()
	want := Settings{Stats: false, Sort: SortName, ContainersAll: false, ImagesAll: false}
	if got := Defaults(); got != want {
		t.Errorf("Defaults() = %+v, want %+v", got, want)
	}
}

func TestPath(t *testing.T) {
	t.Parallel()
	const fromHome = "/home/me/.local/state/drydock/state.json"
	for _, tc := range []struct {
		name   string
		vars   map[string]string
		lookup string // returned by LookupHome
		noCall bool   // LookupHome must not be called
		want   string
		wantOK bool
	}{
		{
			name:   "XDG_STATE_HOME absolute",
			vars:   map[string]string{"XDG_STATE_HOME": "/tmp/state", "HOME": "/home/me"},
			noCall: true,
			want:   "/tmp/state/drydock/state.json", wantOK: true,
		},
		{
			name:   "XDG_STATE_HOME absolute, HOME unset",
			vars:   map[string]string{"XDG_STATE_HOME": "/tmp/state"},
			noCall: true,
			want:   "/tmp/state/drydock/state.json", wantOK: true,
		},
		{
			name:   "XDG_STATE_HOME cleaned",
			vars:   map[string]string{"XDG_STATE_HOME": "/tmp//state/"},
			noCall: true,
			want:   "/tmp/state/drydock/state.json", wantOK: true,
		},
		{
			name:   "XDG_STATE_HOME unset",
			vars:   map[string]string{"HOME": "/home/me"},
			noCall: true,
			want:   fromHome, wantOK: true,
		},
		{
			name:   "XDG_STATE_HOME empty",
			vars:   map[string]string{"XDG_STATE_HOME": "", "HOME": "/home/me"},
			noCall: true,
			want:   fromHome, wantOK: true,
		},
		{
			name:   "XDG_STATE_HOME relative ignored",
			vars:   map[string]string{"XDG_STATE_HOME": "state", "HOME": "/home/me"},
			noCall: true,
			want:   fromHome, wantOK: true,
		},
		{
			name:   "HOME unset, user database",
			vars:   nil,
			lookup: "/home/me",
			want:   fromHome, wantOK: true,
		},
		{
			name:   "HOME unset, relative XDG_STATE_HOME, user database",
			vars:   map[string]string{"XDG_STATE_HOME": "state"},
			lookup: "/home/me",
			want:   fromHome, wantOK: true,
		},
		{
			name:   "no location",
			vars:   nil,
			lookup: "",
			want:   "", wantOK: false,
		},
		{
			name:   "relative HOME",
			vars:   map[string]string{"HOME": "me"},
			noCall: true,
			want:   "", wantOK: false,
		},
		{
			name:   "relative user database home",
			vars:   nil,
			lookup: "me",
			want:   "", wantOK: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := Env{
				Getenv: env(tc.vars),
				LookupHome: func() string {
					if tc.noCall {
						t.Error("LookupHome called although HOME is set")
					}
					return tc.lookup
				},
			}
			got, ok := Path(e)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("Path() = %q, %v; want %q, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestPathNilFunctions(t *testing.T) {
	t.Parallel()
	if got, ok := Path(Env{}); got != "" || ok {
		t.Errorf("Path(Env{}) = %q, %v; want \"\", false", got, ok)
	}
}
