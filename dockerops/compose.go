package dockerops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ComposeConfig returns the normalized Compose model as JSON.
func ComposeConfig(ctx context.Context, dir, project string) ([]byte, error) {
	return OutputBytes(ctx, dir, "docker", "compose", "-p", project, "config", "--format", "json")
}

func ComposeHasContainers(ctx context.Context, dir, project string) (bool, error) {
	out, err := Output(ctx, dir, "docker", "compose", "-p", project, "ps", "-q")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

func ComposeContainerIDs(ctx context.Context, dir, project string) ([]string, error) {
	out, err := Output(ctx, dir, "docker", "compose", "-p", project, "ps", "-q")
	if err != nil {
		return nil, err
	}
	var ids []string
	seen := make(map[string]bool)
	for _, id := range strings.Fields(out) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func ProjectNetworks(ctx context.Context, project string) ([]string, error) {
	out, err := Output(ctx, "", "docker", "network", "ls", "--filter", "label=com.docker.compose.project="+project, "--format", "{{.Name}}")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var networks []string
	for _, name := range strings.Fields(out) {
		if !seen[name] {
			seen[name] = true
			networks = append(networks, name)
		}
	}
	sort.Strings(networks)
	return networks, nil
}

// ContainersStoppedGracefully verifies that containers are no longer running
// and did not terminate due to SIGKILL/OOM.
func ContainersStoppedGracefully(ctx context.Context, ids []string) (bool, error) {
	if len(ids) == 0 {
		return true, nil
	}
	args := append([]string{"inspect", "--format", "{{.State.Status}}|{{.State.ExitCode}}|{{.State.OOMKilled}}"}, ids...)
	out, err := Output(ctx, "", "docker", args...)
	if err != nil {
		return false, fmt.Errorf("inspect stopped containers: %w", err)
	}
	rows := strings.Split(strings.TrimSpace(out), "\n")
	if len(rows) != len(ids) {
		return false, fmt.Errorf("inspect stopped containers: got %d results for %d containers", len(rows), len(ids))
	}
	for _, row := range rows {
		parts := strings.Split(row, "|")
		if len(parts) != 3 {
			return false, fmt.Errorf("inspect stopped containers: malformed result")
		}
		if parts[0] == "running" || parts[0] == "restarting" {
			return false, errors.New("one or more containers remained running after stop")
		}
		if parts[1] == "137" || strings.EqualFold(parts[2], "true") {
			return false, nil
		}
	}
	return true, nil
}

// ComposeImages returns unique image IDs reported by a Compose project.
func ComposeImages(ctx context.Context, dir, project string) ([]string, error) {
	out, err := Output(ctx, dir, "docker", "compose", "-p", project, "images", "-q")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var images []string
	for _, line := range strings.Fields(out) {
		if !seen[line] {
			seen[line] = true
			images = append(images, line)
		}
	}
	return images, nil
}

// ComposeImageRefs returns sorted unique image references from Compose config.
func ComposeImageRefs(ctx context.Context, dir, project string) ([]string, error) {
	out, err := Output(ctx, dir, "docker", "compose", "-p", project, "config", "--images")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var refs []string
	for _, line := range strings.Fields(out) {
		if !seen[line] {
			seen[line] = true
			refs = append(refs, line)
		}
	}
	sort.Strings(refs)
	return refs, nil
}

// ComposeDeclaredVolumes returns sorted unique volume names from Compose config.
func ComposeDeclaredVolumes(ctx context.Context, dir, project string) ([]string, error) {
	out, err := Output(ctx, dir, "docker", "compose", "-p", project, "config", "--volumes")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var volumes []string
	for _, line := range strings.Fields(out) {
		if !seen[line] {
			seen[line] = true
			volumes = append(volumes, line)
		}
	}
	sort.Strings(volumes)
	return volumes, nil
}

// InspectProjectMounts returns Docker volume names and bind sources used by a
// Compose project's currently created containers.
func InspectProjectMounts(ctx context.Context, dir, project string) ([]string, []string, error) {
	out, err := Output(ctx, dir, "docker", "compose", "-p", project, "ps", "-aq")
	if err != nil {
		return nil, nil, err
	}
	volumeSet, bindSet := map[string]bool{}, map[string]bool{}
	for _, id := range strings.Fields(out) {
		data, err := Output(ctx, "", "docker", "inspect", id)
		if err != nil {
			return nil, nil, err
		}
		var rows []struct {
			Mounts []struct {
				Type   string `json:"Type"`
				Name   string `json:"Name"`
				Source string `json:"Source"`
			} `json:"Mounts"`
		}
		if err := json.Unmarshal([]byte(data), &rows); err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			for _, mount := range row.Mounts {
				switch mount.Type {
				case "volume":
					if mount.Name != "" {
						volumeSet[mount.Name] = true
					}
				case "bind":
					if mount.Source != "" {
						bindSet[mount.Source] = true
					}
				}
			}
		}
	}
	var volumes, binds []string
	for name := range volumeSet {
		volumes = append(volumes, name)
	}
	for source := range bindSet {
		binds = append(binds, source)
	}
	sort.Strings(volumes)
	sort.Strings(binds)
	return volumes, binds, nil
}

// InspectVolumeComposeName returns the Compose volume label, if present.
func InspectVolumeComposeName(ctx context.Context, volume string) (string, error) {
	data, err := Output(ctx, "", "docker", "volume", "inspect", volume)
	if err != nil {
		return "", err
	}
	var rows []struct {
		Labels map[string]string `json:"Labels"`
	}
	if err := json.Unmarshal([]byte(data), &rows); err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", nil
	}
	return rows[0].Labels["com.docker.compose.volume"], nil
}
