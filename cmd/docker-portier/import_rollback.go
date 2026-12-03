package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func rollbackImport(ctx context.Context, target, targetBackup string, targetWasAbsent bool, createdVolumes []string, existingVolumeBackups map[string]volumeBackup, composeMayHaveStarted bool, projectName string) error {
	var rollbackErr error
	if composeMayHaveStarted {
		downArgs := []string{}
		if override := filepath.Join(target, "compose.portier-clone.yaml"); fileExists(override) {
			if base, err := findComposeFile(target); err == nil {
				downArgs = append(downArgs, "-f", base, "-f", override)
			}
		}
		downArgs = append(downArgs, "down", "--remove-orphans")
		if err := dockerops.Compose(ctx, target, projectName, downArgs...); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("remove partially started Compose resources: %w", err))
		}
	}
	for index := len(createdVolumes) - 1; index >= 0; index-- {
		if err := run(ctx, "", "docker", "volume", "rm", "-f", createdVolumes[index]); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("remove volume %s: %w", createdVolumes[index], err))
		}
	}
	for volumeName, backup := range existingVolumeBackups {
		if err := dockerops.ClearVolume(ctx, volumeName, backup.HelperImage); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("clear volume %s for snapshot restore: %w", volumeName, err))
			continue
		}
		if err := dockerops.RestoreVolume(ctx, volumeName, backup.ArchivePath, backup.HelperImage); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("restore volume %s snapshot: %w", volumeName, err))
		}
	}
	if targetBackup != "" {
		if err := os.RemoveAll(target); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("remove partial target: %w", err))
		} else if err := os.Rename(targetBackup, target); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("restore original target: %w", err))
		}
	} else if targetWasAbsent {
		if err := os.RemoveAll(target); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("remove partial target: %w", err))
		}
	}
	return rollbackErr
}
