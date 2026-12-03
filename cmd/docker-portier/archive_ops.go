package main

import (
	"fmt"

	"github.com/klauspost/compress/zstd"
	"github.com/rbelshevitz/docker-portier/archiveformat"
)

func verifyArchiveFile(archivePath, passphrase string) error {
	stage, cleanup, err := unpackToTemp(archivePath, passphrase)
	if err != nil {
		return err
	}
	defer cleanup()
	return verifyStage(stage)
}

func verifyStage(stage string) error {
	summary, err := archiveformat.VerifyStage(stage)
	if err != nil {
		return err
	}
	fmt.Printf("Verified %d checksums and %d manifest files\n", summary.Checksums, summary.ManifestFiles)
	return nil
}

func validSHA256(value string) bool          { return archiveformat.ValidSHA256(value) }
func equalSHA256Hex(left, right string) bool { return archiveformat.EqualSHA256Hex(left, right) }
func writeChecksumsAndManifest(stage string, manifest *Manifest) error {
	return archiveformat.WriteChecksumsAndManifest(stage, manifest)
}
func packStage(stage, output string, level zstd.EncoderLevel, threads int, passphrase string) error {
	return archiveformat.PackStage(stage, output, level, threads, passphrase)
}
func unpackToTemp(archivePath, passphrase string) (string, func(), error) {
	return archiveformat.UnpackToTemp(archivePath, passphrase)
}
func readManifest(stage string) (Manifest, error) { return archiveformat.ReadManifest(stage) }
func validateManifest(manifest Manifest) error    { return archiveformat.ValidateManifest(manifest) }
func hashFile(path string) (string, error)        { return archiveformat.HashFile(path) }
