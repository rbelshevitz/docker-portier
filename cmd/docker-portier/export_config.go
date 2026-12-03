package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func applyExportConfig(opts *exportOptions, cmd *cobra.Command, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg exportConfig
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Version != 0 && cfg.Version != 1 {
		return fmt.Errorf("unsupported config version: %d", cfg.Version)
	}
	if !cmd.Flags().Changed("project-dir") && cfg.ProjectDir != "" {
		opts.ProjectDir = cfg.ProjectDir
	}
	if !cmd.Flags().Changed("output") && cfg.Output != "" {
		opts.Output = cfg.Output
	}
	if !cmd.Flags().Changed("include-secrets") && cfg.IncludeSecrets != nil {
		opts.IncludeSecrets = *cfg.IncludeSecrets
	}
	if !cmd.Flags().Changed("include-images") && cfg.IncludeImages != nil {
		opts.IncludeImages = *cfg.IncludeImages
	}
	if !cmd.Flags().Changed("no-stop") && cfg.NoStop != nil {
		opts.NoStop = *cfg.NoStop
	}
	if !cmd.Flags().Changed("public-env") && len(cfg.PublicEnv) > 0 {
		opts.PublicEnv = cfg.PublicEnv
	}
	if !cmd.Flags().Changed("sensitive-env") && len(cfg.SensitiveEnv) > 0 {
		opts.SensitiveEnv = cfg.SensitiveEnv
	}
	if !cmd.Flags().Changed("strict-env") {
		opts.StrictEnv = cfg.StrictEnv
	}
	if !cmd.Flags().Changed("pre-export-hook") && cfg.PreExportHook != "" {
		opts.PreExportHook = cfg.PreExportHook
	}
	if !cmd.Flags().Changed("post-export-hook") && cfg.PostExportHook != "" {
		opts.PostExportHook = cfg.PostExportHook
	}
	if !cmd.Flags().Changed("stop-timeout") && cfg.StopTimeout > 0 {
		opts.StopTimeout = cfg.StopTimeout
	}
	if !cmd.Flags().Changed("helper-image") && cfg.HelperImage != "" {
		opts.HelperImage = cfg.HelperImage
	}
	if !cmd.Flags().Changed("compression") && cfg.Compression != "" {
		opts.Compression = cfg.Compression
	}
	if !cmd.Flags().Changed("compression-threads") && cfg.CompressionThreads != 0 {
		opts.CompressionThreads = cfg.CompressionThreads
	}
	if !cmd.Flags().Changed("workers") && cfg.Workers != 0 {
		opts.Workers = cfg.Workers
	}
	if !cmd.Flags().Changed("platform") && cfg.Platform != "" {
		opts.Platform = cfg.Platform
	}
	return nil
}
