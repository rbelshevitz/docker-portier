package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func finishImport(ctx context.Context, journalPath string, journal *operationJournal, manifest Manifest, opts importOptions, target, cloneOverride string) error {
	if opts.Start {
		journal.ComposeMayHaveStarted = true
		if err := updateOperationJournal(journalPath, journal, "starting-compose", nil); err != nil {
			return fmt.Errorf("update import journal: %w", err)
		}
		progress(4, 4, "Start Compose")
		composeFile := filepath.Join(target, filepath.Base(filepath.FromSlash(manifest.ComposeFile)))
		composeFiles := []string{composeFile}
		if cloneOverride != "" {
			composeFiles = append(composeFiles, cloneOverride)
		}
		args := []string{"compose", "-p", manifest.ProjectName}
		for _, file := range composeFiles {
			args = append(args, "-f", file)
		}
		args = append(args, "up", "-d")
		if opts.AllowPull {
			args = append(args, "--pull", "missing")
		} else {
			args = append(args, "--pull", "never")
		}
		if opts.Wait {
			if opts.WaitTimeout < 1 {
				return errors.New("wait-timeout must be at least 1 second")
			}
			args = append(args, "--wait", "--wait-timeout", strconv.Itoa(opts.WaitTimeout))
		}
		if err := dockerops.Run(ctx, target, "docker", args...); err != nil {
			return err
		}
	} else {
		if err := updateOperationJournal(journalPath, journal, "staged", nil); err != nil {
			return fmt.Errorf("update import journal: %w", err)
		}
		progress(4, 4, "Restore staged; not started")
	}
	if err := updateOperationJournal(journalPath, journal, "completed", nil); err != nil {
		return fmt.Errorf("update import journal: %w", err)
	}
	fmt.Println(colorize(ansiGreen, "Restored to: "+target))
	if cloneOverride != "" {
		fmt.Println("Clone mode: start Compose with -f", filepath.Base(filepath.FromSlash(manifest.ComposeFile)), "-f", filepath.Base(cloneOverride))
		fmt.Println("Existing volumes were left untouched.")
	}
	return nil
}
