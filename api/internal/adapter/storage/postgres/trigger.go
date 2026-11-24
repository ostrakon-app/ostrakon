package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MaxSearchLength limits search input to prevent expensive LIKE queries
const MaxSearchLength = 100

// escapeLikePattern escapes LIKE/ILIKE metacharacters so user search input is
// matched literally. Postgres uses backslash as the default ESCAPE char, so we
// escape backslash first, then % and _. Without this, input like "a%b%c%" turns
// into wildcards and forces expensive scans (DoS).
func escapeLikePattern(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	s = strings.ReplaceAll(s, "_", `\_`)
	return s
}

type TriggerRepository struct {
	db *DB
}

func NewTriggerRepository(db *DB) *TriggerRepository {
	return &TriggerRepository{db: db}
}

// triggerColumns is the list of columns to select for a trigger
const triggerColumns = `id, account_id, owner_type, owner_id, created_by, name, slug, tags, color, description, visibility, allow_public_events, event_mode, max_batch_size, created_at, updated_at, group_id`

// scanTrigger scans a row into a Trigger struct
func scanTrigger(row interface{ Scan(...any) error }) (*domain.Trigger, error) {
	var trigger domain.Trigger
	err := row.Scan(
		&trigger.ID,
		&trigger.AccountID,
		&trigger.OwnerType,
		&trigger.OwnerID,
		&trigger.CreatedBy,
		&trigger.Name,
		&trigger.Slug,
		&trigger.Tags,
		&trigger.Color,
		&trigger.Description,
		&trigger.Visibility,
		&trigger.AllowPublicEvents,
		&trigger.EventMode,
		&trigger.MaxBatchSize,
		&trigger.CreatedAt,
		&trigger.UpdatedAt,
		&trigger.GroupID,
	)
	if err != nil {
		return nil, err
	}
	return &trigger, nil
}

// publicOwnerExpr resolves the owner label exposed on public trigger payloads.
// Tenant-owned triggers report the tenant name, falling back to a short form of
// the owner id when the tenant row is gone (TenantService.Delete leaves triggers
// behind when it does not transfer them). System-owned triggers report the
// product name. Accounts have no display name, so account-owned triggers report
// a short form of the account id (first 8 characters of the UUID). Kept as a
// correlated subquery so it composes with triggerColumns without re-qualifying
// every column in the public queries.
const publicOwnerExpr = `CASE
		WHEN owner_type = 'tenant' THEN COALESCE((SELECT name FROM tenants WHERE id = triggers.owner_id), LEFT(owner_id::text, 8))
		WHEN owner_type = 'system' THEN 'BeCounted'
		ELSE LEFT(owner_id::text, 8)
	END`

// scanPublicTrigger scans a public trigger row: triggerColumns plus owner_name.
func scanPublicTrigger(row interface{ Scan(...any) error }) (*domain.Trigger, error) {
	var trigger domain.Trigger
	err := row.Scan(
		&trigger.ID,
		&trigger.AccountID,
		&trigger.OwnerType,
		&trigger.OwnerID,
		&trigger.CreatedBy,
		&trigger.Name,
		&trigger.Slug,
		&trigger.Tags,
		&trigger.Color,
		&trigger.Description,
		&trigger.Visibility,
		&trigger.AllowPublicEvents,
		&trigger.EventMode,
		&trigger.MaxBatchSize,
		&trigger.CreatedAt,
		&trigger.UpdatedAt,
		&trigger.GroupID,
		&trigger.OwnerName,
	)
	if err != nil {
		return nil, err
	}
	return &trigger, nil
}

// triggerUniqueViolation maps a unique violation on a trigger constraint to its
// port sentinel: the global slug index or the per-owner name index. It returns
// nil for anything else, which keeps its own path.
func triggerUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	switch pgErr.ConstraintName {
	case "idx_triggers_slug_unique":
		return port.ErrTriggerSlugTaken
	case "uq_triggers_owner_name":
		return port.ErrTriggerNameTaken
	}
	return nil
}

