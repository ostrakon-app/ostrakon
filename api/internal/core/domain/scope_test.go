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

func TestValidateScopes(t *testing.T) {
	tests := []struct {
		name   string
		scopes []string
		want   bool
	}{
		// Valid trigger scopes
		{"trigger read wildcard", []string{"trigger:read:*"}, true},
		{"trigger read id", []string{"trigger:read:uuid-123"}, true},
		{"trigger write wildcard", []string{"trigger:write:*"}, true},
		{"trigger write id", []string{"trigger:write:uuid-123"}, true},
		{"trigger manage wildcard", []string{"trigger:manage:*"}, true},
		{"trigger hit wildcard", []string{"trigger:hit:*"}, true},
		{"trigger stats wildcard", []string{"trigger:stats:*"}, true},
		{"trigger share wildcard", []string{"trigger:share:*"}, true},
		{"trigger delete wildcard", []string{"trigger:delete:*"}, true},
		{"trigger transfer wildcard", []string{"trigger:transfer:*"}, true},

		// Valid key scopes
		{"key manage wildcard", []string{"key:manage:*"}, true},

		// Valid tenant scopes
		{"tenant read wildcard", []string{"tenant:read:*"}, true},
		{"tenant write wildcard", []string{"tenant:write:*"}, true},
		{"tenant delete wildcard", []string{"tenant:delete:*"}, true},
		{"tenant admin wildcard", []string{"tenant:admin:*"}, true},

		// Valid tenant member scopes (4-part composite form)
		{"tenant member read wildcard", []string{"tenant:member:read:*"}, true},
		{"tenant member write wildcard", []string{"tenant:member:write:*"}, true},
		{"tenant member delete wildcard", []string{"tenant:member:delete:*"}, true},
		{"tenant member read id", []string{"tenant:member:read:uuid-123"}, true},
		{"tenant member read uuid", []string{"tenant:member:read:123e4567-e89b-12d3-a456-426614174000"}, true},

		// Valid group scopes
		{"group read wildcard", []string{"group:read:*"}, true},
		{"group write wildcard", []string{"group:write:*"}, true},
		{"group delete wildcard", []string{"group:delete:*"}, true},
		{"group manage wildcard", []string{"group:manage:*"}, true},
		{"group stats wildcard", []string{"group:stats:*"}, true},

		// Multiple valid scopes
		{"multiple valid scopes", []string{"trigger:read:*", "trigger:write:*", "group:manage:*"}, true},

		// Removed key actions
		{"key read rejected", []string{"key:read:*"}, false},
		{"key write rejected", []string{"key:write:*"}, false},
		{"key delete rejected", []string{"key:delete:*"}, false},

		// Removed account resource
		{"account read rejected", []string{"account:read:*"}, false},
		{"account write rejected", []string{"account:write:*"}, false},
		{"account delete rejected", []string{"account:delete:*"}, false},
		{"account manage rejected", []string{"account:manage:*"}, false},

		// Never-valid standalone member resource
		{"member read rejected", []string{"member:read:*"}, false},
		{"member write rejected", []string{"member:write:*"}, false},

		// Invalid actions on valid resources
		{"trigger admin rejected", []string{"trigger:admin:*"}, false},
		{"trigger unknown action rejected", []string{"trigger:foo:*"}, false},
		{"tenant manage rejected", []string{"tenant:manage:*"}, false},
		{"group admin rejected", []string{"group:admin:*"}, false},
		{"tenant member manage rejected", []string{"tenant:member:manage:*"}, false},

		// Malformed scopes
		{"empty scope rejected", []string{""}, false},
		{"too few parts rejected", []string{"trigger:read"}, false},
		{"empty resource rejected", []string{":read:*"}, false},
		{"empty action rejected", []string{"trigger::*"}, false},
		{"empty target rejected", []string{"trigger:read:"}, false},
		{"unknown resource rejected", []string{"unknown:read:*"}, false},
		{"tenant member too few parts rejected", []string{"tenant:member:read"}, false},
		{"tenant member empty target rejected", []string{"tenant:member:read:"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateScopes(tt.scopes); got != tt.want {
				t.Errorf("ValidateScopes(%v) = %v, want %v", tt.scopes, got, tt.want)
			}
		})
	}
}

// TestValidateScopesConsistentWithResourceActions pins the single source of
// truth: every resource/action pair in ResourceActions must be accepted by
// ValidateScopes. The 4-part tenant:member:* form is a special case and is not
// covered here.
func TestValidateScopesConsistentWithResourceActions(t *testing.T) {
	for resource, actions := range ResourceActions {
		for _, action := range actions {
			scope := BuildScope(string(resource), string(action), ScopeWildcard)
			if !ValidateScopes([]string{scope}) {
				t.Errorf("ValidateScopes rejected %q, but ResourceActions lists it as valid", scope)
			}
		}
	}
}

func TestTriggerCreateScope(t *testing.T) {
	create := ScopeTriggerCreateAll()
	if create != "trigger:create:*" {
		t.Fatalf("ScopeTriggerCreateAll() = %q", create)
	}

	t.Run("create implies nothing else", func(t *testing.T) {
		for _, required := range []Action{ActionRead, ActionHit, ActionDelete, ActionWrite, ActionStats, ActionShare, ActionTransfer, ActionManage} {
			if ImpliesAction(ActionCreate, required) {
				t.Errorf("create must not imply %s", required)
			}
			if MatchScope([]string{create}, BuildScope("trigger", string(required), "abc")) {
				t.Errorf("trigger:create:* must not match trigger:%s:abc", required)
			}
			p := &Permission{Resource: ResourceTrigger, Action: ActionCreate, Target: ScopeWildcard}
			if p.Matches(NewPermission(ResourceTrigger, required, "abc")) {
				t.Errorf("create permission must not match %s", required)
			}
		}
	})

	t.Run("manage implies create", func(t *testing.T) {
		if !ImpliesAction(ActionManage, ActionCreate) {
			t.Error("manage must imply create")
		}
		if !MatchScope([]string{ScopeTriggerManage()}, create) {
			t.Error("trigger:manage:* must match trigger:create:*")
		}
		p := &Permission{Resource: ResourceTrigger, Action: ActionManage, Target: ScopeWildcard}
		if !p.Matches(NewPermission(ResourceTrigger, ActionCreate, ScopeWildcard)) {
			t.Error("manage permission must match create")
		}
	})

	t.Run("nothing but manage and create grants create", func(t *testing.T) {
		for _, held := range []Action{ActionRead, ActionWrite, ActionDelete, ActionHit, ActionStats, ActionShare, ActionTransfer, ActionAdmin} {
			if MatchScope([]string{BuildScope("trigger", string(held), ScopeWildcard)}, create) {
				t.Errorf("trigger:%s:* must not grant trigger:create:*", held)
			}
		}
	})

	t.Run("a specific target never grants the wildcard", func(t *testing.T) {
		if MatchScope([]string{"trigger:create:abc"}, create) {
			t.Error("trigger:create:abc must not match trigger:create:*")
		}
	})

	t.Run("validation accepts the wildcard only", func(t *testing.T) {
		if !ValidateScopes([]string{create}) {
			t.Error("trigger:create:* must be valid")
		}
		if ValidateScopes([]string{"trigger:create:123e4567-e89b-12d3-a456-426614174000"}) {
			t.Error("trigger:create:<id> must be rejected")
		}
		if ValidateScopes([]string{"tenant:create:*"}) || ValidateScopes([]string{"group:create:*"}) {
			t.Error("create is a trigger action only")
		}
	})
}
