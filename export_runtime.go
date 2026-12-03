package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

func exportProject(ctx context.Context, opts exportOptions) (retErr error) {
	progress(1, 5, "Check project")
	paths, err := prepareExportPaths(ctx, opts)
	if err != nil {
		return err
	}
	projectDir, composeFile, output := paths.ProjectDir, paths.ComposeFile, paths.Output
	lifecycle, err := newExportLifecycle(output, projectDir, opts.ProjectName, opts.PreExportHook, opts.PostExportHook)
	if err != nil {
		return err
	}
	defer func() {
		if restartErr := lifecycle.restartIfNeeded(projectDir, opts.ProjectName); restartErr != nil {
			retErr = errors.Join(retErr, restartErr)
		}
		lifecycle.close(&retErr)
	}()
	passphrase, err := exportPassphrase(opts)
	if err != nil {
		return err
	}
	if opts.IncludeSecrets && passphrase == "" {
		if sensitiveFiles, err := findSensitiveEnvFilesWithPolicy(projectDir, makeEnvPolicy(opts)); err != nil {
			return err
		} else if len(sensitiveFiles) > 0 {
			return fmt.Errorf("sensitive environment values found in %s; use --encrypt to include them", strings.Join(sensitiveFiles, ", "))
		}
	}
	composeModel, effectiveTimeout, config, err := prepareExportCompose(ctx, projectDir, opts.ProjectName, opts.StopTimeout)
	if err != nil {
		return err
	}
	opts.StopTimeout = effectiveTimeout
	if err := lifecycle.runPreHook(ctx, opts.PreExportHook, projectDir, opts.ProjectName); err != nil {
		return err
	}

	running, captureMode, err := lifecycle.stop(ctx, projectDir, opts.ProjectName, opts)
	if err != nil {
		return err
	}

	stage, err := os.MkdirTemp("", "docker-portier-export-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := updateOperationJournal(lifecycle.journalPath, lifecycle.journal, "capturing", nil); err != nil {
		return fmt.Errorf("update export journal: %w", err)
	}
	progress(2, 5, "Copy project; write metadata")
	capture, err := captureExportPayload(ctx, stage, projectDir, config, composeModel, opts)
	if err != nil {
		return err
	}
	if opts.Workers < 1 {
		return errors.New("workers must be at least 1")
	}
	progress(4, 5, fmt.Sprintf("Save %s, %s", countLabel(len(capture.Volumes), "volume", "volumes"), countLabel(len(capture.Binds), "bind mount", "bind mounts")))
	if err := archiveVolumes(ctx, stage, capture.Volumes, opts.HelperImage, opts.Workers); err != nil {
		return err
	}
	return finalizeExport(ctx, stage, output, projectDir, composeFile, composeModel, capture.ImageRefs, capture.Images, capture.ImageInventory, capture.DeclaredVolumes, capture.Volumes, capture.Binds, opts, passphrase, running, lifecycle.stopped, lifecycle.gracefulStop, captureMode, lifecycle.journalPath, lifecycle.journal, &lifecycle.restoreAttempted)
}
