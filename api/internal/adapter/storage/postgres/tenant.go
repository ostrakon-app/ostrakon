package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

type TenantRepository struct {
	db *DB
}

func NewTenantRepository(db *DB) *TenantRepository {
	return &TenantRepository{db: db}
}

const tenantColumns = `id, name, slug, description, owner_id, plan, color, created_at, updated_at`

// tenantTriggerCountColumn counts the triggers owned by the tenant. It is a
// scalar subquery so listing tenants stays a single round-trip instead of one
// count per row, and it rides the partial index idx_triggers_tenant_owner (013).
// alias is the alias of the tenants table in the surrounding query.
func tenantTriggerCountColumn(alias string) string {
	return fmt.Sprintf(
		`(SELECT COUNT(*) FROM triggers WHERE owner_type = 'tenant' AND owner_id = %s.id) AS trigger_count`,
		alias,
	)
}

func scanTenant(row interface{ Scan(...any) error }) (*domain.Tenant, error) {
	var tenant domain.Tenant
	err := row.Scan(
		&tenant.ID,
		&tenant.Name,
		&tenant.Slug,
		&tenant.Description,
		&tenant.OwnerID,
		&tenant.Plan,
		&tenant.Color,
		&tenant.CreatedAt,
		&tenant.UpdatedAt,
		&tenant.TriggerCount,
	)
	if err != nil {
		return nil, err
	}
	return &tenant, nil
}

func (r *TenantRepository) Create(ctx context.Context, tenant *domain.Tenant) error {
	query := `
		INSERT INTO tenants (id, name, slug, description, owner_id, plan, color, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err := r.db.Pool.Exec(ctx, query,
		tenant.ID,
		tenant.Name,
		tenant.Slug,
		tenant.Description,
		tenant.OwnerID,
		tenant.Plan,
		tenant.Color,
		tenant.CreatedAt,
		tenant.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create tenant: %w", err)
	}

	return nil
}

func (r *TenantRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Tenant, error) {
	query := `SELECT ` + tenantColumns + `, ` + tenantTriggerCountColumn("tenants") + ` FROM tenants WHERE id = $1`

	tenant, err := scanTenant(r.db.Pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}

	return tenant, nil
}

func (r *TenantRepository) GetBySlug(ctx context.Context, slug string) (*domain.Tenant, error) {
	query := `SELECT ` + tenantColumns + `, ` + tenantTriggerCountColumn("tenants") + ` FROM tenants WHERE slug = $1`

	tenant, err := scanTenant(r.db.Pool.QueryRow(ctx, query, slug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant by slug: %w", err)
	}

	return tenant, nil
}

func (r *TenantRepository) GetByOwnerID(ctx context.Context, ownerID uuid.UUID) ([]*domain.Tenant, error) {
	query := `SELECT ` + tenantColumns + `, ` + tenantTriggerCountColumn("tenants") + ` FROM tenants WHERE owner_id = $1 ORDER BY created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, ownerID)
	if err != nil {
		return nil, fmt.Errorf("failed to query tenants by owner: %w", err)
	}
	defer rows.Close()

	var tenants []*domain.Tenant
	for rows.Next() {
		tenant, err := scanTenant(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan tenant: %w", err)
		}
		tenants = append(tenants, tenant)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating tenants: %w", err)
	}

	return tenants, nil
}

func (r *TenantRepository) GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Tenant, error) {
	// Get tenants where the account is a member (including owner)
	query := `
		SELECT t.id, t.name, t.slug, t.description, t.owner_id, t.plan, t.color, t.created_at, t.updated_at, ` + tenantTriggerCountColumn("t") + `
		FROM tenants t
		INNER JOIN tenant_members tm ON t.id = tm.tenant_id
		WHERE tm.account_id = $1
		ORDER BY t.created_at DESC
	`

	rows, err := r.db.Pool.Query(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query tenants by account: %w", err)
	}
	defer rows.Close()

	var tenants []*domain.Tenant
	for rows.Next() {
		tenant, err := scanTenant(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan tenant: %w", err)
		}
		tenants = append(tenants, tenant)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating tenants: %w", err)
	}

	return tenants, nil
}

