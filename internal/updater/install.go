package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// How this installation is updated.
const (
	BySelf   = "self"   // it replaces its own program
	ByHelper = "helper" // the service's helper does, as root
	ByHand   = "hand"   // see Reason
)

// Install says how CMDsmtp was installed.
type Install struct {
	How    string `json:"how"`
	Reason string `json:"reason,omitempty"` // development, container, flatpak, package, capability or no_permission
	exe    string
}

// Executable is the path of the running program, without links. Ask before an update moves the file.
func Executable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real
	}
	return exe
}

func detect(version, exe, spool string) Install {
	in := Install{How: ByHand, exe: exe}
	switch {
	case !valid(version):
		in.Reason = "development"
	case os.Getenv("FLATPAK_ID") != "":
		in.Reason = "flatpak"
	case exists("/.dockerenv") || exists("/run/.containerenv") || os.Getenv("KUBERNETES_SERVICE_HOST") != "":
		in.Reason = "container"
	case helperReady(spool):
		in.How = ByHelper
	case packaged(exe):
		in.Reason = "package"
	case exe == "" || !writable(filepath.Dir(exe)):
		in.Reason = "no_permission"
	case hasCapability(exe):
		in.Reason = "capability" // a new file wouldn't have the right to open port 25
	default:
		in.How = BySelf
	}
	return in
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".update-*")
	if err != nil {
		return false
	}
	f.Close()
	return os.Remove(f.Name()) == nil
}

// The names beside the program: the next one until it is in place, the one before until the new one has proved itself,
// and one that didn't start. Windows can't delete a program that runs, and starts only .exe files.
func beside(exe, what string) string {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	return strings.TrimSuffix(exe, ext) + "." + what + ext
}

// Replace puts the program of a release in the place of exe, and keeps the old one until Settle or GoBack.
func Replace(ctx context.Context, r *Release, exe string) error {
	bin, err := r.download(ctx, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	next, old := beside(exe, "new"), beside(exe, "old")
	os.Remove(next)
	defer os.Remove(next)
	if err := os.WriteFile(next, bin, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(next, 0o755); err != nil { // whatever the umask says
		return err
	}
	if err := runs(ctx, next, r.Version); err != nil {
		return err
	}
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(next, exe); err != nil {
		return errors.Join(err, os.Rename(old, exe))
	}
	return nil
}

// runs starts a downloaded program, so that one that can't run here is never put in place.
func runs(ctx context.Context, bin, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return fmt.Errorf("the new program doesn't run here: %w", err)
	}
	if got := strings.TrimSpace(string(out)); got != want {
		return fmt.Errorf("the new program says it is %q, not %s", got, want)
	}
	return nil
}

// Swap exchanges the program with the one before.
func Swap(exe string) error {
	old, failed := beside(exe, "old"), beside(exe, "failed")
	if !exists(old) {
		return errors.New("the program before the update is gone")
	}
	os.Remove(failed)
	if err := os.Rename(exe, failed); err != nil {
		return err
	}
	if err := os.Rename(old, exe); err != nil {
		return errors.Join(err, os.Rename(failed, exe))
	}
	return os.Rename(failed, old)
}

// Clean removes what an update left beside the program.
func Clean(exe string) {
	for _, what := range []string{"new", "old", "failed"} {
		os.Remove(beside(exe, what))
	}
}

// Outcome is what is known about the last update. It is kept in a file, because the program that began the update
// isn't the one that sees how it ended.
type Outcome struct {
	From    string    `json:"from"`
	Version string    `json:"version"`
	Done    bool      `json:"done"`
	Error   string    `json:"error,omitempty"`
	Starts  int       `json:"starts,omitempty"` // of the new program, until it is done
	Steps   []int     `json:"steps,omitempty"`  // of the databases before the update
	At      time.Time `json:"at"`
}

// outcomeFile is in the data folder, or in that of the helper.
const outcomeFile = "update.json"

func readOutcome(dir string) (o Outcome, err error) {
	b, err := os.ReadFile(filepath.Join(dir, outcomeFile))
	if err == nil {
		err = json.Unmarshal(b, &o)
	}
	return o, err
}

func (o Outcome) write(dir string, mode os.FileMode) error {
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".update-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close(), os.Chmod(f.Name(), mode)); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, outcomeFile))
}

func (o Outcome) pending(version string) bool {
	return !o.Done && o.Error == "" && o.Version == version
}

// mostStarts is how often a new program may start without lasting. One that is killed or crashes can't say so itself.
const mostStarts = 3

// Starting counts the start of a program that an update has just put in place, and says whether it had its chances.
func Starting(dir, version string) (gaveUp bool) {
	o, err := readOutcome(dir)
	if err != nil || !o.pending(version) {
		return false
	}
	o.Starts++
	return o.write(dir, 0o600) == nil && o.Starts > mostStarts
}

// GoBack puts the program before the update back, if this one came with an update and hasn't lasted yet. It doesn't
// if the databases have changed since, because the old program can't read them. steps tells how they are now.
func GoBack(dir, exe, version string, why error, steps func() []int) bool {
	o, err := readOutcome(dir)
	if err != nil || !o.pending(version) {
		return false
	}
	now := steps()
	if len(now) != len(o.Steps) {
		return false
	}
	for i := range now {
		if now[i] != o.Steps[i] {
			return false
		}
	}
	if Swap(exe) != nil {
		return false
	}
	o.Error, o.At = why.Error(), time.Now()
	_ = o.write(dir, 0o600)
	return true
}
