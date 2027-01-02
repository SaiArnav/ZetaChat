//go:build !windows

package vault

import "os"

// Folder keeps other users of the computer out of a folder.
func Folder(dir string) error { return os.Chmod(dir, 0o700) }
