package main

import (
	"context"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func inspectImageInventory(ctx context.Context, refs []string, model composeConfigModel, embedded bool) []ImageRecord {
	buildRefs := make(map[string]bool)
	for _, service := range model.Services {
		if len(service.Build) > 0 && string(service.Build) != "null" && service.Image != "" {
			buildRefs[service.Image] = true
		}
	}
	var inventory []ImageRecord
	for _, ref := range refs {
		record := ImageRecord{Reference: ref, Source: "registry", Embedded: false}
		if buildRefs[ref] {
			record.Source = "build"
		}
		image, err := dockerops.InspectImage(ctx, ref)
		if err == nil {
			record.AvailableLocally = true
			record.Embedded = embedded
			record.ID = image.ID
			record.RepoDigests = image.RepoDigests
			record.Size = image.Size
			if image.OS != "" || image.Architecture != "" {
				record.Platform = image.OS + "/" + image.Architecture
			}
		}
		inventory = append(inventory, record)
	}
	return inventory
}
