package service

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	for _, x := range [][2][]string{
		{{"--install"}, {"install"}},
		{{"--data-dir", "/x", "--install"}, {"install", "--data-dir", "/x"}},
		{{"uninstall"}, {"uninstall"}},
		{{"run", "--data-dir", "/x"}, {"run", "--data-dir", "/x"}},
	} {
		if got := Command(x[0]); !slices.Equal(got, x[1]) {
			t.Errorf("%v became %v", x[0], got)
		}
	}
}

func TestPlace(t *testing.T) {
	target := filepath.Join(t.TempDir(), "new", "cmdsmtp")
	for range 2 { // also over an older one
		if err := place(target); err != nil {
			t.Fatal(err)
		}
	}
	self, _ := os.Executable()
	a, _ := os.Stat(self)
	b, err := os.Stat(target)
	if err != nil || a.Size() != b.Size() {
		t.Fatal(b, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".cmdsmtp-*")); len(left) > 0 {
		t.Error("left over:", left)
	}
}

func TestHelperUnit(t *testing.T) {
	got := helperUnit(`/srv/100% "mail"`, "/etc/x.yaml")
	if want := `update --requested --data-dir "/srv/100%% \"mail\"" --config "/etc/x.yaml"` + "\n"; !strings.Contains(got, want) {
		t.Error(got)
	}
}

// The unit in the packages is a file of its own, and must not fall behind.
func TestPackagedUnit(t *testing.T) {
	b, err := os.ReadFile("../../packaging/linux/cmdsmtp.service")
	if err != nil {
		t.Fatal(err)
	}
	ours := strings.NewReplacer("{{Path | cmdEscape}}{{range Arguments}} {{. | cmd}}{{end}}", "/usr/bin/cmdsmtp run --data-dir /var/lib/cmdsmtp",
		"{{Description}}", "CMDsmtp mail relay", "{{UserName}}", Name, "{{WorkingDirectory}}", "/var/lib/cmdsmtp").Replace(unit)
	_, theirs, _ := strings.Cut(string(b), "[Unit]")
	if "[Unit]"+theirs != ours {
		t.Errorf("the packages have\n[Unit]%s\ninstead of\n%s", theirs, ours)
	}
}
