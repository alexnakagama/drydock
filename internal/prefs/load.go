package prefs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
)

// formatVersion is the file format this build reads and writes.
const formatVersion = 1

// maxFileSize bounds how much Load reads, so a huge file or a link to an
// endless device cannot stall startup.
const maxFileSize = 64 << 10

// LoadStatus says whether the file's settings were used.
type LoadStatus int

const (
	// LoadOK: the file was missing (defaults) or usable.
	LoadOK LoadStatus = iota
	// LoadIgnored: the file exists but could not be used; the defaults are
	// returned and the next save replaces it.
	LoadIgnored
	// LoadNewer: the file was written by a newer drydock; the defaults are
	// returned and nothing is saved, so the file is never downgraded.
	LoadNewer
)

// LoadResult is Load's verdict. Err explains a LoadIgnored or LoadNewer
// result for the user-visible warning; it is nil for LoadOK. Its text does
// not include the path.
type LoadResult struct {
	Status LoadStatus
	Err    error
}

// ErrNewer is LoadResult.Err for a file written by a newer drydock.
var ErrNewer = errors.New("written by a newer drydock")

var (
	errNotRegular   = errors.New("not a regular file")
	errTooLarge     = fmt.Errorf("larger than %d KiB", maxFileSize>>10)
	errNotObject    = errors.New("not a JSON object")
	errNoVersion    = errors.New("no format version")
	errVersionValue = errors.New("invalid format version")
)

// Load reads the settings at path. It never blocks on a special file and
// never fails: a missing file gives the defaults and LoadOK; a path that is
// not a regular file (checked on the open descriptor), a read error, a file
// over 64 KiB, invalid JSON, a top level that is not an object, or a version
// that is missing, not an integer or below 1 give the defaults and
// LoadIgnored; a version above formatVersion gives the defaults and
// LoadNewer. In a usable file, a field or group with an unknown value or the
// wrong JSON type takes its default, and unknown keys are ignored.
// Symlinks are followed.
func Load(path string) (Settings, LoadResult) {
	data, err := readLimited(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Defaults(), LoadResult{Status: LoadOK}
		}
		return Defaults(), LoadResult{Status: LoadIgnored, Err: err}
	}
	s, res := decode(data)
	if res.Status != LoadOK {
		return Defaults(), res
	}
	return s, res
}

// readLimited opens path without blocking, rejects anything but a regular
// file before reading, and reads at most maxFileSize bytes. Errors carry no
// path, since the caller's warning names it.
func readLimited(path string) ([]byte, error) {
	f, err := openNoBlock(path)
	if err != nil {
		return nil, unwrapPath(err)
	}
	defer func() { _ = f.Close() }() // read-only; a close error loses nothing
	fi, err := f.Stat()
	if err != nil {
		return nil, unwrapPath(err)
	}
	if !fi.Mode().IsRegular() {
		return nil, errNotRegular
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, unwrapPath(err)
	}
	if len(data) > maxFileSize {
		return nil, errTooLarge
	}
	return data, nil
}

// unwrapPath drops the path from a *fs.PathError, keeping the operation and
// the cause, so errors.Is still matches the underlying errno.
func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("%s: %w", pe.Op, pe.Err)
	}
	return err
}

// decode validates the top level and version, then reads each setting on
// its own so one bad value never discards the others.
func decode(data []byte) (Settings, LoadResult) {
	ignored := func(err error) (Settings, LoadResult) {
		return Settings{}, LoadResult{Status: LoadIgnored, Err: err}
	}
	if !json.Valid(data) {
		return ignored(invalidJSON(data))
	}
	top := object(data)
	if top == nil {
		return ignored(errNotObject)
	}
	raw, ok := top["version"]
	if !ok {
		return ignored(errNoVersion)
	}
	switch version, err := parseVersion(raw); {
	case errors.Is(err, strconv.ErrRange) && !bytes.HasPrefix(raw, []byte("-")):
		// A positive integer too large for int64 is still newer.
		return Settings{}, LoadResult{Status: LoadNewer, Err: ErrNewer}
	case err != nil || version < 1:
		return ignored(errVersionValue)
	case version > formatVersion:
		return Settings{}, LoadResult{Status: LoadNewer, Err: ErrNewer}
	}

	s := Defaults()
	if c := object(top["containers"]); c != nil {
		decodeField(c, "stats", &s.Stats)
		var sort string
		sortKnown := decodeField(c, "sort", &sort) && validSort(sort)
		if sortKnown {
			s.Sort = sort
		}
		decodeField(c, "all", &s.ContainersAll)
		if sortKnown {
			decodeField(c, "reverse", &s.SortReverse)
		}
	}
	if i := object(top["images"]); i != nil {
		decodeField(i, "all", &s.ImagesAll)
		s.ImagesSort = decodeViewSort(i, validImagesSort)
	}
	s.VolumesSort = decodeViewSort(object(top["volumes"]), validUseSort)
	s.NetworksSort = decodeViewSort(object(top["networks"]), validUseSort)
	s.ProjectsSort = decodeViewSort(object(top["projects"]), validProjectsSort)
	if l := object(top["layout"]); l != nil {
		var detail bool
		if decodeField(l, "detail", &detail) {
			s.HideDetail = !detail
		}
	}
	if in := object(top["input"]); in != nil {
		var mouse bool
		if decodeField(in, "mouse", &mouse) {
			s.NoMouse = !mouse
		}
	}
	if l := object(top["logs"]); l != nil {
		decodeField(l, "wrap", &s.LogsWrap)
		decodeField(l, "timestamps", &s.LogsTimestamps)
	}
	return s, LoadResult{Status: LoadOK}
}

// invalidJSON describes why data is not JSON, without echoing its content.
func invalidJSON(data []byte) error {
	var v any
	var se *json.SyntaxError
	if err := json.Unmarshal(data, &v); errors.As(err, &se) {
		return fmt.Errorf("invalid JSON at byte %d", se.Offset)
	}
	return errors.New("invalid JSON")
}

// object decodes raw as a JSON object, or returns nil when raw is absent,
// null or another JSON type.
func object(raw json.RawMessage) map[string]json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

// decodeField sets *dst from m[key] when it is present, not null and of the
// right JSON type, and reports whether it did. Otherwise *dst is untouched.
func decodeField[T bool | string](m map[string]json.RawMessage, key string, dst *T) bool {
	raw, ok := m[key]
	if !ok || string(raw) == "null" {
		return false
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return false
	}
	*dst = v
	return true
}

// decodeViewSort reads "sort" and "reverse" from a view's group g (nil when
// the group is absent or not an object). A missing, mistyped or unrecognized
// sort gives the zero value, so its direction is dropped too; a mistyped
// reverse alone is ignored.
func decodeViewSort(g map[string]json.RawMessage, valid func(string) bool) ViewSort {
	var v ViewSort
	if !decodeField(g, "sort", &v.Sort) || !valid(v.Sort) {
		return ViewSort{}
	}
	decodeField(g, "reverse", &v.Reverse)
	return v.canonical(valid)
}

// parseVersion accepts only a JSON integer literal: a string, a fraction
// or an exponent is rejected.
func parseVersion(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 || (raw[0] != '-' && (raw[0] < '0' || raw[0] > '9')) {
		return 0, errVersionValue
	}
	return strconv.ParseInt(string(raw), 10, 64)
}
