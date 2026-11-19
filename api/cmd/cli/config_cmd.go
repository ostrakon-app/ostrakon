package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/hoka/becounted/internal/cli/output"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage bctl configuration",
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a config value",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := cfg.Set(args[0], args[1]); err != nil {
			return err
		}
		return cfg.Save()
	},
}

var configUnsetCmd = &cobra.Command{
	Use:   "unset <key>",
	Short: "Remove an alias (alias.<slug>) or reset a key to its default",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := cfg.Unset(args[0]); err != nil {
			return err
		}
		return cfg.Save()
	},
}

var configGetCmd = &cobra.Command{
	Use:   "get <key>",
	Short: "Get a config value",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		val, err := cfg.Get(args[0])
		if err != nil {
			return err
		}
		fmt.Println(val)
		return nil
	},
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all config values",
	Annotations: map[string]string{
		outputCSVKey: outputCSVSupported,
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		entries := cfg.List()

		switch outFormat {
		case "json":
			f := output.NewJSONFormatter(os.Stdout, flagQuiet)
			m := make(map[string]string, len(entries))
			for _, e := range entries {
				m[e.Key] = e.Value
			}
			return f.WriteObject(m)
		case "csv":
			f := output.NewCSVFormatter(os.Stdout)
			rows := make([][]string, len(entries))
			for i, e := range entries {
				rows[i] = []string{e.Key, e.Value}
			}
			return f.WriteTable([]string{"Key", "Value"}, rows)
		default:
			f := output.NewTableFormatter(os.Stdout)
			rows := make([][]string, len(entries))
			for i, e := range entries {
				rows[i] = []string{e.Key, e.Value}
			}
			return f.WriteTable([]string{"Key", "Value"}, rows)
		}
	},
}

func init() {
	configCmd.AddCommand(configSetCmd, configUnsetCmd, configGetCmd, configListCmd)
	rootCmd.AddCommand(configCmd)
}
