package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// PackagedExe is where the packages for Debian, Fedora, Arch and Alpine put the program. "cmdsmtp install" uses
// another place, so the path tells them apart.
const PackagedExe = "/usr/bin/" + program

func packaged(exe string) bool { return runtime.GOOS == "linux" && exe == PackagedExe }

// tool is a package manager. packaging/linuxpkg makes the files and gives them these names.
type tool struct {
	owner   []string // prints which package PackagedExe belongs to
	file    func(version, arch, cpu string) string
	about   []string // prints name and version of the package in a file, whose path is added
	install []string // installs a file, also over a newer version
}

var tools = []tool{
	{
		owner:   []string{"dpkg-query", "-S", PackagedExe},
		file:    func(v, arch, _ string) string { return program + "_" + v + "_" + arch + ".deb" },
		about:   []string{"dpkg-deb", "-W", "--showformat=${Package} ${Version}"},
		install: []string{"dpkg", "-i"},
	},
	{
		owner:   []string{"rpm", "-qf", "--queryformat", "%{NAME}", PackagedExe},
		file:    func(v, _, cpu string) string { return program + "-" + v + "-1." + cpu + ".rpm" },
		about:   []string{"rpm", "-qp", "--queryformat", "%{NAME} %{VERSION}"},
		install: []string{"rpm", "-U", "--oldpackage"},
	},
	{
		owner:   []string{"pacman", "-Qqo", PackagedExe},
		file:    func(v, _, cpu string) string { return program + "-" + v + "-1-" + cpu + ".pkg.tar.zst" },
		about:   []string{"pacman", "-Qp"},
		install: []string{"pacman", "-U", "--noconfirm"},
	},
	{
		owner:   []string{"apk", "info", "-q", "-W", PackagedExe},
		file:    func(v, _, cpu string) string { return program + "_" + v + "_" + cpu + ".apk" },
		install: []string{"apk", "add", "--allow-untrusted"}, // it isn't signed; the checksum has been compared
	},
}

func (t *tool) name(v string) string {
	return t.file(v, runtime.GOARCH, map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH])
}

func command(ctx context.Context, words []string, more ...string) (string, error) {
	c := exec.CommandContext(ctx, words[0], append(words[1:len(words):len(words)], more...)...)
	c.Env = append(os.Environ(), "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive")
	var notes strings.Builder // pacman, for one, warns there while all is well
	c.Stderr = &notes
	b, err := c.Output()
	out := strings.TrimSpace(string(b))
	if err != nil {
		err = fmt.Errorf("%s: %w: %s", words[0], err, strings.TrimSpace(out+"\n"+notes.String()))
	}
	return out, err
}

func findTool(ctx context.Context) (*tool, error) {
	for i := range tools {
		if _, err := exec.LookPath(tools[i].owner[0]); err != nil {
			continue
		}
		if out, err := command(ctx, tools[i].owner); err == nil && strings.HasPrefix(out, program) {
			return &tools[i], nil
		}
	}
	return nil, errors.New("no package manager here knows " + PackagedExe)
}

// Package is an update of a program that a package manager installed.
type Package struct {
	tool     *tool
	dir      string
	new, old string // old is empty if the running version isn't a release any more
}

// GetPackage fetches the package of a release, and that of the running version for the way back. nil: exe doesn't
// come from a package.
func GetPackage(ctx context.Context, list []Release, r *Release, exe, version string) (*Package, error) {
	if !packaged(exe) {
		return nil, nil
	}
	t, err := findTool(ctx)
	if err != nil {
		return nil, err
	}
	p := &Package{tool: t}
	if p.dir, err = os.MkdirTemp("", program+"-update-"); err != nil { // only its owner can write there
		return nil, err
	}
	if p.new, err = p.fetch(ctx, r); err != nil {
		p.Close()
		return nil, err
	}
	if before := Pick(list, version, true); before != nil {
		if p.old, err = p.fetch(ctx, before); err != nil {
			p.Close()
			return nil, fmt.Errorf("the package of this version, for the way back: %w", err)
		}
	}
	return p, nil
}

func (p *Package) fetch(ctx context.Context, r *Release) (string, error) {
	name := p.tool.name(r.Version)
	b, err := r.verified(ctx, name)
	if err != nil {
		return "", err
	}
	path := filepath.Join(p.dir, name)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return "", err
	}
	if p.tool.about == nil {
		return path, nil
	}
	got, err := command(ctx, p.tool.about, path)
	if err != nil {
		return "", err
	}
	if want := program + " " + r.Version; got != want && got != want+"-1" {
		return "", fmt.Errorf("%s holds %q, not %s", name, got, want)
	}
	return path, nil
}

// Install lets the package manager install the new version. Its scripts restart the service.
func (p *Package) Install(ctx context.Context) error {
	_, err := command(ctx, p.tool.install, p.new)
	return err
}

// GoBack installs the version before again.
func (p *Package) GoBack(ctx context.Context) error {
	if p.old == "" {
		return errors.New("the version before isn't among the releases, so it can't come back by itself")
	}
	_, err := command(ctx, p.tool.install, p.old)
	return err
}

// Close removes the downloads.
func (p *Package) Close() { os.RemoveAll(p.dir) }
