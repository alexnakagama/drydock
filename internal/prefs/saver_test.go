package prefs

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var (
	statsOn   = Settings{Stats: true, Sort: SortName}
	sortCPU   = Settings{Stats: true, Sort: SortCPU}
	sortMEM   = Settings{Stats: true, Sort: SortMEM}
	imagesAll = Settings{Sort: SortName, ImagesAll: true}
)

func statePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "drydock", "state.json")
}

// countingSaver returns a saver whose writes go to the real file and are
// counted.
func countingSaver(path string) (*Saver, *atomic.Int32) {
	s := NewSaver(path, LoadResult{Status: LoadOK})
	var n atomic.Int32
	s.write = func(p string, st Settings) error {
		n.Add(1)
		return writeFile(p, st)
	}
	return s, &n
}

func mustLoad(t *testing.T, path string) Settings {
	t.Helper()
	s, res := Load(path)
	if res.Status != LoadOK {
		t.Fatalf("Load = %+v", res)
	}
	return s
}

func TestSaverWrites(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s := NewSaver(path, LoadResult{Status: LoadOK})
	if err := s.Prepare(statsOn)(); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path); got != statsOn {
		t.Errorf("file = %+v, want %+v", got, statsOn)
	}
}

func TestSaverOutOfOrder(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s, n := countingSaver(path)
	first := s.Prepare(sortCPU)
	second := s.Prepare(sortMEM)
	if err := second(); err != nil {
		t.Fatal(err)
	}
	if err := first(); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path); got != sortMEM {
		t.Errorf("file = %+v, want the later change %+v", got, sortMEM)
	}
	if got := n.Load(); got != 1 {
		t.Errorf("writes = %d, want 1 (the stale one skipped)", got)
	}
}

func TestSaverConcurrent(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s := NewSaver(path, LoadResult{Status: LoadOK})
	sorts := []string{SortName, SortCPU, SortMEM}
	var fns []func() error
	var last Settings
	for i := range 30 {
		last = Settings{Stats: true, Sort: sorts[i%3], ContainersAll: i%2 == 0}
		fns = append(fns, s.Prepare(last))
	}
	var wg sync.WaitGroup
	for i := len(fns) - 1; i >= 0; i-- {
		wg.Go(func() {
			if err := fns[i](); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := mustLoad(t, path); got != last {
		t.Errorf("file = %+v, want the last change %+v", got, last)
	}
}

func TestSaverNeverWrites(t *testing.T) {
	t.Parallel()

	t.Run("nil saver", func(t *testing.T) {
		t.Parallel()
		var s *Saver
		if fn := s.Prepare(statsOn); fn != nil {
			t.Error("Prepare on a nil saver returned a closure")
		}
		s.Flush(time.Second) // must not panic
	})

	t.Run("no path", func(t *testing.T) {
		t.Parallel()
		s := NewSaver("", LoadResult{Status: LoadOK})
		if fn := s.Prepare(statsOn); fn != nil {
			t.Error("Prepare without a path returned a closure")
		}
		s.Flush(time.Second)
	})

	t.Run("newer file", func(t *testing.T) {
		t.Parallel()
		path := writeState(t, `{"version":2,"containers":{"stats":false}}`)
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, res := Load(path)
		if res.Status != LoadNewer {
			t.Fatalf("Load = %+v, want LoadNewer", res)
		}
		s := NewSaver(path, res)
		if fn := s.Prepare(statsOn); fn != nil {
			t.Error("Prepare after LoadNewer returned a closure")
		}
		s.Flush(time.Second)
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Errorf("newer file changed:\n%s", after)
		}
	})
}

func TestSaverReplacesIgnoredFile(t *testing.T) {
	t.Parallel()
	path := writeState(t, `{"version":1,`)
	_, res := Load(path)
	if res.Status != LoadIgnored {
		t.Fatalf("Load = %+v, want LoadIgnored", res)
	}
	s := NewSaver(path, res)
	fn := s.Prepare(statsOn)
	if fn == nil {
		t.Fatal("Prepare after LoadIgnored returned nil")
	}
	if err := fn(); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path); got != statsOn {
		t.Errorf("file = %+v, want %+v", got, statsOn)
	}
}

func TestSaverCreatesMissingDirectory(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a", "b", "drydock", "state.json")
	if err := NewSaver(path, LoadResult{}).Prepare(statsOn)(); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path); got != statsOn {
		t.Errorf("file = %+v, want %+v", got, statsOn)
	}
}

