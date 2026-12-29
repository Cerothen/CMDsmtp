//go:build !linux

package updater

func hasCapability(string) bool { return false }
