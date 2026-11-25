package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Configuration commands",
}

var configCheckCmd = &cobra.Command{
	Use:   "check",
	Short: "Validate the configuration without connecting to anything",
	Long: `Load and validate the configuration the way serve does (YAML file, OSTRAKON_*
variables, JWT secret guard, edition). It opens no database or Redis connection.
Exits 0 when valid, 1 with the reason otherwise. Secret values are never printed.`,
	SilenceUsage: true,
	RunE:         runConfigCheck,
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.AddCommand(configCheckCmd)
}

func runConfigCheck(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Configuration is valid (edition %s)\n", cfg.Edition)
	return nil
}
