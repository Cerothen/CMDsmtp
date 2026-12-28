//go:build !windows

package secret

import "os"

// restrict leaves a file to its owner.
func restrict(path string) error { return os.Chmod(path, 0o600) }
