package main

import (
	"encoding/json"
	"fmt"
	"strings"

	journalstore "github.com/rbelshevitz/docker-portier/journal"
	"github.com/spf13/cobra"
)

func statusCommand() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use: "status JOURNAL", Short: "Inspect an operation journal",
		Long: `Inspect an export or import journal without changing Docker or the
filesystem. Use this command after an interrupted or failed operation to see
its last recorded state and error.`,
		Example: `  docker-portier status /srv/myapp.portier-import.journal.json
  docker-portier status /srv/myapp.portier-import.journal.json --json`, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			journal, err := journalstore.Read(args[0])
			if err != nil {
				return fmt.Errorf("read journal: %w", err)
			}
			if jsonOutput {
				encoded, err := json.MarshalIndent(journal, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(encoded))
				return nil
			}
			fmt.Printf("Operation: %s\nState: %s\nUpdated: %s\nArchive: %s\nProject/target: %s\n", journal.Operation, journal.State, journal.UpdatedAt, journal.ArchivePath, journal.ProjectDir)
			if journal.TargetBackup != "" {
				fmt.Println("Target backup:", journal.TargetBackup)
			}
			if len(journal.CreatedVolumes) > 0 {
				fmt.Println("Created volumes:", strings.Join(journal.CreatedVolumes, ", "))
			}
			if journal.Error != "" {
				fmt.Println("Error:", journal.Error)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Print machine-readable JSON")
	return cmd
}
