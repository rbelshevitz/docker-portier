package archiveformat

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"filippo.io/age"
	"github.com/klauspost/compress/zstd"
)

func PackStage(stage, output string, level zstd.EncoderLevel, threads int, passphrase string) error {
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return err
	}
	partial := output + ".partial"
	_ = os.Remove(partial)
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
		if err != nil {
			_ = os.Remove(partial)
		}
	}()
	var encrypted io.WriteCloser
	var compressed io.Writer = f
	if passphrase != "" {
		recipient, recipientErr := age.NewScryptRecipient(passphrase)
		if recipientErr != nil {
			return recipientErr
		}
		encrypted, err = age.Encrypt(f, recipient)
		if err != nil {
			return err
		}
		compressed = encrypted
	}
	zw, err := zstd.NewWriter(compressed, zstd.WithEncoderLevel(level), zstd.WithEncoderConcurrency(threads), zstd.WithEncoderCRC(true), zstd.WithLowerEncoderMem(true))
	if err != nil {
		return err
	}
	tw := tar.NewWriter(zw)
	err = filepath.WalkDir(stage, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == stage {
			return nil
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks in project archive are not supported: %s", name)
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = name
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(tw, in)
		closeErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if closeErr := tw.Close(); err == nil {
		err = closeErr
	}
	if closeErr := zw.Close(); err == nil {
		err = closeErr
	}
	if encrypted != nil {
		if closeErr := encrypted.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		_ = os.Remove(partial)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(partial)
		return err
	}
	if err := os.Rename(partial, output); err != nil {
		_ = os.Remove(partial)
		return err
	}
	return nil
}

func UnpackToTemp(archivePath, passphrase string) (string, func(), error) {
	stage, err := os.MkdirTemp("", "docker-portier-archive-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(stage) }
	f, err := os.Open(archivePath)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	var decrypted io.Reader = f
	if passphrase != "" {
		identity, identityErr := age.NewScryptIdentity(passphrase)
		if identityErr != nil {
			_ = f.Close()
			cleanup()
			return "", nil, identityErr
		}
		decrypted, err = age.Decrypt(f, identity)
		if err != nil {
			_ = f.Close()
			cleanup()
			return "", nil, fmt.Errorf("decrypt archive: %w", err)
		}
	}
	zr, err := zstd.NewReader(decrypted, zstd.WithDecoderConcurrency(1))
	if err != nil {
		_ = f.Close()
		cleanup()
		return "", nil, err
	}
	completed := false
	defer func() {
		if !completed {
			zr.Close()
			_ = f.Close()
			cleanup()
		}
	}()
	tr := tar.NewReader(zr)
	entries := make(map[string]bool)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", nil, err
		}
		if !SafeRelative(filepath.FromSlash(header.Name)) {
			return "", nil, fmt.Errorf("unsafe archive path: %s", header.Name)
		}
		if entries[header.Name] {
			return "", nil, fmt.Errorf("duplicate archive path: %s", header.Name)
		}
		entries[header.Name] = true
		dest := filepath.Join(stage, filepath.FromSlash(header.Name))
		if header.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return "", nil, err
			}
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return "", nil, fmt.Errorf("unsupported archive entry type for %s", header.Name)
		}
		if header.Size < 0 {
			return "", nil, fmt.Errorf("invalid negative size for archive entry: %s", header.Name)
		}
		freeBytes, freeInodes := filesystemFree(stage)
		if freeInodes < 1 {
			return "", nil, fmt.Errorf("not enough free inodes while unpacking %s", header.Name)
		}
		if uint64(header.Size) > freeBytes {
			return "", nil, fmt.Errorf("not enough free space while unpacking %s: need %s, have %s", header.Name, humanBytes(uint64(header.Size)), humanBytes(freeBytes))
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return "", nil, err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, fs.FileMode(header.Mode)&0o777)
		if err != nil {
			return "", nil, err
		}
		_, copyErr := io.Copy(out, tr)
		closeErr := out.Close()
		if copyErr != nil {
			return "", nil, copyErr
		}
		if closeErr != nil {
			return "", nil, closeErr
		}
	}
	zr.Close()
	_ = f.Close()
	completed = true
	return stage, cleanup, nil
}

func filesystemFree(path string) (bytes, inodes uint64) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0
	}
	return stat.Bavail * uint64(stat.Bsize), stat.Ffree
}

func humanBytes(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	for _, suffix := range []string{"KiB", "MiB", "GiB", "TiB"} {
		value /= 1024
		if value < 1024 || suffix == "TiB" {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}