func (r *TriggerRepository) Create(ctx context.Context, trigger *domain.Trigger) error {
	query := `
		INSERT INTO triggers (id, account_id, owner_type, owner_id, created_by, name, slug, tags, color, description, visibility, allow_public_events, event_mode, max_batch_size, created_at, updated_at, group_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
	`

	_, err := r.db.Pool.Exec(ctx, query,
		trigger.ID,
		trigger.AccountID,
		trigger.OwnerType,
		trigger.OwnerID,
		trigger.CreatedBy,
		trigger.Name,
		trigger.Slug,
		trigger.Tags,
		trigger.Color,
		trigger.Description,
		trigger.Visibility,
		trigger.AllowPublicEvents,
		trigger.EventMode,
		trigger.MaxBatchSize,
		trigger.CreatedAt,
		trigger.UpdatedAt,
		trigger.GroupID,
	)
	if err != nil {
		if taken := triggerUniqueViolation(err); taken != nil {
			return taken
		}
		return fmt.Errorf("failed to create trigger: %w", err)
	}

	return nil
}

func (r *TriggerRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + ` FROM triggers WHERE id = $1`

	trigger, err := scanTrigger(r.db.Pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}

	return trigger, nil
}

func (r *TriggerRepository) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Trigger, error) {
	if len(ids) == 0 {
		return []*domain.Trigger{}, nil
	}

	query := `SELECT ` + triggerColumns + ` FROM triggers WHERE id = ANY($1) ORDER BY created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to query triggers by IDs: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	for rows.Next() {
		trigger, err := scanTrigger(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, trigger)
	}

	return triggers, nil
}

func (r *TriggerRepository) GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Trigger, error) {
	// Owner-only: the deprecated account_id mirror is not read here. Legacy rows
	// without an owner are backfilled by 030_backfill_trigger_owner.
	query := `SELECT ` + triggerColumns + ` FROM triggers
		WHERE owner_type = 'account' AND owner_id = $1
		ORDER BY created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query triggers: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	for rows.Next() {
		trigger, err := scanTrigger(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, nil
}

func (r *TriggerRepository) GetByAccountIDWithQuotas(ctx context.Context, accountID uuid.UUID) ([]*domain.Trigger, map[uuid.UUID]*domain.PublicEventQuota, error) {
	query := `SELECT t.id, t.account_id, t.owner_type, t.owner_id, t.created_by, t.name, t.slug, t.tags, t.color, t.description, t.visibility, t.allow_public_events, t.event_mode, t.max_batch_size, t.created_at, t.updated_at, t.group_id,
		q.trigger_id, q.hourly_limit, q.daily_limit, q.current_hourly, q.current_daily, q.last_hourly_reset, q.last_daily_reset
		FROM triggers t
		LEFT JOIN public_event_quotas q ON t.id = q.trigger_id
		WHERE t.owner_type = 'account' AND t.owner_id = $1
		ORDER BY t.created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, accountID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to query triggers with quotas: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	quotas := make(map[uuid.UUID]*domain.PublicEventQuota)

	for rows.Next() {
		var trigger domain.Trigger
		var quotaTriggerID *uuid.UUID
		var hourlyLimit, dailyLimit, currentHourly, currentDaily *int
		var lastHourlyReset, lastDailyReset *time.Time

		err := rows.Scan(
			&trigger.ID,
			&trigger.AccountID,
			&trigger.OwnerType,
			&trigger.OwnerID,
			&trigger.CreatedBy,
			&trigger.Name,
			&trigger.Slug,
			&trigger.Tags,
			&trigger.Color,
			&trigger.Description,
			&trigger.Visibility,
			&trigger.AllowPublicEvents,
			&trigger.EventMode,
			&trigger.MaxBatchSize,
			&trigger.CreatedAt,
			&trigger.UpdatedAt,
			&trigger.GroupID,
			&quotaTriggerID,
			&hourlyLimit,
			&dailyLimit,
			&currentHourly,
			&currentDaily,
			&lastHourlyReset,
			&lastDailyReset,
		)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to scan trigger with quota: %w", err)
		}

		triggers = append(triggers, &trigger)

		if quotaTriggerID != nil {
			quotas[trigger.ID] = &domain.PublicEventQuota{
				TriggerID:       *quotaTriggerID,
				HourlyLimit:     *hourlyLimit,
				DailyLimit:      *dailyLimit,
				CurrentHourly:   *currentHourly,
				CurrentDaily:    *currentDaily,
				LastHourlyReset: *lastHourlyReset,
				LastDailyReset:  *lastDailyReset,
			}
		}
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, quotas, nil
}

func (r *TriggerRepository) GetByAccountIDWithTags(ctx context.Context, accountID uuid.UUID, tags []string) ([]*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + ` FROM triggers
		WHERE owner_type = 'account' AND owner_id = $1 AND tags && $2
		ORDER BY created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, accountID, tags)
	if err != nil {
		return nil, fmt.Errorf("failed to query triggers by tags: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	for rows.Next() {
		trigger, err := scanTrigger(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, nil
}

func (r *TriggerRepository) GetByAccountIDAndName(ctx context.Context, accountID uuid.UUID, name string) (*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + ` FROM triggers
		WHERE owner_type = 'account' AND owner_id = $1 AND name = $2`

	trigger, err := scanTrigger(r.db.Pool.QueryRow(ctx, query, accountID, name))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}

	return trigger, nil
}

func (r *TriggerRepository) GetByOwnerAndName(ctx context.Context, ownerType string, ownerID uuid.UUID, name string) (*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + ` FROM triggers
		WHERE owner_type = $1 AND owner_id = $2 AND name = $3`

	trigger, err := scanTrigger(r.db.Pool.QueryRow(ctx, query, ownerType, ownerID, name))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}

	return trigger, nil
}

func (r *TriggerRepository) CountByAccountID(ctx context.Context, accountID uuid.UUID) (int, error) {
	query := `SELECT COUNT(*) FROM triggers WHERE owner_type = 'account' AND owner_id = $1`

	var count int
	err := r.db.Pool.QueryRow(ctx, query, accountID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count triggers: %w", err)
	}

	return count, nil
}

func (r *TriggerRepository) CountByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) (int, error) {
	query := `SELECT COUNT(*) FROM triggers WHERE owner_type = $1 AND owner_id = $2`

	var count int
	err := r.db.Pool.QueryRow(ctx, query, ownerType, ownerID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count triggers by owner: %w", err)
	}

	return count, nil
}

func (r *TriggerRepository) GetByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) ([]*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + ` FROM triggers
		WHERE owner_type = $1 AND owner_id = $2
		ORDER BY created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, ownerType, ownerID)
	if err != nil {
		return nil, fmt.Errorf("failed to query triggers by owner: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	for rows.Next() {
		trigger, err := scanTrigger(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, nil
}

// GetByAccessSet loads in one query every trigger a scope=all resolution may
// grant: the account's own, those of the given tenants and the granted ones. The
// (created_at, id) order is the stable order of ScopeResolver truncation.
func (r *TriggerRepository) GetByAccessSet(ctx context.Context, accountID uuid.UUID, tenantIDs []uuid.UUID, ids []uuid.UUID) ([]*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + ` FROM triggers
		WHERE (owner_type = 'account' AND owner_id = $1)
		   OR (owner_type = 'tenant' AND owner_id = ANY($2))
		   OR id = ANY($3)
		ORDER BY created_at, id`

	rows, err := r.db.Pool.Query(ctx, query, accountID, tenantIDs, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to query triggers by access set: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	for rows.Next() {
		trigger, err := scanTrigger(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, nil
}

func (r *TriggerRepository) GetByOwnerAndGroup(ctx context.Context, ownerType string, ownerID uuid.UUID, groupID uuid.UUID) ([]*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + ` FROM triggers
		WHERE owner_type = $1 AND owner_id = $2 AND group_id = $3
		ORDER BY created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, ownerType, ownerID, groupID)
	if err != nil {
		return nil, fmt.Errorf("failed to query triggers by owner and group: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	for rows.Next() {
		trigger, err := scanTrigger(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, nil
}

func (r *TriggerRepository) Update(ctx context.Context, trigger *domain.Trigger) error {
	query := `UPDATE triggers SET name = $1, slug = $2, tags = $3, color = $4, description = $5, visibility = $6, allow_public_events = $7, event_mode = $8, max_batch_size = $9, group_id = $10, owner_type = $11, owner_id = $12, account_id = $13 WHERE id = $14 RETURNING updated_at`

	// RETURNING keeps trigger.UpdatedAt in step with the updated_at DB trigger, so callers
	// hand out the new version.
	err := r.db.Pool.QueryRow(ctx, query, trigger.Name, trigger.Slug, trigger.Tags, trigger.Color, trigger.Description, trigger.Visibility, trigger.AllowPublicEvents, trigger.EventMode, trigger.MaxBatchSize, trigger.GroupID, trigger.OwnerType, trigger.OwnerID, trigger.AccountID, trigger.ID).Scan(&trigger.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if taken := triggerUniqueViolation(err); taken != nil {
			return taken
		}
		return fmt.Errorf("failed to update trigger: %w", err)
	}

	return nil
}

// UpdateIfUnmodified writes the trigger only when updated_at still equals version
// (compared at the column's microsecond precision, set by the updated_at DB trigger).
// Zero rows means another write landed first, or the row is gone: ErrTriggerStale.
func (r *TriggerRepository) UpdateIfUnmodified(ctx context.Context, trigger *domain.Trigger, version time.Time) error {
	query := `UPDATE triggers SET name = $1, slug = $2, tags = $3, color = $4, description = $5, visibility = $6, allow_public_events = $7, event_mode = $8, max_batch_size = $9, group_id = $10, owner_type = $11, owner_id = $12, account_id = $13 WHERE id = $14 AND updated_at = $15 RETURNING updated_at`

	err := r.db.Pool.QueryRow(ctx, query, trigger.Name, trigger.Slug, trigger.Tags, trigger.Color, trigger.Description, trigger.Visibility, trigger.AllowPublicEvents, trigger.EventMode, trigger.MaxBatchSize, trigger.GroupID, trigger.OwnerType, trigger.OwnerID, trigger.AccountID, trigger.ID, version).Scan(&trigger.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return port.ErrTriggerStale
		}
		if taken := triggerUniqueViolation(err); taken != nil {
			return taken
		}
		return fmt.Errorf("failed to update trigger: %w", err)
	}

	return nil
}

func (r *TriggerRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM triggers WHERE id = $1`

	result, err := r.db.Pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete trigger: %w", err)
	}

	if result.RowsAffected() == 0 {
		return nil
	}

	return nil
}

// GetPublicByID returns a trigger by ID only if it has public visibility
func (r *TriggerRepository) GetPublicByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + `, ` + publicOwnerExpr + ` AS owner_name FROM triggers WHERE id = $1 AND visibility = 'public'`

	trigger, err := scanPublicTrigger(r.db.Pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get public trigger: %w", err)
	}

	return trigger, nil
}

// ListPublic returns all triggers with public visibility with pagination
func (r *TriggerRepository) ListPublic(ctx context.Context, limit, offset int) ([]*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + `, ` + publicOwnerExpr + ` AS owner_name FROM triggers
		WHERE visibility = 'public'
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := r.db.Pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to query public triggers: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	for rows.Next() {
		trigger, err := scanPublicTrigger(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, nil
}

// CountPublic returns the total number of triggers with public visibility
func (r *TriggerRepository) CountPublic(ctx context.Context) (int, error) {
	query := `SELECT COUNT(*) FROM triggers WHERE visibility = 'public'`

	var count int
	err := r.db.Pool.QueryRow(ctx, query).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count public triggers: %w", err)
	}

	return count, nil
}

// ListPublicFiltered returns triggers with public visibility with advanced filtering
func (r *TriggerRepository) ListPublicFiltered(ctx context.Context, filters port.PublicTriggerFilters) ([]*domain.Trigger, error) {
	query := `SELECT ` + triggerColumns + `, ` + publicOwnerExpr + ` AS owner_name FROM triggers WHERE visibility = 'public'`
	args := []any{}
	argIdx := 1

	// Tags filter (overlap with &&)
	if len(filters.Tags) > 0 {
		query += fmt.Sprintf(" AND tags && $%d", argIdx)
		args = append(args, filters.Tags)
		argIdx++
	}

	// AllowPublicEvents filter
	if filters.AllowPublicEvents != nil {
		query += fmt.Sprintf(" AND allow_public_events = $%d", argIdx)
		args = append(args, *filters.AllowPublicEvents)
		argIdx++
	}

	// Search filter (ILIKE) - limit input length to prevent expensive queries
	if filters.Search != "" {
		search := filters.Search
		if len(search) > MaxSearchLength {
			search = search[:MaxSearchLength]
		}
		query += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+escapeLikePattern(search)+"%")
		argIdx++
	}

	// Order and pagination
	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	args = append(args, filters.Limit, filters.Offset)

	rows, err := r.db.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query public triggers with filters: %w", err)
	}
	defer rows.Close()

	var triggers []*domain.Trigger
	for rows.Next() {
		trigger, err := scanPublicTrigger(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, nil
}

// CountPublicFiltered returns the count of public triggers matching the filters
func (r *TriggerRepository) CountPublicFiltered(ctx context.Context, filters port.PublicTriggerFilters) (int, error) {
	query := `SELECT COUNT(*) FROM triggers WHERE visibility = 'public'`
	args := []any{}
	argIdx := 1

	// Tags filter (overlap with &&)
	if len(filters.Tags) > 0 {
		query += fmt.Sprintf(" AND tags && $%d", argIdx)
		args = append(args, filters.Tags)
		argIdx++
	}

	// AllowPublicEvents filter
	if filters.AllowPublicEvents != nil {
		query += fmt.Sprintf(" AND allow_public_events = $%d", argIdx)
		args = append(args, *filters.AllowPublicEvents)
		argIdx++
	}

	// Search filter (ILIKE) - limit input length to prevent expensive queries
	if filters.Search != "" {
		search := filters.Search
		if len(search) > MaxSearchLength {
			search = search[:MaxSearchLength]
		}
		query += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+escapeLikePattern(search)+"%")
		argIdx++
	}

	var count int
	err := r.db.Pool.QueryRow(ctx, query, args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count public triggers with filters: %w", err)
	}

	return count, nil
}

// ListPublicWithCount returns public triggers and total count in a single query using COUNT(*) OVER()
func (r *TriggerRepository) ListPublicWithCount(ctx context.Context, limit, offset int) ([]*domain.Trigger, int, error) {
	query := `SELECT ` + triggerColumns + `, ` + publicOwnerExpr + ` AS owner_name, COUNT(*) OVER() as total_count FROM triggers
		WHERE visibility = 'public'
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := r.db.Pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query public triggers with count: %w", err)
	}
	defer rows.Close()

	triggers := make([]*domain.Trigger, 0, limit) // Pre-allocate
	var totalCount int

	for rows.Next() {
		var trigger domain.Trigger
		err := rows.Scan(
			&trigger.ID,
			&trigger.AccountID,
			&trigger.OwnerType,
			&trigger.OwnerID,
			&trigger.CreatedBy,
			&trigger.Name,
			&trigger.Slug,
			&trigger.Tags,
			&trigger.Color,
			&trigger.Description,
			&trigger.Visibility,
			&trigger.AllowPublicEvents,
			&trigger.EventMode,
			&trigger.MaxBatchSize,
			&trigger.CreatedAt,
			&trigger.UpdatedAt,
			&trigger.GroupID,
			&trigger.OwnerName,
			&totalCount,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, &trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, totalCount, nil
}

// ListPublicFilteredWithCount returns filtered public triggers and total count in a single query
func (r *TriggerRepository) ListPublicFilteredWithCount(ctx context.Context, filters port.PublicTriggerFilters) ([]*domain.Trigger, int, error) {
	query := `SELECT ` + triggerColumns + `, ` + publicOwnerExpr + ` AS owner_name, COUNT(*) OVER() as total_count FROM triggers WHERE visibility = 'public'`
	args := []any{}
	argIdx := 1

	// Tags filter (overlap with &&)
	if len(filters.Tags) > 0 {
		query += fmt.Sprintf(" AND tags && $%d", argIdx)
		args = append(args, filters.Tags)
		argIdx++
	}

	// AllowPublicEvents filter
	if filters.AllowPublicEvents != nil {
		query += fmt.Sprintf(" AND allow_public_events = $%d", argIdx)
		args = append(args, *filters.AllowPublicEvents)
		argIdx++
	}

	// Search filter (ILIKE) - limit input length to prevent expensive queries
	if filters.Search != "" {
		search := filters.Search
		if len(search) > MaxSearchLength {
			search = search[:MaxSearchLength]
		}
		query += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+escapeLikePattern(search)+"%")
		argIdx++
	}

	// Order and pagination
	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	args = append(args, filters.Limit, filters.Offset)

	rows, err := r.db.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query public triggers with filters and count: %w", err)
	}
	defer rows.Close()

	triggers := make([]*domain.Trigger, 0, filters.Limit) // Pre-allocate
	var totalCount int

	for rows.Next() {
		var trigger domain.Trigger
		err := rows.Scan(
			&trigger.ID,
			&trigger.AccountID,
			&trigger.OwnerType,
			&trigger.OwnerID,
			&trigger.CreatedBy,
			&trigger.Name,
			&trigger.Slug,
			&trigger.Tags,
			&trigger.Color,
			&trigger.Description,
			&trigger.Visibility,
			&trigger.AllowPublicEvents,
			&trigger.EventMode,
			&trigger.MaxBatchSize,
			&trigger.CreatedAt,
			&trigger.UpdatedAt,
			&trigger.GroupID,
			&trigger.OwnerName,
			&totalCount,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan trigger: %w", err)
		}
		triggers = append(triggers, &trigger)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error iterating triggers: %w", err)
	}

	return triggers, totalCount, nil
}

// GetPublicBySlug returns a public trigger by its slug
// Global triggers (owner_type = 'system') take precedence over per-owner triggers
func (r *TriggerRepository) GetPublicBySlug(ctx context.Context, slug string) (*domain.Trigger, error) {
	// Prioritize global (system) triggers, then fall back to any public trigger with that slug
	query := `SELECT ` + triggerColumns + `, ` + publicOwnerExpr + ` AS owner_name FROM triggers
		WHERE slug = $1 AND visibility = 'public'
		ORDER BY CASE WHEN owner_type = 'system' THEN 0 ELSE 1 END
		LIMIT 1`

	trigger, err := scanPublicTrigger(r.db.Pool.QueryRow(ctx, query, slug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get public trigger by slug: %w", err)
	}
	return trigger, nil
}

// SlugExists checks if a slug exists within the given owner scope
func (r *TriggerRepository) SlugExists(ctx context.Context, slug string, ownerType string, ownerID uuid.UUID) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM triggers WHERE slug = $1 AND owner_type = $2 AND owner_id = $3)`
	var exists bool
	err := r.db.Pool.QueryRow(ctx, query, slug, ownerType, ownerID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check slug existence: %w", err)
	}
	return exists, nil
}
