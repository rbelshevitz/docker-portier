package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func snapshotExistingVolumes(ctx context.Context, volumeBackupDir, journalPath string, journal *operationJournal, manifest Manifest, opts importOptions, volumeExists map[string]bool) (map[string]volumeBackup, error) {
	backups := make(map[string]volumeBackup)
	journal.ExistingVolumeBackups = make(map[string]string)
	if err := updateOperationJournal(journalPath, journal, "snapshotting-existing-volumes", nil); err != nil {
		return nil, fmt.Errorf("update import journal: %w", err)
	}
	for _, volume := range manifest.Volumes {
		if !volumeExists[volume.Name] {
			continue
		}
		helper := volume.HelperImage
		if helper == "" {
			helper = opts.HelperImage
		}
		archivePath := filepath.Join(volumeBackupDir, volume.Name+".tar")
		fmt.Println("Snapshotting existing volume:", volume.Name)
		if err := dockerops.ArchiveVolume(ctx, volume.Name, archivePath, helper); err != nil {
			return nil, fmt.Errorf("snapshot existing volume %s: %w", volume.Name, err)
		}
		backups[volume.Name] = volumeBackup{ArchivePath: archivePath, HelperImage: helper}
		journal.ExistingVolumeBackups[volume.Name] = archivePath
		if err := updateOperationJournal(journalPath, journal, "snapshot-volume:"+volume.Name, nil); err != nil {
			return nil, fmt.Errorf("update import journal: %w", err)
		}
	}
	return backups, nil
}

func prepareVolumeSnapshotDir() (string, error) {
	dir, err := os.MkdirTemp("", "docker-portier-import-volume-backups-")
	if err != nil {
		return "", fmt.Errorf("prepare volume snapshots: %w", err)
	}
	return dir, nil
}
