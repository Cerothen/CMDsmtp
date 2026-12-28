package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Cerothen/CMDsmtp/internal/config"
)

type closedOutput struct{}

func (closedOutput) Write([]byte) (int, error) { return 0, errors.New("the handle is invalid") }

func TestLogFileWithoutStandardError(t *testing.T) {
	cfg := &config.Config{}
	cfg.Log.File = filepath.Join(t.TempDir(), "cmdsmtp.log")
	log, done := newLogger(cfg, closedOutput{})
	log.Info("started")
	done()
	if b, err := os.ReadFile(cfg.Log.File); err != nil || !strings.Contains(string(b), "started") {
		t.Fatalf("%q %v", b, err)
	}
}