func TestSaverOneErrorOnRepeatedFailures(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	readOnlyDir(t, dir)
	s := NewSaver(path, LoadResult{Status: LoadOK})

	if err := s.Prepare(statsOn)(); err == nil {
		t.Fatal("first failed save returned nil")
	}
	for _, st := range []Settings{sortCPU, sortMEM, imagesAll} {
		if err := s.Prepare(st)(); err != nil {
			t.Errorf("later failed save returned %v, want nil", err)
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file exists after failed saves: %v", err)
	}
}

func TestSaverFailureAfterSuccess(t *testing.T) {
	t.Parallel()
	s := NewSaver(statePath(t), LoadResult{Status: LoadOK})
	errDisk := errors.New("disk full")
	results := []error{errDisk, nil, errDisk, errDisk}
	var calls int
	s.write = func(string, Settings) error {
		err := results[calls]
		calls++
		return err
	}
	if err := s.Prepare(statsOn)(); !errors.Is(err, errDisk) {
		t.Errorf("first failure returned %v, want %v", err, errDisk)
	}
	if err := s.Prepare(sortCPU)(); err != nil {
		t.Errorf("success returned %v", err)
	}
	if err := s.Prepare(sortMEM)(); err != nil {
		t.Errorf("failure after a success returned %v, want nil", err)
	}
	if err := s.Prepare(imagesAll)(); err != nil {
		t.Errorf("another failure returned %v, want nil", err)
	}
	if calls != len(results) {
		t.Errorf("writes attempted = %d, want %d", calls, len(results))
	}
}

func TestSaverLaterSaveSucceeds(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	readOnlyDir(t, dir)
	s := NewSaver(path, LoadResult{Status: LoadOK})
	if err := s.Prepare(statsOn)(); err == nil {
		t.Fatal("save in a read-only directory returned nil")
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.Prepare(sortMEM)(); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path); got != sortMEM {
		t.Errorf("file = %+v, want %+v", got, sortMEM)
	}
}

func TestSaverStaleAfterFailedNewerWrite(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s := NewSaver(path, LoadResult{Status: LoadOK})
	var calls int
	s.write = func(p string, st Settings) error {
		calls++
		return errors.New("disk full")
	}
	older := s.Prepare(sortCPU)
	newer := s.Prepare(sortMEM)
	_ = newer()
	if err := older(); err != nil {
		t.Errorf("stale closure returned %v", err)
	}
	if calls != 1 {
		t.Errorf("writes attempted = %d, want 1: a change older than an attempted one must not be written", calls)
	}
}

func TestFlushWritesUnrunClosure(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s, n := countingSaver(path)
	_ = s.Prepare(sortCPU)
	_ = s.Prepare(sortMEM) // never run, as when Bubble Tea exits first
	s.Flush(2 * time.Second)
	if got := mustLoad(t, path); got != sortMEM {
		t.Errorf("file = %+v, want %+v", got, sortMEM)
	}
	if got := n.Load(); got != 1 {
		t.Errorf("writes = %d, want 1", got)
	}
}

func TestFlushStopsLaterClosures(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s, n := countingSaver(path)
	fn := s.Prepare(sortCPU)
	s.Flush(2 * time.Second)
	if got := n.Load(); got != 1 {
		t.Fatalf("writes after Flush = %d, want 1", got)
	}
	if err := fn(); err != nil {
		t.Errorf("closure after Flush returned %v", err)
	}
	if got := n.Load(); got != 1 {
		t.Errorf("writes = %d, want 1: a closure started after Flush wrote", got)
	}
}

func TestFlushClosedBeforeAnyWrite(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s, n := countingSaver(path)
	// A closure prepared after the newest one Flush saw must not write
	// either, so a write cannot land after Flush has returned.
	_ = s.Prepare(sortCPU)
	s.Flush(2 * time.Second)
	late := s.Prepare(sortMEM)
	if err := late(); err != nil {
		t.Errorf("closure after Flush returned %v", err)
	}
	if got := n.Load(); got != 1 {
		t.Errorf("writes = %d, want 1", got)
	}
	if got := mustLoad(t, path); got != sortCPU {
		t.Errorf("file = %+v, want %+v", got, sortCPU)
	}
}

func TestFlushAfterWriteDoesNotRewrite(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s, n := countingSaver(path)
	if err := s.Prepare(sortCPU)(); err != nil {
		t.Fatal(err)
	}
	s.Flush(2 * time.Second)
	if got := n.Load(); got != 1 {
		t.Errorf("writes = %d, want 1", got)
	}
}

func TestFlushWithoutChanges(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s, n := countingSaver(path)
	s.Flush(2 * time.Second)
	if got := n.Load(); got != 0 {
		t.Errorf("writes = %d, want 0", got)
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Flush with no change created the directory: %v", err)
	}
}

func TestFlushRetriesFailedWrite(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s := NewSaver(path, LoadResult{Status: LoadOK})
	var calls int
	s.write = func(p string, st Settings) error {
		calls++
		if calls == 1 {
			return errors.New("disk full")
		}
		return writeFile(p, st)
	}
	if err := s.Prepare(sortMEM)(); err == nil {
		t.Fatal("failed write returned nil")
	}
	s.Flush(2 * time.Second)
	if got := mustLoad(t, path); got != sortMEM {
		t.Errorf("file = %+v, want %+v", got, sortMEM)
	}
}

// stallingSaver returns a saver whose writes block until release is closed.
func stallingSaver(t *testing.T) (s *Saver, started chan struct{}, release chan struct{}) {
	t.Helper()
	s = NewSaver(statePath(t), LoadResult{Status: LoadOK})
	started = make(chan struct{}, 10)
	release = make(chan struct{})
	s.write = func(string, Settings) error {
		started <- struct{}{}
		<-release
		return nil
	}
	t.Cleanup(func() { close(release) })
	return s, started, release
}

func flushWithin(t *testing.T, s *Saver, timeout, limit time.Duration) {
	t.Helper()
	begin := time.Now()
	done := make(chan struct{})
	go func() {
		s.Flush(timeout)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("Flush(%v) still running after %v", timeout, limit)
	}
	if took := time.Since(begin); took < timeout {
		t.Errorf("Flush returned after %v, before its %v timeout although the write was blocked", took, timeout)
	}
}

func TestFlushTimeoutWhileClosureWrites(t *testing.T) {
	t.Parallel()
	s, started, _ := stallingSaver(t)
	fn := s.Prepare(sortCPU)
	_ = s.Prepare(sortMEM)
	go func() { _ = fn() }()
	<-started // the closure holds the write lock
	flushWithin(t, s, 100*time.Millisecond, 5*time.Second)
}

func TestFlushTimeoutWhileFlushWrites(t *testing.T) {
	t.Parallel()
	s, started, _ := stallingSaver(t)
	_ = s.Prepare(sortCPU)
	flushWithin(t, s, 100*time.Millisecond, 5*time.Second)
	select {
	case <-started:
	default:
		t.Error("Flush did not start the write")
	}
}

func TestPrepareDoesNotBlockOnStalledWrite(t *testing.T) {
	t.Parallel()
	s, started, _ := stallingSaver(t)
	fn := s.Prepare(sortCPU)
	go func() { _ = fn() }()
	<-started // the closure holds the write lock and is stuck in I/O

	done := make(chan func() error, 1)
	go func() { done <- s.Prepare(sortMEM) }()
	select {
	case next := <-done:
		if next == nil {
			t.Error("Prepare returned nil")
		}
	case <-time.After(time.Second):
		t.Fatal("Prepare blocked while a write was stalled")
	}
}

func TestPrepareAndFlushConcurrent(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s := NewSaver(path, LoadResult{Status: LoadOK})
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if fn := s.Prepare(Settings{Stats: true, Sort: SortName, ImagesAll: i%2 == 0}); fn != nil {
				_ = fn()
			}
		})
	}
	wg.Go(func() { s.Flush(2 * time.Second) })
	wg.Wait()
	// Whatever interleaving happened, the file, if written, is valid.
	if _, err := os.Stat(path); err == nil {
		mustLoad(t, path)
	}
}

