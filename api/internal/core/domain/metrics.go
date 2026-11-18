package domain

// BusinessCounts is a point-in-time snapshot of the platform size, read by the
// metrics collector. Every field is an aggregate: nothing in it identifies an
// account, tenant, trigger or session.
type BusinessCounts struct {
	// AccountsByPlan counts the accounts not pending deletion, per plan tier.
	// Every known tier is present, with 0 when it has no account.
	AccountsByPlan map[PlanTier]int64
	// AccountsPendingDeletion counts accounts whose deletion was requested and
	// whose data is not purged yet.
	AccountsPendingDeletion int64
	// TriggersByVisibility counts triggers per visibility, every visibility
	// present.
	TriggersByVisibility map[TriggerVisibility]int64
	Triggers             int64
	Groups               int64
	Tenants              int64
	TenantMembers        int64
	// InvitationsPending counts tenant and trigger invitations neither used nor
	// expired.
	InvitationsPending int64
	APIKeys            int64
	// ActiveSessions counts the live refresh tokens: not expired, not revoked
	// and not rotated away. One per signed-in session.
	ActiveSessions int64
	// EventsLast24h is the number of events of the last 24 hours, read from the
	// events_hourly continuous aggregate.
	EventsLast24h int64
}
