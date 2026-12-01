package main

import "testing"

func validTestManifest() Manifest {
	return Manifest{
		FormatVersion: formatVersion,
		ProjectName:   "myapp",
		ComposeFile:   "project/compose.yaml",
		Volumes: []VolumeRecord{{
			Name:        "myapp_data",
			ArchivePath: "volumes/myapp_data.tar",
		}},
		BindMounts: []BindMountRecord{{
			Source:      "/srv/myapp/data",
			ArchivePath: "bind-mounts/000",
			External:    true,
		}},
		Files: []FileRecord{{Path: "project/compose.yaml"}},
	}
}

func TestValidateManifestRejectsUnsafePaths(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Manifest)
	}{
		{"project traversal", func(m *Manifest) { m.ProjectName = "../escape" }},
		{"compose traversal", func(m *Manifest) { m.ComposeFile = "project/../secret" }},
		{"volume traversal", func(m *Manifest) { m.Volumes[0].ArchivePath = "volumes/../../secret" }},
		{"bind traversal", func(m *Manifest) { m.BindMounts[0].ArchivePath = "bind-mounts/../../secret" }},
		{"external relative source", func(m *Manifest) { m.BindMounts[0].Source = "relative/path" }},
		{"file traversal", func(m *Manifest) { m.Files[0].Path = "../secret" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manifest := validTestManifest()
			test.edit(&manifest)
			if err := validateManifest(manifest); err == nil {
				t.Fatal("unsafe manifest was accepted")
			}
		})
	}
}

func TestExternalResourcesAreNotRestoredAutomatically(t *testing.T) {
	manifest := validTestManifest()
	if err := rejectExternalBindMounts(manifest); err == nil {
		t.Fatal("external bind mount was not rejected")
	}
	manifest.BindMounts = nil
	manifest.Volumes[0].External = true
	if err := rejectExternalVolumes(manifest); err == nil {
		t.Fatal("external volume was not rejected")
	}
}
