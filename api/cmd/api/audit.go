package main

import (
	"context"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

var auditOrphansApply bool

var auditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Data audit commands",
}

var auditOrphansCmd = &cobra.Command{
	Use:   "orphans",
	Short: "List (or delete) tenant-owned triggers and groups whose tenant is gone",
	Long: `List the triggers and groups with owner_type='tenant' whose owner_id matches no
tenant, with their event counts. Dry-run by default: nothing is deleted.

With --apply, delete them with their events and panes in a single transaction
and print what was removed. Personal (owner_type='account') rows are never touched.
Run the dry-run first and never --apply against a shared or production database
without a backup.`,
	Args: cobra.NoArgs,
	RunE: runAuditOrphans,
}

func init() {
	rootCmd.AddCommand(auditCmd)
	auditCmd.AddCommand(auditOrphansCmd)
	auditOrphansCmd.Flags().BoolVar(&auditOrphansApply, "apply", false, "delete the orphans (default: dry-run, list only)")
}

func runAuditOrphans(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	ctx := context.Background()
	db, err := postgres.New(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer db.Close()

	return auditOrphans(ctx, postgres.NewOrphanAuditRepository(db), cmd.OutOrStdout(), auditOrphansApply)
}

// auditOrphans lists the orphans and, when apply is set, deletes them. The
// report printed after an apply is the set the transaction deleted.
func auditOrphans(ctx context.Context, repo *postgres.OrphanAuditRepository, out io.Writer, apply bool) error {
	var report *postgres.OrphanReport
	var err error
	if apply {
		report, err = repo.Purge(ctx)
	} else {
		report, err = repo.List(ctx)
	}
	if err != nil {
		return err
	}

	printOrphans(out, "Orphaned triggers", report.Triggers)
	printOrphans(out, "Orphaned groups", report.Groups)

	var events int64
	for _, row := range report.Triggers {
		events += row.EventCount
	}
	if apply {
		fmt.Fprintf(out, "Deleted %d triggers, %d groups, %d events\n", len(report.Triggers), len(report.Groups), events)
	} else {
		fmt.Fprintf(out, "Found %d triggers, %d groups, %d events (dry-run, nothing deleted; rerun with --apply to delete)\n",
			len(report.Triggers), len(report.Groups), events)
	}
	return nil
}

func printOrphans(out io.Writer, title string, rows []postgres.OrphanRow) {
	fmt.Fprintf(out, "%s: %d\n", title, len(rows))
	if len(rows) == 0 {
		return
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tOWNER_ID\tEVENTS\tCREATED_AT")
	for _, row := range rows {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\n", row.ID, row.Name, row.OwnerID, row.EventCount, row.CreatedAt.UTC().Format(time.RFC3339))
	}
	_ = w.Flush()
}
