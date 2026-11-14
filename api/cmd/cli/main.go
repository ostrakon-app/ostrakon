package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/hoka/becounted/internal/cli/output"
)

// Version is set at build time via -ldflags.
var Version = "dev"

func main() {
	if err := rootCmd.Execute(); err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			output.PrintError(outFormat, ee.code, ee.errCode, ee.message)
			os.Exit(ee.code)
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
