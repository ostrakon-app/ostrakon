package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/hokanosekai/becounted/api/internal/cli/output"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the bctl version",
	RunE: func(cmd *cobra.Command, args []string) error {
		v := Version
		if v == "" {
			v = "unknown"
		}

		if flagQuiet {
			fmt.Println(v)
			return nil
		}

		switch outFormat {
		case "json":
			f := output.NewJSONFormatter(os.Stdout, false)
			return f.WriteObject(map[string]string{"version": v})
		default:
			fmt.Println(v)
			return nil
		}
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
