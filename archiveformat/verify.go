package archiveformat

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type VerificationSummary struct {
	Checksums     int
	ManifestFiles int
}

func ReadManifest(stage string) (Manifest, error) {
	var manifest Manifest
	data, err := os.ReadFile(filepath.Join(stage, "manifest.json"))
	if err != nil {
		return manifest, err
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, err
	}
	return manifest, nil
}

func VerifyStage(stage string) (VerificationSummary, error) {
	manifest, err := ReadManifest(stage)
	if err != nil {
		return VerificationSummary{}, err
	}
	if manifest.FormatVersion != FormatVersion {
		return VerificationSummary{}, fmt.Errorf("unsupported archive format: %d", manifest.FormatVersion)
	}
	if err := ValidateManifest(manifest); err != nil {
		return VerificationSummary{}, err
	}
	checksumFile, err := os.Open(filepath.Join(stage, "checksums.sha256"))
	if err != nil {
		return VerificationSummary{}, fmt.Errorf("checksums.sha256: %w", err)
	}
	defer checksumFile.Close()
	scanner := bufio.NewScanner(checksumFile)
	checked := 0
	checksumByPath := make(map[string]string)
	for scanner.Scan() {
		parts := strings.Fields(scanner.Text())
		if len(parts) != 2 {
			return VerificationSummary{}, fmt.Errorf("invalid checksum line: %q", scanner.Text())
		}
		path := filepath.FromSlash(parts[1])
		if !SafeRelative(path) {
			return VerificationSummary{}, fmt.Errorf("unsafe checksum path: %s", parts[1])
		}
		if _, exists := checksumByPath[parts[1]]; exists {
			return VerificationSummary{}, fmt.Errorf("duplicate checksum path: %s", parts[1])
		}
		actual, err := HashFile(filepath.Join(stage, path))
		if err != nil {
			return VerificationSummary{}, fmt.Errorf("checksum %s: %w", parts[1], err)
		}
		if !EqualSHA256Hex(actual, parts[0]) {
			return VerificationSummary{}, fmt.Errorf("checksum mismatch for %s", parts[1])
		}
		checksumByPath[parts[1]] = parts[0]
		checked++
	}
	if err := scanner.Err(); err != nil {
		return VerificationSummary{}, err
	}
	if _, ok := checksumByPath["manifest.json"]; !ok {
		return VerificationSummary{}, errors.New("checksums.sha256 is missing manifest.json")
	}
	manifestPaths := make(map[string]bool, len(manifest.Files))
	for _, record := range manifest.Files {
		if record.Path == "manifest.json" || record.Path == "checksums.sha256" {
			return VerificationSummary{}, fmt.Errorf("manifest must not list control file: %s", record.Path)
		}
		if record.Size < 0 || !ValidSHA256(record.SHA256) {
			return VerificationSummary{}, fmt.Errorf("invalid manifest record: %s", record.Path)
		}
		if manifestPaths[record.Path] {
			return VerificationSummary{}, fmt.Errorf("duplicate manifest path: %s", record.Path)
		}
		manifestPaths[record.Path] = true
		path := filepath.Join(stage, filepath.FromSlash(record.Path))
		info, err := os.Stat(path)
		if err != nil {
			return VerificationSummary{}, fmt.Errorf("manifest file missing: %s", record.Path)
		}
		if info.Size() != record.Size {
			return VerificationSummary{}, fmt.Errorf("manifest size mismatch for %s: got %d, want %d", record.Path, info.Size(), record.Size)
		}
		actual, err := HashFile(path)
		if err != nil {
			return VerificationSummary{}, fmt.Errorf("manifest hash %s: %w", record.Path, err)
		}
		if !EqualSHA256Hex(actual, record.SHA256) {
			return VerificationSummary{}, fmt.Errorf("manifest hash mismatch for %s", record.Path)
		}
		if !EqualSHA256Hex(checksumByPath[record.Path], record.SHA256) {
			return VerificationSummary{}, fmt.Errorf("manifest/checksum disagreement for %s", record.Path)
		}
	}
	for path := range checksumByPath {
		if path != "manifest.json" && !manifestPaths[path] {
			return VerificationSummary{}, fmt.Errorf("checksum has no manifest entry: %s", path)
		}
	}
	if err := requireManifestFiles(stage, manifest, manifestPaths); err != nil {
		return VerificationSummary{}, err
	}
	if err := rejectUnlistedFiles(stage, manifestPaths); err != nil {
		return VerificationSummary{}, err
	}
	return VerificationSummary{Checksums: checked, ManifestFiles: len(manifest.Files)}, nil
}

func requireManifestFiles(stage string, manifest Manifest, paths map[string]bool) error {
	required := []string{manifest.ComposeFile}
	if manifest.ImagesEmbedded {
		required = append(required, "images/images.tar")
	}
	for _, volume := range manifest.Volumes {
		required = append(required, volume.ArchivePath)
	}
	for _, bind := range manifest.BindMounts {
		info, err := os.Stat(filepath.Join(stage, filepath.FromSlash(bind.ArchivePath)))
		if err != nil || !info.IsDir() {
			return fmt.Errorf("manifest bind mount payload is missing: %s", bind.ArchivePath)
		}
	}
	for _, path := range required {
		if !paths[path] {
			return fmt.Errorf("manifest required file is missing: %s", path)
		}
	}
	return nil
}

func rejectUnlistedFiles(stage string, manifestPaths map[string]bool) error {
	return filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if name == "manifest.json" || name == "checksums.sha256" {
			return nil
		}
		if !manifestPaths[name] {
			return fmt.Errorf("archive contains unlisted file: %s", name)
		}
		return nil
	})
}

func WriteChecksumsAndManifest(stage string, manifest *Manifest) error {
	var records []FileRecord
	err := filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Base(path) == "manifest.json" || filepath.Base(path) == "checksums.sha256" {
			return nil
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		hash, err := HashFile(path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		records = append(records, FileRecord{Path: filepath.ToSlash(rel), Size: info.Size(), SHA256: hash})
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Path < records[j].Path })
	manifest.Files = records
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), data, 0o600); err != nil {
		return err
	}
	manifestHash, err := HashFile(filepath.Join(stage, "manifest.json"))
	if err != nil {
		return err
	}
	checksums := make([]string, 0, len(records)+2)
	for _, record := range records {
		checksums = append(checksums, record.SHA256+"  "+record.Path)
	}
	checksums = append(checksums, manifestHash+"  manifest.json", "")
	return os.WriteFile(filepath.Join(stage, "checksums.sha256"), []byte(strings.Join(checksums, "\n")), 0o600)
}
