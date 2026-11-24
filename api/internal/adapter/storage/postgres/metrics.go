package postgres

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// MetricsRepository serves the read-only queries behind the Prometheus business
// gauges. Every query is an aggregate over a small table or over the
// events_hourly continuous aggregate; none of them scans the raw events
// hypertable beyond the not-yet-materialised tail of the last 24 hours.
type MetricsRepository struct {
	db *DB
}

func NewMetricsRepository(db *DB) *MetricsRepository {
	return &MetricsRepository{db: db}
}

// BusinessCounts returns the platform size aggregates. A failing query fails
// the whole snapshot: the collector then keeps the previous values rather than
// publishing a partly stale mix.
func (r *MetricsRepository) BusinessCounts(ctx context.Context) (*domain.BusinessCounts, error) {
	counts := &domain.BusinessCounts{
		AccountsByPlan: map[domain.PlanTier]int64{
			domain.PlanFree:       0,
			domain.PlanPremium:    0,
			domain.PlanEnterprise: 0,
			domain.PlanAdmin:      0,
		},
		TriggersByVisibility: map[domain.TriggerVisibility]int64{
			domain.VisibilityPrivate: 0,
			domain.VisibilityPublic:  0,
		},
	}

	// The reserved system account (uuid.Nil) owns the global triggers: it is not
	// a user account.
	rows, err := r.db.Pool.Query(ctx, `
		SELECT plan::text,
		       count(*) FILTER (WHERE deletion_requested_at IS NULL),
		       count(*) FILTER (WHERE deletion_requested_at IS NOT NULL)
		FROM accounts
		WHERE id <> $1
		GROUP BY plan
	`, uuid.Nil)
	if err != nil {
		return nil, fmt.Errorf("failed to count accounts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var plan string
		var active, pending int64
		if err := rows.Scan(&plan, &active, &pending); err != nil {
			return nil, fmt.Errorf("failed to scan account counts: %w", err)
		}
		// plan_tier is a closed enum: an unknown value would be a schema change
		// the metrics must not turn into a new label value.
		if _, known := counts.AccountsByPlan[domain.PlanTier(plan)]; known {
			counts.AccountsByPlan[domain.PlanTier(plan)] = active
		}
		counts.AccountsPendingDeletion += pending
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate account counts: %w", err)
	}
	rows.Close()

	trows, err := r.db.Pool.Query(ctx, `SELECT visibility::text, count(*) FROM triggers GROUP BY visibility`)
	if err != nil {
		return nil, fmt.Errorf("failed to count triggers: %w", err)
	}
	defer trows.Close()
	for trows.Next() {
		var visibility string
		var n int64
		if err := trows.Scan(&visibility, &n); err != nil {
			return nil, fmt.Errorf("failed to scan trigger counts: %w", err)
		}
		if _, known := counts.TriggersByVisibility[domain.TriggerVisibility(visibility)]; known {
			counts.TriggersByVisibility[domain.TriggerVisibility(visibility)] = n
		}
	}
	if err := trows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate trigger counts: %w", err)
	}
	trows.Close()

	err = r.db.Pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM triggers),
			(SELECT count(*) FROM groups),
			(SELECT count(*) FROM tenants),
			(SELECT count(*) FROM tenant_members),
			(SELECT count(*) FROM tenant_invitations WHERE used_at IS NULL AND expires_at > now())
			  + (SELECT count(*) FROM trigger_invitations WHERE used_at IS NULL AND expires_at > now()),
			(SELECT count(*) FROM api_keys),
			(SELECT count(*) FROM refresh_tokens
			  WHERE expires_at > now() AND revoked_at IS NULL AND rotated_at IS NULL),
			(SELECT COALESCE(sum(n), 0)::bigint FROM events_hourly
			  WHERE bucket >= now() - INTERVAL '24 hours')
	`).Scan(&counts.Triggers, &counts.Groups, &counts.Tenants, &counts.TenantMembers, &counts.InvitationsPending, &counts.APIKeys, &counts.ActiveSessions, &counts.EventsLast24h)
	if err != nil {
		return nil, fmt.Errorf("failed to count platform rows: %w", err)
	}

	return counts, nil
}

// eventsHourlyLagQuery reads the last successful run of the events_hourly
// refresh policy. job_stats is keyed on the continuous aggregate's
// materialization hypertable, which also carries the retention policy job, hence
// the proc_name filter. The age is computed on the database clock, the same one
// that stamps last_successful_finish.
const eventsHourlyLagQuery = `
	SELECT EXTRACT(EPOCH FROM (now() - js.last_successful_finish))::float8
	FROM timescaledb_information.continuous_aggregates ca
	JOIN timescaledb_information.job_stats js
	  ON js.hypertable_schema = ca.materialization_hypertable_schema
	 AND js.hypertable_name = ca.materialization_hypertable_name
	JOIN timescaledb_information.jobs j ON j.job_id = js.job_id
	WHERE ca.view_schema = current_schema()
	  AND ca.view_name = 'events_hourly'
	  AND j.proc_name = 'policy_refresh_continuous_aggregate'
	  AND js.last_successful_finish IS NOT NULL
	  AND isfinite(js.last_successful_finish)
	ORDER BY js.last_successful_finish DESC
	LIMIT 1
`

// EventsHourlyRefreshLag returns the age of the last successful refresh of the
// events_hourly policy. ok is false when there is no measure: no policy job, a
// job that never succeeded, or the TimescaleDB information views being absent.
func (r *MetricsRepository) EventsHourlyRefreshLag(ctx context.Context) (time.Duration, bool, error) {
	var seconds *float64
	err := r.db.Pool.QueryRow(ctx, eventsHourlyLagQuery).Scan(&seconds)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		// The extension (or its information schema) is not installed.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "3F000" || pgErr.Code == "42P01") {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("failed to read events_hourly job stats: %w", err)
	}
	if seconds == nil || math.IsInf(*seconds, 0) || math.IsNaN(*seconds) {
		return 0, false, nil
	}
	if *seconds < 0 {
		*seconds = 0
	}
	return time.Duration(*seconds * float64(time.Second)), true, nil
}
