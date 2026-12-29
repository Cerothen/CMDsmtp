package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Cerothen/CMDsmtp/internal/updater"
)

// The service can't change its own program. This pair of units does it when the service asks; see updater.Spool.
const (
	helperPath    = "/etc/systemd/system/cmdsmtp-update.path"
	helperService = "/etc/systemd/system/cmdsmtp-update.service"

	pathUnit = `# To keep the web interface from installing updates: systemctl mask --now cmdsmtp-update.path
[Unit]
Description=Watch for updates of CMDsmtp that its web interface asks for

[Path]
PathExists=` + updater.Spool + "/" + updater.Request + `

[Install]
WantedBy=multi-user.target
`
	serviceUnit = `[Unit]
Description=Install an update of CMDsmtp
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
ExecStart=%s
TimeoutStartSec=30min
NoNewPrivileges=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectSystem=strict
ProtectHome=read-only
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
ReadWritePaths=%s ` + updater.Spool + ` ` + updater.Status + `
`
)

// quoted is a word of a command in a unit.
func quoted(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`).Replace(s) + `"`
}

func helperUnit(data, configPath string) string {
	command := []string{Program(), "update", "--requested", "--data-dir", quoted(data)}
	if configPath != "" {
		command = append(command, "--config", quoted(configPath))
	}
	return fmt.Sprintf(serviceUnit, strings.Join(command, " "), filepath.Dir(Program()))
}

func installHelper(data, configPath string) error {
	g, err := user.LookupGroup(Name)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return err
	}
	for _, d := range []struct {
		path  string
		group int
		mode  os.FileMode
	}{{updater.Spool, gid, 0o770}, {updater.Status, 0, 0o755}} {
		if err := os.MkdirAll(d.path, 0o700); err != nil {
			return err
		}
		if err := errors.Join(os.Lchown(d.path, 0, d.group), os.Chmod(d.path, d.mode)); err != nil {
			return err
		}
	}
	if err := errors.Join(os.WriteFile(helperPath, []byte(pathUnit), 0o644), os.WriteFile(helperService, []byte(helperUnit(data, configPath)), 0o644)); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "--now", filepath.Base(helperPath)}} {
		if b, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s: %w: %s", args[0], err, b)
		}
	}
	return nil
}

func removeHelper() {
	exec.Command("systemctl", "disable", "--now", filepath.Base(helperPath)).Run()
	os.Remove(helperPath)
	os.Remove(helperService)
	exec.Command("systemctl", "daemon-reload").Run()
	os.RemoveAll(updater.Spool)
	os.RemoveAll(updater.Status)
}
