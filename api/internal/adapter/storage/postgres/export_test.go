package postgres

// RawBreakdown returns a repository whose GetScopedBreakdown never reads events_hourly,
// the reference the aggregate path is compared with.
func (r *EventRepository) RawBreakdown() *EventRepository {
	cp := &EventRepository{db: r.db, rawBreakdown: true}
	return cp
}
