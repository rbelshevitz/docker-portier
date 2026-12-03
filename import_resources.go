package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func restoreImportResources(ctx context.Context, stage, target, journalPath string, journal *operationJournal, manifest Manifest, opts importOptions, cloneNames map[string]string, volumeExists map[string]bool) (string, []string, error) {
	if err := updateOperationJournal(journalPath, journal, "restoring-project", nil); err != nil {
		return "", nil, fmt.Errorf("update import journal: %w", err)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", nil, err
	}
	if err := copyTree(filepath.Join(stage, "project"), target, true); err != nil {
		return "", nil, err
	}
	cloneOverride := ""
	if opts.CloneVolumes {
		cloneOverride = filepath.Join(target, "compose.portier-clone.yaml")
		if err := writeCloneComposeOverride(cloneOverride, manifest.Volumes, cloneNames); err != nil {
			return "", nil, err
		}
	}
	if imageTar := filepath.Join(stage, "images", "images.tar"); fileExists(imageTar) {
		if err := updateOperationJournal(journalPath, journal, "loading-images", nil); err != nil {
			return "", nil, fmt.Errorf("update import journal: %w", err)
		}
		fmt.Println("Loading images...")
		if err := dockerops.LoadImages(ctx, imageTar); err != nil {
			return "", nil, err
		}
		if err := verifyLoadedImages(ctx, manifest.ImageInventory); err != nil {
			return "", nil, err
		}
		journal.ImagesLoaded = true
		if err := updateOperationJournal(journalPath, journal, "images-loaded", nil); err != nil {
			return "", nil, fmt.Errorf("update import journal: %w", err)
		}
	}
	progress(3, 4, fmt.Sprintf("Restore %s", countLabel(len(manifest.Volumes), "volume", "volumes")))
	var createdVolumes []string
	for _, volume := range manifest.Volumes {
		if err := updateOperationJournal(journalPath, journal, "restoring-volume:"+volume.Name, nil); err != nil {
			return "", nil, fmt.Errorf("update import journal: %w", err)
		}
		composeName := volume.ComposeName
		if composeName == "" {
			composeName = volume.Name
		}
		restoreName := volume.Name
		if opts.CloneVolumes {
			restoreName = cloneNames[volume.Name]
		}
		helper := volume.HelperImage
		if helper == "" {
			helper = opts.HelperImage
		}
		if !volumeExists[volume.Name] {
			if err := run(ctx, "", "docker", "volume", "create", "--label", "com.docker.compose.project="+manifest.ProjectName, "--label", "com.docker.compose.volume="+composeName, restoreName); err != nil {
				return "", nil, err
			}
			createdVolumes = append(createdVolumes, restoreName)
			journal.CreatedVolumes = append([]string(nil), createdVolumes...)
		} else if err := dockerops.ClearVolume(ctx, restoreName, helper); err != nil {
			return "", nil, fmt.Errorf("clear existing volume %s: %w", restoreName, err)
		}
		fmt.Println("Restoring volume:", restoreName)
		if err := dockerops.RestoreVolume(ctx, restoreName, filepath.Join(stage, filepath.FromSlash(volume.ArchivePath)), helper); err != nil {
			return "", nil, err
		}
		if err := testFaultAfterVolumeRestore(restoreName); err != nil {
			return "", nil, err
		}
	}
	return cloneOverride, createdVolumes, nil
}
