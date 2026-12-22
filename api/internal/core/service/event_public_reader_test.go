package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// publicReaderFixture is an EventService wired like production (with an
// AuthorizationService) around one public trigger holding events that carry
// server-generated metadata.
type publicReaderFixture struct {
	*authzFixture
	svc     *EventService
	events  *mock.MockEventRepository
	owner   uuid.UUID
	trigger *domain.Trigger
}

func newPublicReaderFixture(t *testing.T) *publicReaderFixture {
	t.Helper()
	f := &publicReaderFixture{authzFixture: newAuthzFixture(), events: mock.NewMockEventRepository(), owner: uuid.New()}
	f.svc = NewEventService(nil, f.triggers, mock.NewMockAccountRepository(), f.events, nil).WithAuthorizationService(f.authz)
	f.trigger = f.seed(t, factory.PublicTrigger(f.owner))
	f.events.EventsResult = &port.EventsResult{
		TriggerID: f.trigger.ID,
		Events: []*domain.Event{factory.NewEventBuilder().WithTriggerID(f.trigger.ID).
			WithMetadata(json.RawMessage(eventMetadataWithSystemKeys)).Build()},
	}
	f.events.MetadataSchema = []port.MetadataField{{Key: "_source_ip", Type: "string"}, {Key: "page", Type: "string"}}
	f.events.MetadataTotal = 1
	return f
}

// readers are the callers that keep seeing server-generated metadata, plus the
// one that must not (stranger: access from public visibility alone).
type publicReader struct {
	name    string
	account uuid.UUID
	system  bool // sees _* keys
}

func (f *publicReaderFixture) readers(t *testing.T) []publicReader {
	t.Helper()
	grantee := uuid.New()
	require.NoError(t, f.access.Grant(context.Background(), factory.ValidTriggerAccess(f.trigger.ID, grantee, f.owner, []string{domain.PermissionStats})))
	return []publicReader{
		{"stranger", uuid.New(), false},
		{"owner", f.owner, true},
		{"grantee", grantee, true},
	}
}

func TestEventService_PublicOnlyReader_EventsAreStripped(t *testing.T) {
	f := newPublicReaderFixture(t)
	for _, r := range f.readers(t) {
		t.Run(r.name, func(t *testing.T) {
			res, err := f.svc.GetEvents(context.Background(), r.account, f.trigger.ID, "now-1h", "now", nil, "desc", 10, nil)
			require.NoError(t, err)
			require.Len(t, res.Events, 1)
			meta := unmarshalMetadata(t, res.Events[0].Metadata)
			assert.Equal(t, "/home", meta["page"])
			if r.system {
				assert.Equal(t, "203.0.113.7", meta["_source_ip"])
			} else {
				assert.NotContains(t, meta, "_source_ip")
				assert.NotContains(t, meta, "_geo_city")
			}
		})
	}
	// The repository-owned result is never mutated.
	assert.Equal(t, "203.0.113.7", unmarshalMetadata(t, f.events.EventsResult.Events[0].Metadata)["_source_ip"])
}

func TestEventService_PublicOnlyReader_ExportIsStripped(t *testing.T) {
	f := newPublicReaderFixture(t)
	for _, r := range f.readers(t) {
		t.Run(r.name, func(t *testing.T) {
			export, err := f.svc.PrepareEventsExport(context.Background(), r.account, f.trigger.ID, "now-1h", "now", nil)
			require.NoError(t, err)
			var got []map[string]interface{}
			require.NoError(t, export.Stream(context.Background(), func(e *domain.Event) error {
				got = append(got, unmarshalMetadata(t, e.Metadata))
				return nil
			}))
			require.Len(t, got, 1)
			assert.Equal(t, r.system, got[0]["_source_ip"] != nil)
		})
	}
}

func TestEventService_PublicOnlyReader_SchemaHidesSystemFields(t *testing.T) {
	f := newPublicReaderFixture(t)
	for _, r := range f.readers(t) {
		t.Run(r.name, func(t *testing.T) {
			fields, _, _, err := f.svc.GetMetadataSchema(context.Background(), r.account, f.trigger.ID)
			require.NoError(t, err)
			keys := []string{}
			for _, fl := range fields {
				keys = append(keys, fl.Key)
			}
			if r.system {
				assert.Contains(t, keys, "_source_ip")
			} else {
				assert.Equal(t, []string{"page"}, keys)
			}
		})
	}
}

