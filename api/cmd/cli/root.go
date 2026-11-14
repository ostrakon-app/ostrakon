package main

import (
	"fmt"
	"net/http"
	"os"

	"github.com/spf13/cobra"

	"github.com/hoka/becounted/internal/cli/client"
	"github.com/hoka/becounted/internal/cli/config"
	"github.com/hoka/becounted/internal/cli/output"
)

var (
	flagOutput   string
	flagAPIKey   string
	flagEndpoint string
	flagQuiet    bool

	// Resolved at pre-run
	cfg        *config.Config
	apiClient  *client.Client
	tokenStore *client.TokenStore
	outFormat  string
)

var rootCmd = &cobra.Command{
	Use:   "bctl",
	Short: "BeCounted CLI — manage triggers, events, and stats",
	Long:  "bctl is the command-line client for BeCounted event tracking.",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Load config
		var err error
		cfg, err = config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		cfg.ApplyEnv()

		// Flag overrides
		if flagEndpoint != "" {
			cfg.Endpoint = flagEndpoint
		}
		if flagAPIKey != "" {
			cfg.APIKey = flagAPIKey
		}

		// Resolve output format: flag > config > TTY detection
		outFormat = output.ResolveFormat(flagOutput, output.IsTTY())
		if cfg.Output != "" && flagOutput == "" {
			outFormat = output.ResolveFormat(cfg.Output, output.IsTTY())
		}

		// Reject csv output on commands that cannot render CSV (no matter the
		// source: --output flag, config, or env), instead of silently falling
		// back to table output.
		if err := checkCSVSupport(cmd, outFormat); err != nil {
			return err
		}

		// Setup token store
		tokenStore = client.NewTokenStore(client.DefaultTokenPath())

		// Setup API client with auth
		tokens, _ := tokenStore.Load()
		resolver := client.NewAuthResolver(cfg.APIKey, os.Getenv("BCTL_API_KEY"), tokens)
		apiClient = client.New(cfg.Endpoint, resolver).WithTokenStore(tokenStore)

		// Fail early when a JWT-only command is invoked with API key auth,
		// instead of sending a request the server would reject with 403.
		if err := checkJWTAuth(cmd, apiClient); err != nil {
			return newExitError(client.MapExitCode(http.StatusForbidden), "forbidden", err.Error())
		}

		return nil
	},
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&flagOutput, "output", "o", "", "Output format: json, table, csv")
	rootCmd.PersistentFlags().StringVar(&flagAPIKey, "api-key", "", "API key for authentication")
	rootCmd.PersistentFlags().StringVar(&flagEndpoint, "endpoint", "", "API endpoint URL")
	rootCmd.PersistentFlags().BoolVarP(&flagQuiet, "quiet", "q", false, "Minimal output")
}

// exitError carries a mapped exit code plus the user-facing error code and
// message. main() prints it and exits with the code instead of the generic 1.
type exitError struct {
	code    int
	errCode string
	message string
}

func (e *exitError) Error() string { return e.message }

// newExitError builds an error carrying the given exit code.
func newExitError(code int, errCode, message string) error {
	return &exitError{code: code, errCode: errCode, message: message}
}
