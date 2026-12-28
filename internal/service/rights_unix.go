//go:build !windows

package service

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
)

const needRights = "only root can do this; use sudo"

func elevated() bool { return os.Geteuid() == 0 }

// own makes the service's user, if it doesn't exist, and gives it the data.
func own(data string) error {
	u, err := user.Lookup(Name)
	var unknown user.UnknownUserError
	if errors.As(err, &unknown) {
		if b, err := exec.Command("useradd", "--system", "--user-group", "--no-create-home", "--home-dir", data, "--shell", "/usr/sbin/nologin", Name).CombinedOutput(); err != nil {
			return fmt.Errorf("the user %s can't be made: %w: %s", Name, err, b)
		}
		u, err = user.Lookup(Name)
	}
	if err != nil {
		return err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return err
	}
	// Only a folder of CMDsmtp: a slip of the keyboard must not give away the whole home folder.
	list, err := os.ReadDir(data)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(data, "config.yaml")); len(list) > 0 && err != nil {
		return fmt.Errorf("%s holds other things than the data of CMDsmtp; choose an empty folder", data)
	}
	return filepath.WalkDir(data, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(path, uid, gid)
	})
}

// KeepOwner gives files that root just made in the data folder to the folder's owner, so that the service can
// still read them.
func KeepOwner(data string) error {
	at, err := os.Stat(data)
	if err != nil || !elevated() {
		return nil
	}
	s, ok := at.Sys().(*syscall.Stat_t)
	if !ok || s.Uid == 0 {
		return nil
	}
	return filepath.WalkDir(data, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(path, int(s.Uid), int(s.Gid))
	})
}
