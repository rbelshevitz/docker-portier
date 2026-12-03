package main

import "github.com/spf13/cobra"

func importCommand() *cobra.Command {
	var opts importOptions
	cmd := &cobra.Command{
		Use: "import ARCHIVE", Short: "Restore a deployment archive",
		Example: `  docker-portier import myapp.portier.tar.zst --target /srv/myapp --no-start
  docker-portier import myapp.portier.tar.zst --target /srv/myapp --allow-pull`,
		Long: `Verify and restore a Portier archive.

The archive is verified before target changes. Existing target directories require
--force; existing volumes are not replaced unless --snapshot-existing-volumes
is also set. A failed import rolls back resources created by Portier and uses
volume snapshots when available. Missing non-embedded images are not pulled by
default; use --allow-pull only when registry access is intended.

If the archive contains redacted environment values, use --no-start, restore
the secrets on the target, then start Compose yourself.

Use --clone-volumes to restore into newly named volumes while leaving existing
volumes untouched. Portier writes a Compose override for the cloned names; the
old volumes remain available for comparison or rollback.`,
		Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error { return importArchive(cmd.Context(), args[0], opts) },
	}
	cmd.Flags().StringVarP(&opts.Target, "target", "t", "", "Target project directory")
	cmd.Flags().BoolVar(&opts.Start, "start", true, "Start the Compose project after restore (default)")
	cmd.Flags().BoolVar(&opts.NoStart, "no-start", false, "Restore without starting the Compose project")
	cmd.Flags().BoolVar(&opts.Wait, "wait", true, "Wait for services to be running or healthy after start (default)")
	cmd.Flags().BoolVar(&opts.NoWait, "no-wait", false, "Do not wait for service health after start")
	cmd.Flags().IntVar(&opts.WaitTimeout, "wait-timeout", 120, "Maximum seconds to wait for services")
	cmd.Flags().BoolVar(&opts.Force, "force", false, "Allow restoring into a non-empty target (existing volumes still need --snapshot-existing-volumes)")
	cmd.Flags().StringVar(&opts.HelperImage, "helper-image", defaultHelper, "Image used to restore volumes")
	cmd.Flags().StringVar(&opts.PassphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	cmd.Flags().BoolVar(&opts.AllowPull, "allow-pull", false, "Allow Compose to pull non-embedded images during import")
	cmd.Flags().BoolVar(&opts.SnapshotExistingVolumes, "snapshot-existing-volumes", false, "Snapshot existing volumes before --force replacement")
	cmd.Flags().BoolVar(&opts.CloneVolumes, "clone-volumes", false, "Restore into new volume names and leave existing volumes untouched")
	_ = cmd.Flags().MarkHidden("start")
	_ = cmd.Flags().MarkHidden("wait")
	return cmd
}
