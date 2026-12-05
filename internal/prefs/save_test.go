package prefs

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// readOnlyDir makes dir non-writable for the rest of the test.
func readOnlyDir(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root writes to read-only directories")
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

func tempFiles(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, ".state-*"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestWriteFileRoundTrip(t *testing.T) {
	t.Parallel()
	for _, want := range []Settings{
		Defaults(),
		{Stats: true, Sort: SortCPU, ContainersAll: true, ImagesAll: false},
		{Stats: true, Sort: SortMEM, ContainersAll: false, ImagesAll: true},
		{Sort: SortName, ContainersAll: true, ImagesAll: true},
		{Sort: SortName, HideDetail: true},
		{Stats: true, Sort: SortMEM, ContainersAll: true, ImagesAll: true, HideDetail: true},
		{Sort: SortName, NoMouse: true},
		{Sort: SortName, HideDetail: true, NoMouse: true},
		{Stats: true, Sort: SortCPU, ContainersAll: true, ImagesAll: true, HideDetail: true, NoMouse: true},
		{Sort: SortName, LogsWrap: true},
		{Sort: SortMEM, SortReverse: true},
		{Sort: SortName, SortReverse: true},
		{
			Sort:         SortCPU,
			ImagesSort:   ViewSort{Sort: SortCreated, Reverse: true},
			VolumesSort:  ViewSort{Sort: SortInUse, Reverse: true},
			NetworksSort: ViewSort{Sort: SortInUse},
			ProjectsSort: ViewSort{Sort: SortState, Reverse: true},
		},
		{Sort: SortName, ImagesSort: ViewSort{Sort: SortSize}},
		{Sort: SortName, ImagesSort: ViewSort{Reverse: true}, VolumesSort: ViewSort{Reverse: true}, NetworksSort: ViewSort{Reverse: true}, ProjectsSort: ViewSort{Reverse: true}},
		{Sort: SortName, LogsTimestamps: true},
		{Stats: true, Sort: SortMEM, ContainersAll: true, ImagesAll: true, HideDetail: true, NoMouse: true, LogsWrap: true, LogsTimestamps: true},
	} {
		path := filepath.Join(t.TempDir(), "drydock", "state.json")
		if err := writeFile(path, want); err != nil {
			t.Fatal(err)
		}
		got, res := Load(path)
		if res.Status != LoadOK || got != want {
			t.Errorf("round trip of %+v = %+v, %+v", want, got, res)
		}
	}
}

func TestWriteFileFormat(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := writeFile(path, Settings{Stats: true, Sort: SortCPU, ImagesAll: true}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "version": 1,
  "containers": {
    "stats": true,
    "sort": "cpu",
    "reverse": false,
    "all": false
  },
  "images": {
    "all": true,
    "sort": "name",
    "reverse": false
  },
  "volumes": {
    "sort": "name",
    "reverse": false
  },
  "networks": {
    "sort": "name",
    "reverse": false
  },
  "projects": {
    "sort": "name",
    "reverse": false
  },
  "layout": {
    "detail": true
  },
  "input": {
    "mouse": true
  },
  "logs": {
    "wrap": false,
    "timestamps": false
  }
}
`
	if string(data) != want {
		t.Errorf("file =\n%s\nwant\n%s", data, want)
	}
}

// The pane setting is written as the positive "layout.detail".
func TestWriteFileDetailHidden(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := writeFile(path, Settings{Sort: SortName, HideDetail: true}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f fileFormat
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != formatVersion || f.Layout.Detail {
		t.Errorf("written version %d, layout.detail %v; want %d, false", f.Version, f.Layout.Detail, formatVersion)
	}
}

// The mouse setting is written as the positive "input.mouse", in the same
// format version, and does not touch the pane setting.
func TestWriteFileMouseOff(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := writeFile(path, Settings{Sort: SortName, NoMouse: true}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f fileFormat
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != formatVersion || f.Input.Mouse || !f.Layout.Detail {
		t.Errorf("written version %d, input.mouse %v, layout.detail %v; want %d, false, true",
			f.Version, f.Input.Mouse, f.Layout.Detail, formatVersion)
	}
	want := `  "input": {
    "mouse": false
  },
  "logs": {
    "wrap": false,
    "timestamps": false
  }
}
`
	if !strings.HasSuffix(string(data), want) {
		t.Errorf("file =\n%s\nwant it to end with\n%s", data, want)
	}
}

func TestWriteFileUnknownSortWrittenAsName(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := writeFile(path, Settings{Stats: true, Sort: ""}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f fileFormat
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Containers.Sort != SortName {
		t.Errorf("sort written = %q, want %q", f.Containers.Sort, SortName)
	}
}

func TestWriteFileModes(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "state", "drydock")
	path := filepath.Join(dir, "state.json")
	if err := writeFile(path, Defaults()); err != nil {
		t.Fatal(err)
	}
	di, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := di.Mode().Perm(); got != 0o700 {
		t.Errorf("directory mode = %o, want 700", got)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.Mode().IsRegular() {
		t.Errorf("file mode = %v, want a regular file", fi.Mode())
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode = %o, want 600", got)
	}
	if m := tempFiles(t, dir); len(m) != 0 {
		t.Errorf("temporary files left behind: %v", m)
	}
}

func TestWriteFileKeepsExistingDirectoryMode(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "drydock")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o750); err != nil { // undo the umask
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(dir, "state.json"), Defaults()); err != nil {
		t.Fatal(err)
	}
	di, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := di.Mode().Perm(); got != 0o750 {
		t.Errorf("directory mode = %o, want 750 (unchanged)", got)
	}
}

func TestWriteFileFailureKeepsPreviousFile(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "drydock")
	path := filepath.Join(dir, "state.json")
	if err := writeFile(path, Settings{Stats: true, Sort: SortMEM}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	readOnlyDir(t, dir)

	if err := writeFile(path, Settings{Sort: SortName, ImagesAll: true}); err == nil {
		t.Fatal("writeFile in a read-only directory succeeded")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("file changed after a failed write:\n%s", after)
	}
	if m := tempFiles(t, dir); len(m) != 0 {
		t.Errorf("temporary files left behind: %v", m)
	}
}

func TestWriteFileRenameFailureRemovesTemp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	// A non-empty directory at path makes the final rename fail after the
	// temporary file was written.
	if err := os.MkdirAll(filepath.Join(path, "keep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(path, Defaults()); err == nil {
		t.Fatal("writeFile over a non-empty directory succeeded")
	}
	if m := tempFiles(t, dir); len(m) != 0 {
		t.Errorf("temporary files left behind: %v", m)
	}
}

func TestWriteFileReplacesSymlink(t *testing.T) {
	t.Parallel()
	targetDir := t.TempDir()
	target := filepath.Join(targetDir, "dotfiles-state.json")
	const original = `{"version":1}`
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}

	if err := writeFile(path, Settings{Stats: true, Sort: SortName}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		t.Errorf("state.json mode = %v, want a regular file replacing the link", fi.Mode())
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != original {
		t.Errorf("link target was written through: %s", data)
	}
	if s, _ := Load(path); !s.Stats {
		t.Errorf("Load after replacing the link = %+v, want stats on", s)
	}
}

func TestWriteFileThroughSymlinkedDirectory(t *testing.T) {
	t.Parallel()
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "drydock")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(link, "state.json"), Settings{Stats: true, Sort: SortName}); err != nil {
		t.Fatal(err)
	}
	if s, res := Load(filepath.Join(real, "state.json")); res.Status != LoadOK || !s.Stats {
		t.Errorf("Load in the link target = %+v, %+v; want stats on", s, res)
	}
}

func TestWriteFileRemovesStaleTemps(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	old := time.Now().Add(-2 * staleTempAge)
	mk := func(name string, mtime time.Time) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		return p
	}
	stale := mk(".state-111.json", old)
	fresh := mk(".state-222.json", time.Now()) // another instance mid-write
	other := mk("notes.json", old)
	otherDot := mk(".state-333.txt", old)
	staleDir := filepath.Join(dir, ".state-444.json")
	if err := os.Mkdir(staleDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(staleDir, old, old); err != nil {
		t.Fatal(err)
	}

	if err := writeFile(filepath.Join(dir, "state.json"), Defaults()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale temporary file kept: %v", err)
	}
	for _, p := range []string{fresh, other, otherDot, staleDir} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("%s removed: %v", filepath.Base(p), err)
		}
	}
}

func TestWriteFileErrorOmitsTempName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.MkdirAll(filepath.Join(path, "keep"), 0o700); err != nil {
		t.Fatal(err)
	}
	err := writeFile(path, Defaults())
	if err == nil {
		t.Fatal("writeFile over a non-empty directory succeeded")
	}
	if msg := err.Error(); strings.Contains(msg, ".state-") || !strings.HasPrefix(msg, dir+": rename: ") {
		t.Errorf("err = %q, want %q followed by the cause and no temporary name", msg, dir+": rename: ")
	}
}

func TestWriteFileReadOnlyErrorIsPermission(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	readOnlyDir(t, dir)
	err := writeFile(filepath.Join(dir, "state.json"), Defaults())
	if !errors.Is(err, os.ErrPermission) {
		t.Errorf("err = %v, want a permission error", err)
	}
}

// The log settings are written as the "logs" group, in the same format
// version, and do not touch the other groups.
func TestWriteFileLogsOn(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := writeFile(path, Settings{Sort: SortName, LogsWrap: true, LogsTimestamps: true}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `  "logs": {
    "wrap": true,
    "timestamps": true
  }
}
`
	if !strings.HasSuffix(string(data), want) {
		t.Errorf("file =\n%s\nwant it to end with\n%s", data, want)
	}
	var f fileFormat
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != formatVersion || !f.Input.Mouse || !f.Layout.Detail {
		t.Errorf("written version %d, input.mouse %v, layout.detail %v; want %d, true, true",
			f.Version, f.Input.Mouse, f.Layout.Detail, formatVersion)
	}
}

// Every view's column and direction survive a save and a load, one view at a
// time so a field written to the wrong group is caught.
func TestWriteFileViewSortRoundTrip(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		set  func(*Settings, ViewSort)
		cols []string
	}{
		{"images", func(s *Settings, v ViewSort) { s.ImagesSort = v }, []string{SortSize, SortCreated, SortInUse}},
		{"volumes", func(s *Settings, v ViewSort) { s.VolumesSort = v }, []string{SortInUse}},
		{"networks", func(s *Settings, v ViewSort) { s.NetworksSort = v }, []string{SortInUse}},
		{"projects", func(s *Settings, v ViewSort) { s.ProjectsSort = v }, []string{SortState}},
	} {
		for _, col := range append([]string{""}, tc.cols...) {
			for _, rev := range []bool{false, true} {
				want := Defaults()
				tc.set(&want, ViewSort{Sort: col, Reverse: rev})
				path := filepath.Join(t.TempDir(), "state.json")
				if err := writeFile(path, want); err != nil {
					t.Fatal(err)
				}
				got, res := Load(path)
				if res.Status != LoadOK || got != want {
					t.Errorf("%s %q reverse=%v: round trip = %+v, %+v; want %+v", tc.name, col, rev, got, res, want)
				}
			}
		}
	}
}

// A sort a view does not know is written as name without its direction, so
// the file loads back as name A→Z.
func TestWriteFileUnknownSortWrittenAsNameInEveryView(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	err := writeFile(path, Settings{
		Sort:         "disk",
		SortReverse:  true,
		ImagesSort:   ViewSort{Sort: SortState, Reverse: true}, // a projects value
		VolumesSort:  ViewSort{Sort: SortSize, Reverse: true},
		NetworksSort: ViewSort{Sort: "bogus", Reverse: true},
		ProjectsSort: ViewSort{Sort: SortInUse, Reverse: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f fileFormat
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Containers.Sort != SortName || f.Containers.Reverse {
		t.Errorf("containers = %+v, want name not reversed", f.Containers)
	}
	for name, g := range map[string]sortGroup{
		"images":   {f.Images.Sort, f.Images.Reverse},
		"volumes":  f.Volumes,
		"networks": f.Networks,
		"projects": f.Projects,
	} {
		if g.Sort != SortName || g.Reverse {
			t.Errorf("%s = %+v, want name not reversed", name, g)
		}
	}
	got, res := Load(path)
	if res.Status != LoadOK || got != Defaults() {
		t.Errorf("Load = %+v, %+v; want defaults", got, res)
	}
}

// The file keeps version 1 and a containers sort an earlier drydock, which
// sorts only containers, still understands. This covers "Sort settings
// readable by earlier versions".
func TestWriteFileReadableByEarlierVersion(t *testing.T) {
	t.Parallel()
	for _, sort := range []string{SortName, SortCPU, SortMEM} {
		path := filepath.Join(t.TempDir(), "state.json")
		err := writeFile(path, Settings{
			Stats:        true,
			Sort:         sort,
			SortReverse:  true,
			ImagesSort:   ViewSort{Sort: SortSize, Reverse: true},
			VolumesSort:  ViewSort{Sort: SortInUse},
			NetworksSort: ViewSort{Sort: SortInUse, Reverse: true},
			ProjectsSort: ViewSort{Sort: SortState},
		})
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// Decode as an earlier version would: only the keys it knows, so the
		// new groups and "reverse" are skipped without an error.
		var old struct {
			Version    int `json:"version"`
			Containers struct {
				Stats bool   `json:"stats"`
				Sort  string `json:"sort"`
				All   bool   `json:"all"`
			} `json:"containers"`
			Images struct {
				All bool `json:"all"`
			} `json:"images"`
		}
		if err := json.Unmarshal(data, &old); err != nil {
			t.Fatal(err)
		}
		if old.Version != 1 {
			t.Errorf("version = %d, want 1", old.Version)
		}
		if old.Containers.Sort != sort || !validSort(old.Containers.Sort) {
			t.Errorf("containers.sort = %q, want %q", old.Containers.Sort, sort)
		}
	}
}

// An unset containers sort means name, so its direction is kept.
func TestWriteFileEmptySortKeepsReverse(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := writeFile(path, Settings{SortReverse: true}); err != nil {
		t.Fatal(err)
	}
	got, res := Load(path)
	if want := (Settings{Sort: SortName, SortReverse: true}); res.Status != LoadOK || got != want {
		t.Errorf("Load = %+v, %+v; want %+v", got, res, want)
	}
}
