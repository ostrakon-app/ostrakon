package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// loginEventColumns selects the inet column as text so it scans into a Go string.
const loginEventColumns = `id, account_id, event_type, success, COALESCE(host(ip), ''), user_agent, metadata, created_at`

// LoginEventRepository implements port.LoginEventRepository.
type LoginEventRepository struct {
	db *DB
}

// NewLoginEventRepository creates a new login event repository.
func NewLoginEventRepository(db *DB) *LoginEventRepository {
	return &LoginEventRepository{db: db}
}

func scanLoginEvent(row interface{ Scan(...any) error }) (*domain.LoginEvent, error) {
	var event domain.LoginEvent
	var metadata []byte
	err := row.Scan(
		&event.ID,
		&event.AccountID,
		&event.EventType,
		&event.Success,
		&event.IP,
		&event.UserAgent,
		&metadata,
		&event.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if metadata != nil {
		if err := json.Unmarshal(metadata, &event.Metadata); err != nil {
			return nil, fmt.Errorf("failed to decode login event metadata: %w", err)
		}
	}
	return &event, nil
}

func (r *LoginEventRepository) Create(ctx context.Context, event *domain.LoginEvent) error {
	query := `
		INSERT INTO login_events (id, account_id, event_type, success, ip, user_agent, metadata, created_at)
		VALUES ($1, $2, $3, $4, NULLIF($5::text, '')::inet, $6, $7, $8)
	`
	// NULL when empty, so events without details stay as they were.
	var metadata []byte
	if len(event.Metadata) > 0 {
		var err error
		if metadata, err = json.Marshal(event.Metadata); err != nil {
			return fmt.Errorf("failed to encode login event metadata: %w", err)
		}
	}
	_, err := r.db.Pool.Exec(ctx, query,
		event.ID,
		event.AccountID,
		event.EventType,
		event.Success,
		event.IP,
		event.UserAgent,
		metadata,
		event.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create login event: %w", err)
	}
	return nil
}

func (r *LoginEventRepository) ListByAccountID(ctx context.Context, accountID uuid.UUID, limit int, cursor *domain.LoginEventCursor) ([]*domain.LoginEvent, error) {
	query := `SELECT ` + loginEventColumns + ` FROM login_events WHERE account_id = $1`
	args := []any{accountID}
	if cursor != nil {
		// Keyset on (created_at, id) so events sharing a timestamp are not lost.
		query += ` AND (created_at, id) < ($2, $3)`
		args = append(args, cursor.CreatedAt, cursor.ID)
	}
	query += fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, len(args)+1)
	args = append(args, limit)

	rows, err := r.db.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query login events: %w", err)
	}
	defer rows.Close()

	var events []*domain.LoginEvent
	for rows.Next() {
		event, err := scanLoginEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan login event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating login events: %w", err)
	}
	return events, nil
}

func (r *LoginEventRepository) PruneByAccountID(ctx context.Context, accountID uuid.UUID, keep int) (int64, error) {
	query := `
		DELETE FROM login_events
		WHERE account_id = $1
		  AND id NOT IN (
		      SELECT id FROM login_events
		      WHERE account_id = $1
		      ORDER BY created_at DESC, id DESC
		      LIMIT $2
		  )
	`
	result, err := r.db.Pool.Exec(ctx, query, accountID, keep)
	if err != nil {
		return 0, fmt.Errorf("failed to prune login events: %w", err)
	}
	return result.RowsAffected(), nil
}
