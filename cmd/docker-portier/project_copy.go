package main

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func copyProject(source, dest string, includeSecrets bool, policy envPolicy) error {
	if err := copyTreeFiltered(source, dest, func(rel string, entry fs.DirEntry) bool {
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			return false
		}
		return true
	}); err != nil {
		return err
	}
	if includeSecrets {
		return nil
	}
	return redactSensitiveEnvFilesWithPolicy(dest, policy)
}

func copyTree(source, dest string, allowSecrets bool) error {
	return copyTreeFiltered(source, dest, func(rel string, entry fs.DirEntry) bool { return allowSecrets || filepath.Base(rel) != ".env" })
}

func copyTreeFiltered(source, dest string, keep func(string, fs.DirEntry) bool) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dest, 0o755)
		}
		if !keep(rel, entry) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		target := filepath.Join(dest, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode()&0o777)
		if err != nil {
			_ = in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		inputCloseErr := in.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputCloseErr != nil {
			return inputCloseErr
		}
		return closeErr
	})
}
