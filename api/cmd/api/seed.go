package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/devseed"
)

const seedTriggerName = "geo-seed"

var (
	seedCount   int
	seedDays    int
	seedTrigger string
	seedAccount string
)

var seedCmd = &cobra.Command{
	Use:   "seed",
	Short: "Dev data seeding commands (dev only)",
}

var seedGeoCmd = &cobra.Command{
	Use:   "geo",
	Short: "Insert geolocated events to preview the GeoMap",
	Long: `Insert fake events carrying _geo_country/_geo_city/_geo_lat/_geo_lon metadata,
spread over ~30 countries and the last N days. Refuses to run unless BECOUNTED_ENV=dev.
Target either an existing trigger (--trigger <uuid|public slug>) or a "geo-seed"
trigger created (or reused) for an account (--account <uuid>).`,
	RunE: runSeedGeo,
}

func init() {
	rootCmd.AddCommand(seedCmd)
	seedCmd.AddCommand(seedGeoCmd)
	seedGeoCmd.Flags().IntVar(&seedCount, "count", 500, "number of events to insert")
	seedGeoCmd.Flags().IntVar(&seedDays, "days", 30, "spread timestamps over the last N days")
	seedGeoCmd.Flags().StringVar(&seedTrigger, "trigger", "", "existing trigger id or public slug")
	seedGeoCmd.Flags().StringVar(&seedAccount, "account", "", "account id owning the \"geo-seed\" trigger (created if missing)")
}

func runSeedGeo(cmd *cobra.Command, args []string) error {
	if err := devseed.CheckDev(os.Getenv); err != nil {
		return err
	}
	if (seedTrigger == "") == (seedAccount == "") {
		return fmt.Errorf("set exactly one of --trigger or --account")
	}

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

	triggers := postgres.NewTriggerRepository(db)
	trigger, err := resolveSeedTrigger(ctx, db, triggers)
	if err != nil {
		return err
	}

	now := time.Now()
	events, err := devseed.Generate(rand.New(rand.NewSource(now.UnixNano())), seedCount, seedDays, now, devseed.Cities)
	if err != nil {
		return err
	}

	// Free-plan retention applies on purpose: seeded rows expire like real ones.
	expiresAt := domain.CalculateExpiry(domain.PlanFree)
	rows := make([]*domain.Event, len(events))
	for i, e := range events {
		rows[i] = &domain.Event{Time: e.Time, TriggerID: trigger.ID, Metadata: e.Metadata, ExpiresAt: expiresAt}
	}
	if err := postgres.NewEventRepository(db).BulkInsert(ctx, rows); err != nil {
		return err
	}

	fmt.Printf("Inserted %d events on trigger %s (%s)\n", len(rows), trigger.ID, trigger.Name)
	return nil
}

func resolveSeedTrigger(ctx context.Context, db *postgres.DB, triggers *postgres.TriggerRepository) (*domain.Trigger, error) {
	if seedTrigger != "" {
		var t *domain.Trigger
		var err error
		if id, perr := uuid.Parse(seedTrigger); perr == nil {
			t, err = triggers.GetByID(ctx, id)
		} else {
			t, err = triggers.GetPublicBySlug(ctx, seedTrigger)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to load trigger: %w", err)
		}
		if t == nil {
			return nil, fmt.Errorf("trigger %q not found", seedTrigger)
		}
		return t, nil
	}

	accountID, err := uuid.Parse(seedAccount)
	if err != nil {
		return nil, fmt.Errorf("invalid --account: %w", err)
	}
	account, err := postgres.NewAccountRepository(db).GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to load account: %w", err)
	}
	if account == nil {
		return nil, fmt.Errorf("account %s not found", accountID)
	}
	existing, err := triggers.GetByAccountIDAndName(ctx, accountID, seedTriggerName)
	if err != nil {
		return nil, fmt.Errorf("failed to look up seed trigger: %w", err)
	}
	if existing != nil {
		return existing, nil
	}
	desc := "Dev seed for the GeoMap (make seed-geo)"
	t := domain.NewTrigger(accountID, seedTriggerName, []string{"seed"}, nil, &desc)
	if err := triggers.Create(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}
