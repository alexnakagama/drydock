package prefs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// fileFormat is the on-disk layout. Every field is always written.
type fileFormat struct {
	Version    int             `json:"version"`
	Containers containersGroup `json:"containers"`
	Images     imagesGroup     `json:"images"`
	Volumes    sortGroup       `json:"volumes"`
	Networks   sortGroup       `json:"networks"`
	Projects   sortGroup       `json:"projects"`
	Layout     layoutGroup     `json:"layout"`
	Input      inputGroup      `json:"input"`
	Logs       logsGroup       `json:"logs"`
}

type containersGroup struct {
	Stats   bool   `json:"stats"`
	Sort    string `json:"sort"`
	Reverse bool   `json:"reverse"`
	All     bool   `json:"all"`
}

type imagesGroup struct {
	All     bool   `json:"all"`
	Sort    string `json:"sort"`
	Reverse bool   `json:"reverse"`
}

// sortGroup holds the order of a view with no other setting.
type sortGroup struct {
	Sort    string `json:"sort"`
	Reverse bool   `json:"reverse"`
}

// newSortGroup renders v, spelling the name column "name".
func newSortGroup(v ViewSort, valid func(string) bool) sortGroup {
	v = v.canonical(valid)
	if v.Sort == "" {
		v.Sort = SortName
	}
	return sortGroup{Sort: v.Sort, Reverse: v.Reverse}
}

// layoutGroup holds the screen layout settings. Detail is the positive
// "pane shown", the inverse of Settings.HideDetail.
type layoutGroup struct {
	Detail bool `json:"detail"`
}

// inputGroup holds the input device settings. Mouse is the positive
// "mouse on", the inverse of Settings.NoMouse.
type inputGroup struct {
	Mouse bool `json:"mouse"`
}

// logsGroup holds the logs view settings.
type logsGroup struct {
	Wrap       bool `json:"wrap"`
	Timestamps bool `json:"timestamps"`
}