func (r *TenantRepository) CountByOwnerID(ctx context.Context, ownerID uuid.UUID) (int, error) {
	query := `SELECT COUNT(*) FROM tenants WHERE owner_id = $1`

	var count int
	err := r.db.Pool.QueryRow(ctx, query, ownerID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count tenants: %w", err)
	}

	return count, nil
}

// HasTenantOnPlans is a cheap EXISTS on tenants.plan. Tenants are hard-deleted,
// so every stored row counts.
func (r *TenantRepository) HasTenantOnPlans(ctx context.Context, plans []domain.PlanTier) (bool, error) {
	names := make([]string, len(plans))
	for i, p := range plans {
		names[i] = string(p)
	}
	var exists bool
	err := r.db.Pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM tenants WHERE plan = ANY($1))`,
		names).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check for tenants on plans: %w", err)
	}
	return exists, nil
}

func (r *TenantRepository) Update(ctx context.Context, tenant *domain.Tenant) error {
	query := `UPDATE tenants SET name = $1, slug = $2, description = $3, plan = $4, color = $5 WHERE id = $6`

	result, err := r.db.Pool.Exec(ctx, query, tenant.Name, tenant.Slug, tenant.Description, tenant.Plan, tenant.Color, tenant.ID)
	if err != nil {
		return fmt.Errorf("failed to update tenant: %w", err)
	}

	if result.RowsAffected() == 0 {
		return nil
	}

	return nil
}

func (r *TenantRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM tenants WHERE id = $1`

	result, err := r.db.Pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete tenant: %w", err)
	}

	if result.RowsAffected() == 0 {
		return nil
	}

	return nil
}

