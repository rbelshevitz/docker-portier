package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

type exportPaths struct {
	ProjectDir  string
	ComposeFile string
	Output      string
}

func prepareExportPaths(ctx context.Context, opts exportOptions) (exportPaths, error) {
	projectDir, err := filepath.Abs(opts.ProjectDir)
	if err != nil {
		return exportPaths{}, err
	}
	if _, err := os.Stat(projectDir); err != nil {
		return exportPaths{}, fmt.Errorf("project directory: %w", err)
	}
	_, _, daemonLocal := dockerops.ContextInfo(ctx)
	if !daemonLocal {
		return exportPaths{}, errors.New("Docker is running on another host; run docker-portier on that host")
	}
	composeFile, err := findComposeFile(projectDir)
	if err != nil {
		return exportPaths{}, err
	}
	output, err := filepath.Abs(opts.Output)
	if err != nil {
		return exportPaths{}, err
	}
	if output == filepath.Join(projectDir, filepath.Base(output)) {
		return exportPaths{}, errors.New("output archive must not be inside the project directory")
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return exportPaths{}, fmt.Errorf("prepare output directory: %w", err)
	}
	if err := validateExportHook(opts.PreExportHook); err != nil {
		return exportPaths{}, fmt.Errorf("pre-export hook: %w", err)
	}
	if err := validateExportHook(opts.PostExportHook); err != nil {
		return exportPaths{}, fmt.Errorf("post-export hook: %w", err)
	}
	return exportPaths{ProjectDir: projectDir, ComposeFile: composeFile, Output: output}, nil
}
