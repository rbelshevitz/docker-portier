package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func findComposeFile(dir string) (string, error) {
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"} {
		path := filepath.Join(dir, name)
		if fileExists(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("no Compose file found in %s; pass --project-dir with the Compose project path", dir)
}

func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }

func safeRelative(path string) bool {
	if path == "" || path == "." || filepath.IsAbs(path) {
		return false
	}
	clean := filepath.Clean(path)
	return clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}
