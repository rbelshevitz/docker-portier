package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

const (
	ansiReset  = "\033[0m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
	ansiRed    = "\033[31m"
	ansiCyan   = "\033[36m"
)

var showVersion bool

var rootCmd = &cobra.Command{
	Use:          "docker-portier",
	Short:        "Portable Docker Compose deployment archives",
	Long:         "Create, verify and restore portable Docker Compose deployment archives.",
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if showVersion {
			fmt.Printf("docker-portier %s\nAuthor: Roman Belshevitz\n", version)
			return nil
		}
		return cmd.Help()
	},
}

func init() {
	rootCmd.Flags().BoolVarP(&showVersion, "version", "V", false, "Show version information")
	rootCmd.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		out := cmd.OutOrStdout()
		if cmd != rootCmd {
			description := cmd.Long
			if description == "" {
				description = cmd.Short
			}
			fmt.Fprintln(out, description)
			usage := strings.Replace(cmd.UseLine(), "[flags]", "[OPTIONS]", 1)
			fmt.Fprintf(out, "\nUsage:\n  %s\n", usage)
			if cmd.Example != "" {
				fmt.Fprintf(out, "\nExamples:\n%s\n", cmd.Example)
			}
			if cmd.HasAvailableSubCommands() {
				fmt.Fprintln(out, "\nCommands:")
				for _, child := range cmd.Commands() {
					if child.IsAvailableCommand() {
						fmt.Fprintf(out, "  %-12s %s\n", child.Name(), child.Short)
					}
				}
			}
			fmt.Fprintln(out, "\nOptions:")
			fmt.Fprint(out, cmd.LocalNonPersistentFlags().FlagUsages())
			return
		}
		fmt.Fprintln(out, cmd.Long)
		fmt.Fprintln(out, "Author: Roman Belshevitz")
		fmt.Fprintln(out, "\nUsage:\n  docker-portier [OPTIONS] COMMAND")
		fmt.Fprintln(out, "\nTypical workflow:")
		fmt.Fprintln(out, "  docker-portier now")
		fmt.Fprintln(out, "  docker-portier plan PROJECT")
		fmt.Fprintln(out, "  docker-portier export PROJECT --project-dir DIR -o ARCHIVE")
		fmt.Fprintln(out, "  docker-portier inspect ARCHIVE")
		fmt.Fprintln(out, "  docker-portier verify ARCHIVE")
		fmt.Fprintln(out, "  docker-portier preflight ARCHIVE --target DIR")
		fmt.Fprintln(out, "  docker-portier import ARCHIVE --target DIR")
		fmt.Fprintln(out, "  docker-portier status JOURNAL")
		fmt.Fprintln(out, "\nSafety defaults:")
		fmt.Fprintln(out, "  .env files are copied; secret-like values are redacted unless explicitly selected")
		fmt.Fprintln(out, "  running projects are stopped for export unless --no-stop is used")
		fmt.Fprintln(out, "  import verifies the archive before changing Docker state")
		fmt.Fprintln(out, "  import does not pull missing images unless --allow-pull is used")
		fmt.Fprintln(out, "\nCommands:")
		for _, child := range cmd.Commands() {
			if !child.IsAvailableCommand() || child.Name() == "completion" || child.Name() == "help" {
				continue
			}
			fmt.Fprintf(out, "  %-10s %s\n", child.Name(), child.Short)
		}
		fmt.Fprintln(out, "\nOptions:")
		fmt.Fprint(out, cmd.LocalNonPersistentFlags().FlagUsages())
		fmt.Fprintln(out, "\nRun 'docker-portier COMMAND --help' for more information on a command.")
	})
}
