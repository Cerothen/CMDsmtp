// Command linuxpkg builds the packages for Debian, Fedora, Arch and Alpine from packaging/linux/nfpm.yaml. It is a
// module of its own, so that its libraries stay out of the program. .github/scripts/build-all.sh runs it:
//
//	go run -C packaging/linuxpkg . -root ../.. -bin dist/cmdsmtp -licenses THIRD_PARTY_LICENSES.md -arch amd64 -version 2026.12.29.0318 -out dist
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goreleaser/nfpm/v2"
	_ "github.com/goreleaser/nfpm/v2/apk"
	_ "github.com/goreleaser/nfpm/v2/arch"
	_ "github.com/goreleaser/nfpm/v2/deb"
	_ "github.com/goreleaser/nfpm/v2/rpm"
)

func main() {
	root := flag.String("root", ".", "source `folder`; the other paths start there")
	bin := flag.String("bin", "", "the program for Linux")
	licenses := flag.String("licenses", "", "licenses of the libraries")
	arch := flag.String("arch", "amd64", "amd64 or arm64")
	version := flag.String("version", "", "version without v")
	out := flag.String("out", "dist", "output `folder`")
	flag.Parse()
	err := os.Chdir(*root)
	for _, kind := range []string{"deb", "rpm", "archlinux", "apk"} {
		if err == nil {
			err = build(kind, *bin, *licenses, *arch, *version, *out)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "linuxpkg:", err)
		os.Exit(1)
	}
}

// fileName is what internal/updater/package.go looks for in a release.
func fileName(kind, version, arch string) string {
	cpu := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[arch]
	switch kind {
	case "deb":
		return "cmdsmtp_" + version + "_" + arch + ".deb"
	case "rpm":
		return "cmdsmtp-" + version + "-1." + cpu + ".rpm"
	case "archlinux":
		return "cmdsmtp-" + version + "-1-" + cpu + ".pkg.tar.zst"
	}
	return "cmdsmtp_" + version + "_" + cpu + ".apk"
}

func build(kind, bin, licenses, arch, version, out string) error {
	if bin == "" || version == "" || licenses == "" {
		return errors.New("-bin, -licenses and -version are needed")
	}
	release := "1"
	if kind == "deb" {
		release = "" // it would become a part of the version
	}
	values := map[string]string{"PKG_BIN": bin, "PKG_LICENSES": licenses, "PKG_ARCH": arch, "PKG_VERSION": version, "PKG_RELEASE": release}
	raw, err := os.ReadFile("packaging/linux/nfpm.yaml")
	if err != nil {
		return err
	}
	get := func(name string) string { return values[name] }
	config, err := nfpm.ParseWithEnvMapping(strings.NewReader(os.Expand(string(raw), get)), get)
	if err != nil {
		return err
	}
	info, err := config.Get(kind)
	if err != nil {
		return err
	}
	info = nfpm.WithDefaults(info)
	if err := nfpm.Validate(info); err != nil {
		return err
	}
	p, err := nfpm.Get(kind)
	if err != nil {
		return err
	}
	info.Target = filepath.Join(out, fileName(kind, version, arch))
	f, err := os.Create(info.Target)
	if err != nil {
		return err
	}
	if err := errors.Join(p.Package(info, f), f.Close()); err != nil {
		os.Remove(info.Target)
		return err
	}
	fmt.Println(info.Target)
	return nil
}