func TestEventService_PublicOnlyReader_FacetsRefuseSystemField(t *testing.T) {
	f := newPublicReaderFixture(t)
	for _, r := range f.readers(t) {
		t.Run(r.name, func(t *testing.T) {
			_, err := f.svc.GetMetadataFacets(context.Background(), r.account, f.trigger.ID, "_source_ip", "now-1h", "now", nil, nil)
			if r.system {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrInvalidFacetField)
			}
			_, err = f.svc.GetMetadataFacets(context.Background(), r.account, f.trigger.ID, "page", "now-1h", "now", map[string]interface{}{"_source_ip": "203.0.113.7"}, nil)
			if r.system {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrReservedMetadataFilter)
			}
		})
	}
}

func TestEventService_PublicOnlyReader_FilterOnSystemKeyRefused(t *testing.T) {
	f := newPublicReaderFixture(t)
	ctx := context.Background()
	filter := map[string]interface{}{"_source_ip": "203.0.113.7"}
	for _, r := range f.readers(t) {
		t.Run(r.name, func(t *testing.T) {
			calls := map[string]error{}
			_, calls["events"] = f.svc.GetEvents(ctx, r.account, f.trigger.ID, "now-1h", "now", filter, "desc", 10, nil)
			_, calls["export"] = f.svc.PrepareEventsExport(ctx, r.account, f.trigger.ID, "now-1h", "now", filter)
			_, calls["stats"] = f.svc.GetStats(ctx, r.account, f.trigger.ID, "now-1h", "now", "1h", "", filter)
			_, calls["geo"] = f.svc.GetGeo(ctx, r.account, f.trigger.ID, "now-1h", "now", filter)
			for route, err := range calls {
				if r.system {
					assert.NoError(t, err, route)
				} else {
					assert.ErrorIs(t, err, ErrReservedMetadataFilter, route)
				}
			}
			// A user metadata filter stays allowed for everyone.
			_, err := f.svc.GetEvents(ctx, r.account, f.trigger.ID, "now-1h", "now", map[string]interface{}{"page": "/home"}, "desc", 10, nil)
			assert.NoError(t, err)
		})
	}
}

func TestEventService_PublicOnlyReader_TenantMemberAndKeyOfOwnerUnchanged(t *testing.T) {
	f := newPublicReaderFixture(t)
	ctx := context.Background()
	tenantID, member := uuid.New(), uuid.New()
	trigger := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).AsPublic().Build())
	require.NoError(t, f.members.Create(ctx, factory.ValidTenantMember(tenantID, member, domain.TenantRoleViewer)))
	f.events.EventsResult = &port.EventsResult{TriggerID: trigger.ID, Events: []*domain.Event{
		factory.NewEventBuilder().WithTriggerID(trigger.ID).WithMetadata(json.RawMessage(eventMetadataWithSystemKeys)).Build()}}

	res, err := f.svc.GetEvents(ctx, member, trigger.ID, "now-1h", "now", map[string]interface{}{"_source_ip": "203.0.113.7"}, "desc", 10, nil)
	require.NoError(t, err)
	assert.Contains(t, unmarshalMetadata(t, res.Events[0].Metadata), "_source_ip")

	// An API key resolves to its account: the owner's key scoped on the trigger is not public-only.
	key := keySubject(f.owner, domain.BuildScope(string(domain.ResourceTrigger), string(domain.ActionStats), f.trigger.ID.String()))
	assert.False(t, f.authz.IsPublicOnlyAccess(ctx, key, f.trigger, domain.ActionStats))
	assert.True(t, f.authz.IsPublicOnlyAccess(ctx, accountSubject(uuid.New()), f.trigger, domain.ActionStats))
	assert.False(t, f.authz.IsPublicOnlyAccess(ctx, accountSubject(uuid.New()), factory.ValidTrigger(uuid.New()), domain.ActionStats), "denied is not public-only")
}
