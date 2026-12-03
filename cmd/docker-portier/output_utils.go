package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
)

func progress(step, total int, message string) {
	fmt.Println(colorize(ansiCyan, fmt.Sprintf("[%d/%d] %s...", step, total, message)))
}

func colorize(code, value string) string {
	if !colorEnabled {
		return value
	}
	return code + value + ansiReset
}

func countLabel(count int, singular, plural string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", count, plural)
}

func treeSize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}
