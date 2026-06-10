package domain

import "testing"

func TestParseScope(t *testing.T) {
	tests := []struct {
		name         string
		scope        string
		wantResource string
		wantAction   string
		wantTarget   string
	}{
		{
			name:         "valid scope with wildcard",
			scope:        "trigger:read:*",
			wantResource: "trigger",
			wantAction:   "read",
			wantTarget:   "*",
		},
		{
			name:         "valid scope with UUID",
			scope:        "trigger:write:123e4567-e89b-12d3-a456-426614174000",
			wantResource: "trigger",
			wantAction:   "write",
			wantTarget:   "123e4567-e89b-12d3-a456-426614174000",
		},
		{
			name:         "invalid scope - too few parts",
			scope:        "trigger:read",
			wantResource: "",
			wantAction:   "",
			wantTarget:   "",
		},
		{
			name:         "empty scope",
			scope:        "",
			wantResource: "",
			wantAction:   "",
			wantTarget:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resource, action, target := ParseScope(tt.scope)
			if resource != tt.wantResource {
				t.Errorf("ParseScope() resource = %v, want %v", resource, tt.wantResource)
			}
			if action != tt.wantAction {
				t.Errorf("ParseScope() action = %v, want %v", action, tt.wantAction)
			}
			if target != tt.wantTarget {
				t.Errorf("ParseScope() target = %v, want %v", target, tt.wantTarget)
			}
		})
	}
}

func TestMatchScope(t *testing.T) {
	tests := []struct {
		name            string
		availableScopes []string
		required        string
		want            bool
	}{
		// Basic exact matching
		{
			name:            "exact match",
			availableScopes: []string{"trigger:read:uuid-123"},
			required:        "trigger:read:uuid-123",
			want:            true,
		},
		{
			name:            "no match - different target",
			availableScopes: []string{"trigger:read:uuid-123"},
			required:        "trigger:read:uuid-456",
			want:            false,
		},
		{
			name:            "no match - different action",
			availableScopes: []string{"trigger:read:uuid-123"},
			required:        "trigger:write:uuid-123",
			want:            false,
		},
		{
			name:            "no match - different resource",
			availableScopes: []string{"trigger:read:uuid-123"},
			required:        "tenant:read:uuid-123",
			want:            false,
		},

		// Wildcard matching
		{
			name:            "wildcard matches specific target",
			availableScopes: []string{"trigger:read:*"},
			required:        "trigger:read:uuid-123",
			want:            true,
		},
		{
			name:            "specific target does not match other target",
			availableScopes: []string{"trigger:read:uuid-123"},
			required:        "trigger:read:uuid-456",
			want:            false,
		},

		// ACTION HIERARCHY TESTS
		{
			name:            "manage implies read",
			availableScopes: []string{"trigger:manage:*"},
			required:        "trigger:read:uuid-123",
			want:            true,
		},
		{
			name:            "manage implies write",
			availableScopes: []string{"trigger:manage:*"},
			required:        "trigger:write:uuid-123",
			want:            true,
		},
		{
			name:            "manage implies hit",
			availableScopes: []string{"trigger:manage:*"},
			required:        "trigger:hit:uuid-123",
			want:            true,
		},
		{
			name:            "manage implies stats",
			availableScopes: []string{"trigger:manage:*"},
			required:        "trigger:stats:uuid-123",
			want:            true,
		},
		{
			name:            "manage implies delete",
			availableScopes: []string{"trigger:manage:*"},
			required:        "trigger:delete:uuid-123",
			want:            true,
		},
		{
			name:            "manage implies share",
			availableScopes: []string{"trigger:manage:*"},
			required:        "trigger:share:uuid-123",
			want:            true,
		},
		{
			name:            "manage implies transfer",
			availableScopes: []string{"trigger:manage:*"},
			required:        "trigger:transfer:uuid-123",
			want:            true,
		},
		{
			name:            "admin implies read",
			availableScopes: []string{"trigger:admin:*"},
			required:        "trigger:read:uuid-123",
			want:            true,
		},
		{
			name:            "admin implies hit",
			availableScopes: []string{"trigger:admin:*"},
			required:        "trigger:hit:uuid-123",
			want:            true,
		},
		{
			name:            "write implies read",
			availableScopes: []string{"trigger:write:*"},
			required:        "trigger:read:uuid-123",
			want:            true,
		},
		{
			name:            "write does NOT imply hit",
			availableScopes: []string{"trigger:write:*"},
			required:        "trigger:hit:uuid-123",
			want:            false,
		},
		{
			name:            "read does NOT imply write",
			availableScopes: []string{"trigger:read:*"},
			required:        "trigger:write:uuid-123",
			want:            false,
		},
		{
			name:            "hit does NOT imply read",
			availableScopes: []string{"trigger:hit:*"},
			required:        "trigger:read:uuid-123",
			want:            false,
		},
		{
			name:            "delete implies write (transitive)",
			availableScopes: []string{"trigger:delete:*"},
			required:        "trigger:write:uuid-123",
			want:            true,
		},
		{
			name:            "delete implies read (transitive through write)",
			availableScopes: []string{"trigger:delete:*"},
			required:        "trigger:read:uuid-123",
			want:            true,
		},

		// Multiple scopes
		{
			name:            "match from multiple scopes",
			availableScopes: []string{"trigger:read:*", "trigger:write:uuid-123"},
			required:        "trigger:write:uuid-123",
			want:            true,
		},
		{
			name:            "no match from multiple scopes",
			availableScopes: []string{"trigger:read:*", "trigger:write:uuid-123"},
			required:        "trigger:delete:uuid-123",
			want:            false,
		},

		// Tenant scopes with hierarchy
		{
			name:            "tenant admin implies read",
			availableScopes: []string{"tenant:admin:*"},
			required:        "tenant:read:uuid-123",
			want:            true,
		},
		{
			name:            "tenant admin implies write",
			availableScopes: []string{"tenant:admin:*"},
			required:        "tenant:write:uuid-123",
			want:            true,
		},
		{
			name:            "tenant admin implies delete",
			availableScopes: []string{"tenant:admin:*"},
			required:        "tenant:delete:uuid-123",
			want:            true,
		},

		// Edge cases
		{
			name:            "empty available scopes",
			availableScopes: []string{},
			required:        "trigger:read:uuid-123",
			want:            false,
		},
		{
			name:            "invalid required scope",
			availableScopes: []string{"trigger:read:*"},
			required:        "invalid",
			want:            false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MatchScope(tt.availableScopes, tt.required); got != tt.want {
				t.Errorf("MatchScope(%v, %v) = %v, want %v", tt.availableScopes, tt.required, got, tt.want)
			}
		})
	}
}

