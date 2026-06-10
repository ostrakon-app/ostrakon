package sse

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/core/domain"
)

// LocalPublisher publishes events directly to the local SSE Manager
// Used as a fallback when Redis is unavailable
type LocalPublisher struct {
	manager    *Manager
	bufferPool sync.Pool
}

// NewLocalPublisher creates a new local publisher
func NewLocalPublisher(manager *Manager) *LocalPublisher {
	return &LocalPublisher{
		manager: manager,
		bufferPool: sync.Pool{
			New: func() interface{} {
				return new(bytes.Buffer)
			},
		},
	}
}

// PublishEvent publishes a single event locally
func (p *LocalPublisher) PublishEvent(ctx context.Context, event *domain.Event) error {
	msg, err := p.serializeEvent(event)
	if err != nil {
		return err
	}

	p.manager.Distribute(event.TriggerID, msg)
	return nil
}

// PublishBatch publishes multiple events individually
func (p *LocalPublisher) PublishBatch(ctx context.Context, events []*domain.Event) error {
	if len(events) == 0 {
		return nil
	}

	for _, event := range events {
		msg, err := p.serializeEvent(event)
		if err != nil {
			slog.Error("failed to serialize event for local broadcast", "error", err)
			continue
		}
		p.manager.Distribute(event.TriggerID, msg)
	}

	slog.Debug("published event batch locally", "count", len(events))
	return nil
}

// PublishBatchAggregated publishes one aggregated message per trigger
func (p *LocalPublisher) PublishBatchAggregated(ctx context.Context, events []*domain.Event) error {
	if len(events) == 0 {
		return nil
	}

	// Group events by triggerID
	byTrigger := make(map[uuid.UUID][]*domain.Event)
	for _, e := range events {
		byTrigger[e.TriggerID] = append(byTrigger[e.TriggerID], e)
	}

	for triggerID, triggerEvents := range byTrigger {
		// Find the latest timestamp
		latestTime := triggerEvents[0].Time
		for _, e := range triggerEvents {
			if e.Time.After(latestTime) {
				latestTime = e.Time
			}
		}

		// Derive source from the first event's SourceAccountID and SourceAuthType
		var source *domain.EventSource
		if triggerEvents[0].SourceAccountID != nil {
			source = &domain.EventSource{
				Type:      domain.SourceTypeAuthenticated,
				AccountID: triggerEvents[0].SourceAccountID,
				AuthType:  triggerEvents[0].SourceAuthType,
			}
		} else {
			source = &domain.EventSource{
				Type: domain.SourceTypePublic,
			}
		}

		// Create aggregated message
		msg := domain.NewBatchBroadcastMessage(triggerID, len(triggerEvents), latestTime, source)

		buf := p.bufferPool.Get().(*bytes.Buffer)
		buf.Reset()

		encoder := json.NewEncoder(buf)
		if err := encoder.Encode(msg); err != nil {
			p.bufferPool.Put(buf)
			slog.Error("failed to serialize batch broadcast message", "error", err)
			continue
		}

		msgBytes := make([]byte, buf.Len())
		copy(msgBytes, buf.Bytes())
		p.bufferPool.Put(buf)

		p.manager.Distribute(triggerID, msgBytes)
	}

	slog.Debug("published aggregated batch locally", "events", len(events), "triggers", len(byTrigger))
	return nil
}

func (p *LocalPublisher) serializeEvent(event *domain.Event) ([]byte, error) {
	buf := p.bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer p.bufferPool.Put(buf)

	msg := domain.NewBroadcastMessage(event)

	encoder := json.NewEncoder(buf)
	if err := encoder.Encode(msg); err != nil {
		return nil, err
	}

	// Return a copy since buf will be reused
	result := make([]byte, buf.Len())
	copy(result, buf.Bytes())
	return result, nil
}
