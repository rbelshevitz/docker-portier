package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func buildDeploymentPlan(ctx context.Context, project string, opts planOptions) (deploymentPlan, error) {
	plan := deploymentPlan{Project: project}
	projectDir, err := filepath.Abs(opts.ProjectDir)
	if err != nil {
		return plan, err
	}
	plan.ProjectDir = projectDir
	plan.FreeBytes, plan.FreeInodes = filesystemFree(projectDir)
	composeFile, err := findComposeFile(projectDir)
	if err != nil {
		return plan, err
	}
	plan.ComposeFile = composeFile
	if err := run(ctx, projectDir, "docker", "compose", "-p", project, "config", "-q"); err != nil {
		return plan, fmt.Errorf("invalid Compose configuration: %w", err)
	}
	config, err := dockerops.ComposeConfig(ctx, projectDir, project)
	if err != nil {
		return plan, err
	}
	var model composeConfigModel
	if err := json.Unmarshal(config, &model); err != nil {
		return plan, fmt.Errorf("parse Compose model: %w", err)
	}
	for name, network := range model.Networks {
		if network.External {
			if network.Name != "" {
				plan.ExternalNetwork = append(plan.ExternalNetwork, network.Name)
			} else {
				plan.ExternalNetwork = append(plan.ExternalNetwork, name)
			}
		}
	}
	plan.Findings = analyzeComposeModel(model)
	plan.Warnings = append(plan.Warnings, findingWarnings(plan.Findings)...)
	sort.Strings(plan.ExternalNetwork)
	for name, volume := range model.Volumes {
		if volume.External {
			if volume.Name != "" {
				plan.ExternalVolumes = append(plan.ExternalVolumes, volume.Name)
			} else {
				plan.ExternalVolumes = append(plan.ExternalVolumes, name)
			}
		}
	}
	sort.Strings(plan.ExternalVolumes)
	plan.DockerContext, plan.DockerHost, plan.DaemonLocal = dockerops.ContextInfo(ctx)
	if info, infoErr := dockerops.InspectInfo(ctx); infoErr == nil {
		plan.DockerArch = info.Architecture
		plan.StorageDriver = info.Driver
		securityOptions := strings.ToLower(strings.Join(info.SecurityOptions, " "))
		if info.Rootless || strings.Contains(securityOptions, "rootless") {
			plan.Warnings = append(plan.Warnings, "Docker rootless mode detected; verify UID/GID mapping and bind-mount permissions on the target")
		}
		if strings.Contains(securityOptions, "selinux") {
			plan.Warnings = append(plan.Warnings, "SELinux security option detected; verify volume and bind-mount labels after restore")
		}
	}
	plan.Containers, err = discoverProjectContainers(ctx, project)
	if err != nil {
		return plan, err
	}
	for _, container := range plan.Containers {
		if strings.EqualFold(container.State, "running") {
			plan.Running = true
		}
		if container.Health == "none" || container.Health == "" {
			plan.Warnings = append(plan.Warnings, "service "+container.Service+" has no healthcheck")
		}
	}
	plan.Images, err = dockerops.ComposeImages(ctx, projectDir, project)
	if err != nil {
		return plan, err
	}
	plan.DeclaredVolumes, err = dockerops.ComposeDeclaredVolumes(ctx, projectDir, project)
	if err != nil {
		return plan, err
	}
	plan.CapturedVolumes, plan.BindMounts, err = inspectProjectMountsAsNow(ctx, projectDir, project)
	if err != nil {
		return plan, err
	}
	for _, mount := range plan.BindMounts {
		if !pathWithin(projectDir, mount.Source) {
			plan.Warnings = append(plan.Warnings, "bind mount is outside project directory: "+mount.Source)
		}
	}
	if len(plan.CapturedVolumes) < len(plan.DeclaredVolumes) {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("only %d of %d declared volumes are attached to containers", len(plan.CapturedVolumes), len(plan.DeclaredVolumes)))
	}
	if len(plan.ExternalNetwork) > 0 {
		plan.Warnings = append(plan.Warnings, "external networks are not bundled: "+strings.Join(plan.ExternalNetwork, ", "))
	}
	if len(plan.ExternalVolumes) > 0 {
		plan.Warnings = append(plan.Warnings, "external volumes require manual preparation: "+strings.Join(plan.ExternalVolumes, ", "))
	}
	if !plan.DaemonLocal {
		plan.Warnings = append(plan.Warnings, "Docker daemon is remote; export must run on the daemon host")
	}
	if fileExists(filepath.Join(projectDir, ".env")) {
		plan.Warnings = append(plan.Warnings, ".env is included; secret-like values are redacted unless --include-secrets and --encrypt are used")
	}
	plan.ArchiveTree = plannedArchiveTree(plan)
	return plan, nil
}
