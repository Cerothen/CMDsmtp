//go:build !windows

package updater

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// owner must own the helper's folders. Tests aren't always root.
var owner = uint32(0)

// trusted makes sure that dir is a real folder of root that not everybody can write to.
func trusted(dir string) error {
	at, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	s, ok := at.Sys().(*syscall.Stat_t)
	if !at.IsDir() || !ok || s.Uid != owner || at.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("%s must be a folder that belongs to root and that not everybody can write to", dir)
	}
	return nil
}

func helperReady(dir string) bool { return trusted(dir) == nil && writable(dir) }

// ask leaves the version for the helper, whole or not at all.
func ask(dir, v string) error {
	f, err := os.CreateTemp(dir, ".request-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(v + "\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, Request))
}

// Requested takes the version that the service asked for; "" if there is none. The service can write to the folder, so
// the file isn't trusted: no links, small, and gone before it is used, so that a bad one can't come back.
func Requested(dir string) (string, error) {
	if err := trusted(dir); err != nil {
		return "", err
	}
	path := filepath.Join(dir, Request)
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if errors.Is(err, syscall.ENOENT) {
		return "", nil
	}
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(path))
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	at, err := f.Stat()
	if err = errors.Join(err, os.RemoveAll(path)); err != nil {
		return "", err
	}
	if !at.Mode().IsRegular() {
		return "", errors.New("the request isn't a file")
	}
	b, err := io.ReadAll(io.LimitReader(f, 64))
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(b))
	if !valid(v) {
		return "", errors.New("the request names no version")
	}
	return v, nil
}

// Report tells the service how it went.
func Report(dir string, o Outcome) error {
	if err := trusted(dir); err != nil {
		return err
	}
	return o.write(dir, 0o644)
}

// Restart becomes the program at exe, with the same arguments and process number.
func Restart(exe string) error { return syscall.Exec(exe, os.Args, os.Environ()) }
