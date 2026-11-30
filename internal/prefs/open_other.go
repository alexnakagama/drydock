//go:build !unix

package prefs

import "os"

// openNoBlock opens path read-only. Platforms outside unix have no FIFOs
// that block on open.
func openNoBlock(path string) (*os.File, error) {
	return os.Open(path)
}
