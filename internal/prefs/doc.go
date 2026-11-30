// Package prefs remembers drydock's display settings across runs. It
// resolves the state file location from the environment (Path), reads and
// validates the file without ever blocking or failing the caller (Load), and
// writes it atomically and privately through a Saver, which orders
// concurrent saves so an older change never replaces a newer one.
//
// The package does no UI work and reads no global state: the environment and
// the user-database lookup are injected through Env, so tests stay hermetic.
package prefs
