package main

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func inspectCommand() *cobra.Command {
	var passphraseFile string
	cmd := &cobra.Command{Use: "inspect ARCHIVE", Short: "Display an archive manifest", Long: "Display the validated manifest from an archive without changing Docker or the filesystem.", Example: `  docker-portier inspect myapp.portier.tar.zst`, Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		passphrase, err := archivePassphrase(args[0], passphraseFile)
		if err != nil {
			return err
		}
		stage, cleanup, err := unpackToTemp(args[0], passphrase)
		if err != nil {
			return err
		}
		defer cleanup()
		manifest, err := readManifest(stage)
		if err != nil {
			return err
		}
		if err := validateManifest(manifest); err != nil {
			return err
		}
		pretty, _ := json.MarshalIndent(manifest, "", "  ")
		fmt.Println(string(pretty))
		return nil
	}}
	cmd.Flags().StringVar(&passphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	return cmd
}

func verifyCommand() *cobra.Command {
	var passphraseFile string
	cmd := &cobra.Command{Use: "verify ARCHIVE", Short: "Verify archive integrity", Long: "Verify archive structure, manifest entries, sizes and SHA-256 checksums without changing Docker or the filesystem.", Example: `  docker-portier verify myapp.portier.tar.zst
  docker-portier verify myapp.portier.tar.zst.age --passphrase-file ./passphrase`, Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		passphrase, err := archivePassphrase(args[0], passphraseFile)
		if err != nil {
			return err
		}
		stage, cleanup, err := unpackToTemp(args[0], passphrase)
		if err != nil {
			return err
		}
		defer cleanup()
		if err := verifyStage(stage); err != nil {
			return err
		}
		fmt.Println(colorize(ansiGreen, "OK: "+args[0]))
		return nil
	}}
	cmd.Flags().StringVar(&passphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	return cmd
}
