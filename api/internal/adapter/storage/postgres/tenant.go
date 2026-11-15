package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hoka/becounted/internal/core/domain"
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
