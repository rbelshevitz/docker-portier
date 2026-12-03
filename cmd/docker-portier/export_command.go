package main

import (
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func exportCommand() *cobra.Command {
	var opts exportOptions
	cmd := &cobra.Command{
		Use: "export PROJECT", Short: "Export a Compose deployment to a portable archive",
		Example: `  docker-portier export myapp --project-dir ./deploy --output myapp.portier.tar.zst
  docker-portier export myapp --include-images --encrypt --output myapp.portier.tar.zst.age`,
		Long: `Export a Compose deployment to a portable, checksum-verified archive.

The project .env files and referenced env/config files are copied by default.
Secret-like values are redacted. To preserve selected secret values, name them
with --include-secrets and protect the archive with --encrypt. Use --public-env
or --sensitive-env to override classification; --strict-env treats every
included value as sensitive.

Optional --pre-export-hook and --post-export-hook run an explicitly supplied
executable for database-native dumps, checkpoints or cleanup. Hooks are never
run implicitly; they receive PORTIER_PROJECT_DIR, PORTIER_PROJECT_NAME and
PORTIER_HOOK_PHASE in their environment.

Running services are stopped by default so filesystem data is less likely to be
captured mid-write. For databases, this is still not a logical database backup;
use the database's own backup procedure when application consistency matters.
--no-stop is an explicit best-effort mode and may produce an inconsistent
snapshot. See FORMAT.md in the source distribution for the archive contract.`,
		Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			opts.ProjectName = args[0]
			if opts.ConfigPath != "" {
				if err := applyExportConfig(&opts, cmd, opts.ConfigPath); err != nil {
					return err
				}
			}
			if opts.Output == "" {
				opts.Output = opts.ProjectName + "-" + time.Now().Format("2006-01-02") + ".portier.tar.zst"
			}
			if opts.Encrypt && !strings.HasSuffix(opts.Output, ".age") {
				opts.Output += ".age"
			}
			return exportProject(cmd.Context(), opts)
		},
	}
	cmd.Flags().StringVar(&opts.ConfigPath, "config", "", "Optional YAML export description")
	cmd.Flags().StringVarP(&opts.ProjectDir, "project-dir", "p", ".", "Compose project directory")
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "", "Output archive path")
	cmd.Flags().BoolVar(&opts.IncludeSecrets, "include-secrets", false, "Include exact selected secret-like env values (requires --encrypt when detected)")
	cmd.Flags().BoolVar(&opts.IncludeImages, "include-images", false, "Include Docker images and all required layers")
	cmd.Flags().BoolVar(&opts.NoStop, "no-stop", false, "Do not stop the project (best-effort, possibly inconsistent capture)")
	cmd.Flags().IntVar(&opts.StopTimeout, "stop-timeout", 120, "Seconds to wait for graceful stop; Compose stop_grace_period may increase this")
	cmd.Flags().StringVar(&opts.HelperImage, "helper-image", defaultHelper, "Image used to archive volumes")
	cmd.Flags().StringVar(&opts.Compression, "compression", "default", "Zstandard profile: fastest, default, better, best")
	cmd.Flags().IntVar(&opts.CompressionThreads, "compression-threads", 1, "Maximum compression workers")
	cmd.Flags().IntVar(&opts.Workers, "workers", 1, "Maximum concurrent volume archivers")
	cmd.Flags().StringVar(&opts.Platform, "platform", "", "Image platform to export, for example linux/arm64")
	cmd.Flags().BoolVar(&opts.Encrypt, "encrypt", false, "Encrypt the archive with an interactive passphrase")
	cmd.Flags().StringVar(&opts.PassphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	cmd.Flags().StringSliceVar(&opts.PublicEnv, "public-env", nil, "Comma-separated env keys or globs to treat as non-sensitive")
	cmd.Flags().StringSliceVar(&opts.SensitiveEnv, "sensitive-env", nil, "Comma-separated env keys or globs to treat as sensitive")
	cmd.Flags().BoolVar(&opts.StrictEnv, "strict-env", false, "Treat every included environment value as sensitive")
	cmd.Flags().StringVar(&opts.PreExportHook, "pre-export-hook", "", "Run this executable before capture (explicit database-native hook)")
	cmd.Flags().StringVar(&opts.PostExportHook, "post-export-hook", "", "Run this executable after archive verification and restart")
	return cmd
}
