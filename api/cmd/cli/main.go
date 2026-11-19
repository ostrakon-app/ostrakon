package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/hoka/becounted/internal/cli/client"
	"github.com/hoka/becounted/internal/cli/output"
)

// Version is set at build time via -ldflags.
var Version = "dev"

func main() {
	if err := rootCmd.Execute(); err != nil {
		var ee *exitError
		switch {
		case errors.As(err, &ee):
			output.PrintError(outFormat, ee.code, ee.errCode, ee.message)
		case errors.Is(err, client.ErrTimeout):
			output.PrintError(outFormat, client.ExitTimeout, "timeout", err.Error())
		default:
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
		os.Exit(exitCodeFor(err))
	}
}
