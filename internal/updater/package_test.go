//go:build linux

package updater

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPackageNames(t *testing.T) {
	// The same names as in packaging/linuxpkg.
	want := []string{"cmdsmtp_1.2.3_arm64.deb", "cmdsmtp-1.2.3-1.aarch64.rpm", "cmdsmtp-1.2.3-1-aarch64.pkg.tar.zst", "cmdsmtp_1.2.3_aarch64.apk"}
	for i := range tools {
		if got := tools[i].file("1.2.3", "arm64", "aarch64"); got != want[i] {
			t.Error(got)
		}
	}
}

// A pretended package manager notes what it installs.
func TestPackage(t *testing.T) {
	pretend(t)
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	script := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+text+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	before := tools
	t.Cleanup(func() { tools = before })
	tools = []tool{{
		owner:   []string{script("owner", "echo cmdsmtp: here")},
		file:    func(v, _, _ string) string { return programName(v, runtime.GOOS, runtime.GOARCH) },
		about:   []string{script("about", `echo "cmdsmtp $(basename "$1" | cut -d- -f2)-1"`)},
		install: []string{script("install", `basename "$1" | cut -d- -f2 >> `+log)},
	}}
	ctx := context.Background()
	list, err := Fetch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := GetPackage(ctx, list, Pick(list, next, true), "/usr/local/bin/cmdsmtp", current); p != nil || err != nil {
		t.Fatal(p, err)
	}
	p, err := GetPackage(ctx, list, Pick(list, next, true), PackagedExe, current)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Install(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.GoBack(ctx); err != nil {
		t.Fatal(err)
	}
	if got := read(log); got != next+"\n"+current+"\n" {
		t.Error(got)
	}
	p.Close()
	if exists(p.dir) {
		t.Error("the downloads are still there")
	}
	// A build that was never released has no way back, and says so.
	p, err = GetPackage(ctx, list, Pick(list, next, true), PackagedExe, "2026.12.01.0901")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.GoBack(ctx) == nil {
		t.Error("went back to nothing")
	}
	tools[0].about = []string{script("about", "echo other 1.0")}
	if _, err := GetPackage(ctx, list, Pick(list, next, true), PackagedExe, current); err == nil {
		t.Error("took another package")
	}
}
