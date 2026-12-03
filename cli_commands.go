package main

func registerCommands() {
	rootCmd.AddCommand(
		nowCommand(),
		planCommand(),
		exportCommand(),
		inspectCommand(),
		verifyCommand(),
		preflightCommand(),
		importCommand(),
		statusCommand(),
	)
}
