package main

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func nowCommand() *cobra.Command {
	var opts nowOptions
	cmd := &cobra.Command{
		Use: "now", Short: "List Docker Compose deployments",
		Long: `List Compose deployments known to the current Docker daemon.

By default, only running deployments are shown. Use --all to include stopped
projects and --json for machine-readable output.`,
		Example: `  docker-portier now
  docker-portier now --all --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			projects, err := discoverProjects(cmd.Context(), opts.All)
			if err != nil {
				return err
			}
			if opts.JSON {
				data, err := json.MarshalIndent(projects, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(data))
				return nil
			}
			printProjects(projects)
			return nil
		},
	}
	cmd.Flags().BoolVar(&opts.All, "all", false, "Include stopped Compose deployments")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "Print machine-readable JSON")
	return cmd
}
