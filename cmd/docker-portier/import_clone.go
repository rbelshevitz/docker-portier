package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

func cloneVolumeName(project, original string) string {
	sum := sha256.Sum256([]byte(project + "\x00" + original + "\x00" + time.Now().UTC().Format(time.RFC3339Nano)))
	name := fmt.Sprintf("%s-portier-%s-%s", project, time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(sum[:])[:12])
	if len(name) > 240 {
		name = name[:240]
	}
	return name
}

func writeCloneComposeOverride(path string, volumes []VolumeRecord, cloneNames map[string]string) error {
	type volumeOverride struct {
		Name string `yaml:"name"`
	}
	override := struct {
		Volumes map[string]volumeOverride `yaml:"volumes"`
	}{Volumes: make(map[string]volumeOverride)}
	for _, volume := range volumes {
		composeName := volume.ComposeName
		if composeName == "" {
			composeName = volume.Name
		}
		cloneName := cloneNames[volume.Name]
		if cloneName == "" {
			return fmt.Errorf("missing clone name for volume %s", volume.Name)
		}
		override.Volumes[composeName] = volumeOverride{Name: cloneName}
	}
	data, err := yaml.Marshal(override)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
