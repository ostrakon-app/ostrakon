package service

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/core/domain"
)

const (
	// Default panes use the builder defaults.
	defaultPaneRange    = domain.PaneRange24h
	defaultPaneInterval = domain.PaneInterval1h

	// defaultPaneFieldCount is the number of metadata fields the default panes use.
	defaultPaneFieldCount = 2
	// defaultPaneGroupTriggers caps the group triggers whose schema is read.
	defaultPaneGroupTriggers = 10

	paneCountryDimension = "@country"
	paneHourDimension    = "hour"
)

// ensureDefaultPanes applies the default Overview panes once per
// (account, scope). The caller has already authorized the scope. A trace row
// remembers the application, so deleting every pane never brings them back.
func (s *PaneService) ensureDefaultPanes(ctx context.Context, accountID uuid.UUID, scopeType domain.PaneScopeType, scopeID uuid.UUID) error {
	if s.eventRepo == nil || s.triggerRepo == nil {
		return nil
	}

	applied, err := s.paneRepo.HasDefaultsApplied(ctx, accountID, string(scopeType), scopeID)
	if err != nil {
		return fmt.Errorf("pane.ensureDefaultPanes: %w", err)
	}
	if applied {
		return nil
	}

	fields, err := s.defaultPaneFields(ctx, scopeType, scopeID)
	if err != nil {
		// Apply nothing and write no trace: the trace is once-only, so a partial
		// set (map + punch card without the field panes) would never be completed.
		// The next successful list applies the whole set.
		slog.Warn("default panes skipped, schema computation failed",
			"scope_type", string(scopeType), "scope_id", scopeID, "account_id", accountID, "error", err)
		return nil
	}

	// Lost races are fine: ApplyDefaults inserts nothing when the trace exists.
	// The defaults are an optional enrichment of a read: a failed write (rolled
	// back as a whole, trace included) is logged and retried by the next list.
	if _, err := s.paneRepo.ApplyDefaults(ctx, accountID, string(scopeType), scopeID, buildDefaultPanes(accountID, scopeType, scopeID, fields)); err != nil {
		slog.Warn("default panes skipped, apply failed",
			"scope_type", string(scopeType), "scope_id", scopeID, "account_id", accountID, "error", err)
	}
	return nil
}

// buildDefaultPanes returns the default panes in display order: the country
// map, the punch card, then a bars pane on the first field and a heatmap on
// the first two. All are pinned. created_at is spaced so the order is stable.
func buildDefaultPanes(accountID uuid.UUID, scopeType domain.PaneScopeType, scopeID uuid.UUID, fields []string) []*domain.Pane {
	type spec struct {
		name   string
		config domain.PaneConfig
	}
	specs := []spec{
		{"Events by country", domain.PaneConfig{Viz: domain.PaneVizMap, Dimension: paneCountryDimension}},
		{"When it happens", domain.PaneConfig{Viz: domain.PaneVizPunchcard, Dimension: paneHourDimension}},
	}
	if len(fields) >= 1 {
		specs = append(specs, spec{"Events by " + fields[0], domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: fields[0]}})
	}
	if len(fields) >= 2 {
		specs = append(specs, spec{fields[0] + " × " + fields[1], domain.PaneConfig{Viz: domain.PaneVizHeatmap, Dimension: fields[0], Cross: fields[1]}})
	}

	base := time.Now()
	panes := make([]*domain.Pane, 0, len(specs))
	for i, sp := range specs {
		sp.config.Range = defaultPaneRange
		sp.config.Interval = defaultPaneInterval
		pane := domain.NewPane(accountID, scopeType, scopeID, truncatePaneName(sp.name), sp.config, true)
		pane.CreatedAt = base.Add(time.Duration(i) * time.Millisecond)
		pane.UpdatedAt = pane.CreatedAt
		panes = append(panes, pane)
	}
	return panes
}

// truncatePaneName keeps a generated name within the pane name limit.
func truncatePaneName(name string) string {
	runes := []rune(name)
	if len(runes) > domain.PaneMaxNameLen {
		return string(runes[:domain.PaneMaxNameLen])
	}
	return name
}

// defaultPaneFields returns up to defaultPaneFieldCount user metadata keys of
// the scope. A trigger's schema is the existing metadata schema (sample of its
// 1000 latest events, alphabetical, no frequency available); a group ranks keys
// by how many of its triggers (first defaultPaneGroupTriggers) carry them.
// "_"-prefixed server keys and non-scalar types are skipped.
func (s *PaneService) defaultPaneFields(ctx context.Context, scopeType domain.PaneScopeType, scopeID uuid.UUID) ([]string, error) {
	triggerIDs := []uuid.UUID{scopeID}
	if scopeType == domain.PaneScopeGroup {
		group, err := s.groupRepo.GetByID(ctx, scopeID)
		if err != nil {
			return nil, fmt.Errorf("get group: %w", err)
		}
		if group == nil {
			return nil, nil
		}
		triggers, err := s.triggerRepo.GetByOwnerAndGroup(ctx, string(group.OwnerType), group.OwnerID, group.ID)
		if err != nil {
			return nil, fmt.Errorf("list group triggers: %w", err)
		}
		triggerIDs = triggerIDs[:0]
		for _, trigger := range triggers {
			if len(triggerIDs) == defaultPaneGroupTriggers {
				break
			}
			triggerIDs = append(triggerIDs, trigger.ID)
		}
	}

	counts := map[string]int{}
	for _, triggerID := range triggerIDs {
		schema, _, err := s.eventRepo.GetMetadataSchema(ctx, triggerID)
		if err != nil {
			return nil, fmt.Errorf("get metadata schema: %w", err)
		}
		for _, field := range schema {
			if domain.IsSystemMetadataKey(field.Key) || !isDefaultPaneFieldType(field.Type) {
				continue
			}
			counts[field.Key]++
		}
	}

	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > defaultPaneFieldCount {
		keys = keys[:defaultPaneFieldCount]
	}
	return keys, nil
}

func isDefaultPaneFieldType(fieldType string) bool {
	switch fieldType {
	case "string", "number", "boolean":
		return true
	default:
		return false
	}
}
