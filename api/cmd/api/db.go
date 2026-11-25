package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

var dbCmd = &cobra.Command{
	Use:   "db",
	Short: "Database management commands",
}

var dbPingCmd = &cobra.Command{
	Use:          "ping",
	Short:        "Check database connectivity",
	Long:         `Ping the database to check if it's ready to accept connections.`,
	SilenceUsage: true,
	RunE:         runDBPing,
}

func init() {
	rootCmd.AddCommand(dbCmd)
	dbCmd.AddCommand(dbPingCmd)
}

func runDBPing(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	db, err := postgres.New(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("database ping failed (%s:%d): %s", cfg.Database.Host, cfg.Database.Port, redactDBError(err, cfg.Database))
	}
	defer db.Close()

	fmt.Println("Database is ready")
	return nil
}

// redactDBError renders a connection error without the password or the DSN,
// whatever the driver put in the message. The output of this command ends up in
// container logs.
func redactDBError(err error, cfg config.DatabaseConfig) string {
	msg := err.Error()
	for _, secret := range []string{cfg.DSN(), cfg.Password} {
		if secret != "" {
			msg = strings.ReplaceAll(msg, secret, "[redacted]")
		}
	}
	return msg
}