// encode renders s as the indented file content, writing an unknown sort
// order as SortName so the file always loads back cleanly.
func encode(s Settings) ([]byte, error) {
	sort, reverse := s.Sort, s.SortReverse
	if sort == "" {
		sort = SortName // an unset sort is name, like the other views' zero value
	}
	if !validSort(sort) {
		sort, reverse = SortName, false
	}
	images := newSortGroup(s.ImagesSort, validImagesSort)
	data, err := json.MarshalIndent(fileFormat{
		Version:    formatVersion,
		Containers: containersGroup{Stats: s.Stats, Sort: sort, Reverse: reverse, All: s.ContainersAll},
		Images:     imagesGroup{All: s.ImagesAll, Sort: images.Sort, Reverse: images.Reverse},
		Volumes:    newSortGroup(s.VolumesSort, validUseSort),
		Networks:   newSortGroup(s.NetworksSort, validUseSort),
		Projects:   newSortGroup(s.ProjectsSort, validProjectsSort),
		Layout:     layoutGroup{Detail: !s.HideDetail},
		Input:      inputGroup{Mouse: !s.NoMouse},
		Logs:       logsGroup{Wrap: s.LogsWrap, Timestamps: s.LogsTimestamps},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// writeFile replaces path with s atomically: it creates the directory with
// mode 0700 when missing (an existing directory keeps its mode), writes a
// 0600 temporary file in the same directory, syncs it and renames it over
// path, so a crash or a full disk leaves either the previous file or the new
// one. A symlink at path is replaced, never written through. The temporary
// file is removed on any error, and temporary files abandoned by an earlier
// run (a crash, or a write Flush gave up on) are removed once stale.
//
// Errors name the directory and the cause, never the random temporary name.
func writeFile(path string, s Settings) (err error) {
	data, err := encode(s)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err // a *PathError naming the directory that could not be made
	}
	removeStaleTemps(dir, time.Now())
	f, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return writeErr(dir, err)
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = f.Close() // may already be closed; the error is not useful
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return writeErr(dir, err)
	}
	if err := f.Sync(); err != nil {
		return writeErr(dir, err)
	}
	if err := f.Close(); err != nil {
		return writeErr(dir, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return writeErr(dir, err)
	}
	syncDir(dir)
	return nil
}

// tempPattern names the temporary files; tempPrefix and tempSuffix match it.
const (
	tempPattern = ".state-*.json"
	tempPrefix  = ".state-"
	tempSuffix  = ".json"
)

// staleTempAge is how old an abandoned temporary file must be before a save
// removes it. It is far above any real write, so a concurrent drydock's
// in-progress temporary file is never touched.
const staleTempAge = time.Hour

// removeStaleTemps deletes this package's temporary files in dir that were
// last modified before now - staleTempAge. Only regular files and symlinks
// (removed, not followed) with the temporary name are considered. It is best
// effort: errors are ignored, since the save itself does not depend on it.
func removeStaleTemps(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, tempPrefix) || !strings.HasSuffix(name, tempSuffix) {
			continue
		}
		if !e.Type().IsRegular() && e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		info, err := e.Info() // lstat: a link's own time, not its target's
		if err != nil || now.Sub(info.ModTime()) < staleTempAge {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// writeErr reports a failed save step as "<dir>: <op>: <cause>", dropping
// the temporary file's name from *fs.PathError and *os.LinkError so the
// status-line warning stays short, while errors.Is still matches the cause.
func writeErr(dir string, err error) error {
	var le *os.LinkError
	if errors.As(err, &le) {
		return fmt.Errorf("%s: %s: %w", dir, le.Op, le.Err)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("%s: %s: %w", dir, pe.Op, pe.Err)
	}
	return fmt.Errorf("%s: %w", dir, err)
}

// syncDir makes a completed rename durable. It is best effort: some file
// systems do not support syncing a directory, and the rename has already
// replaced the file atomically either way.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

// Saver is the only writer of the settings file. Prepare runs on the UI's
// update goroutine and never blocks on I/O; the closures it returns run
// concurrently (as Bubble Tea commands) and are ordered by sequence number,
// so the file always ends with the latest change written. A nil *Saver is
// valid and never saves.
type Saver struct {
	path     string
	disabled bool // no location, or a newer file that must not be replaced

	// write performs one save; tests replace it to stall or fail writes.
	write func(path string, s Settings) error

	// state guards the fields Prepare updates. It is never held during I/O.
	state     sync.Mutex
	seq       uint64   // last sequence number handed out
	latest    Settings // settings of change seq
	closed    atomic.Bool
	failedOne atomic.Bool // a save error was already reported this session

	// writeMu serializes writes and guards attempted and written.
	writeMu   sync.Mutex
	attempted uint64 // highest sequence number a write was started for
	written   uint64 // highest sequence number successfully written
}

// NewSaver returns the saver for path given Load's result. An empty path
// (Path found no location) or a LoadNewer result gives a saver that never
// writes; LoadIgnored still allows saving, so an invalid file is replaced
// by the first change.
func NewSaver(path string, res LoadResult) *Saver {
	return &Saver{
		path:     path,
		disabled: path == "" || res.Status == LoadNewer,
		write:    writeFile,
	}
}

// Prepare records s as the newest change and returns a closure that writes
// it, or nil when this saver never writes. The closure skips the write when
// a later change was already written or attempted, or once Flush has
// started. It returns the write error only the first time a write fails in
// the session, and nil afterwards, even after successes in between.
func (s *Saver) Prepare(settings Settings) func() error {
	if s == nil || s.disabled {
		return nil
	}
	s.state.Lock()
	s.seq++
	seq := s.seq
	s.latest = settings
	s.state.Unlock()

	return func() error {
		// Fast path only: it spares a closure started after Flush from
		// queueing behind a stalled write. The check under writeMu below is
		// the one that guarantees no closure starts writing once Flush has begun.
		if s.closed.Load() {
			return nil
		}
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		if s.closed.Load() || seq <= s.attempted {
			return nil
		}
		s.attempted = seq
		if err := s.write(s.path, settings); err != nil {
			if s.failedOne.CompareAndSwap(false, true) {
				return err
			}
			return nil
		}
		s.written = seq
		return nil
	}
}

// Flush is called once the UI has exited. It stops every closure that has
// not started writing, then writes the newest change if it was not yet
// written (including one whose write failed), waiting for at most timeout
// in total. A write still running at the deadline is abandoned; the atomic
// rename leaves either the old file or the new one. Flush reports nothing:
// there is no UI left to show a warning in.
func (s *Saver) Flush(timeout time.Duration) {
	if s == nil || s.disabled {
		return
	}
	s.state.Lock()
	s.closed.Store(true)
	seq, latest := s.seq, s.latest
	s.state.Unlock()
	if seq == 0 {
		return
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		if seq <= s.written {
			return
		}
		s.attempted = max(s.attempted, seq)
		if err := s.write(s.path, latest); err == nil {
			s.written = seq
		}
	}()
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
	}
}
