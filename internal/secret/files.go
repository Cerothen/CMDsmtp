package secret

import (
	"errors"
	"os"
)

// Restrict leaves a file to its owner (on Windows also to the system and administrators).
func Restrict(path string) error { return restrict(path) }

// WritePrivateFile writes a new file that only its owner can read. It never replaces one.
func WritePrivateFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := restrict(path); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Sync(), f.Close())
}
