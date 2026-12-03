package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func prepareImportTarget(target, journalPath string, journal *operationJournal, force bool) (backup string, absent bool, err error) {
	targetInfo, statErr := os.Stat(target)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return "", false, fmt.Errorf("inspect target: %w", statErr)
	}
	if statErr == nil && !targetInfo.IsDir() {
		return "", false, fmt.Errorf("target is not a directory: %s", target)
	}
	absent = errors.Is(statErr, os.ErrNotExist)
	if statErr == nil && targetInfo.IsDir() && force {
		parent := filepath.Dir(target)
		backup, err = os.MkdirTemp(parent, ".portier-rollback-")
		if err != nil {
			return "", absent, fmt.Errorf("prepare target rollback: %w", err)
		}
		_ = os.Remove(backup)
		if err := os.Rename(target, backup); err != nil {
			return "", absent, fmt.Errorf("prepare target rollback: %w", err)
		}
		journal.TargetBackup = backup
		if err := updateOperationJournal(journalPath, journal, "target-backed-up", nil); err != nil {
			return "", absent, fmt.Errorf("update import journal: %w", err)
		}
	}
	return backup, absent, nil
}
