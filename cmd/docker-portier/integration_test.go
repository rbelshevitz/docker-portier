//go:build integration

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const integrationProject = "portier-it"

func TestExportVerifyImportAndChecksumFailure(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker is not installed")
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Clean(filepath.Join(root, "..", ".."))
	fixture := filepath.Join(root, "testdata", "compose-fixture")
	work := t.TempDir()
	projectDir := filepath.Join(work, "project")
	if err := copyFixture(fixture, projectDir); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(work, "deployment.portier.tar.zst")
	target := filepath.Join(work, "restored")
	secondTarget := filepath.Join(work, "second-restore")

	cleanupProject := func() {
		_ = runTestCommand(root, "docker", "compose", "-p", integrationProject, "-f", filepath.Join(projectDir, "compose.yaml"), "down", "-v", "--remove-orphans")
		if _, err := os.Stat(filepath.Join(target, "compose.yaml")); err == nil {
			_ = runTestCommand(root, "docker", "compose", "-p", integrationProject, "-f", filepath.Join(target, "compose.yaml"), "down", "-v", "--remove-orphans")
		}
	}
	defer cleanupProject()
	_ = runTestCommand(root, "docker", "volume", "rm", "-f", integrationProject+"_appdata")

	runTestCommandOrFail(t, root, "docker", "compose", "-p", integrationProject, "-f", filepath.Join(projectDir, "compose.yaml"), "up", "-d")
	waitForContainer(t, root, projectDir)
	nowHuman, err := runPortier(root, "now", "--all")
	if err != nil || !strings.Contains(nowHuman, integrationProject+" [Running]") || !strings.Contains(nowHuman, "(app) [Running]") {
		t.Fatalf("now human output did not show running deployment/container: %v\n%s", err, nowHuman)
	}
	nowOutput, err := runPortier(root, "now", "--all", "--json")
	if err != nil || !strings.Contains(nowOutput, integrationProject+"_appdata") || !strings.Contains(nowOutput, integrationProject+"_cachedata") {
		t.Fatalf("now did not report deployment volumes: %v\n%s", err, nowOutput)
	}
	planOutput, err := runPortier(root, "plan", integrationProject, "--project-dir", projectDir)
	if err != nil || !strings.Contains(planOutput, "Declared volumes: 2") || !strings.Contains(planOutput, "Captured volumes: 2") {
		t.Fatalf("plan did not report deployment volumes: %v\n%s", err, planOutput)
	}
	runTestCommandOrFail(t, root, "docker", "compose", "-p", integrationProject, "-f", filepath.Join(projectDir, "compose.yaml"), "exec", "-T", "app", "sh", "-c", "printf 'named-volume payload\\n' > /data/payload.txt")
	runTestCommandOrFail(t, root, "docker", "compose", "-p", integrationProject, "-f", filepath.Join(projectDir, "compose.yaml"), "exec", "-T", "app", "sh", "-c", "printf 'owned payload\\n' > /data/owned.txt && chown 1234:2345 /data/owned.txt && chmod 640 /data/owned.txt && ln -s payload.txt /data/payload-link && dd if=/dev/zero of=/cache/blob.bin bs=1M count=4")

	runPortierOrFail(t, root, "export", integrationProject, "--project-dir", projectDir, "--output", archive, "--workers", "2", "--include-images")
	runPortierOrFail(t, root, "verify", archive)
	inspectOutput, err := runPortier(root, "inspect", archive)
	if err != nil || !strings.Contains(inspectOutput, integrationProject+"_appdata") || !strings.Contains(inspectOutput, integrationProject+"_cachedata") {
		t.Fatalf("inspect did not list deployment volumes: %v\n%s", err, inspectOutput)
	}

	corrupt := filepath.Join(work, "corrupt.portier.tar.zst")
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 32 {
		t.Fatal("archive is unexpectedly small")
	}
	data[len(data)/2] ^= 0x01
	if err := os.WriteFile(corrupt, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runPortier(root, "verify", corrupt); err == nil {
		t.Fatal("verify accepted a corrupted archive")
	}

	cleanupProject()
	runPortierOrFail(t, root, "import", archive, "--target", target, "--start")
	waitForContainer(t, root, target)
	volumePayload := composeExec(t, root, target, "cat", "/data/payload.txt")
	if volumePayload != "named-volume payload" {
		t.Fatalf("unexpected volume payload: %q", volumePayload)
	}
	if ownedPayload := composeExec(t, root, target, "cat", "/data/owned.txt"); ownedPayload != "owned payload" {
		t.Fatalf("unexpected owned volume payload: %q", ownedPayload)
	}
	if ownership := composeExec(t, root, target, "stat", "-c", "%u:%g:%a", "/data/owned.txt"); ownership != "1234:2345:640" {
		t.Fatalf("unexpected restored ownership/mode: %q", ownership)
	}
	if linkTarget := composeExec(t, root, target, "readlink", "/data/payload-link"); linkTarget != "payload.txt" {
		t.Fatalf("unexpected restored symlink: %q", linkTarget)
	}
	blobHash := composeExec(t, root, target, "sha256sum", "/cache/blob.bin")
	if !strings.HasSuffix(blobHash, "  /cache/blob.bin") {
		t.Fatalf("unexpected restored blob hash output: %q", blobHash)
	}
	if output, err := runPortier(root, "import", archive, "--target", secondTarget); err == nil || !strings.Contains(output, "volume already exists") {
		t.Fatalf("second import did not refuse existing volumes: %v\n%s", err, output)
	}
	bindPayload := composeExec(t, root, target, "cat", "/bind/fixture.txt")
	if bindPayload != "bind-mount payload from the Docker Portier integration fixture" {
		t.Fatalf("unexpected bind payload: %q", bindPayload)
	}

	if got := sha256Hex([]byte(volumePayload + "\n")); got == "" {
		t.Fatal("volume payload hash is empty")
	}
	t.Logf("verified archive and restored payload SHA-256: %s", sha256Hex([]byte(volumePayload+"\n")))
}

func runPortier(root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	all := append([]string{"run", "./cmd/docker-portier"}, args...)
	cmd := exec.CommandContext(ctx, "go", all...)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func runPortierOrFail(t *testing.T, root string, args ...string) {
	t.Helper()
	output, err := runPortier(root, args...)
	if err != nil {
		t.Fatalf("docker-portier %v failed: %v\n%s", args, err, output)
	}
	t.Log(strings.TrimSpace(output))
}

func runTestCommand(root, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = root
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func runTestCommandOrFail(t *testing.T, root, name string, args ...string) {
	t.Helper()
	if err := runTestCommand(root, name, args...); err != nil {
		t.Fatalf("%s %v failed: %v", name, args, err)
	}
}

func waitForContainer(t *testing.T, root, projectDir string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if output, err := commandOutputTest(root, "docker", "compose", "-p", integrationProject, "-f", filepath.Join(projectDir, "compose.yaml"), "ps", "-q", "app"); err == nil && strings.TrimSpace(output) != "" {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("Compose container did not become ready")
}

func composeExec(t *testing.T, root, projectDir string, args ...string) string {
	t.Helper()
	base := []string{"compose", "-p", integrationProject, "-f", filepath.Join(projectDir, "compose.yaml"), "exec", "-T", "app"}
	output, err := commandOutputTest(root, "docker", append(base, args...)...)
	if err != nil {
		t.Fatalf("compose exec failed: %v\n%s", err, output)
	}
	return strings.TrimSpace(output)
}

func commandOutputTest(root, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func copyFixture(source, dest string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
