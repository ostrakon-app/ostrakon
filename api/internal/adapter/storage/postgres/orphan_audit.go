package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// OrphanRow is a trigger or a group owned by a tenant that no longer exists.
// EventCount is the number of events of the trigger, or of the triggers in the
// group.
type OrphanRow struct {
	ID         uuid.UUID
	Name       string
	OwnerID    uuid.UUID
	EventCount int64
	CreatedAt  time.Time
}

// OrphanReport lists the rows left behind by tenants deleted before BEC-178:
// triggers.owner_id and groups.owner_id are polymorphic and carry no foreign
// key, so nothing removed them with the tenant.
type OrphanReport struct {
	Triggers []OrphanRow
	Groups   []OrphanRow
}

// OrphanAuditRepository finds and removes tenant-owned triggers and groups
// whose tenant is gone. Personal (owner_type = 'account') rows are never read.
type OrphanAuditRepository struct {
	db *DB
}

func NewOrphanAuditRepository(db *DB) *OrphanAuditRepository {
	return &OrphanAuditRepository{db: db}
}

const orphanTriggersQuery = `
	SELECT t.id, t.name, t.owner_id, t.created_at,
	       (SELECT COUNT(*) FROM events e WHERE e.trigger_id = t.id)
	FROM triggers t
	WHERE t.owner_type = 'tenant'
	  AND NOT EXISTS (SELECT 1 FROM tenants n WHERE n.id = t.owner_id)
	ORDER BY t.created_at, t.id`

const orphanGroupsQuery = `
	SELECT g.id, g.name, g.owner_id, g.created_at,
	       (SELECT COUNT(*) FROM events e
	        WHERE e.trigger_id IN (SELECT id FROM triggers WHERE group_id = g.id))
	FROM groups g
	WHERE g.owner_type = 'tenant'
	  AND NOT EXISTS (SELECT 1 FROM tenants n WHERE n.id = g.owner_id)
	ORDER BY g.created_at, g.id`

// List reports the orphans without changing anything.
func (r *OrphanAuditRepository) List(ctx context.Context) (*OrphanReport, error) {
	report := &OrphanReport{}
	var err error
	if report.Triggers, err = listOrphanRows(ctx, r.db.Pool, orphanTriggersQuery); err != nil {
		return nil, fmt.Errorf("failed to list orphaned triggers: %w", err)
	}
	if report.Groups, err = listOrphanRows(ctx, r.db.Pool, orphanGroupsQuery); err != nil {
		return nil, fmt.Errorf("failed to list orphaned groups: %w", err)
	}
	return report, nil
}

// listOrphanRows runs one of the orphan queries on the pool or inside a transaction.
func listOrphanRows(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, query string) ([]OrphanRow, error) {
	rows, err := q.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []OrphanRow
	for rows.Next() {
		var row OrphanRow
		if err := rows.Scan(&row.ID, &row.Name, &row.OwnerID, &row.CreatedAt, &row.EventCount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// Purge deletes every orphan, with its events and panes, in one transaction:
// a failure part-way leaves everything in place. It reuses the tenant deletion
// helper (deleteTenantTriggers), one dead tenant ID at a time, and returns the
// triggers and groups it removed.
func (r *OrphanAuditRepository) Purge(ctx context.Context) (*OrphanReport, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin orphan purge: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Listed inside the transaction so the report matches what is deleted.
	report := &OrphanReport{}
	if report.Triggers, err = listOrphanRows(ctx, tx, orphanTriggersQuery); err != nil {
		return nil, fmt.Errorf("failed to list orphaned triggers: %w", err)
	}
	if report.Groups, err = listOrphanRows(ctx, tx, orphanGroupsQuery); err != nil {
		return nil, fmt.Errorf("failed to list orphaned groups: %w", err)
	}

	deadTenants := map[uuid.UUID]struct{}{}
	for _, row := range report.Triggers {
		deadTenants[row.OwnerID] = struct{}{}
	}
	for _, row := range report.Groups {
		deadTenants[row.OwnerID] = struct{}{}
	}

	for tenantID := range deadTenants {
		if _, err := deleteTenantTriggers(ctx, tx, tenantID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM panes
			WHERE scope_type = 'group'
			  AND scope_id IN (SELECT id FROM groups WHERE owner_type = 'tenant' AND owner_id = $1)`, tenantID); err != nil {
			return nil, fmt.Errorf("failed to delete orphaned group panes: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM groups WHERE owner_type = 'tenant' AND owner_id = $1`, tenantID); err != nil {
			return nil, fmt.Errorf("failed to delete orphaned groups: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit orphan purge: %w", err)
	}
	return report, nil
}
