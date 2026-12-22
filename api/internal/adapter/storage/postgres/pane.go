package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

const paneColumns = `id, account_id, scope_type, scope_id, name, config, position, width, public, created_at, updated_at`

// PaneRepository implements port.PaneRepository.
type PaneRepository struct {
	db *DB
}

// NewPaneRepository creates a new pane repository.
func NewPaneRepository(db *DB) *PaneRepository {
	return &PaneRepository{db: db}
}

func scanPane(row interface{ Scan(...any) error }) (*domain.Pane, error) {
	var (
		pane domain.Pane
		raw  []byte
	)
	err := row.Scan(
		&pane.ID, &pane.AccountID, &pane.ScopeType, &pane.ScopeID,
		&pane.Name, &raw, &pane.Position, &pane.Width, &pane.Public, &pane.CreatedAt, &pane.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &pane.Config); err != nil {
			return nil, fmt.Errorf("failed to unmarshal pane config: %w", err)
		}
	}
	return &pane, nil
}

func (r *PaneRepository) Create(ctx context.Context, pane *domain.Pane) error {
	config, err := json.Marshal(pane.Config)
	if err != nil {
		return fmt.Errorf("failed to marshal pane config: %w", err)
	}

	query := `
		INSERT INTO panes (id, account_id, scope_type, scope_id, name, config, width, position, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7,
			(SELECT COALESCE(MAX(position) + 1, 0) FROM panes WHERE account_id = $2 AND scope_type = $3 AND scope_id = $4),
			$8, $9)
	`
	_, err = r.db.Pool.Exec(ctx, query,
		pane.ID,
		pane.AccountID,
		pane.ScopeType,
		pane.ScopeID,
		pane.Name,
		config,
		pane.Width,
		pane.CreatedAt,
		pane.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create pane: %w", err)
	}
	return nil
}

func (r *PaneRepository) ListByScope(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID) ([]*domain.Pane, error) {
	query := `SELECT ` + paneColumns + ` FROM panes WHERE account_id = $1 AND scope_type = $2 AND scope_id = $3 ORDER BY position ASC, created_at ASC`

	rows, err := r.db.Pool.Query(ctx, query, accountID, scopeType, scopeID)
	if err != nil {
		return nil, fmt.Errorf("failed to query panes by scope: %w", err)
	}
	defer rows.Close()

	var panes []*domain.Pane
	for rows.Next() {
		pane, err := scanPane(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan pane: %w", err)
		}
		panes = append(panes, pane)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating panes: %w", err)
	}
	return panes, nil
}

func (r *PaneRepository) ListPublicByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.Pane, error) {
	query := `SELECT ` + paneColumns + ` FROM panes WHERE scope_type = 'trigger' AND scope_id = $1 AND public ORDER BY position ASC, created_at ASC`

	rows, err := r.db.Pool.Query(ctx, query, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to query public panes: %w", err)
	}
	defer rows.Close()

	var panes []*domain.Pane
	for rows.Next() {
		pane, err := scanPane(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan pane: %w", err)
		}
		panes = append(panes, pane)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating public panes: %w", err)
	}
	return panes, nil
}

func (r *PaneRepository) Get(ctx context.Context, id uuid.UUID) (*domain.Pane, error) {
	query := `SELECT ` + paneColumns + ` FROM panes WHERE id = $1`

	pane, err := scanPane(r.db.Pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get pane: %w", err)
	}
	return pane, nil
}

func (r *PaneRepository) Update(ctx context.Context, id uuid.UUID, accountID uuid.UUID, update port.PaneUpdate) (*domain.Pane, error) {
	set := make([]string, 0, 4)
	args := make([]any, 0, 6)
	placeholder := 1

	if update.Name != nil {
		set = append(set, fmt.Sprintf("name = $%d", placeholder))
		args = append(args, *update.Name)
		placeholder++
	}
	if update.Config != nil {
		config, err := json.Marshal(*update.Config)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal pane config: %w", err)
		}
		set = append(set, fmt.Sprintf("config = $%d", placeholder))
		args = append(args, config)
		placeholder++
	}
	if update.Width != nil {
		set = append(set, fmt.Sprintf("width = $%d", placeholder))
		args = append(args, *update.Width)
		placeholder++
	}
	if update.Public != nil {
		set = append(set, fmt.Sprintf("public = $%d", placeholder))
		args = append(args, *update.Public)
		placeholder++
	}

	// Nothing to update: return the current row scoped to the account.
	if len(set) == 0 {
		return r.getOwned(ctx, id, accountID)
	}

	args = append(args, id, accountID)
	query := `UPDATE panes SET ` + strings.Join(set, ", ") +
		fmt.Sprintf(` WHERE id = $%d AND account_id = $%d RETURNING `, placeholder, placeholder+1) + paneColumns

	pane, err := scanPane(r.db.Pool.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to update pane: %w", err)
	}
	return pane, nil
}