func TestBuildScope(t *testing.T) {
	tests := []struct {
		name     string
		resource string
		action   string
		target   string
		want     string
	}{
		{
			name:     "build trigger read scope",
			resource: "trigger",
			action:   "read",
			target:   "*",
			want:     "trigger:read:*",
		},
		{
			name:     "build trigger write scope with UUID",
			resource: "trigger",
			action:   "write",
			target:   "uuid-123",
			want:     "trigger:write:uuid-123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BuildScope(tt.resource, tt.action, tt.target); got != tt.want {
				t.Errorf("BuildScope() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseScope_TenantMember(t *testing.T) {
	tests := []struct {
		name         string
		scope        string
		wantResource string
		wantAction   string
		wantTarget   string
	}{
		{
			name:         "tenant member read scope",
			scope:        "tenant:member:read:uuid-123",
			wantResource: "tenant",
			wantAction:   "member:read",
			wantTarget:   "uuid-123",
		},
		{
			name:         "tenant member write scope with wildcard",
			scope:        "tenant:member:write:*",
			wantResource: "tenant",
			wantAction:   "member:write",
			wantTarget:   "*",
		},
		{
			name:         "tenant member delete scope",
			scope:        "tenant:member:delete:uuid-456",
			wantResource: "tenant",
			wantAction:   "member:delete",
			wantTarget:   "uuid-456",
		},
		{
			name:         "regular tenant scope unaffected",
			scope:        "tenant:admin:*",
			wantResource: "tenant",
			wantAction:   "admin",
			wantTarget:   "*",
		},
		{
			name:         "regular trigger scope unaffected",
			scope:        "trigger:read:uuid-789",
			wantResource: "trigger",
			wantAction:   "read",
			wantTarget:   "uuid-789",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resource, action, target := ParseScope(tt.scope)
			if resource != tt.wantResource {
				t.Errorf("ParseScope() resource = %v, want %v", resource, tt.wantResource)
			}
			if action != tt.wantAction {
				t.Errorf("ParseScope() action = %v, want %v", action, tt.wantAction)
			}
			if target != tt.wantTarget {
				t.Errorf("ParseScope() target = %v, want %v", target, tt.wantTarget)
			}
		})
	}
}

func TestMatchScope_TenantMember(t *testing.T) {
	tests := []struct {
		name            string
		availableScopes []string
		required        string
		want            bool
	}{
		{
			name:            "exact tenant member read match",
			availableScopes: []string{"tenant:member:read:uuid-123"},
			required:        "tenant:member:read:uuid-123",
			want:            true,
		},
		{
			name:            "tenant member wildcard matches specific",
			availableScopes: []string{"tenant:member:read:*"},
			required:        "tenant:member:read:uuid-123",
			want:            true,
		},
		{
			name:            "tenant member write implies read",
			availableScopes: []string{"tenant:member:write:*"},
			required:        "tenant:member:read:uuid-123",
			want:            true,
		},
		{
			name:            "tenant member delete implies write and read",
			availableScopes: []string{"tenant:member:delete:*"},
			required:        "tenant:member:read:uuid-123",
			want:            true,
		},
		{
			name:            "tenant member read does NOT imply write",
			availableScopes: []string{"tenant:member:read:*"},
			required:        "tenant:member:write:uuid-123",
			want:            false,
		},
		{
			name:            "tenant member read does NOT match tenant admin",
			availableScopes: []string{"tenant:member:read:*"},
			required:        "tenant:admin:uuid-123",
			want:            false,
		},
		{
			name:            "tenant admin does NOT match tenant member read",
			availableScopes: []string{"tenant:admin:*"},
			required:        "tenant:member:read:uuid-123",
			want:            false,
		},
		{
			name:            "tenant member write does NOT match trigger write",
			availableScopes: []string{"tenant:member:write:*"},
			required:        "trigger:write:uuid-123",
			want:            false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MatchScope(tt.availableScopes, tt.required); got != tt.want {
				t.Errorf("MatchScope(%v, %v) = %v, want %v", tt.availableScopes, tt.required, got, tt.want)
			}
		})
	}
}

func TestImpliesAction(t *testing.T) {
	tests := []struct {
		name     string
		held     Action
		required Action
		want     bool
	}{
		// Same action
		{"read implies read", ActionRead, ActionRead, true},
		{"write implies write", ActionWrite, ActionWrite, true},
		{"manage implies manage", ActionManage, ActionManage, true},

		// Manage implies everything
		{"manage implies read", ActionManage, ActionRead, true},
		{"manage implies write", ActionManage, ActionWrite, true},
		{"manage implies delete", ActionManage, ActionDelete, true},
		{"manage implies hit", ActionManage, ActionHit, true},
		{"manage implies stats", ActionManage, ActionStats, true},
		{"manage implies share", ActionManage, ActionShare, true},
		{"manage implies transfer", ActionManage, ActionTransfer, true},
		{"manage implies admin", ActionManage, ActionAdmin, true},

		// Admin implies most things
		{"admin implies read", ActionAdmin, ActionRead, true},
		{"admin implies write", ActionAdmin, ActionWrite, true},
		{"admin implies delete", ActionAdmin, ActionDelete, true},
		{"admin implies hit", ActionAdmin, ActionHit, true},
		{"admin implies stats", ActionAdmin, ActionStats, true},
		{"admin implies share", ActionAdmin, ActionShare, true},
		{"admin does NOT imply manage", ActionAdmin, ActionManage, false},
		{"admin does NOT imply transfer", ActionAdmin, ActionTransfer, false},

		// Write implies read
		{"write implies read", ActionWrite, ActionRead, true},
		{"write does NOT imply hit", ActionWrite, ActionHit, false},
		{"write does NOT imply manage", ActionWrite, ActionManage, false},

		// Delete implies write and read (transitive)
		{"delete implies write", ActionDelete, ActionWrite, true},
		{"delete implies read (transitive)", ActionDelete, ActionRead, true},

		// Stats implies read
		{"stats implies read", ActionStats, ActionRead, true},
		{"stats does NOT imply write", ActionStats, ActionWrite, false},

		// Share implies read
		{"share implies read", ActionShare, ActionRead, true},
		{"share does NOT imply write", ActionShare, ActionWrite, false},

		// Hit is standalone
		{"hit does NOT imply read", ActionHit, ActionRead, false},
		{"hit does NOT imply write", ActionHit, ActionWrite, false},

		// Read doesn't imply anything else
		{"read does NOT imply write", ActionRead, ActionWrite, false},
		{"read does NOT imply hit", ActionRead, ActionHit, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ImpliesAction(tt.held, tt.required); got != tt.want {
				t.Errorf("ImpliesAction(%v, %v) = %v, want %v", tt.held, tt.required, got, tt.want)
			}
		})
	}
}
