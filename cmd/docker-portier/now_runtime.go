package main

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
)

func inspectProjectMountsAsNow(ctx context.Context, dir, project string) ([]nowMount, []nowMount, error) {
	containers, err := discoverProjectContainers(ctx, project)
	if err != nil {
		return nil, nil, err
	}
	volumes, binds := map[string]nowMount{}, map[string]nowMount{}
	for _, container := range containers {
		mounts, _, err := inspectContainerRuntime(ctx, container.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, mount := range mounts {
			if mount.Name != "" {
				volumes[mount.Name] = mount
			} else {
				binds[mount.Source+"\x00"+mount.Destination] = mount
			}
		}
	}
	var volumeList, bindList []nowMount
	for _, mount := range volumes {
		volumeList = append(volumeList, mount)
	}
	for _, mount := range binds {
		bindList = append(bindList, mount)
	}
	sort.Slice(volumeList, func(a, b int) bool { return volumeList[a].Name < volumeList[b].Name })
	sort.Slice(bindList, func(a, b int) bool { return bindList[a].Source < bindList[b].Source })
	return volumeList, bindList, nil
}

func pathWithin(root, path string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, pathAbs)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