func (r *PaneRepository) MakePrivate(ctx context.Context, id uuid.UUID) (*domain.Pane, error) {
	query := `UPDATE panes SET public = false WHERE id = $1 AND public AND scope_type = 'trigger' RETURNING ` + paneColumns

	pane, err := scanPane(r.db.Pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to make pane private: %w", err)
	}
	return pane, nil
}

func (r *PaneRepository) Delete(ctx context.Context, id uuid.UUID, accountID uuid.UUID) error {
	query := `DELETE FROM panes WHERE id = $1 AND account_id = $2`

	if _, err := r.db.Pool.Exec(ctx, query, id, accountID); err != nil {
		return fmt.Errorf("failed to delete pane: %w", err)
	}
	return nil
}

func (r *PaneRepository) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]*domain.Pane, error) {
	query := `SELECT ` + paneColumns + ` FROM panes WHERE account_id = $1 ORDER BY updated_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query account panes: %w", err)
	}
	defer rows.Close()

	var panes []*domain.Pane
	for rows.Next() {
		pane, err := scanPane(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan pane: %w", err)
		}
		panes = append(panes, pane)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating account panes: %w", err)
	}
	return panes, nil
}

// Reorder writes the positions in one statement inside a transaction. The row
// count check rejects foreign, out-of-scope or unknown ids, and the rollback
// leaves the order untouched in that case.
func (r *PaneRepository) Reorder(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID, ids []uuid.UUID) (bool, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to begin pane reorder transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE panes SET position = o.position - 1
		FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, position)
		WHERE panes.id = o.id AND panes.account_id = $2 AND panes.scope_type = $3 AND panes.scope_id = $4`,
		ids, accountID, scopeType, scopeID)
	if err != nil {
		return false, fmt.Errorf("failed to reorder panes: %w", err)
	}
	if int(tag.RowsAffected()) != len(ids) {
		return false, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("failed to commit pane reorder: %w", err)
	}
	return true, nil
}

func (r *PaneRepository) HasDefaultsApplied(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID) (bool, error) {
	query := `SELECT EXISTS (
		SELECT 1 FROM pane_defaults_applied
		WHERE account_id = $1 AND scope_type = $2 AND scope_id = $3)`

	var applied bool
	if err := r.db.Pool.QueryRow(ctx, query, accountID, scopeType, scopeID).Scan(&applied); err != nil {
		return false, fmt.Errorf("failed to check pane defaults trace: %w", err)
	}
	return applied, nil
}

// ApplyDefaults inserts the trace and the panes in one transaction. The trace
// primary key arbitrates concurrent callers: a concurrent INSERT of the same
// key blocks until the winner commits, then affects zero rows and returns
// false without touching panes.
func (r *PaneRepository) ApplyDefaults(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID, panes []*domain.Pane) (bool, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to begin pane defaults transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO pane_defaults_applied (account_id, scope_type, scope_id)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, accountID, scopeType, scopeID)
	if err != nil {
		return false, fmt.Errorf("failed to record pane defaults trace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	for _, pane := range panes {
		config, err := json.Marshal(pane.Config)
		if err != nil {
			return false, fmt.Errorf("failed to marshal pane config: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO panes (id, account_id, scope_type, scope_id, name, config, width, position, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			pane.ID, pane.AccountID, pane.ScopeType, pane.ScopeID, pane.Name, config,
			pane.Width, pane.Position, pane.CreatedAt, pane.UpdatedAt,
		); err != nil {
			return false, fmt.Errorf("failed to create default pane: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("failed to commit pane defaults: %w", err)
	}
	return true, nil
}

// getOwned returns a pane only when it belongs to accountID.
func (r *PaneRepository) getOwned(ctx context.Context, id uuid.UUID, accountID uuid.UUID) (*domain.Pane, error) {
	query := `SELECT ` + paneColumns + ` FROM panes WHERE id = $1 AND account_id = $2`

	pane, err := scanPane(r.db.Pool.QueryRow(ctx, query, id, accountID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get pane: %w", err)
	}
	return pane, nil
}
