package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func verifyLoadedImages(ctx context.Context, inventory []ImageRecord) error {
	for _, image := range inventory {
		if !image.Embedded || image.Reference == "" || image.ID == "" {
			continue
		}
		actualID, actualPlatform, err := dockerops.InspectImagePlatform(ctx, image.Reference)
		if err != nil {
			return fmt.Errorf("inspect loaded image %s: %w", image.Reference, err)
		}
		if actualID != image.ID {
			return fmt.Errorf("loaded image digest mismatch for %s: got %s, want %s", image.Reference, actualID, image.ID)
		}
		if image.Platform != "" && image.Platform != actualPlatform {
			return fmt.Errorf("loaded image platform mismatch for %s: got %s, want %s", image.Reference, actualPlatform, image.Platform)
		}
	}
	return nil
}

func preflightImportImages(ctx context.Context, inventory []ImageRecord, allowPull bool) ([]string, error) {
	var missing []string
	for _, image := range inventory {
		if image.Embedded || image.Reference == "" {
			continue
		}
		actualID, actualPlatform, err := dockerops.InspectImagePlatform(ctx, image.Reference)
		if err != nil {
			if image.Source == "build" {
				continue
			}
			if allowPull {
				missing = append(missing, image.Reference)
				continue
			}
			return nil, fmt.Errorf("image %s is not available locally and is not embedded; use --allow-pull or prepare it before import", image.Reference)
		}
		if image.ID != "" && actualID != image.ID {
			return nil, fmt.Errorf("local image digest mismatch for %s: got %s, want %s", image.Reference, actualID, image.ID)
		}
		if image.Platform != "" && image.Platform != actualPlatform {
			return nil, fmt.Errorf("local image platform mismatch for %s: got %s, want %s", image.Reference, actualPlatform, image.Platform)
		}
	}
	sort.Strings(missing)
	return missing, nil
}

func preflightEmbeddedImageTags(ctx context.Context, inventory []ImageRecord) error {
	for _, image := range inventory {
		if !image.Embedded || image.Reference == "" || image.ID == "" {
			continue
		}
		actualID, _, err := dockerops.InspectImagePlatform(ctx, image.Reference)
		if err != nil {
			continue
		}
		if actualID != image.ID {
			return fmt.Errorf("image tag collision for %s: local ID %s differs from archive ID %s", image.Reference, actualID, image.ID)
		}
	}
	return nil
}

func verifyTargetPlatform(ctx context.Context, expected string) error {
	if expected == "" {
		return nil
	}
	parts := strings.SplitN(expected, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("invalid archive platform: %q", expected)
	}
	dockerInfo, err := dockerops.InspectInfo(ctx)
	if err != nil {
		return fmt.Errorf("inspect target platform: %w", err)
	}
	if dockerInfo.OSType == "" || dockerInfo.Architecture == "" {
		return errors.New("inspect target platform: malformed Docker info")
	}
	actualPlatform := normalizePlatform(dockerInfo.OSType, dockerInfo.Architecture)
	if actualPlatform != expected {
		return fmt.Errorf("target platform mismatch: got %s, want %s", actualPlatform, expected)
	}
	return nil
}

func normalizePlatform(osName, architecture string) string {
	switch architecture {
	case "x86_64":
		architecture = "amd64"
	case "aarch64":
		architecture = "arm64"
	}
	return strings.ToLower(osName) + "/" + strings.ToLower(architecture)
}
