package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func preflightCommand() *cobra.Command {
	var target, passphraseFile string
	var allowPull, cloneVolumes, jsonOutput bool
	cmd := &cobra.Command{
		Use: "preflight ARCHIVE", Short: "Check an archive and target before import",
		Example: `  docker-portier preflight myapp.portier.tar.zst --target /srv/myapp
  docker-portier preflight myapp.portier.tar.zst --target /srv/myapp --json`,
		Long: `Run the read-only target-side checks used by import.

This verifies the archive, Docker platform and storage information, target
directory, image availability, resource collisions and free space. It does not
create volumes, load images, copy files or start Compose. Use --allow-pull to
report missing registry images as planned pulls instead of an error.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			report, err := runTargetPreflight(cmd.Context(), args[0], target, passphraseFile, allowPull, cloneVolumes)
			if err != nil {
				return err
			}
			if jsonOutput {
				data, _ := json.MarshalIndent(report, "", "  ")
				fmt.Println(string(data))
				return nil
			}
			fmt.Printf("Archive: %s\nProject: %s\nTarget: %s\n", report.Archive, report.Project, report.Target)
			if report.DockerVersion != "" {
				fmt.Printf("Docker: %s\n", report.DockerVersion)
			}
			if report.Platform != "" {
				fmt.Printf("Platform: %s\n", report.Platform)
			}
			if report.StorageDriver != "" {
				fmt.Printf("Storage driver: %s\n", report.StorageDriver)
			}
			fmt.Printf("Archive: %s; payload estimate: %s\n", humanBytes(report.ArchiveBytes), humanBytes(report.PayloadBytes))
			fmt.Printf("Effective UID/GID: %d/%d; target path: %s; writable: %t\n", report.EffectiveUID, report.EffectiveGID, report.CheckedPath, report.TargetWritable)
			if report.UIDGIDPolicy != "" {
				fmt.Println("UID/GID policy:", report.UIDGIDPolicy)
			}
			if report.DockerRootless || report.UsernsRemap || report.SELinuxEnabled {
				fmt.Printf("Docker security: rootless=%t userns-remap=%t selinux=%t\n", report.DockerRootless, report.UsernsRemap, report.SELinuxEnabled)
			}
			if report.DockerRootDir != "" {
				fmt.Printf("Docker root: %s; free: %s\n", report.DockerRootDir, humanBytes(report.DockerFreeBytes))
			}
			if report.HelperImage != "" {
				state := "available locally"
				if report.HelperEmbedded {
					state = "embedded in archive"
				}
				fmt.Printf("Helper image: %s (%s)\n", report.HelperImage, state)
			}
			fmt.Printf("Free space: %s; free inodes: %d\n", humanBytes(report.FreeBytes), report.FreeInodes)
			if len(report.MissingImages) > 0 {
				fmt.Println("Images planned for pull:", strings.Join(report.MissingImages, ", "))
			}
			if len(report.ExistingVolumes) > 0 {
				fmt.Println("Existing volumes:", strings.Join(report.ExistingVolumes, ", "))
			}
			if len(report.ExistingNetworks) > 0 {
				fmt.Println("Existing networks:", strings.Join(report.ExistingNetworks, ", "))
			}
			for _, warning := range report.Warnings {
				fmt.Println("WARNING:", warning)
			}
			fmt.Println(colorize(ansiGreen, "Preflight OK: no target changes made"))
			return nil
		},
	}
	cmd.Flags().StringVar(&target, "target", "", "Target project directory (default: ./<project-name>)")
	cmd.Flags().StringVar(&passphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	cmd.Flags().BoolVar(&allowPull, "allow-pull", false, "Allow missing registry images to be planned for pull")
	cmd.Flags().BoolVar(&cloneVolumes, "clone-volumes", false, "Plan restoration into new volume names, leaving existing volumes untouched")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Print a machine-readable report")
	return cmd
}
