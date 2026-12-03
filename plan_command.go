package main

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func planCommand() *cobra.Command {
	var opts planOptions
	cmd := &cobra.Command{
		Use: "plan PROJECT", Short: "Plan a Compose deployment export",
		Long: `Inspect a Compose project and show the resources and host conditions
that an export would capture. This command does not stop the project or change
Docker state. Use --json for machine-readable output.`,
		Example: `  docker-portier plan myapp --project-dir ./deploy
  docker-portier plan myapp --project-dir ./deploy --json`, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			plan, err := buildDeploymentPlan(cmd.Context(), args[0], opts)
			if err != nil {
				return err
			}
			if opts.JSON {
				data, err := json.MarshalIndent(plan, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(data))
				return nil
			}
			printDeploymentPlan(plan)
			return nil
		},
	}
	cmd.Flags().StringVarP(&opts.ProjectDir, "project-dir", "p", ".", "Compose project directory")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "Print machine-readable JSON")
	return cmd
}
