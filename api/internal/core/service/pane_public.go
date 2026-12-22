package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// ErrPublicPaneMap rejects the data of a map pane: the map reads the geo endpoint
// of its trigger, not a breakdown.
var ErrPublicPaneMap = errors.New("a map pane has no breakdown, read the geo endpoint of its trigger")

// DefaultPublicPaneWindow is the window of a pane that follows the page range, when
// the visitor passes none.
const DefaultPublicPaneWindow = "now-24h"

// PublicPaneService serves the panes a trigger manager made public to anonymous
// visitors of a public trigger. A visitor never chooses an axis, a measure or a
// filter: the breakdown is computed from the stored config.
type PublicPaneService struct {
	paneRepo  port.PaneRepository
	triggers  port.TriggerRepository
	breakdown *ScopedMetadataService
	authz     *AuthorizationService
	public    publicStatsLimiter
}

// NewPublicPaneService creates a PublicPaneService.
func NewPublicPaneService(paneRepo port.PaneRepository, triggers port.TriggerRepository, breakdown *ScopedMetadataService, authz *AuthorizationService) *PublicPaneService {
	return &PublicPaneService{paneRepo: paneRepo, triggers: triggers, breakdown: breakdown, authz: authz}
}

// ListByTrigger returns the public panes of a public trigger in display order.
// A private or unknown trigger is ErrTriggerNotFound.
//
// A pane whose owner no longer has the manage right on the trigger is left out.
// This is checked at read time and nothing is written: the pane shows again if the
// right is given back.
func (s *PublicPaneService) ListByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.Pane, error) {
	trigger, err := s.triggers.GetPublicByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("pane.public.ListByTrigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}
	panes, err := s.paneRepo.ListPublicByTrigger(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("pane.public.ListByTrigger: %w", err)
	}
	// A config stored around the checks of PaneService.Update (concurrent PATCHes)
	// must not be published: skip it rather than list a server-generated key.
	safe := make([]*domain.Pane, 0, len(panes))
	manages := make(map[uuid.UUID]bool)
	for _, pane := range panes {
		if validatePublicPane(pane.Config) != nil {
			continue
		}
		can, seen := manages[pane.AccountID]
		if !seen {
			can, err = canManageTrigger(ctx, s.authz, pane.AccountID, trigger)
			if err != nil {
				return nil, fmt.Errorf("pane.public.ListByTrigger: %w", err)
			}
			manages[pane.AccountID] = can
		}
		if can {
			safe = append(safe, pane)
		}
	}
	return safe, nil
}

// GetData returns the breakdown of a public pane of a public trigger, read as an
// anonymous visitor (no filter on, and no axis or measure key of, server-generated
// metadata). A pane that is private, a trigger that is private, a pane whose owner
// no longer has the manage right on the trigger (see ListByTrigger), or an unknown
// id is ErrPaneNotFound, without telling which.
//
// The window is the pane range when it has one, otherwise from and to (default: the
// last 24 hours); either way it is clamped to the last MaxScopedMetadataLookback
// (30 days): its length, and its age (from moves up to now-30d, a window that ends
// before that is ErrInvalidTimeRange). tz is the
// time zone of the hour and weekday axes. clientKey identifies the visitor (its IP)
// for the concurrency caps MaxConcurrentPublicStatsPerClient and
// MaxConcurrentPublicStats.
func (s *PublicPaneService) GetData(ctx context.Context, clientKey string, paneID uuid.UUID, from, to, tz string) (*ScopedBreakdown, error) {
	if !s.public.acquire(clientKey) {
		return nil, ErrTooManyScopedMetadata
	}
	defer s.public.release(clientKey)

	ctx, cancel := context.WithTimeout(ctx, ScopedMetadataTimeout)
	defer cancel()

	pane, err := s.paneRepo.Get(ctx, paneID)
	if err != nil {
		return nil, publicPaneError("pane.public.GetData", err)
	}
	if pane == nil || !pane.Public || pane.ScopeType != domain.PaneScopeTrigger {
		return nil, ErrPaneNotFound
	}
	trigger, err := s.triggers.GetPublicByID(ctx, pane.ScopeID)
	if err != nil {
		return nil, publicPaneError("pane.public.GetData", err)
	}
	if trigger == nil {
		return nil, ErrPaneNotFound
	}
	can, err := canManageTrigger(ctx, s.authz, pane.AccountID, trigger)
	if err != nil {
		return nil, publicPaneError("pane.public.GetData", err)
	}
	if !can {
		return nil, ErrPaneNotFound
	}

	config := pane.Config
	if config.Viz == domain.PaneVizMap {
		return nil, ErrPublicPaneMap
	}
	// Stored before or around the checks of PaneService.Update: never trust it.
	if err := validatePublicPane(config); err != nil {
		return nil, err
	}

	now := time.Now()
	if config.Range != domain.PaneRangeFollowPage {
		from, to = "now-"+string(config.Range), "now"
	} else if from == "" {
		from = DefaultPublicPaneWindow
	}
	plan, err := newBreakdownPlan(config.Dimension, config.Cross, tz, config.Measure, from, to, nil)
	if err != nil {
		return nil, err
	}
	if err := plan.clampToRecent(now); err != nil {
		return nil, err
	}
	return s.breakdown.runBreakdown(ctx, plan, []uuid.UUID{trigger.ID}, config.Filters, []uuid.UUID{}, false)
}

func publicPaneError(op string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrScopedMetadataTimeout
	}
	return fmt.Errorf("%s: %w", op, err)
}
