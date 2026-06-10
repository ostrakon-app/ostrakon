package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hoka/becounted/internal/core/domain"
)

type PublicEventQuotaRepository struct {
	db *DB
}

func NewPublicEventQuotaRepository(db *DB) *PublicEventQuotaRepository {
	return &PublicEventQuotaRepository{db: db}
}

func (r *PublicEventQuotaRepository) GetByTriggerID(ctx context.Context, triggerID uuid.UUID) (*domain.PublicEventQuota, error) {
	query := `
		SELECT trigger_id, hourly_limit, daily_limit, current_hourly, current_daily, last_hourly_reset, last_daily_reset
		FROM public_event_quotas
		WHERE trigger_id = $1
	`

	var quota domain.PublicEventQuota
	err := r.db.Pool.QueryRow(ctx, query, triggerID).Scan(
		&quota.TriggerID,
		&quota.HourlyLimit,
		&quota.DailyLimit,
		&quota.CurrentHourly,
		&quota.CurrentDaily,
		&quota.LastHourlyReset,
		&quota.LastDailyReset,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get quota: %w", err)
	}

	return &quota, nil
}

func (r *PublicEventQuotaRepository) GetByTriggerIDs(ctx context.Context, triggerIDs []uuid.UUID) (map[uuid.UUID]*domain.PublicEventQuota, error) {
	if len(triggerIDs) == 0 {
		return make(map[uuid.UUID]*domain.PublicEventQuota), nil
	}

	query := `
		SELECT trigger_id, hourly_limit, daily_limit, current_hourly, current_daily, last_hourly_reset, last_daily_reset
		FROM public_event_quotas
		WHERE trigger_id = ANY($1)
	`

	rows, err := r.db.Pool.Query(ctx, query, triggerIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get quotas: %w", err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID]*domain.PublicEventQuota)
	for rows.Next() {
		var quota domain.PublicEventQuota
		err := rows.Scan(
			&quota.TriggerID,
			&quota.HourlyLimit,
			&quota.DailyLimit,
			&quota.CurrentHourly,
			&quota.CurrentDaily,
			&quota.LastHourlyReset,
			&quota.LastDailyReset,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan quota: %w", err)
		}
		result[quota.TriggerID] = &quota
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate quotas: %w", err)
	}

	return result, nil
}

func (r *PublicEventQuotaRepository) Upsert(ctx context.Context, quota *domain.PublicEventQuota) error {
	query := `
		INSERT INTO public_event_quotas (trigger_id, hourly_limit, daily_limit, current_hourly, current_daily, last_hourly_reset, last_daily_reset)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (trigger_id) DO UPDATE SET
			hourly_limit = EXCLUDED.hourly_limit,
			daily_limit = EXCLUDED.daily_limit,
			current_hourly = EXCLUDED.current_hourly,
			current_daily = EXCLUDED.current_daily,
			last_hourly_reset = EXCLUDED.last_hourly_reset,
			last_daily_reset = EXCLUDED.last_daily_reset
	`

	_, err := r.db.Pool.Exec(ctx, query,
		quota.TriggerID,
		quota.HourlyLimit,
		quota.DailyLimit,
		quota.CurrentHourly,
		quota.CurrentDaily,
		quota.LastHourlyReset,
		quota.LastDailyReset,
	)
	if err != nil {
		return fmt.Errorf("failed to upsert quota: %w", err)
	}

	return nil
}

// IncrementAndCheck atomically increments counters and checks if quota allows the event.
// It resets counters if the time window has passed.
// Returns true if the event can be accepted, false if quota exceeded.
func (r *PublicEventQuotaRepository) IncrementAndCheck(ctx context.Context, triggerID uuid.UUID) (bool, error) {
	// Use a single atomic query that:
	// 1. Acquires advisory lock to serialize concurrent quota checks for same trigger
	// 2. Resets counters if time window passed
	// 2. Increments counters
	// 3. Returns whether the quota is exceeded
	query := `
		WITH advisory_lock AS (
				SELECT pg_advisory_xact_lock(
					('x' || substring($1::text, 1, 16))::bit(64)::bigint
				)
			),
			updated AS (
			INSERT INTO public_event_quotas (trigger_id, hourly_limit, daily_limit, current_hourly, current_daily, last_hourly_reset, last_daily_reset)
			VALUES ($1::uuid, 0, 0, 1, 1, NOW(), NOW())
			ON CONFLICT (trigger_id) DO UPDATE SET
				-- Reset hourly counter if an hour has passed
				current_hourly = CASE
					WHEN NOW() - public_event_quotas.last_hourly_reset >= INTERVAL '1 hour' THEN 1
					ELSE public_event_quotas.current_hourly + 1
				END,
				last_hourly_reset = CASE
					WHEN NOW() - public_event_quotas.last_hourly_reset >= INTERVAL '1 hour' THEN NOW()
					ELSE public_event_quotas.last_hourly_reset
				END,
				-- Reset daily counter if a day has passed
				current_daily = CASE
					WHEN NOW() - public_event_quotas.last_daily_reset >= INTERVAL '1 day' THEN 1
					ELSE public_event_quotas.current_daily + 1
				END,
				last_daily_reset = CASE
					WHEN NOW() - public_event_quotas.last_daily_reset >= INTERVAL '1 day' THEN NOW()
					ELSE public_event_quotas.last_daily_reset
				END
			RETURNING
				hourly_limit,
				daily_limit,
				current_hourly,
				current_daily
		)
		SELECT
			-- Return true if within limits (0 means unlimited)
			(hourly_limit = 0 OR current_hourly <= hourly_limit) AND
			(daily_limit = 0 OR current_daily <= daily_limit) AS allowed
		FROM updated
	`

	var allowed bool
	err := r.db.Pool.QueryRow(ctx, query, triggerID).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("failed to check quota: %w", err)
	}

	return allowed, nil
}

