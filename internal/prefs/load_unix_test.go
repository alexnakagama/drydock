//go:build unix

package prefs

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// loadWithin runs Load and fails the test if it does not return in time.
func loadWithin(t *testing.T, path string) (Settings, LoadResult) {
	t.Helper()
	type out struct {
		s   Settings
		res LoadResult
	}
	done := make(chan out, 1)
	go func() {
		s, res := Load(path)
		done <- out{s, res}
	}()
	select {
	case o := <-done:
		return o.s, o.res
	case <-time.After(5 * time.Second):
		t.Fatal("Load blocked")
		return Settings{}, LoadResult{}
	}
}

func TestLoadFIFO(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	s, res := loadWithin(t, path)
	if res.Status != LoadIgnored || !errors.Is(res.Err, errNotRegular) {
		t.Errorf("result = %+v, want LoadIgnored not a regular file", res)
	}
	if s != Defaults() {
		t.Errorf("settings = %+v, want defaults", s)
	}
}

func TestLoadSymlinkToDevice(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("/dev/zero"); err != nil {
		t.Skip("no /dev/zero")
	}
	link := filepath.Join(t.TempDir(), "state.json")
	if err := os.Symlink("/dev/zero", link); err != nil {
		t.Fatal(err)
	}
	_, res := loadWithin(t, link)
	if res.Status != LoadIgnored || !errors.Is(res.Err, errNotRegular) {
		t.Errorf("result = %+v, want LoadIgnored not a regular file", res)
	}
}
