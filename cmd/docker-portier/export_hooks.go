package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func restartExportedProject(projectDir, projectName string) error {
	if err := restoreFileSizeLimit(); err != nil {
		return fmt.Errorf("restore file-size limit before restart: %w", err)
	}
	restartCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return dockerops.Compose(restartCtx, projectDir, projectName, "start")
}

func restoreFileSizeLimit() error {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		return err
	}
	if limit.Cur >= limit.Max {
		return nil
	}
	limit.Cur = limit.Max
	return syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit)
}

func validateExportHook(path string) error {
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		return errors.New("hook path must be absolute")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("hook is not a regular file")
	}
	if info.Mode()&0o111 == 0 {
		return errors.New("hook is not executable")
	}
	return nil
}

func runExportHook(ctx context.Context, path, projectDir, projectName, phase string) error {
	cmd := exec.CommandContext(ctx, path)
	cmd.Dir = projectDir
	cmd.Env = append(os.Environ(), "PORTIER_PROJECT_DIR="+projectDir, "PORTIER_PROJECT_NAME="+projectName, "PORTIER_HOOK_PHASE="+phase)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s hook %s failed: %w", phase, path, err)
	}
	return nil
}