// IncrementByNAndCheck atomically increments counters by n and returns how many were allowed.
// It resets counters if the time window has passed.
// Returns the number of events that fit within quota limits (0 to n).
func (r *PublicEventQuotaRepository) IncrementByNAndCheck(ctx context.Context, triggerID uuid.UUID, n int) (int, error) {
	if n <= 0 {
		return 0, nil
	}

	// Use a single atomic query that:
	// 1. Acquires advisory lock to serialize concurrent quota checks for same trigger
	// 2. Ensures a quota row exists (INSERT ... ON CONFLICT DO NOTHING)
	// 3. Reads current state with window reset logic
	// 4. Calculates how many events can be accepted based on remaining quota
	// 5. Increments counters by the allowed amount
	// 6. Returns the number of events allowed
	query := `
		WITH advisory_lock AS (
				SELECT pg_advisory_xact_lock(
					('x' || substring($1::text, 1, 16))::bit(64)::bigint
				)
			),
			ensure_row AS (
				INSERT INTO public_event_quotas (trigger_id, hourly_limit, daily_limit, current_hourly, current_daily, last_hourly_reset, last_daily_reset)
				VALUES ($1::uuid, 0, 0, 0, 0, NOW(), NOW())
				ON CONFLICT (trigger_id) DO NOTHING
			),
			current_state AS (
			SELECT
				hourly_limit,
				daily_limit,
				CASE
					WHEN NOW() - last_hourly_reset >= INTERVAL '1 hour' THEN 0
					ELSE current_hourly
				END AS current_hourly,
				CASE
					WHEN NOW() - last_daily_reset >= INTERVAL '1 day' THEN 0
					ELSE current_daily
				END AS current_daily,
				CASE
					WHEN NOW() - last_hourly_reset >= INTERVAL '1 hour' THEN NOW()
					ELSE last_hourly_reset
				END AS last_hourly_reset,
				CASE
					WHEN NOW() - last_daily_reset >= INTERVAL '1 day' THEN NOW()
					ELSE last_daily_reset
				END AS last_daily_reset
			FROM public_event_quotas
			WHERE trigger_id = $1
		),
		allowed_calc AS (
			SELECT
				hourly_limit,
				daily_limit,
				current_hourly,
				current_daily,
				last_hourly_reset,
				last_daily_reset,
				CASE WHEN hourly_limit = 0 THEN $2 ELSE GREATEST(0, hourly_limit - current_hourly) END AS hourly_remaining,
				CASE WHEN daily_limit = 0 THEN $2 ELSE GREATEST(0, daily_limit - current_daily) END AS daily_remaining
			FROM current_state
		),
		final_allowed AS (
			SELECT
				hourly_limit,
				daily_limit,
				current_hourly,
				current_daily,
				last_hourly_reset,
				last_daily_reset,
				LEAST($2, hourly_remaining, daily_remaining) AS allowed
			FROM allowed_calc
		),
		updated AS (
			UPDATE public_event_quotas p
			SET
				current_hourly = f.current_hourly + f.allowed,
				current_daily = f.current_daily + f.allowed,
				last_hourly_reset = f.last_hourly_reset,
				last_daily_reset = f.last_daily_reset
			FROM final_allowed f
			WHERE p.trigger_id = $1
			RETURNING f.allowed
		)
		SELECT COALESCE((SELECT allowed FROM updated), 0) AS allowed
	`

	var allowed int
	err := r.db.Pool.QueryRow(ctx, query, triggerID, n).Scan(&allowed)
	if err != nil {
		return 0, fmt.Errorf("failed to check quota: %w", err)
	}

	return allowed, nil
}

func (r *PublicEventQuotaRepository) Delete(ctx context.Context, triggerID uuid.UUID) error {
	query := `DELETE FROM public_event_quotas WHERE trigger_id = $1`

	_, err := r.db.Pool.Exec(ctx, query, triggerID)
	if err != nil {
		return fmt.Errorf("failed to delete quota: %w", err)
	}

	return nil
}
