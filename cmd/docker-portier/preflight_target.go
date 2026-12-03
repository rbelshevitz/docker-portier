package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func preparePreflightTarget(report *targetPreflightReport, target string) (string, error) {
	if target == "" {
		target = filepath.Join(".", report.Project)
	}
	resolved, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	report.Target = resolved
	if info, statErr := os.Stat(report.Target); statErr == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("target is not a directory: %s", report.Target)
		}
		if entries, readErr := os.ReadDir(report.Target); readErr != nil {
			return "", fmt.Errorf("inspect target: %w", readErr)
		} else if len(entries) > 0 {
			report.Warnings = append(report.Warnings, "target directory is not empty; import will require --force")
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", fmt.Errorf("inspect target: %w", statErr)
	}
	freePath := report.Target
	if _, statErr := os.Stat(freePath); errors.Is(statErr, os.ErrNotExist) {
		freePath = filepath.Dir(freePath)
	}
	report.CheckedPath = freePath
	report.EffectiveUID = uint32(os.Geteuid())
	report.EffectiveGID = uint32(os.Getegid())
	ownerUID, ownerGID, mode, writable, err := inspectTargetAccess(freePath)
	if err != nil {
		return "", err
	}
	report.TargetOwnerUID, report.TargetOwnerGID, report.TargetMode, report.TargetWritable = ownerUID, ownerGID, mode, writable
	if !writable {
		return "", safetyStop(fmt.Sprintf("target path %s is not writable by effective UID/GID %d/%d", freePath, report.EffectiveUID, report.EffectiveGID))
	}
	report.FreeBytes, report.FreeInodes = filesystemFree(freePath)
	return freePath, nil
}
