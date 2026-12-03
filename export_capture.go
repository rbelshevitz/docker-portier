package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

type exportCapture struct {
	ImageRefs       []string
	ImageInventory  []ImageRecord
	Images          []string
	Volumes         []string
	Binds           []string
	DeclaredVolumes []string
}

func captureExportPayload(ctx context.Context, stage, projectDir string, config []byte, composeModel composeConfigModel, opts exportOptions) (exportCapture, error) {
	if err := os.MkdirAll(filepath.Join(stage, "project"), 0o755); err != nil {
		return exportCapture{}, err
	}
	if err := copyProject(projectDir, filepath.Join(stage, "project"), opts.IncludeSecrets, makeEnvPolicy(opts)); err != nil {
		return exportCapture{}, err
	}
	for _, name := range []string{"images", "volumes", "bind-mounts", "metadata"} {
		if err := os.MkdirAll(filepath.Join(stage, name), 0o755); err != nil {
			return exportCapture{}, err
		}
	}
	if err := os.WriteFile(filepath.Join(stage, "metadata", "compose-config.json"), config, 0o600); err != nil {
		return exportCapture{}, err
	}
	if err := writeCommandOutput(ctx, filepath.Join(stage, "metadata", "docker-info.json"), "docker", "info", "--format", "{{json .}}"); err != nil {
		return exportCapture{}, err
	}

	imageRefs, err := dockerops.ComposeImageRefs(ctx, projectDir, opts.ProjectName)
	if err != nil {
		return exportCapture{}, err
	}
	imageInventory := inspectImageInventory(ctx, imageRefs, composeModel, opts.IncludeImages)
	if helperInventory := inspectImageInventory(ctx, []string{opts.HelperImage}, composeModel, true); len(helperInventory) > 0 {
		helperInventory[0].Source = "helper"
		found := false
		for index, image := range imageInventory {
			if image.Reference == helperInventory[0].Reference {
				found = true
				imageInventory[index].Embedded = true
				imageInventory[index].Source = "helper"
				break
			}
		}
		if !found {
			imageInventory = append(imageInventory, helperInventory[0])
		}
	}
	imageProgress := "Save helper image"
	if opts.IncludeImages {
		imageProgress = "Save images"
	}
	progress(3, 5, imageProgress)
	images := []string{opts.HelperImage}
	if opts.IncludeImages {
		// `docker compose images -q` returns image IDs. Docker 29 rejects
		// those raw 64-byte IDs as arguments to `docker image save`; use the
		// repository references from `compose config --images` instead.
		images = append([]string(nil), imageRefs...)
		if !contains(images, opts.HelperImage) {
			images = append(images, opts.HelperImage)
		}
	}
	if err := dockerops.SaveImages(ctx, projectDir, stage, images, opts.Platform); err != nil {
		return exportCapture{}, err
	}
	volumes, binds, err := dockerops.InspectProjectMounts(ctx, projectDir, opts.ProjectName)
	if err != nil {
		return exportCapture{}, err
	}
	declaredVolumes, err := dockerops.ComposeDeclaredVolumes(ctx, projectDir, opts.ProjectName)
	if err != nil {
		return exportCapture{}, err
	}
	return exportCapture{ImageRefs: imageRefs, ImageInventory: imageInventory, Images: images, Volumes: volumes, Binds: binds, DeclaredVolumes: declaredVolumes}, nil
}
