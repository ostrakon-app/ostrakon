package sse

import (
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// batchGroupKey identifies one source inside an aggregated flush: the trigger
// plus the account, auth type and web tab that fired the events. Public events leave
// accountID empty and hasAccount false.
type batchGroupKey struct {
	triggerID  uuid.UUID
	accountID  uuid.UUID
	authType   domain.AuthType
	clientID   string
	hasAccount bool
}

// buildBatchBroadcasts groups a flush by trigger and source and returns one
// batch_event message per group. Aggregating only on trigger used to let the
// first event decide the source of the whole batch, so a public event arriving
// first marked the user's own events as public and they were counted twice.
func buildBatchBroadcasts(events []*domain.Event) []*domain.BatchBroadcastMessage {
	type group struct {
		count  int
		latest time.Time
	}

	groups := make(map[batchGroupKey]*group)
	for _, e := range events {
		key := batchGroupKey{triggerID: e.TriggerID}
		if e.SourceAccountID != nil {
			key.accountID = *e.SourceAccountID
			key.authType = e.SourceAuthType
			key.clientID = e.SourceClientID
			key.hasAccount = true
		}

		g, ok := groups[key]
		if !ok {
			g = &group{latest: e.Time}
			groups[key] = g
		}
		g.count++
		if e.Time.After(g.latest) {
			g.latest = e.Time
		}
	}

	keys := make([]batchGroupKey, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	// Deterministic order for tests and stable logs: trigger, public first,
	// then account, then auth type.
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.triggerID != b.triggerID {
			return a.triggerID.String() < b.triggerID.String()
		}
		if a.hasAccount != b.hasAccount {
			return !a.hasAccount
		}
		if a.hasAccount {
			if a.accountID != b.accountID {
				return a.accountID.String() < b.accountID.String()
			}
			if a.authType != b.authType {
				return a.authType < b.authType
			}
			return a.clientID < b.clientID
		}
		return false
	})

	messages := make([]*domain.BatchBroadcastMessage, 0, len(keys))
	for _, key := range keys {
		var source *domain.EventSource
		if key.hasAccount {
			accountID := key.accountID
			source = &domain.EventSource{
				Type:      domain.SourceTypeAuthenticated,
				AccountID: &accountID,
				AuthType:  key.authType,
				ClientID:  key.clientID,
			}
		} else {
			source = &domain.EventSource{Type: domain.SourceTypePublic}
		}
		messages = append(messages, domain.NewBatchBroadcastMessage(key.triggerID, groups[key].count, groups[key].latest, source))
	}

	return messages
}