func TestFlushWaitsForInFlightClosure(t *testing.T) {
	t.Parallel()
	path := statePath(t)
	s := NewSaver(path, LoadResult{Status: LoadOK})
	started := make(chan struct{}, 10)
	release := make(chan struct{})
	var n atomic.Int32
	s.write = func(p string, st Settings) error {
		n.Add(1)
		started <- struct{}{}
		<-release
		return writeFile(p, st)
	}
	fn := s.Prepare(sortMEM) // the newest change, already being written
	closureDone := make(chan error, 1)
	go func() { closureDone <- fn() }()
	<-started

	flushed := make(chan struct{})
	begin := time.Now()
	go func() {
		s.Flush(2 * time.Second)
		close(flushed)
	}()
	time.AfterFunc(50*time.Millisecond, func() { close(release) })

	select {
	case <-flushed:
	case <-time.After(5 * time.Second):
		t.Fatal("Flush did not return")
	}
	if took := time.Since(begin); took >= 2*time.Second {
		t.Errorf("Flush took %v: it should return once the in-flight write finished", took)
	}
	if err := <-closureDone; err != nil {
		t.Fatal(err)
	}
	if got := n.Load(); got != 1 {
		t.Errorf("writes = %d, want 1: Flush rewrote a change the closure had written", got)
	}
	if got := mustLoad(t, path); got != sortMEM {
		t.Errorf("file = %+v, want %+v", got, sortMEM)
	}
}
