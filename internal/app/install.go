package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/config"
	"github.com/Cerothen/CMDsmtp/internal/service"
)

// Install makes CMDsmtp a service of the system and waits until it answers.
func Install(ctx context.Context, o Options) error {
	dir, err := filepath.Abs(o.DataDir)
	if err != nil {
		return err
	}
	if o.ConfigPath != "" {
		if o.ConfigPath, err = filepath.Abs(o.ConfigPath); err != nil {
			return err
		}
	}
	if err := service.Install(dir, o.ConfigPath, o.Stderr); err != nil {
		return err
	}
	o.DataDir = dir
	for range 60 {
		if err = HealthCheck(ctx, o); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	if err != nil {
		return fmt.Errorf("the service was started but doesn't answer; its log says why: %w", err)
	}
	path := o.ConfigPath
	if path == "" {
		path = filepath.Join(dir, "config.yaml")
	}
	cfg, err := config.Load(path, dir)
	if err != nil {
		return err
	}
	fmt.Fprintf(o.Stderr, "  web      %s\n", cfg.UI.Bind)
	if b, err := os.ReadFile(filepath.Join(dir, passwordFile)); err == nil {
		fmt.Fprintf(o.Stderr, "\nSign in with\n\n  name      %s\n  password  %s\n", cfg.Admin.Username, strings.TrimSpace(string(b)))
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
