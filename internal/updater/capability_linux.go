package updater

import (
	"os"
	"syscall"
)

// hasCapability finds a program that was allowed to open low ports with setcap. Only root can do that again.
func hasCapability(exe string) bool {
	n, err := syscall.Getxattr(exe, "security.capability", nil)
	return err == nil && n > 0 && os.Geteuid() != 0
}
