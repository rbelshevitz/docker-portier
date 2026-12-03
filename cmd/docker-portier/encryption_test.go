package main

import (
	"archive/tar"
	"io"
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

func TestUnpackRejectsTruncatedArchives(t *testing.T) {
	root := t.TempDir()
	stage := filepath.Join(root, "stage")
	if err := os.MkdirAll(filepath.Join(stage, "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "project", "payload.txt"), []byte("payload\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name       string
		passphrase string
	}{
		{name: "zstd", passphrase: ""},
		{name: "age", passphrase: "passphrase"},
	} {
		archive := filepath.Join(root, test.name+".tar.zst")
		if err := packStage(stage, archive, zstd.SpeedDefault, 1, test.passphrase); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(archive)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) < 2 {
			t.Fatal("archive is unexpectedly small")
		}
		if err := os.WriteFile(archive, data[:len(data)-1], 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := unpackToTemp(archive, test.passphrase); err == nil {
			t.Fatalf("truncated %s archive was accepted", test.name)
		}
	}
}

func TestUnpackRejectsDuplicateArchivePaths(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "duplicate.tar.zst")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	encoder, err := zstd.NewWriter(file)
	if err != nil {
		t.Fatal(err)
	}
	writer := tar.NewWriter(encoder)
	for _, payload := range []string{"first", "second"} {
		if err := writer.WriteHeader(&tar.Header{Name: "project/duplicate.txt", Mode: 0o600, Size: int64(len(payload))}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(writer, payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := encoder.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := unpackToTemp(archivePath, ""); err == nil {
		t.Fatal("duplicate archive path was accepted")
	}
}
