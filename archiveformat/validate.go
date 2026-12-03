package archiveformat

import (
	"fmt"
	"path/filepath"
	"strings"
)

func ValidateManifest(manifest Manifest) error {
	if manifest.ProjectName == "" || manifest.ProjectName == "." || manifest.ProjectName == ".." ||
		strings.ContainsAny(manifest.ProjectName, `/\\`) {
		return fmt.Errorf("unsafe project name in manifest: %q", manifest.ProjectName)
	}
	composePath := filepath.ToSlash(filepath.Clean(filepath.FromSlash(manifest.ComposeFile)))
	if !SafeRelative(filepath.FromSlash(manifest.ComposeFile)) || !strings.HasPrefix(composePath, "project/") {
		return fmt.Errorf("unsafe Compose path in manifest: %q", manifest.ComposeFile)
	}
	if manifest.SourceProjectDir != "" && !filepath.IsAbs(manifest.SourceProjectDir) {
		return fmt.Errorf("source project directory is not absolute: %q", manifest.SourceProjectDir)
	}
	for _, source := range manifest.SourceFiles {
		if source.Kind != "compose" && source.Kind != "env" {
			return fmt.Errorf("unsupported source file kind: %q", source.Kind)
		}
		if !filepath.IsAbs(source.SourcePath) {
			return fmt.Errorf("source file path is not absolute: %q", source.SourcePath)
		}
		if !SafeRelative(filepath.FromSlash(source.ArchivePath)) || !strings.HasPrefix(source.ArchivePath, "project/") {
			return fmt.Errorf("unsafe source archive path: %q", source.ArchivePath)
		}
	}
	volumePaths := make(map[string]bool, len(manifest.Volumes))
	for _, volume := range manifest.Volumes {
		if !SafeRelative(filepath.FromSlash(volume.ArchivePath)) || !strings.HasPrefix(volume.ArchivePath, "volumes/") {
			return fmt.Errorf("unsafe volume archive path: %q", volume.ArchivePath)
		}
		if volumePaths[volume.ArchivePath] {
			return fmt.Errorf("duplicate volume archive path: %q", volume.ArchivePath)
		}
		volumePaths[volume.ArchivePath] = true
	}
	bindPaths := make(map[string]bool, len(manifest.BindMounts))
	for _, bind := range manifest.BindMounts {
		if !SafeRelative(filepath.FromSlash(bind.ArchivePath)) || !strings.HasPrefix(bind.ArchivePath, "bind-mounts/") {
			return fmt.Errorf("unsafe bind mount archive path: %q", bind.ArchivePath)
		}
		if bindPaths[bind.ArchivePath] {
			return fmt.Errorf("duplicate bind mount archive path: %q", bind.ArchivePath)
		}
		bindPaths[bind.ArchivePath] = true
		if bind.External && !filepath.IsAbs(bind.Source) {
			return fmt.Errorf("external bind mount source is not absolute: %q", bind.Source)
		}
	}
	for _, record := range manifest.Files {
		if !SafeRelative(filepath.FromSlash(record.Path)) {
			return fmt.Errorf("unsafe manifest file path: %q", record.Path)
		}
		if record.Path == "manifest.json" || record.Path == "checksums.sha256" {
			return fmt.Errorf("manifest must not list control file: %q", record.Path)
		}
	}
	return nil
}

func SafeRelative(path string) bool {
	if path == "" || path == "." || filepath.IsAbs(path) {
		return false
	}
	clean := filepath.Clean(path)
	return clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}
