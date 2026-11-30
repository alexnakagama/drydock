//go:build unix

package prefs

import (
	"os"
	"syscall"
)

// openNoBlock opens path read-only with O_NONBLOCK, so opening a FIFO that
// has no writer returns at once instead of blocking, and with O_NOCTTY, so
// a terminal device in place of the file never becomes the controlling
// terminal. Reads of a regular file are unaffected by either flag.
func openNoBlock(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
}
