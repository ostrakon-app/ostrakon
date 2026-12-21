package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// PaneScopeType represents the kind of entity a pane is attached to.
type PaneScopeType string

const (
	PaneScopeTrigger PaneScopeType = "trigger"
	PaneScopeGroup   PaneScopeType = "group"
)

// ValidatePaneScopeType checks if a scope type value is valid.
func ValidatePaneScopeType(scopeType string) bool {
	switch PaneScopeType(scopeType) {
	case PaneScopeTrigger, PaneScopeGroup:
		return true
	default:
		return false
	}
}

// PaneWidth is the share of the Overview row a pane takes (the row has two columns
// on wide screens; every pane is full width on narrow ones).
type PaneWidth string

const (
	PaneWidthHalf PaneWidth = "half"
	PaneWidthFull PaneWidth = "full"
)

// ValidatePaneWidth checks if a width value is valid.
func ValidatePaneWidth(width string) bool {
	switch PaneWidth(width) {
	case PaneWidthHalf, PaneWidthFull:
		return true
	default:
		return false
	}
}

// PaneViz is the visualization rendered by a pane.
type PaneViz string

const (
	PaneVizHeatmap   PaneViz = "heatmap"
	PaneVizPunchcard PaneViz = "punchcard"
	PaneVizMap       PaneViz = "map"
	PaneVizBars      PaneViz = "bars"
	PaneVizDonut     PaneViz = "donut"
	PaneVizCols      PaneViz = "cols"
	PaneVizLine      PaneViz = "line"
	PaneVizTable     PaneViz = "table"
	PaneVizStack     PaneViz = "stack"
)

// PaneRange is the time window covered by a pane.
type PaneRange string

const (
	// PaneRangeFollowPage is the absent range: the pane reads the range of the page it sits on.
	PaneRangeFollowPage PaneRange = ""
	PaneRange1h         PaneRange = "1h"
	PaneRange6h         PaneRange = "6h"
	PaneRange24h        PaneRange = "24h"
	PaneRange7d         PaneRange = "7d"
	PaneRange30d        PaneRange = "30d"
)

// PaneInterval is the bucket size used by a pane.
type PaneInterval string

const (
	PaneInterval1m  PaneInterval = "1m"
	PaneInterval5m  PaneInterval = "5m"
	PaneInterval30m PaneInterval = "30m"
	PaneInterval1h  PaneInterval = "1h"
	PaneInterval6h  PaneInterval = "6h"
	PaneInterval1d  PaneInterval = "1d"
)

const (
	// PaneMaxConfigBytes caps the serialized size of a pane config.
	PaneMaxConfigBytes = 16 * 1024
	// PaneMaxFiltersDepth caps nesting in the filters object (top-level map = 1).
	PaneMaxFiltersDepth = 3
	// PaneMaxDimensionLen caps the length of dimension and cross field names.
	PaneMaxDimensionLen = 128
	// PaneMaxReorderIDs caps the panes of one reorder request.
	PaneMaxReorderIDs = 100
	// PaneMaxNameLen caps the display name of a pane.
	PaneMaxNameLen = 100
)

var (
	ErrPaneInvalidViz       = errors.New("invalid pane viz")
	ErrPaneInvalidRange     = errors.New("invalid pane range")
	ErrPaneInvalidInterval  = errors.New("invalid pane interval")
	ErrPaneInvalidDimension = errors.New("invalid pane dimension")
	ErrPaneInvalidCross     = errors.New("invalid pane cross")
	ErrPaneInvalidMeasure   = errors.New("invalid pane measure")
	ErrPaneMapSum           = errors.New("a map pane cannot sum a key, it only counts events")
	ErrPaneConfigTooLarge   = errors.New("pane config exceeds size limit")
	ErrPaneFiltersTooDeep   = errors.New("pane filters exceed depth limit")
)

// PaneConfig is the typed configuration of an Explore chart pane.
type PaneConfig struct {
	Viz       PaneViz        `json:"viz" example:"heatmap"`
	Dimension string         `json:"dimension" example:"metadata.hour"`
	Cross     string         `json:"cross,omitempty" example:"metadata.weekday"`
	Filters   map[string]any `json:"filters,omitempty" swaggertype:"object"`
	// Range is an explicit override of the page range; empty means the pane follows the page.
	Range    PaneRange    `json:"range,omitempty" example:"24h"`
	Interval PaneInterval `json:"interval" example:"1h"`
	// Measure is what the figures are: empty or count for the number of events,
	// sum:<metadata key> for the sum of a numeric key (see ParseMeasure).
	Measure string `json:"measure,omitempty" example:"sum:cost_usd"`
}

