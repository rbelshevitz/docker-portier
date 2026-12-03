package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func discoverProjects(ctx context.Context, all bool) ([]composeProject, error) {
	args := []string{"compose", "ls"}
	if all {
		args = append(args, "--all")
	}
	args = append(args, "--format", "json")
	out, err := commandOutput(ctx, "", "docker", args...)
	if err != nil {
		return nil, err
	}
	var rawProjects []struct {
		Name        string `json:"Name"`
		Status      string `json:"Status"`
		ConfigFiles string `json:"ConfigFiles"`
	}
	if err := json.Unmarshal([]byte(out), &rawProjects); err != nil {
		return nil, fmt.Errorf("parse docker compose ls: %w", err)
	}
	projects := make([]composeProject, 0, len(rawProjects))
	for _, raw := range rawProjects {
		projects = append(projects, composeProject{Name: raw.Name, Status: raw.Status, ConfigFiles: raw.ConfigFiles})
	}
	for index := range projects {
		containers, err := discoverProjectContainers(ctx, projects[index].Name)
		if err != nil {
			return nil, err
		}
		projects[index].Containers = containers
		seenVolumes, seenBinds, seenNetworks := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, container := range containers {
			mounts, networks, err := inspectContainerRuntime(ctx, container.ID)
			if err != nil {
				return nil, err
			}
			for _, mount := range mounts {
				if mount.Name != "" && !seenVolumes[mount.Name] {
					seenVolumes[mount.Name] = true
					projects[index].Volumes = append(projects[index].Volumes, mount)
				}
				if mount.Name == "" && !seenBinds[mount.Source+"\x00"+mount.Destination] {
					seenBinds[mount.Source+"\x00"+mount.Destination] = true
					projects[index].BindMounts = append(projects[index].BindMounts, mount)
				}
			}
			for _, network := range networks {
				if !seenNetworks[network] {
					seenNetworks[network] = true
					projects[index].Networks = append(projects[index].Networks, network)
				}
			}
		}
		sort.Slice(projects[index].Volumes, func(a, b int) bool { return projects[index].Volumes[a].Name < projects[index].Volumes[b].Name })
		sort.Slice(projects[index].BindMounts, func(a, b int) bool {
			return projects[index].BindMounts[a].Source < projects[index].BindMounts[b].Source
		})
		sort.Strings(projects[index].Networks)
	}
	return projects, nil
}

func discoverProjectContainers(ctx context.Context, project string) ([]nowContainer, error) {
	out, err := commandOutput(ctx, "", "docker", "ps", "-a", "--filter", "label=com.docker.compose.project="+project, "--format", `{{json .}}`)
	if err != nil {
		return nil, err
	}
	var containers []nowContainer
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		var row struct {
			ID     string `json:"ID"`
			Names  string `json:"Names"`
			Image  string `json:"Image"`
			State  string `json:"State"`
			Status string `json:"Status"`
			Health string `json:"HealthStatus"`
			Labels string `json:"Labels"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("parse docker container: %w", err)
		}
		labels := parseDockerLabels(row.Labels)
		containers = append(containers, nowContainer{ID: row.ID, Name: row.Names, Service: labels["com.docker.compose.service"], Image: row.Image, State: row.State, Status: row.Status, Health: row.Health})
	}
	return containers, nil
}

func inspectContainerRuntime(ctx context.Context, id string) ([]nowMount, []string, error) {
	out, err := commandOutput(ctx, "", "docker", "inspect", id)
	if err != nil {
		return nil, nil, err
	}
	var rows []struct {
		Mounts []struct {
			Type        string `json:"Type"`
			Name        string `json:"Name"`
			Source      string `json:"Source"`
			Destination string `json:"Destination"`
			RW          bool   `json:"RW"`
		} `json:"Mounts"`
		NetworkSettings struct {
			Networks map[string]struct{} `json:"Networks"`
		} `json:"NetworkSettings"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("container disappeared during inspect: %s", id)
	}
	var mounts []nowMount
	for _, mount := range rows[0].Mounts {
		if mount.Type == "volume" || mount.Type == "bind" {
			mounts = append(mounts, nowMount{Name: mount.Name, Source: mount.Source, Destination: mount.Destination, ReadOnly: !mount.RW})
		}
	}
	var networks []string
	for network := range rows[0].NetworkSettings.Networks {
		networks = append(networks, network)
	}
	return mounts, networks, nil
}
