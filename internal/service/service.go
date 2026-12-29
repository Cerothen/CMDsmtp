// Package service makes CMDsmtp start with the computer.
package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/kardianos/service"

	"github.com/Cerothen/CMDsmtp/internal/updater"
)

// Name is that of the service and, on Linux, of its user.
const Name = "cmdsmtp"

// ErrRestart ends the program so that the one an update has put in its place can start.
var ErrRestart = errors.New("restart")

// logFile is for systems that don't keep what a service writes.
const logFile = "cmdsmtp.log"

// DataDir is where an installed CMDsmtp keeps its data.
func DataDir() string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(os.Getenv("ProgramData"), "CMDsmtp")
	case "darwin":
		return "/Library/Application Support/CMDsmtp"
	case "freebsd":
		return "/var/db/cmdsmtp"
	}
	return "/var/lib/cmdsmtp"
}

// Program is where the installed program is.
func Program() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramFiles"), "CMDsmtp", "cmdsmtp.exe")
	}
	return "/usr/local/bin/cmdsmtp"
}

// unit gives the service its own user, the right to open ports below 1024, and little else.
const unit = `[Unit]
Description={{Description}}
Wants=network-online.target
After=network-online.target

[Service]
ExecStart={{Path | cmdEscape}}{{range Arguments}} {{. | cmd}}{{end}}
User={{UserName}}
Restart=on-failure
RestartSec=5
TimeoutStopSec=90
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectSystem=strict
ProtectHome=read-only
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
UMask=0077
ReadWritePaths="{{WorkingDirectory}}"
ReadWritePaths=-` + updater.Spool + `

[Install]
WantedBy=multi-user.target
`

func config(data, configPath string) *service.Config {
	c := &service.Config{Name: Name, DisplayName: "CMDsmtp", Description: "CMDsmtp mail relay", Executable: Program(), WorkingDirectory: data,
		Arguments: []string{"run", "--data-dir", data}, Option: service.KeyValue{"RunAtLoad": true, "OnFailure": "restart", "OnFailureDelayDuration": "5s"}}
	if configPath != "" {
		c.Arguments = append(c.Arguments, "--config", configPath)
	}
	if systemd() {
		c.UserName, c.Option["SystemdScript"] = Name, unit
	} else {
		c.Arguments = append(c.Arguments, "--log-file", logFile)
	}
	return c
}

func systemd() bool { return service.Platform() == "linux-systemd" }

type idle struct{}

func (idle) Start(service.Service) error { return nil }
func (idle) Stop(service.Service) error  { return nil }

var errPackaged = errors.New("CMDsmtp was installed as a package here; use the package manager of this system")

// packaged says whether a package of the system brought CMDsmtp. Its files come and go together.
func packaged() bool {
	_, err := os.Stat("/usr/lib/cmdsmtp/setup.sh")
	return err == nil
}

// Install puts this program in its place and starts it as a service. An installed one is replaced, so this is also
// how to update.
func Install(data, configPath string, out io.Writer) error {
	if !elevated() {
		return errors.New(needRights)
	}
	if packaged() {
		return errPackaged
	}
	s, err := service.New(idle{}, config(data, configPath))
	if err != nil {
		return err
	}
	_, err = s.Status()
	installed := !errors.Is(err, service.ErrNotInstalled)
	if _, err := os.Stat(filepath.Join(data, "config.yaml")); installed && configPath == "" && err != nil {
		return fmt.Errorf("the installed service keeps its data somewhere else than in %s; name the same folder with --data-dir, or uninstall it first", data)
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	if systemd() {
		if err := own(data); err != nil {
			return err
		}
	}
	if installed {
		s.Stop() // fails if it isn't running
		if err := s.Uninstall(); err != nil {
			return fmt.Errorf("the old service can't be removed: %w", err)
		}
	}
	if err := place(Program()); err != nil {
		return err
	}
	if err := s.Install(); err != nil {
		return err
	}
	if systemd() {
		if err := installHelper(data, configPath); err != nil {
			return fmt.Errorf("the update helper can't be installed: %w", err)
		}
	}
	if err := s.Start(); err != nil {
		return fmt.Errorf("the service was installed but doesn't start: %w", err)
	}
	fmt.Fprintf(out, "Installed the service %s.\n\n  program  %s\n  data     %s\n", Name, Program(), data)
	return nil
}

// Restart starts the installed service again with the program that is now in its place. It does nothing, and returns
// false, if exe isn't the program of a service.
func Restart(exe string) (bool, error) {
	if exe != Program() {
		return false, nil
	}
	s, err := service.New(idle{}, config(DataDir(), ""))
	if err != nil {
		return false, err
	}
	if _, err := s.Status(); errors.Is(err, service.ErrNotInstalled) {
		return false, nil
	}
	return true, s.Restart()
}

// Uninstall leaves the data alone.
func Uninstall(out io.Writer) error {
	if !elevated() {
		return errors.New(needRights)
	}
	s, err := service.New(idle{}, config(DataDir(), ""))
	if err != nil {
		return err
	}
	if _, err := s.Status(); errors.Is(err, service.ErrNotInstalled) {
		return errors.New("the service isn't installed")
	}
	if _, err := os.Stat(Program()); err != nil && packaged() {
		return errPackaged
	}
	s.Stop()
	if err := s.Uninstall(); err != nil {
		return err
	}
	if systemd() {
		removeHelper()
	}
	fmt.Fprintf(out, "Removed the service %s. Its data stays, by default in %s.\n", Name, DataDir())
	if err := os.Remove(Program()); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(out, "Delete %s by hand.\n", Program()) // Windows doesn't delete a program that runs
	}
	return nil
}

// place copies the running program to where the service expects it.
func place(target string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return err
	}
	if a, err := os.Stat(self); err == nil {
		if b, err := os.Stat(target); err == nil && os.SameFile(a, b) {
			return nil
		}
	}
	in, err := os.Open(self)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".cmdsmtp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, in)
	if err = errors.Join(err, f.Chmod(0o755), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}

// Run lets Windows start and stop the program. Everywhere else, and in a console, it only calls f.
func Run(ctx context.Context, f func(context.Context) error) error {
	if runtime.GOOS != "windows" || service.Interactive() {
		return f(ctx)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p := &program{f: func() error { return f(ctx) }, cancel: cancel, done: make(chan struct{})}
	s, err := service.New(p, config(DataDir(), ""))
	if err != nil {
		return err
	}
	return s.Run()
}

type program struct {
	f      func() error
	cancel context.CancelFunc
	done   chan struct{}
}

func (p *program) Start(s service.Service) error {
	go func() {
		err := p.f()
		close(p.done)
		if err != nil {
			if log, e := s.SystemLogger(nil); e == nil && !errors.Is(err, ErrRestart) {
				log.Error(err)
			}
			os.Exit(1) // Windows then starts it again
		}
	}()
	return nil
}

func (p *program) Stop(service.Service) error {
	p.cancel()
	<-p.done
	return nil
}

// Command turns the flags that people know from other programs into commands.
func Command(args []string) []string {
	for _, c := range []string{"install", "uninstall"} {
		if i := slices.IndexFunc(args, func(a string) bool { return a == "--"+c || a == "-"+c }); i >= 0 {
			return append([]string{c}, slices.Delete(slices.Clone(args), i, i+1)...)
		}
	}
	return args
}