// Validate checks the config against the allowed enums and bounds.
func (c PaneConfig) Validate() error {
	switch c.Viz {
	case PaneVizHeatmap, PaneVizPunchcard, PaneVizMap, PaneVizBars, PaneVizDonut,
		PaneVizCols, PaneVizLine, PaneVizTable, PaneVizStack:
	default:
		return fmt.Errorf("%w: %q", ErrPaneInvalidViz, c.Viz)
	}

	if c.Dimension == "" {
		return fmt.Errorf("%w: required", ErrPaneInvalidDimension)
	}
	if utf8.RuneCountInString(c.Dimension) > PaneMaxDimensionLen {
		return fmt.Errorf("%w: max %d characters", ErrPaneInvalidDimension, PaneMaxDimensionLen)
	}
	if utf8.RuneCountInString(c.Cross) > PaneMaxDimensionLen {
		return fmt.Errorf("%w: max %d characters", ErrPaneInvalidCross, PaneMaxDimensionLen)
	}

	switch c.Range {
	case PaneRangeFollowPage, PaneRange1h, PaneRange6h, PaneRange24h, PaneRange7d, PaneRange30d:
	default:
		return fmt.Errorf("%w: %q", ErrPaneInvalidRange, c.Range)
	}

	switch c.Interval {
	case PaneInterval1m, PaneInterval5m, PaneInterval30m, PaneInterval1h, PaneInterval6h, PaneInterval1d:
	default:
		return fmt.Errorf("%w: %q", ErrPaneInvalidInterval, c.Interval)
	}

	sumKey, err := ParseMeasure(c.Measure)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrPaneInvalidMeasure, c.Measure)
	}
	if sumKey != "" && c.Viz == PaneVizMap {
		return ErrPaneMapSum
	}

	if depth := jsonDepth(c.Filters); depth > PaneMaxFiltersDepth {
		return fmt.Errorf("%w: max depth %d, got %d", ErrPaneFiltersTooDeep, PaneMaxFiltersDepth, depth)
	}

	raw, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal pane config: %w", err)
	}
	if len(raw) > PaneMaxConfigBytes {
		return fmt.Errorf("%w: max %d bytes, got %d", ErrPaneConfigTooLarge, PaneMaxConfigBytes, len(raw))
	}

	return nil
}

// jsonDepth returns the deepest nesting of maps and slices in v.
// A top-level map has depth 1; a scalar has depth 0.
func jsonDepth(v any) int {
	switch value := v.(type) {
	case map[string]any:
		max := 1
		for _, child := range value {
			if d := jsonDepth(child) + 1; d > max {
				max = d
			}
		}
		return max
	case []any:
		max := 1
		for _, child := range value {
			if d := jsonDepth(child) + 1; d > max {
				max = d
			}
		}
		return max
	default:
		return 0
	}
}

// Pane is a persisted Explore chart configuration.
type Pane struct {
	ID        uuid.UUID     `json:"id"`
	AccountID uuid.UUID     `json:"account_id"`
	ScopeType PaneScopeType `json:"scope_type"`
	ScopeID   uuid.UUID     `json:"scope_id"`
	Name      string        `json:"name"`
	Config    PaneConfig    `json:"config"`
	// Position orders the panes of a scope, ascending (ties fall back on CreatedAt).
	Position int       `json:"position"`
	Width    PaneWidth `json:"width"`
	// Public shows the pane to anonymous visitors of its trigger when the trigger is
	// public. Opt-in, trigger-scoped panes only; false by default.
	Public    bool      `json:"public"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewPane creates a new pane owned by an account.
func NewPane(accountID uuid.UUID, scopeType PaneScopeType, scopeID uuid.UUID, name string, config PaneConfig) *Pane {
	now := time.Now()
	return &Pane{
		ID:        uuid.New(),
		AccountID: accountID,
		ScopeType: scopeType,
		ScopeID:   scopeID,
		Name:      name,
		Config:    config,
		Width:     DefaultPaneWidth(config.Viz),
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// DefaultPaneWidth is the width a new pane starts with: the map has always spanned
// the whole row, every other viz takes half of it.
func DefaultPaneWidth(viz PaneViz) PaneWidth {
	if viz == PaneVizMap {
		return PaneWidthFull
	}
	return PaneWidthHalf
}
