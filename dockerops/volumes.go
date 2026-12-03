package dockerops

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
)

// ArchiveVolume writes a tar stream produced from a Docker volume to output.
func ArchiveVolume(ctx context.Context, volume, output, helper string) error {
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	defer f.Close()

	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "-v", volume+":/volume:ro", helper, "tar", "-C", "/volume", "-cf", "-", ".")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		return err
	}
	_, copyErr := io.Copy(f, stdout)
	waitErr := cmd.Wait()
	if copyErr != nil {
		return copyErr
	}
	return waitErr
}

// RestoreVolume extracts an archive into a Docker volume.
func RestoreVolume(ctx context.Context, volume, archivePath, helper string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "-i", "-v", volume+":/volume", helper, "tar", "-C", "/volume", "-xf", "-")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return err
	}
	_, copyErr := io.Copy(stdin, f)
	closeErr := stdin.Close()
	waitErr := cmd.Wait()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return waitErr
}

// VolumeExists reports whether Docker knows a volume with the given name.
func VolumeExists(ctx context.Context, volume string) (bool, error) {
	out, err := Output(ctx, "", "docker", "volume", "ls", "--format", "{{.Name}}")
	if err != nil {
		return false, err
	}
	for _, name := range strings.Fields(out) {
		if name == volume {
			return true, nil
		}
	}
	return false, nil
}

// ClearVolume removes all contents from a Docker volume while preserving it.
func ClearVolume(ctx context.Context, volume, helper string) error {
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "-v", volume+":/volume", helper,
		"sh", "-c", "find /volume -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
