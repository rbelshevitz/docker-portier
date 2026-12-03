package main

import (
	"fmt"
	"sort"
	"strings"
)

func safetyStop(message string) error { return fmt.Errorf("⚠️ SAFETY STOP: %s", message) }

func rejectExternalBindMounts(manifest Manifest) error {
	var sources []string
	for _, bind := range manifest.BindMounts {
		if bind.External {
			sources = append(sources, bind.Source)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	sort.Strings(sources)
	var details strings.Builder
	for _, source := range sources {
		fmt.Fprintf(&details, "\n  - %s (create/restore this directory and its data manually)", source)
	}
	return safetyStop("archive requires external bind-mount directories; Portier will not create, replace or guess them. Prepare these exact paths on the target before retrying:" + details.String())
}

func rejectExternalVolumes(manifest Manifest) error {
	var names []string
	for _, volume := range manifest.Volumes {
		if volume.External {
			names = append(names, volume.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return safetyStop("archive requires external Docker volumes; Portier will not create, replace or attach substitutes. Prepare these exact volumes manually before retrying: " + strings.Join(names, ", "))
}

func existingVolumeSafetyStop(names []string) error {
	sort.Strings(names)
	return safetyStop(fmt.Sprintf("existing Docker volume(s) found: %s; Portier will not overwrite or rename them, and no target changes were made. Use a clean target, or explicitly choose --force --snapshot-existing-volumes after verifying the data", strings.Join(names, ", ")))
}
