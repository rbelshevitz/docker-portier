package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/rbelshevitz/docker-portier/dockerops"
)

func finalizeExport(ctx context.Context, stage, output, projectDir, composeFile string, composeModel composeConfigModel, imageRefs, images []string, imageInventory []ImageRecord, declaredVolumes []string, volumes, binds []string, opts exportOptions, passphrase string, running, stoppedByPortier, gracefulStop bool, captureMode, journalPath string, journal *operationJournal, restoreAttempted *bool) error {
	var archivedBinds []BindMountRecord
	for index, source := range binds {
		info, statErr := os.Stat(source)
		if statErr != nil {
			return fmt.Errorf("bind mount %s: %w", source, statErr)
		}
		if !info.IsDir() {
			if pathWithin(projectDir, source) {
				continue
			}
			return fmt.Errorf("external file bind mount is not supported: %s", source)
		}
		archivePath := filepath.Join("bind-mounts", fmt.Sprintf("%03d", index))
		if err := copyTree(source, filepath.Join(stage, archivePath), true); err != nil {
			return fmt.Errorf("bind mount %s: %w", source, err)
		}
		archivedBinds = append(archivedBinds, BindMountRecord{Source: source, External: !pathWithin(projectDir, source), ArchivePath: filepath.ToSlash(archivePath)})
	}

	manifest := Manifest{
		FormatVersion: formatVersion, ToolVersion: version, CreatedAt: time.Now().UTC().Format(time.RFC3339),
		ProjectName: opts.ProjectName, SourceProjectDir: projectDir, ComposeFile: filepath.ToSlash(filepath.Join("project", filepath.Base(composeFile))),
		Consistency: map[bool]string{true: "running", false: "stopped"}[running], CaptureMode: captureMode, StopTimeout: opts.StopTimeout, StopObservedWithoutForce: gracefulStop, ApplicationConsistency: "unknown", IncludeSecrets: opts.IncludeSecrets,
		Compression: opts.Compression, CompressionThreads: opts.CompressionThreads, Platform: opts.Platform, Encrypted: opts.Encrypt,
		ImagesEmbedded: opts.IncludeImages, HelperImage: opts.HelperImage, HelperImageEmbedded: true, ImageRefs: imageRefs, ImageInventory: imageInventory, Images: images, DeclaredVolumes: declaredVolumes,
	}
	manifest.Findings = analyzeComposeModel(composeModel)
	manifest.SourceFiles = append(manifest.SourceFiles, SourceFileRecord{
		Kind: "compose", SourcePath: composeFile, ArchivePath: manifest.ComposeFile,
	})
	envFiles, err := projectEnvFiles(projectDir)
	if err != nil {
		return err
	}
	for _, envFile := range envFiles {
		rel, err := filepath.Rel(projectDir, envFile)
		if err != nil {
			return err
		}
		manifest.SourceFiles = append(manifest.SourceFiles, SourceFileRecord{
			Kind: "env", SourcePath: envFile, ArchivePath: filepath.ToSlash(filepath.Join("project", rel)),
		})
	}
	for _, volume := range volumes {
		composeName, _ := dockerops.InspectVolumeComposeName(ctx, volume)
		external := composeModel.Volumes[composeName].External || composeModel.Volumes[volume].External
		manifest.Volumes = append(manifest.Volumes, VolumeRecord{Name: volume, ComposeName: composeName, External: external, ArchivePath: filepath.ToSlash(filepath.Join("volumes", volume+".tar")), HelperImage: opts.HelperImage})
	}
	manifest.BindMounts = archivedBinds
	if err := writeChecksumsAndManifest(stage, &manifest); err != nil {
		return err
	}
	progress(5, 5, "Write manifest; pack archive")
	ok, compression := zstd.EncoderLevelFromString(opts.Compression)
	if !ok {
		return fmt.Errorf("unsupported compression profile: %s", opts.Compression)
	}
	if opts.CompressionThreads < 1 {
		return errors.New("compression threads must be at least 1")
	}
	if err := packStage(stage, output, compression, opts.CompressionThreads, passphrase); err != nil {
		return err
	}
	if err := updateOperationJournal(journalPath, journal, "packed", nil); err != nil {
		return fmt.Errorf("update export journal: %w", err)
	}
	if err := verifyArchiveFile(output, passphrase); err != nil {
		_ = os.Remove(output)
		return fmt.Errorf("verify exported archive: %w", err)
	}
	if err := updateOperationJournal(journalPath, journal, "verified", nil); err != nil {
		return fmt.Errorf("update export journal: %w", err)
	}
	if stoppedByPortier {
		if err := updateOperationJournal(journalPath, journal, "restarting", nil); err != nil {
			return fmt.Errorf("update export journal: %w", err)
		}
		*restoreAttempted = true
		journal.RestartAttempted = true
		if err := restartExportedProject(projectDir, opts.ProjectName); err != nil {
			_ = updateOperationJournal(journalPath, journal, "restart-failed", err)
			return fmt.Errorf("archive created but failed to restart project: %w", err)
		}
		journal.RestartCompleted = true
		if err := updateOperationJournal(journalPath, journal, "restarted", nil); err != nil {
			return fmt.Errorf("update export journal: %w", err)
		}
	}
	if opts.PostExportHook != "" {
		if err := updateOperationJournal(journalPath, journal, "post-hook", nil); err != nil {
			return fmt.Errorf("update export journal: %w", err)
		}
		if err := runExportHook(ctx, opts.PostExportHook, projectDir, opts.ProjectName, "post-export"); err != nil {
			return err
		}
	}
	if err := updateOperationJournal(journalPath, journal, "completed", nil); err != nil {
		return fmt.Errorf("update export journal: %w", err)
	}
	if payloadBytes, sizeErr := treeSize(stage); sizeErr == nil {
		fmt.Println("Payload (before compression):", humanBytes(uint64(payloadBytes)))
	}
	if archiveInfo, statErr := os.Stat(output); statErr == nil {
		archiveLabel := "Archive (compressed)"
		if passphrase != "" {
			archiveLabel = "Archive (compressed + encrypted)"
		}
		fmt.Println(archiveLabel+":", humanBytes(uint64(archiveInfo.Size())))
	}
	fmt.Println(colorize(ansiGreen, "Created: "+output))
	return nil
}
