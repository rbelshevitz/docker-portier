package dockerops

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// ImageIdentity is the Docker identity data needed by archive policy checks.
type ImageIdentity struct {
	ID           string   `json:"Id"`
	RepoDigests  []string `json:"RepoDigests"`
	Architecture string   `json:"Architecture"`
	OS           string   `json:"Os"`
	Size         int64    `json:"Size"`
}

// InspectImage reads an image identity from the Docker daemon.
func InspectImage(ctx context.Context, reference string) (ImageIdentity, error) {
	data, err := Output(ctx, "", "docker", "image", "inspect", reference, "--format", "{{json .}}")
	if err != nil {
		return ImageIdentity{}, err
	}
	var image ImageIdentity
	if err := json.Unmarshal([]byte(data), &image); err != nil {
		return ImageIdentity{}, err
	}
	return image, nil
}

// InspectImagePlatform returns the Docker image ID and normalized platform.
func InspectImagePlatform(ctx context.Context, reference string) (string, string, error) {
	image, err := InspectImage(ctx, reference)
	if err != nil {
		return "", "", err
	}
	if image.ID == "" || image.OS == "" || image.Architecture == "" {
		return "", "", fmt.Errorf("malformed image identity")
	}
	architecture := image.Architecture
	switch architecture {
	case "x86_64":
		architecture = "amd64"
	case "aarch64":
		architecture = "arm64"
	case "armv7l":
		architecture = "arm/v7"
	}
	return image.ID, image.OS + "/" + architecture, nil
}

// SaveImages stores Docker image references in the archive staging directory.
func SaveImages(ctx context.Context, dir, stage string, images []string, platform string) error {
	if len(images) == 0 {
		return nil
	}
	args := []string{"image", "save"}
	if platform != "" {
		args = append(args, "--platform", platform)
	}
	args = append(args, "-o", filepath.Join(stage, "images", "images.tar"))
	args = append(args, images...)
	return Run(ctx, dir, "docker", args...)
}

// LoadImages imports a Docker image archive.
func LoadImages(ctx context.Context, archivePath string) error {
	cmd := exec.CommandContext(ctx, "docker", "image", "load", "-i", archivePath)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
