package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestEncryptedArchiveRoundTrip(t *testing.T) {
	root := t.TempDir()
	stage := filepath.Join(root, "stage")
	if err := os.MkdirAll(filepath.Join(stage, "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := []byte("encrypted archive payload\n")
	if err := os.WriteFile(filepath.Join(stage, "project", "payload.txt"), want, 0o640); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(root, "deployment.tar.zst.age")
	if err := packStage(stage, archive, zstd.SpeedDefault, 1, "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	unzipped, cleanup, err := unpackToTemp(archive, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	got, err := os.ReadFile(filepath.Join(unzipped, "project", "payload.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("payload mismatch: got %q, want %q", got, want)
	}

	if _, _, err := unpackToTemp(archive, "wrong passphrase"); err == nil {
		t.Fatal("wrong passphrase unexpectedly succeeded")
	}
}
