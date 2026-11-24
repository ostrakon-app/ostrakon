package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lib/pq"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// TriggerInvitationRepository implements port.TriggerInvitationRepository
type TriggerInvitationRepository struct {
	db *DB
}

// NewTriggerInvitationRepository creates a new trigger invitation repository
func NewTriggerInvitationRepository(db *DB) *TriggerInvitationRepository {
	return &TriggerInvitationRepository{db: db}
}

// Create creates a new invitation
func (r *TriggerInvitationRepository) Create(ctx context.Context, invitation *domain.TriggerInvitation) error {
	query := `
		INSERT INTO trigger_invitations (id, trigger_id, token, permissions, created_by, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err := r.db.Pool.Exec(ctx, query,
		invitation.ID,
		invitation.TriggerID,
		invitation.Token,
		pq.Array(invitation.Permissions),
		invitation.CreatedBy,
		invitation.ExpiresAt,
		invitation.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create invitation: %w", err)
	}

	return nil
}

// GetByToken returns an invitation by its token
func (r *TriggerInvitationRepository) GetByToken(ctx context.Context, token string) (*domain.TriggerInvitation, error) {
	query := `
		SELECT id, trigger_id, token, permissions, created_by, expires_at, used_by, used_at, created_at
		FROM trigger_invitations
		WHERE token = $1
	`

	var invitation domain.TriggerInvitation
	var permissions []string

	err := r.db.Pool.QueryRow(ctx, query, token).Scan(
		&invitation.ID,
		&invitation.TriggerID,
		&invitation.Token,
		&permissions,
		&invitation.CreatedBy,
		&invitation.ExpiresAt,
		&invitation.UsedBy,
		&invitation.UsedAt,
		&invitation.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get invitation by token: %w", err)
	}

	invitation.Permissions = permissions
	return &invitation, nil
}

// GetByTrigger returns all invitations for a trigger
func (r *TriggerInvitationRepository) GetByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.TriggerInvitation, error) {
	query := `
		SELECT id, trigger_id, token, permissions, created_by, expires_at, used_by, used_at, created_at
		FROM trigger_invitations
		WHERE trigger_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.Pool.Query(ctx, query, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get invitations by trigger: %w", err)
	}
	defer rows.Close()

	var invitations []*domain.TriggerInvitation
	for rows.Next() {
		var invitation domain.TriggerInvitation
		var permissions []string

		if err := rows.Scan(
			&invitation.ID,
			&invitation.TriggerID,
			&invitation.Token,
			&permissions,
			&invitation.CreatedBy,
			&invitation.ExpiresAt,
			&invitation.UsedBy,
			&invitation.UsedAt,
			&invitation.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan invitation: %w", err)
		}

		invitation.Permissions = permissions
		invitations = append(invitations, &invitation)
	}

	return invitations, nil
}

// MarkUsed atomically claims an invitation: the single UPDATE only matches an unused,
// unexpired row, so of N concurrent callers exactly one succeeds.
func (r *TriggerInvitationRepository) MarkUsed(ctx context.Context, id uuid.UUID, usedBy uuid.UUID) error {
	query := `
		UPDATE trigger_invitations
		SET used_by = $2, used_at = $3
		WHERE id = $1 AND used_by IS NULL AND expires_at > $3
	`

	result, err := r.db.Pool.Exec(ctx, query, id, usedBy, time.Now())
	if err != nil {
		return fmt.Errorf("failed to mark invitation as used: %w", err)
	}

	if result.RowsAffected() == 0 {
		return port.ErrInvitationUnavailable
	}

	return nil
}

// Delete deletes an invitation of the given trigger. The trigger scope keeps a
// trigger owner from revoking another trigger's invitation by guessing its ID.
func (r *TriggerInvitationRepository) Delete(ctx context.Context, triggerID, id uuid.UUID) error {
	query := `DELETE FROM trigger_invitations WHERE id = $1 AND trigger_id = $2`

	result, err := r.db.Pool.Exec(ctx, query, id, triggerID)
	if err != nil {
		return fmt.Errorf("failed to delete invitation: %w", err)
	}

	if result.RowsAffected() == 0 {
		return port.ErrInvitationNotFound
	}

	return nil
}

// DeleteExpired removes all expired unused invitations
func (r *TriggerInvitationRepository) DeleteExpired(ctx context.Context) (int64, error) {
	query := `DELETE FROM trigger_invitations WHERE expires_at < NOW() AND used_by IS NULL`

	result, err := r.db.Pool.Exec(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("failed to delete expired invitations: %w", err)
	}

	return result.RowsAffected(), nil
}