// DeleteWithTriggers deletes the tenant and everything it owns in one
// transaction, so a failure part-way leaves the tenant and its triggers
// untouched.
//
// triggers.owner_id and groups.owner_id are polymorphic and carry no foreign
// key to tenants, so the tenant DELETE cascades only to members and
// invitations; triggers and groups are handled explicitly. The tenant row is
// locked first: tenant_members inserts take a FOR KEY SHARE lock on it, so a
// concurrent join either commits before the member list is read here or waits
// and then fails, and no member is missed by the stream notifications.
func (r *TenantRepository) DeleteWithTriggers(ctx context.Context, id uuid.UUID, transferTriggers bool) (*port.TenantDeletion, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin tenant deletion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	result := &port.TenantDeletion{}
	err = tx.QueryRow(ctx, `SELECT owner_id FROM tenants WHERE id = $1 FOR UPDATE`, id).Scan(&result.OwnerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &port.TenantDeletion{}, nil
		}
		return nil, fmt.Errorf("failed to lock tenant: %w", err)
	}

	if result.MemberIDs, err = queryUUIDs(ctx, tx, `SELECT account_id FROM tenant_members WHERE tenant_id = $1`, id); err != nil {
		return nil, fmt.Errorf("failed to list tenant members: %w", err)
	}

	if transferTriggers {
		// Same effect as the per-trigger transfer: personal account, private
		// without public events (the table check ties them to public
		// visibility), out of any group.
		result.TransferredTriggerIDs, err = queryUUIDs(ctx, tx, `
			UPDATE triggers
			SET owner_type = 'account', owner_id = $2, account_id = $2,
			    visibility = 'private', allow_public_events = FALSE, group_id = NULL
			WHERE owner_type = 'tenant' AND owner_id = $1
			RETURNING id`, id, result.OwnerID)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_triggers_owner_name" {
				// The transaction is aborted: roll back, then name the culprits.
				_ = tx.Rollback(ctx)
				names, namesErr := r.transferConflictNames(ctx, id, result.OwnerID)
				if namesErr != nil {
					return nil, fmt.Errorf("failed to list conflicting trigger names: %w", namesErr)
				}
				return nil, &port.TransferNameConflictError{Names: names}
			}
			return nil, fmt.Errorf("failed to transfer tenant triggers: %w", err)
		}
	} else {
		if result.DeletedTriggerIDs, err = deleteTenantTriggers(ctx, tx, id); err != nil {
			return nil, err
		}
	}

	// A trigger created for the tenant while the deletion ran has no foreign key
	// to keep it out and would outlive the tenant with a dead owner_id. In
	// transfer mode the transferred ones no longer belong to the tenant, so this
	// only catches the leftovers.
	swept, err := deleteTenantTriggers(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	result.DeletedTriggerIDs = append(result.DeletedTriggerIDs, swept...)

	// Groups: panes scoped to them have no cascade either. Triggers still in a
	// deleted group are already gone or reset above (group_id SET NULL anyway).
	if _, err := tx.Exec(ctx, `
		DELETE FROM panes
		WHERE scope_type = 'group'
		  AND scope_id IN (SELECT id FROM groups WHERE owner_type = 'tenant' AND owner_id = $1)`, id); err != nil {
		return nil, fmt.Errorf("failed to delete tenant group panes: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM groups WHERE owner_type = 'tenant' AND owner_id = $1`, id); err != nil {
		return nil, fmt.Errorf("failed to delete tenant groups: %w", err)
	}

	// Cascades to members and invitations.
	if _, err := tx.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, id); err != nil {
		return nil, fmt.Errorf("failed to delete tenant: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit tenant deletion: %w", err)
	}
	if len(result.DeletedTriggerIDs) > 0 {
		// Their hourly aggregate rows go with the next policy run at the latest; do it now.
		if err := refreshEventsHourly(ctx, r.db.Pool); err != nil {
			slog.Warn("events_hourly not refreshed after tenant deletion", "tenant_id", id, "error", err)
		}
	}

	return result, nil
}

// queryUUIDs runs a query returning one UUID column and collects it.
func queryUUIDs(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// deleteTenantTriggers deletes the triggers the tenant owns, with their events
// (in bounded chunks, as account deletion does) and panes, and returns their
// IDs. The trigger DELETE cascades quotas, access grants and invitations.
func deleteTenantTriggers(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) ([]uuid.UUID, error) {
	triggerIDs, err := queryUUIDs(ctx, tx, `
		SELECT id FROM triggers WHERE owner_type = 'tenant' AND owner_id = $1`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to list tenant triggers: %w", err)
	}
	if len(triggerIDs) == 0 {
		return nil, nil
	}

	if err := deleteEventsInChunks(ctx, tx, triggerIDs); err != nil {
		return nil, err
	}
	// panes.scope_id is polymorphic too: no cascade from the trigger.
	if _, err := tx.Exec(ctx, `
		DELETE FROM panes WHERE scope_type = 'trigger' AND scope_id = ANY($1)`, triggerIDs); err != nil {
		return nil, fmt.Errorf("failed to delete trigger panes: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM triggers WHERE id = ANY($1)`, triggerIDs); err != nil {
		return nil, fmt.Errorf("failed to delete tenant triggers: %w", err)
	}
	return triggerIDs, nil
}

// transferConflictNames lists the names of the tenant's triggers that the owner
// already uses for a personal trigger. Run after the transfer rolled back.
func (r *TenantRepository) transferConflictNames(ctx context.Context, tenantID, ownerID uuid.UUID) ([]string, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT t.name FROM triggers t
		WHERE t.owner_type = 'tenant' AND t.owner_id = $1
		  AND EXISTS (
			SELECT 1 FROM triggers a
			WHERE a.owner_type = 'account' AND a.owner_id = $2 AND a.name = t.name)
		ORDER BY t.name`, tenantID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
