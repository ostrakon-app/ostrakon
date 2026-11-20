package sse

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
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

// PublishBatchAggregated publishes one aggregated message per trigger and source
func (p *LocalPublisher) PublishBatchAggregated(ctx context.Context, events []*domain.Event) error {
	if len(events) == 0 {
		return nil
	}

	// Group events by trigger and source so a mixed flush (public + authenticated)
	// is not attributed to the first event's source.
	messages := buildBatchBroadcasts(events)

	for _, msg := range messages {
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

		p.manager.Distribute(msg.TriggerID, msgBytes)
	}

	slog.Debug("published aggregated batch locally", "events", len(events), "messages", len(messages))

	// Individual events go to the per-event streams of this instance only, and
	// are serialized only for triggers one of them follows.
	for _, event := range events {
		if !p.manager.HasEventSubscribers(event.TriggerID) {
			continue
		}
		msg, err := p.serializeEvent(event)
		if err != nil {
			slog.Error("failed to serialize event for local per-event stream", "error", err)
			continue
		}
		p.manager.DistributeEvent(event.TriggerID, msg)
	}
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
