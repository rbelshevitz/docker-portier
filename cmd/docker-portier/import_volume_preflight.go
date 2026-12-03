package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func preflightImportVolumes(ctx context.Context, manifest Manifest, opts importOptions, cloneNames map[string]string) (map[string]bool, error) {
	volumeExists := make(map[string]bool, len(manifest.Volumes))
	for _, volume := range manifest.Volumes {
		restoreName := volume.Name
		if opts.CloneVolumes {
			restoreName = cloneNames[volume.Name]
		}
		exists, err := dockerops.VolumeExists(ctx, restoreName)
		if err != nil {
			return nil, err
		}
		volumeExists[volume.Name] = exists
		if opts.CloneVolumes && exists {
			return nil, existingVolumeSafetyStop([]string{restoreName})
		}
		if exists && !opts.Force {
			return nil, existingVolumeSafetyStop([]string{volume.Name})
		}
		if exists && opts.Force && !opts.SnapshotExistingVolumes {
			return nil, safetyStop(fmt.Sprintf("volume already exists: %s; --force alone cannot replace existing data. Use --snapshot-existing-volumes or a clean target", volume.Name))
		}
	}
	return volumeExists, nil
}

func preflightImportProjectResources(ctx context.Context, project string) error {
	if containers, err := discoverProjectContainers(ctx, project); err != nil {
		return fmt.Errorf("check existing Compose resources: %w", err)
	} else if len(containers) > 0 {
		return safetyStop(fmt.Sprintf("Compose project already has %d container(s): %s; Portier will not stop or replace them", len(containers), project))
	}
	if networks, err := dockerops.ProjectNetworks(ctx, project); err != nil {
		return fmt.Errorf("check existing Compose networks: %w", err)
	} else if len(networks) > 0 {
		return safetyStop(fmt.Sprintf("Compose project already has network(s): %s; Portier will not remove or reuse them", strings.Join(networks, ", ")))
	}
	return nil
}
