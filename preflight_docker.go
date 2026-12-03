package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func populatePreflightDocker(ctx context.Context, report *targetPreflightReport, archivePath string, manifest Manifest) error {
	dockerInfo, err := dockerops.InspectInfo(ctx)
	if err != nil {
		return fmt.Errorf("inspect target Docker: %w", err)
	}
	report.DockerVersion = dockerInfo.ServerVersion
	report.Platform = normalizePlatform(dockerInfo.OSType, dockerInfo.Architecture)
	report.StorageDriver = dockerInfo.Driver
	securityOptions := strings.ToLower(strings.Join(dockerInfo.SecurityOptions, " "))
	report.DockerRootless = dockerInfo.Rootless || strings.Contains(securityOptions, "rootless")
	report.UsernsRemap = strings.Contains(securityOptions, "name=userns") || strings.Contains(securityOptions, "userns-remap")
	for _, row := range dockerInfo.DriverStatus {
		if len(row) >= 2 && (strings.Contains(strings.ToLower(row[0]), "userns") || strings.Contains(strings.ToLower(row[1]), "userns")) {
			report.UsernsRemap = true
		}
	}
	report.SELinuxEnabled = strings.Contains(securityOptions, "selinux")
	report.UIDGIDPolicy = fmt.Sprintf("archive numeric IDs are container-side; target host effective UID/GID is %d/%d", report.EffectiveUID, report.EffectiveGID)
	if report.DockerRootless {
		report.Warnings = append(report.Warnings, "rootless Docker maps container UID/GID values; verify non-root bind-mount access on the target")
	}
	if report.UsernsRemap {
		report.Warnings = append(report.Warnings, "userns-remap maps container UID/GID values; verify ownership and bind-mount access on the target")
	}
	if report.SELinuxEnabled {
		report.Warnings = append(report.Warnings, "SELinux is enabled; Portier does not relabel bind mounts; verify labels before starting Compose")
	}
	if archiveInfo, err := os.Stat(archivePath); err == nil {
		report.ArchiveBytes = uint64(archiveInfo.Size())
	}
	report.PayloadBytes = manifestPayloadBytes(manifest)
	report.DockerRootDir = strings.TrimSpace(dockerInfo.RootDir)
	if report.DockerRootDir != "" {
		report.DockerFreeBytes, _ = filesystemFree(report.DockerRootDir)
	}
	if report.DockerFreeBytes > 0 && report.PayloadBytes > report.DockerFreeBytes {
		return safetyStop(fmt.Sprintf("estimated archive payload needs at least %s in Docker storage, but only %s is free", humanBytes(report.PayloadBytes), humanBytes(report.DockerFreeBytes)))
	}
	return nil
}
