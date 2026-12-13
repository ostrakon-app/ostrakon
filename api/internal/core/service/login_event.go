package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

const (
	// LoginHistoryDefaultLimit is the page size used when the caller omits limit.
	LoginHistoryDefaultLimit = 20
	// LoginHistoryMaxLimit caps the page size a caller can request.
	LoginHistoryMaxLimit = 100
	// LoginEventRetention is how many events are kept per account. Older events
	// are pruned on write, which bounds the table without a background job.
	LoginEventRetention = 100
)

// LoginEventService records and lists an account's authentication audit log.
type LoginEventService struct {
	repo port.LoginEventRepository
}

// NewLoginEventService creates a new LoginEventService.
func NewLoginEventService(repo port.LoginEventRepository) *LoginEventService {
	return &LoginEventService{repo: repo}
}

// Record appends an event and prunes the account history to the retention cap.
// Callers treat failures as non-fatal: an audit write must never block or fail
// an authentication flow.
func (s *LoginEventService) Record(
	ctx context.Context,
	accountID uuid.UUID,
	eventType domain.LoginEventType,
	success bool,
	client domain.ClientInfo,
) error {
	return s.RecordWithMetadata(ctx, accountID, eventType, success, client, nil)
}

// RecordWithMetadata is Record with event details, e.g. {"provider": "<id>"}
// for OIDC events.
func (s *LoginEventService) RecordWithMetadata(
	ctx context.Context,
	accountID uuid.UUID,
	eventType domain.LoginEventType,
	success bool,
	client domain.ClientInfo,
	metadata map[string]string,
) error {
	event := domain.NewLoginEvent(accountID, eventType, success, client).WithMetadata(metadata)
	if err := s.repo.Create(ctx, event); err != nil {
		return fmt.Errorf("loginEvent.Record: %w", err)
	}
	if _, err := s.repo.PruneByAccountID(ctx, accountID, LoginEventRetention); err != nil {
		return fmt.Errorf("loginEvent.Record: prune: %w", err)
	}
	return nil
}

// LoginHistoryPage is one page of an account's login history.
type LoginHistoryPage struct {
	Events     []*domain.LoginEvent
	NextCursor *domain.LoginEventCursor
	HasMore    bool
}

// List returns events newest first. A nil cursor starts from the newest event.
func (s *LoginEventService) List(ctx context.Context, accountID uuid.UUID, limit int, cursor *domain.LoginEventCursor) (*LoginHistoryPage, error) {
	if limit <= 0 {
		limit = LoginHistoryDefaultLimit
	}
	if limit > LoginHistoryMaxLimit {
		limit = LoginHistoryMaxLimit
	}

	// Fetch one extra row to detect whether another page exists.
	events, err := s.repo.ListByAccountID(ctx, accountID, limit+1, cursor)
	if err != nil {
		return nil, fmt.Errorf("loginEvent.List: %w", err)
	}

	page := &LoginHistoryPage{Events: events}
	if page.Events == nil {
		page.Events = []*domain.LoginEvent{}
	}
	if len(page.Events) > limit {
		page.Events = page.Events[:limit]
		page.HasMore = true
		last := page.Events[len(page.Events)-1]
		page.NextCursor = &domain.LoginEventCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}
