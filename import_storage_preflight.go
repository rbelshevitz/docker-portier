package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func manifestPayloadBytes(manifest Manifest) uint64 {
	var total uint64
	for _, file := range manifest.Files {
		if file.Size > 0 {
			total += uint64(file.Size)
		}
	}
	return total
}

func checkImportFreeSpace(ctx context.Context, manifest Manifest, target string) error {
	required := manifestPayloadBytes(manifest)
	if required == 0 {
		return nil
	}
	if freeBytes, _ := filesystemFree(os.TempDir()); freeBytes > 0 && required > freeBytes {
		return safetyStop(fmt.Sprintf("estimated archive payload needs at least %s in temporary storage, but only %s is free", humanBytes(required), humanBytes(freeBytes)))
	}
	targetFSPath := target
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		targetFSPath = filepath.Dir(target)
	}
	if freeBytes, _ := filesystemFree(targetFSPath); freeBytes > 0 && required > freeBytes {
		return safetyStop(fmt.Sprintf("estimated archive payload needs at least %s at target filesystem, but only %s is free", humanBytes(required), humanBytes(freeBytes)))
	}
	dockerInfo, err := dockerops.InspectInfo(ctx)
	if err != nil {
		return fmt.Errorf("inspect Docker storage space: %w", err)
	}
	root := strings.TrimSpace(dockerInfo.RootDir)
	if root == "" {
		return errors.New("inspect Docker storage space: empty DockerRootDir")
	}
	if freeBytes, _ := filesystemFree(root); freeBytes > 0 && required > freeBytes {
		return safetyStop(fmt.Sprintf("estimated archive payload needs at least %s in Docker storage, but only %s is free", humanBytes(required), humanBytes(freeBytes)))
	}
	return nil
}
