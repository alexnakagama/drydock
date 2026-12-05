package prefs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeState(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "drydock", "state.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadMissing(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "drydock", "state.json")
	s, res := Load(path)
	if s != Defaults() || res.Status != LoadOK || res.Err != nil {
		t.Errorf("Load(missing) = %+v, %+v; want defaults, LoadOK", s, res)
	}
}

func TestLoadDecoding(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		data string
		want Settings
	}{
		{
			name: "every field",
			data: `{"version":1,"containers":{"stats":true,"sort":"mem","all":true},"images":{"all":true}}`,
			want: Settings{Stats: true, Sort: SortMEM, ContainersAll: true, ImagesAll: true},
		},
		{
			name: "every field, pane hidden",
			data: `{"version":1,"containers":{"stats":true,"sort":"mem","all":true},"images":{"all":true},"layout":{"detail":false}}`,
			want: Settings{Stats: true, Sort: SortMEM, ContainersAll: true, ImagesAll: true, HideDetail: true},
		},
		{
			name: "pane shown",
			data: `{"version":1,"layout":{"detail":true}}`,
			want: Defaults(),
		},
		{
			name: "pane hidden",
			data: `{"version":1,"layout":{"detail":false}}`,
			want: Settings{Sort: SortName, HideDetail: true},
		},
		{
			name: "missing layout group reads as shown",
			data: `{"version":1,"containers":{"stats":true}}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "empty layout group reads as shown",
			data: `{"version":1,"layout":{}}`,
			want: Defaults(),
		},
		{
			name: "detail of the wrong type reads as shown",
			data: `{"version":1,"layout":{"detail":"yes"}}`,
			want: Defaults(),
		},
		{
			name: "detail \"false\" string reads as shown",
			data: `{"version":1,"layout":{"detail":"false"}}`,
			want: Defaults(),
		},
		{
			name: "detail 0 reads as shown",
			data: `{"version":1,"layout":{"detail":0}}`,
			want: Defaults(),
		},
		{
			name: "detail null reads as shown",
			data: `{"version":1,"layout":{"detail":null}}`,
			want: Defaults(),
		},
		{
			name: "layout group of the wrong type",
			data: `{"version":1,"containers":{"stats":true},"layout":false}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "layout group null",
			data: `{"version":1,"layout":null}`,
			want: Defaults(),
		},
		{
			name: "bad detail does not discard siblings",
			data: `{"version":1,"containers":{"stats":true,"sort":"cpu","all":true},"images":{"all":true},"layout":{"detail":"no"}}`,
			want: Settings{Stats: true, Sort: SortCPU, ContainersAll: true, ImagesAll: true},
		},
		{
			name: "unknown layout keys ignored",
			data: `{"version":1,"layout":{"detail":false,"width":60}}`,
			want: Settings{Sort: SortName, HideDetail: true},
		},
		{
			name: "mouse on",
			data: `{"version":1,"input":{"mouse":true}}`,
			want: Defaults(),
		},
		{
			name: "mouse off",
			data: `{"version":1,"input":{"mouse":false}}`,
			want: Settings{Sort: SortName, NoMouse: true},
		},
		{
			name: "missing input group reads as mouse on",
			data: `{"version":1,"containers":{"stats":true},"layout":{"detail":true}}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "empty input group reads as mouse on",
			data: `{"version":1,"input":{}}`,
			want: Defaults(),
		},
		{
			name: "mouse \"no\" reads as on",
			data: `{"version":1,"input":{"mouse":"no"}}`,
			want: Defaults(),
		},
		{
			name: "mouse \"false\" string reads as on",
			data: `{"version":1,"input":{"mouse":"false"}}`,
			want: Defaults(),
		},
		{
			name: "mouse 0 reads as on",
			data: `{"version":1,"input":{"mouse":0}}`,
			want: Defaults(),
		},
		{
			name: "mouse null reads as on",
			data: `{"version":1,"input":{"mouse":null}}`,
			want: Defaults(),
		},
		{
			name: "input group of the wrong type",
			data: `{"version":1,"containers":{"stats":true},"input":false}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "input group null",
			data: `{"version":1,"input":null}`,
			want: Defaults(),
		},
		{
			name: "bad mouse does not discard siblings",
			data: `{"version":1,"containers":{"stats":true,"sort":"cpu","all":true},"images":{"all":true},"layout":{"detail":false},"input":{"mouse":"no"}}`,
			want: Settings{Stats: true, Sort: SortCPU, ContainersAll: true, ImagesAll: true, HideDetail: true},
		},
		{
			name: "unknown input keys ignored",
			data: `{"version":1,"input":{"mouse":false,"keyboard":"dvorak"}}`,
			want: Settings{Sort: SortName, NoMouse: true},
		},
		{
			name: "logs wrap and timestamps on",
			data: `{"version":1,"logs":{"wrap":true,"timestamps":true}}`,
			want: Settings{Sort: SortName, LogsWrap: true, LogsTimestamps: true},
		},
		{
			name: "logs wrap on, timestamps off: independent",
			data: `{"version":1,"logs":{"wrap":true,"timestamps":false}}`,
			want: Settings{Sort: SortName, LogsWrap: true},
		},
		{
			name: "logs timestamps on, wrap missing",
			data: `{"version":1,"logs":{"timestamps":true}}`,
			want: Settings{Sort: SortName, LogsTimestamps: true},
		},
		{
			name: "missing logs group reads both as off",
			data: `{"version":1,"containers":{"stats":true},"input":{"mouse":true}}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "logs group of the wrong type",
			data: `{"version":1,"containers":{"stats":true},"logs":true}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "logs group null",
			data: `{"version":1,"logs":null}`,
			want: Defaults(),
		},
		{
			name: "wrap \"yes\" reads as off and keeps the other settings",
			data: `{"version":1,"containers":{"stats":true},"input":{"mouse":false},"logs":{"wrap":"yes","timestamps":true}}`,
			want: Settings{Stats: true, Sort: SortName, NoMouse: true, LogsTimestamps: true},
		},
		{
			name: "wrap null reads as off",
			data: `{"version":1,"logs":{"wrap":null,"timestamps":true}}`,
			want: Settings{Sort: SortName, LogsTimestamps: true},
		},
		{
			name: "unknown logs keys ignored",
			data: `{"version":1,"logs":{"wrap":true,"color":"auto"}}`,
			want: Settings{Sort: SortName, LogsWrap: true},
		},
		{
			name: "file from before log settings: mouse off keeps logs off",
			data: `{"version":1,"input":{"mouse":false}}`,
			want: Settings{Sort: SortName, NoMouse: true},
		},
		{
			name: "every field, pane hidden, mouse off",
			data: `{"version":1,"containers":{"stats":true,"sort":"mem","all":true},"images":{"all":true},"layout":{"detail":false},"input":{"mouse":false}}`,
			want: Settings{Stats: true, Sort: SortMEM, ContainersAll: true, ImagesAll: true, HideDetail: true, NoMouse: true},
		},
		{
			name: "pane hidden, mouse on: the two settings are independent",
			data: `{"version":1,"layout":{"detail":false},"input":{"mouse":true}}`,
			want: Settings{Sort: SortName, HideDetail: true},
		},
		{
			name: "pane shown, mouse off: the two settings are independent",
			data: `{"version":1,"layout":{"detail":true},"input":{"mouse":false}}`,
			want: Settings{Sort: SortName, NoMouse: true},
		},
		{
			name: "file from before mouse support: pane hidden keeps the mouse on",
			data: `{"version":1,"containers":{"stats":false,"sort":"name","all":false},"images":{"all":false},"layout":{"detail":false}}`,
			want: Settings{Sort: SortName, HideDetail: true},
		},
		{
			name: "file from an earlier version: only containers and images",
			data: `{"version":1,"containers":{"stats":true,"sort":"mem","all":true},"images":{"all":true}}`,
			want: Settings{Stats: true, Sort: SortMEM, ContainersAll: true, ImagesAll: true},
		},
		{
			name: "cpu sort",
			data: `{"version":1,"containers":{"stats":true,"sort":"cpu"}}`,
			want: Settings{Stats: true, Sort: SortCPU},
		},
		{
			name: "only version",
			data: `{"version":1}`,
			want: Defaults(),
		},
		{
			name: "partial: stats on, no images group",
			data: `{"version":1,"containers":{"stats":true}}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "sort without stats is kept as saved",
			data: `{"version":1,"containers":{"stats":false,"sort":"cpu"}}`,
			want: Settings{Sort: SortCPU},
		},
		{
			name: "wrong JSON types take defaults",
			data: `{"version":1,"containers":{"stats":"yes","sort":3,"all":1},"images":{"all":"true"}}`,
			want: Defaults(),
		},
		{
			name: "wrong type does not discard siblings",
			data: `{"version":1,"containers":{"stats":"yes","sort":"mem","all":true},"images":{"all":true}}`,
			want: Settings{Sort: SortMEM, ContainersAll: true, ImagesAll: true},
		},
		{
			name: "group of the wrong type",
			data: `{"version":1,"containers":5,"images":{"all":true}}`,
			want: Settings{Sort: SortName, ImagesAll: true},
		},
		{
			name: "groups null",
			data: `{"version":1,"containers":null,"images":null}`,
			want: Defaults(),
		},
		{
			name: "fields null",
			data: `{"version":1,"containers":{"stats":null,"sort":null,"all":null},"images":{"all":null}}`,
			want: Defaults(),
		},
		{
			name: "unknown sort value",
			data: `{"version":1,"containers":{"stats":true,"sort":"disk"}}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "sort case matters",
			data: `{"version":1,"containers":{"sort":"CPU"}}`,
			want: Defaults(),
		},
		{
			name: "unknown keys ignored",
			data: `{"version":1,"theme":"dark","containers":{"stats":true,"width":3},"volumes":{"all":true}}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "version 1 file from before per-view sorting",
			data: `{"version":1,"containers":{"stats":true,"sort":"mem","all":false},"images":{"all":true},"layout":{"detail":true},"input":{"mouse":true},"logs":{"wrap":false,"timestamps":false}}`,
			want: Settings{Stats: true, Sort: SortMEM, ImagesAll: true},
		},
		{
			name: "every view sorted and reversed",
			data: `{"version":1,"containers":{"sort":"cpu","reverse":true},"images":{"sort":"created","reverse":true},"volumes":{"sort":"inuse","reverse":true},"networks":{"sort":"inuse"},"projects":{"sort":"state","reverse":true}}`,
			want: Settings{
				Sort:         SortCPU,
				SortReverse:  true,
				ImagesSort:   ViewSort{Sort: SortCreated, Reverse: true},
				VolumesSort:  ViewSort{Sort: SortInUse, Reverse: true},
				NetworksSort: ViewSort{Sort: SortInUse},
				ProjectsSort: ViewSort{Sort: SortState, Reverse: true},
			},
		},
		{
			name: "name reversed",
			data: `{"version":1,"containers":{"sort":"name","reverse":true},"images":{"sort":"name","reverse":true},"projects":{"sort":"name","reverse":true}}`,
			want: Settings{Sort: SortName, SortReverse: true, ImagesSort: ViewSort{Reverse: true}, ProjectsSort: ViewSort{Reverse: true}},
		},
		{
			name: "unknown images sort",
			data: `{"version":1,"images":{"sort":"disk"}}`,
			want: Defaults(),
		},
		{
			name: "unknown images sort drops its direction",
			data: `{"version":1,"images":{"all":true,"sort":"disk","reverse":true}}`,
			want: Settings{Sort: SortName, ImagesAll: true},
		},
		{
			name: "unknown containers sort drops its direction",
			data: `{"version":1,"containers":{"stats":true,"sort":"disk","reverse":true}}`,
			want: Settings{Stats: true, Sort: SortName},
		},
		{
			name: "reverse without a sort",
			data: `{"version":1,"containers":{"reverse":true},"volumes":{"reverse":true},"images":{"reverse":true}}`,
			want: Defaults(),
		},
		{
			name: "sort of another view is unknown here",
			data: `{"version":1,"containers":{"sort":"size"},"images":{"sort":"state"},"volumes":{"sort":"size","reverse":true},"networks":{"sort":"created"},"projects":{"sort":"inuse"}}`,
			want: Defaults(),
		},
		{
			name: "sort case matters in every view",
			data: `{"version":1,"images":{"sort":"SIZE"},"volumes":{"sort":"InUse"},"projects":{"sort":"State"}}`,
			want: Defaults(),
		},
		{
			name: "mistyped reverse keeps the sort",
			data: `{"version":1,"containers":{"sort":"cpu","reverse":"yes"},"images":{"sort":"size","reverse":1}}`,
			want: Settings{Sort: SortCPU, ImagesSort: ViewSort{Sort: SortSize}},
		},
		{
			name: "mistyped sort",
			data: `{"version":1,"images":{"sort":3,"reverse":true},"volumes":{"sort":null,"reverse":true},"projects":{"sort":["state"]}}`,
			want: Defaults(),
		},
		{
			name: "mistyped view group",
			data: `{"version":1,"volumes":3,"networks":"inuse","projects":[],"images":true}`,
			want: Defaults(),
		},
		{
			name: "bad view group does not affect the others",
			data: `{"version":1,"volumes":3,"networks":{"sort":"inuse","reverse":true},"containers":{"stats":true}}`,
			want: Settings{Stats: true, Sort: SortName, NetworksSort: ViewSort{Sort: SortInUse, Reverse: true}},
		},
		{
			name: "whitespace and trailing newline",
			data: "\n {\n  \"version\" : 1 ,\n  \"images\" : { \"all\" : true }\n}\n",
			want: Settings{Sort: SortName, ImagesAll: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, res := Load(writeState(t, tc.data))
			if res.Status != LoadOK || res.Err != nil {
				t.Fatalf("result = %+v, want LoadOK", res)
			}
			if s != tc.want {
				t.Errorf("settings = %+v, want %+v", s, tc.want)
			}
		})
	}
}

func TestLoadIgnored(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		data    string
		wantErr string
	}{
		{name: "invalid JSON", data: `{"version":1,`, wantErr: "invalid JSON"},
		{name: "not JSON", data: `stats=on`, wantErr: "invalid JSON"},
		{name: "empty file", data: ``, wantErr: "invalid JSON"},
		{name: "trailing garbage", data: `{"version":1} x`, wantErr: "invalid JSON"},
		{name: "array", data: `[{"version":1}]`, wantErr: "not a JSON object"},
		{name: "string", data: `"version"`, wantErr: "not a JSON object"},
		{name: "null", data: `null`, wantErr: "not a JSON object"},
		{name: "number", data: `1`, wantErr: "not a JSON object"},
		{name: "version missing", data: `{"containers":{"stats":true}}`, wantErr: "no format version"},
		{name: "version 0", data: `{"version":0,"containers":{"stats":true}}`, wantErr: "invalid format version"},
		{name: "version -1", data: `{"version":-1}`, wantErr: "invalid format version"},
		{name: "version 1.5", data: `{"version":1.5}`, wantErr: "invalid format version"},
		{name: "version 1.0", data: `{"version":1.0}`, wantErr: "invalid format version"},
		{name: "version 1e0", data: `{"version":1e0}`, wantErr: "invalid format version"},
		{name: "version string", data: `{"version":"1"}`, wantErr: "invalid format version"},
		{name: "version null", data: `{"version":null}`, wantErr: "invalid format version"},
		{name: "version bool", data: `{"version":true}`, wantErr: "invalid format version"},
		{name: "version huge negative", data: `{"version":-99999999999999999999}`, wantErr: "invalid format version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, res := Load(writeState(t, tc.data))
			if res.Status != LoadIgnored {
				t.Fatalf("status = %v, want LoadIgnored", res.Status)
			}
			if res.Err == nil || !strings.Contains(res.Err.Error(), tc.wantErr) {
				t.Errorf("err = %v, want it to mention %q", res.Err, tc.wantErr)
			}
			if s != Defaults() {
				t.Errorf("settings = %+v, want defaults", s)
			}
		})
	}
}

func TestLoadInvalidJSONDoesNotEchoContent(t *testing.T) {
	t.Parallel()
	_, res := Load(writeState(t, "\x1b[31msecret"))
	if res.Status != LoadIgnored || res.Err == nil {
		t.Fatalf("result = %+v, want LoadIgnored", res)
	}
	if msg := res.Err.Error(); strings.Contains(msg, "secret") || strings.Contains(msg, "\x1b") {
		t.Errorf("err = %q echoes the file content", msg)
	}
}

func TestLoadNewer(t *testing.T) {
	t.Parallel()
	for _, data := range []string{
		`{"version":2,"containers":{"stats":true}}`,
		`{"version":99999999999999999999}`,
	} {
		s, res := Load(writeState(t, data))
		if res.Status != LoadNewer || !errors.Is(res.Err, ErrNewer) {
			t.Errorf("%s: result = %+v, want LoadNewer with ErrNewer", data, res)
		}
		if s != Defaults() {
			t.Errorf("%s: settings = %+v, want defaults", data, s)
		}
	}
}

func TestLoadSizeLimit(t *testing.T) {
	t.Parallel()
	pad := func(n int) string {
		// A valid object of exactly n bytes: {"version":1,"x":"...."}.
		head := `{"version":1,"x":"`
		tail := `"}`
		return head + strings.Repeat("a", n-len(head)-len(tail)) + tail
	}

	s, res := Load(writeState(t, pad(maxFileSize)))
	if res.Status != LoadOK || s != Defaults() {
		t.Errorf("64 KiB file: %+v, %+v; want defaults, LoadOK", s, res)
	}

	s, res = Load(writeState(t, pad(maxFileSize+1)))
	if res.Status != LoadIgnored || !errors.Is(res.Err, errTooLarge) {
		t.Errorf("64 KiB + 1 file: result = %+v, want LoadIgnored too large", res)
	}
	if s != Defaults() {
		t.Errorf("64 KiB + 1 file: settings = %+v, want defaults", s)
	}
}

func TestLoadDirectory(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	s, res := Load(path)
	if res.Status != LoadIgnored || !errors.Is(res.Err, errNotRegular) {
		t.Errorf("result = %+v, want LoadIgnored not a regular file", res)
	}
	if s != Defaults() {
		t.Errorf("settings = %+v, want defaults", s)
	}
}

func TestLoadSymlinkToRegularFile(t *testing.T) {
	t.Parallel()
	target := writeState(t, `{"version":1,"containers":{"stats":true}}`)
	link := filepath.Join(t.TempDir(), "state.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	s, res := Load(link)
	if res.Status != LoadOK || !s.Stats {
		t.Errorf("Load(symlink) = %+v, %+v; want stats on, LoadOK", s, res)
	}
}

func TestLoadDanglingSymlink(t *testing.T) {
	t.Parallel()
	link := filepath.Join(t.TempDir(), "state.json")
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), link); err != nil {
		t.Fatal(err)
	}
	// A link to nothing reads like a missing file: defaults, no warning.
	s, res := Load(link)
	if res.Status != LoadOK || s != Defaults() {
		t.Errorf("Load(dangling) = %+v, %+v; want defaults, LoadOK", s, res)
	}
}

func TestLoadParentNotDirectory(t *testing.T) {
	t.Parallel()
	parent := writeState(t, "x")
	s, res := Load(filepath.Join(parent, "state.json"))
	if res.Status != LoadIgnored || res.Err == nil {
		t.Errorf("result = %+v, want LoadIgnored", res)
	}
	if s != Defaults() {
		t.Errorf("settings = %+v, want defaults", s)
	}
}

func TestLoadUnreadable(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads files regardless of mode")
	}
	path := writeState(t, `{"version":1,"containers":{"stats":true}}`)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	s, res := Load(path)
	if res.Status != LoadIgnored || !errors.Is(res.Err, os.ErrPermission) {
		t.Errorf("result = %+v, want LoadIgnored permission denied", res)
	}
	if strings.Contains(res.Err.Error(), path) {
		t.Errorf("err = %q repeats the path", res.Err)
	}
	if s != Defaults() {
		t.Errorf("settings = %+v, want defaults", s)
	}
}
