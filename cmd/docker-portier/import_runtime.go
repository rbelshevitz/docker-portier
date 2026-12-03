package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func importArchive(ctx context.Context, archivePath string, opts importOptions) (retErr error) {
	progress(1, 4, "Unpack; verify archive")
	passphrase, err := archivePassphrase(archivePath, opts.PassphraseFile)
	if err != nil {
		return err
	}
	stage, cleanup, err := unpackToTemp(archivePath, passphrase)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := verifyStage(stage); err != nil {
		return err
	}
	manifest, err := readManifest(stage)
	if err != nil {
		return err
	}
	if err := validateManifest(manifest); err != nil {
		return err
	}
	if err := rejectExternalBindMounts(manifest); err != nil {
		return err
	}
	if err := rejectExternalVolumes(manifest); err != nil {
		return err
	}
	progress(2, 4, "Restore project")
	if opts.NoStart {
		opts.Start = false
	}
	if opts.NoWait {
		opts.Wait = false
	}
	if opts.Start {
		redacted, err := containsRedactedSecrets(filepath.Join(stage, "project"))
		if err != nil {
			return err
		}
		if redacted {
			return safetyStop("archive contains redacted environment secrets; no deployment was started. Use --no-start, fill them in on the target, then start Compose")
		}
	}
	if opts.Target == "" {
		opts.Target = filepath.Join(".", manifest.ProjectName)
	}
	target, err := filepath.Abs(opts.Target)
	if err != nil {
		return err
	}
	if err := checkImportFreeSpace(ctx, manifest, target); err != nil {
		return err
	}
	if entries, _ := os.ReadDir(target); len(entries) > 0 && !opts.Force {
		return safetyStop(fmt.Sprintf("target is not empty: %s; no files or Docker resources were changed. Use --force only after verifying the target", target))
	}
	cloneNames := make(map[string]string, len(manifest.Volumes))
	if opts.CloneVolumes {
		for _, volume := range manifest.Volumes {
			cloneNames[volume.Name] = cloneVolumeName(manifest.ProjectName, volume.Name)
		}
	}
	volumeExists, err := preflightImportVolumes(ctx, manifest, opts, cloneNames)
	if err != nil {
		return err
	}
	if err := preflightImportProjectResources(ctx, manifest.ProjectName); err != nil {
		return err
	}
	if missing, err := preflightImportImages(ctx, manifest.ImageInventory, opts.AllowPull); err != nil {
		return err
	} else if len(missing) > 0 {
		fmt.Println("WARNING: import will require pulling images:", strings.Join(missing, ", "))
	}
	if err := verifyTargetPlatform(ctx, manifest.Platform); err != nil {
		return err
	}
	if err := preflightEmbeddedImageTags(ctx, manifest.ImageInventory); err != nil {
		return err
	}
	var createdVolumes []string
	var targetBackup string
	var targetWasAbsent, composeMayHaveStarted, committed bool
	var existingVolumeBackups map[string]volumeBackup
	var volumeBackupDir string
	journalPath, journal, err := prepareImportJournal(target, archivePath, manifest.ProjectName)
	if err != nil {
		return err
	}
	if opts.SnapshotExistingVolumes {
		volumeBackupDir, err = prepareVolumeSnapshotDir()
		if err != nil {
			return err
		}
		defer os.RemoveAll(volumeBackupDir)
		existingVolumeBackups, err = snapshotExistingVolumes(ctx, volumeBackupDir, journalPath, journal, manifest, opts, volumeExists)
		if err != nil {
			return err
		}
	}
	targetBackup, targetWasAbsent, err = prepareImportTarget(target, journalPath, journal, opts.Force)
	if err != nil {
		return err
	}
	defer func() {
		if committed || retErr == nil {
			if targetBackup != "" {
				_ = os.RemoveAll(targetBackup)
			}
			_ = os.Remove(journalPath)
			return
		}
		rollbackErr := rollbackImport(ctx, target, targetBackup, targetWasAbsent, createdVolumes, existingVolumeBackups, composeMayHaveStarted, manifest.ProjectName)
		if rollbackErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("rollback import: %w", rollbackErr))
		}
		journal.CreatedVolumes = append([]string(nil), createdVolumes...)
		_ = updateOperationJournal(journalPath, journal, "failed", retErr)
	}()
	cloneOverride, createdVolumes, err := restoreImportResources(ctx, stage, target, journalPath, journal, manifest, opts, cloneNames, volumeExists)
	if err != nil {
		return err
	}
	composeMayHaveStarted = opts.Start
	if err := finishImport(ctx, journalPath, journal, manifest, opts, target, cloneOverride); err != nil {
		return err
	}
	committed = true
	return nil
}
