package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func projectEnvFiles(projectDir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(projectDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != projectDir && (entry.Name() == ".git" || entry.Name() == "secrets") {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() == ".env" || strings.HasPrefix(entry.Name(), ".env.") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func redactSensitiveEnvFiles(projectDir string) error {
	return redactSensitiveEnvFilesWithPolicy(projectDir, envPolicy{})
}

func redactSensitiveEnvFilesWithPolicy(projectDir string, policy envPolicy) error {
	return filepath.WalkDir(projectDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		base := entry.Name()
		if base != ".env" && !strings.HasPrefix(base, ".env.") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := strings.Split(string(data), "\n")
		changed := false
		for index, line := range lines {
			key, value, ok := parseEnvAssignment(line)
			if !ok || !envValueIsSensitive(key, value, policy) {
				continue
			}
			lines[index] = key + "=__PORTIER_SECRET_REQUIRED__"
			changed = true
		}
		if !changed {
			return nil
		}
		return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
	})
}

func containsRedactedSecrets(projectDir string) (bool, error) {
	found := false
	err := filepath.WalkDir(projectDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || (entry.Name() != ".env" && !strings.HasPrefix(entry.Name(), ".env.")) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte("__PORTIER_SECRET_REQUIRED__")) {
			found = true
		}
		return nil
	})
	return found, err
}

func findSensitiveEnvFiles(projectDir string) ([]string, error) {
	return findSensitiveEnvFilesWithPolicy(projectDir, envPolicy{})
}

func findSensitiveEnvFilesWithPolicy(projectDir string, policy envPolicy) ([]string, error) {
	var sensitive []string
	err := filepath.WalkDir(projectDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != projectDir && (entry.Name() == ".git" || entry.Name() == "secrets") {
				return filepath.SkipDir
			}
			return nil
		}
		base := entry.Name()
		if base != ".env" && !strings.HasPrefix(base, ".env.") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read environment file %s: %w", filepath.ToSlash(filepath.Join(".", strings.TrimPrefix(path, projectDir))), err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			key, value, ok := parseEnvAssignment(line)
			if ok && envValueIsSensitive(key, value, policy) {
				sensitive = append(sensitive, filepath.ToSlash(strings.TrimPrefix(path, projectDir+string(filepath.Separator))))
				return nil
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(sensitive)
	return sensitive, nil
}
