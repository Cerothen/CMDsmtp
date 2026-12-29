package updater

import (
	"errors"
	"os"
	"os/exec"
)

var errNoHelper = errors.New("there is no update helper on Windows")

func helperReady(string) bool          { return false }
func ask(string, string) error         { return errNoHelper }
func Requested(string) (string, error) { return "", errNoHelper }
func Report(string, Outcome) error     { return errNoHelper }

// Restart starts the program at exe with the same arguments; this one then ends.
func Restart(exe string) error {
	c := exec.Command(exe, os.Args[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Start()
}
