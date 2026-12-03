package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func populatePreflightResources(ctx context.Context, report *targetPreflightReport, manifest Manifest, allowPull, cloneVolumes bool) error {
	report.HelperImage = manifest.HelperImage
	if report.HelperImage == "" {
		report.HelperImage = defaultHelper
	}
	report.HelperEmbedded = manifest.HelperImageEmbedded
	if report.HelperEmbedded {
		report.HelperAvailable = true
	} else {
		if _, err := dockerops.InspectImage(ctx, report.HelperImage); err != nil {
			return fmt.Errorf("helper image %s is not available locally and is not embedded", report.HelperImage)
		}
		report.HelperAvailable = true
	}
	if err := verifyTargetPlatform(ctx, manifest.Platform); err != nil {
		return err
	}
	missing, err := preflightImportImages(ctx, manifest.ImageInventory, allowPull)
	if err != nil {
		return err
	}
	report.MissingImages = missing
	if err := preflightEmbeddedImageTags(ctx, manifest.ImageInventory); err != nil {
		return err
	}
	for _, volume := range manifest.Volumes {
		exists, err := dockerops.VolumeExists(ctx, volume.Name)
		if err != nil {
			return err
		}
		if exists {
			report.ExistingVolumes = append(report.ExistingVolumes, volume.Name)
		}
	}
	if len(report.ExistingVolumes) > 0 && !cloneVolumes {
		return existingVolumeSafetyStop(report.ExistingVolumes)
	}
	if len(report.ExistingVolumes) > 0 && cloneVolumes {
		report.Warnings = append(report.Warnings, "existing volumes will be left untouched; import will restore into new clone volume names")
	}
	if containers, err := discoverProjectContainers(ctx, manifest.ProjectName); err != nil {
		return fmt.Errorf("check existing Compose resources: %w", err)
	} else if len(containers) > 0 {
		return fmt.Errorf("Compose project already has %d container(s): %s", len(containers), manifest.ProjectName)
	}
	if networks, err := dockerops.ProjectNetworks(ctx, manifest.ProjectName); err != nil {
		return fmt.Errorf("check existing Compose networks: %w", err)
	} else if len(networks) > 0 {
		report.ExistingNetworks = networks
		return fmt.Errorf("Compose project already has network(s): %s", strings.Join(networks, ", "))
	}
	return nil
}
