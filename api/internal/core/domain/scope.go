package domain

import (
	"strings"
)

// Scope format: <resource>:<action>:<target>
// Examples:
//   - trigger:write:*          (write to all triggers)
//   - trigger:write:uuid-123   (write to specific trigger)
//   - trigger:read:*           (read all triggers)
//   - trigger:create:*         (create triggers, wildcard target only; implied by manage)
//   - trigger:manage:*         (create/update/delete triggers)
//   - trigger:stats:*          (view trigger statistics)
//   - trigger:share:*          (manage trigger sharing/invitations)
//   - trigger:transfer:*       (transfer trigger ownership)
//   - key:manage:*             (manage API keys)
//   - tenant:read:*            (read tenant info)
//   - tenant:write:uuid-123    (modify specific tenant)
//   - tenant:delete:uuid-123   (delete specific tenant)
//   - tenant:admin:uuid-123    (full admin on specific tenant)
//   - tenant:member:read:uuid  (read members of tenant)
//   - tenant:member:write:uuid (invite/modify members)
//   - tenant:member:delete:uuid (remove members)

const (
	ScopeWildcard = "*"
)

// Note: Resource and Action constants are defined in permission.go

// ParseScope splits a scope string into its components.
// Regular format: resource:action:target (3 parts)
// Tenant member format: tenant:member:action:targetID (4 parts) — returns
// resource="tenant", action="member:<action>", target=targetID.
func ParseScope(scope string) (resource, action, target string) {
	parts := strings.Split(scope, ":")
	if len(parts) < 3 {
		return "", "", ""
	}
	// Handle 4-part tenant member scopes: tenant:member:<action>:<tenantID>
	if len(parts) == 4 && parts[0] == string(ResourceTenant) && parts[1] == "member" {
		return parts[0], parts[1] + ":" + parts[2], parts[3]
	}
	return parts[0], parts[1], parts[2]
}

// BuildScope creates a scope string from components
func BuildScope(resource, action, target string) string {
	return resource + ":" + action + ":" + target
}

// matchScopeAction checks if an available action satisfies a required action.
// For composite actions like "member:read", it checks that both the prefix
// ("member") and the inner action ("read") satisfy the requirement.
func matchScopeAction(available, required string) bool {
	availParts := strings.SplitN(available, ":", 2)
	reqParts := strings.SplitN(required, ":", 2)

	// Both must be either composite or both simple
	availComposite := len(availParts) == 2
	reqComposite := len(reqParts) == 2

	if availComposite && reqComposite {
		// Both composite: prefixes must match, inner actions use hierarchy
		if availParts[0] != reqParts[0] {
			return false
		}
		return ImpliesAction(Action(availParts[1]), Action(reqParts[1]))
	}
	if !availComposite && !reqComposite {
		// Both simple: use hierarchy directly
		return ImpliesAction(Action(available), Action(required))
	}
	// Mismatch: one composite, one simple — no match
	return false
}

// MatchScope checks if any of the available scopes match the required scope
// Supports wildcard matching and action hierarchy:
//   - trigger:write:* matches trigger:write:uuid-123
//   - trigger:write:uuid-123 only matches trigger:write:uuid-123
//   - trigger:manage:* matches trigger:read:uuid-123 (manage implies read)
//   - trigger:admin:* matches trigger:hit:uuid-123 (admin implies hit)
//   - tenant:member:write:* matches tenant:member:read:uuid-123 (member:write implies member:read)
func MatchScope(availableScopes []string, required string) bool {
	reqResource, reqAction, reqTarget := ParseScope(required)
	if reqResource == "" {
		return false
	}

	for _, scope := range availableScopes {
		resource, action, target := ParseScope(scope)

		// Resource must match
		if resource != reqResource {
			continue
		}

		// Action must match (using hierarchy: manage implies read, etc.)
		if !matchScopeAction(action, reqAction) {
			continue
		}

		// Target: wildcard matches anything, otherwise must be exact
		if target == ScopeWildcard || target == reqTarget {
			return true
		}
	}

	return false
}

// Common scope builders
func ScopeTriggerWrite(triggerID string) string {
	return BuildScope("trigger", "write", triggerID)
}

func ScopeTriggerWriteAll() string {
	return BuildScope("trigger", "write", ScopeWildcard)
}

func ScopeTriggerRead(triggerID string) string {
	return BuildScope("trigger", "read", triggerID)
}

func ScopeTriggerReadAll() string {
	return BuildScope("trigger", "read", ScopeWildcard)
}

func ScopeTriggerCreateAll() string {
	return BuildScope(string(ResourceTrigger), string(ActionCreate), ScopeWildcard)
}

func ScopeTriggerManage() string {
	return BuildScope("trigger", "manage", ScopeWildcard)
}

func ScopeKeyManage() string {
	return BuildScope("key", "manage", ScopeWildcard)
}

// Trigger-specific scope builders
func ScopeTriggerStats(triggerID string) string {
	return BuildScope(string(ResourceTrigger), string(ActionStats), triggerID)
}

func ScopeTriggerStatsAll() string {
	return BuildScope(string(ResourceTrigger), string(ActionStats), ScopeWildcard)
}

func ScopeTriggerShare(triggerID string) string {
	return BuildScope(string(ResourceTrigger), string(ActionShare), triggerID)
}

func ScopeTriggerShareAll() string {
	return BuildScope(string(ResourceTrigger), string(ActionShare), ScopeWildcard)
}

func ScopeTriggerDelete(triggerID string) string {
	return BuildScope(string(ResourceTrigger), string(ActionDelete), triggerID)
}

func ScopeTriggerDeleteAll() string {
	return BuildScope(string(ResourceTrigger), string(ActionDelete), ScopeWildcard)
}

func ScopeTriggerTransfer(triggerID string) string {
	return BuildScope(string(ResourceTrigger), string(ActionTransfer), triggerID)
}

func ScopeTriggerTransferAll() string {
	return BuildScope(string(ResourceTrigger), string(ActionTransfer), ScopeWildcard)
}

func ScopeTriggerHit(triggerID string) string {
	return BuildScope(string(ResourceTrigger), string(ActionHit), triggerID)
}

func ScopeTriggerHitAll() string {
	return BuildScope(string(ResourceTrigger), string(ActionHit), ScopeWildcard)
}

// Tenant scope builders
func ScopeTenantRead(tenantID string) string {
	return BuildScope(string(ResourceTenant), string(ActionRead), tenantID)
}

func ScopeTenantReadAll() string {
	return BuildScope(string(ResourceTenant), string(ActionRead), ScopeWildcard)
}

func ScopeTenantWrite(tenantID string) string {
	return BuildScope(string(ResourceTenant), string(ActionWrite), tenantID)
}

func ScopeTenantWriteAll() string {
	return BuildScope(string(ResourceTenant), string(ActionWrite), ScopeWildcard)
}

func ScopeTenantDelete(tenantID string) string {
	return BuildScope(string(ResourceTenant), string(ActionDelete), tenantID)
}

func ScopeTenantAdmin(tenantID string) string {
	return BuildScope(string(ResourceTenant), string(ActionAdmin), tenantID)
}

func ScopeTenantAdminAll() string {
	return BuildScope(string(ResourceTenant), string(ActionAdmin), ScopeWildcard)
}

// Tenant member scope builders (format: tenant:member:<action>:<tenantID>)
func ScopeTenantMemberRead(tenantID string) string {
	return "tenant:member:" + string(ActionRead) + ":" + tenantID
}

func ScopeTenantMemberReadAll() string {
	return "tenant:member:" + string(ActionRead) + ":" + ScopeWildcard
}

func ScopeTenantMemberWrite(tenantID string) string {
	return "tenant:member:" + string(ActionWrite) + ":" + tenantID
}

func ScopeTenantMemberWriteAll() string {
	return "tenant:member:" + string(ActionWrite) + ":" + ScopeWildcard
}

func ScopeTenantMemberDelete(tenantID string) string {
	return "tenant:member:" + string(ActionDelete) + ":" + tenantID
}

func ScopeTenantMemberDeleteAll() string {
	return "tenant:member:" + string(ActionDelete) + ":" + ScopeWildcard
}

// Group scope builders
func ScopeGroupRead(groupID string) string {
	return BuildScope(string(ResourceGroup), string(ActionRead), groupID)
}
func ScopeGroupReadAll() string {
	return BuildScope(string(ResourceGroup), string(ActionRead), ScopeWildcard)
}
func ScopeGroupManage() string {
	return BuildScope(string(ResourceGroup), string(ActionManage), ScopeWildcard)
}
func ScopeGroupStats(groupID string) string {
	return BuildScope(string(ResourceGroup), string(ActionStats), groupID)
}
func ScopeGroupStatsAll() string {
	return BuildScope(string(ResourceGroup), string(ActionStats), ScopeWildcard)
}

// ValidateScopes checks if all provided scopes are valid
func ValidateScopes(scopes []string) bool {
	// Derive the lookup from the canonical ResourceActions map so there is a
	// single source of truth for which actions are valid per resource.
	validActions := make(map[Resource]map[Action]bool, len(ResourceActions))
	for resource, actions := range ResourceActions {
		set := make(map[Action]bool, len(actions))
		for _, action := range actions {
			set[action] = true
		}
		validActions[resource] = set
	}

	// Valid inner actions for the 4-part tenant:member:<action>:<tenantID>
	// form. This is a composite action on the tenant resource, not a standalone
	// resource, so it is handled as an explicit special case.
	validMemberActions := map[Action]bool{
		ActionRead:   true,
		ActionWrite:  true,
		ActionDelete: true,
	}

	for _, scope := range scopes {
		parts := strings.Split(scope, ":")
		if len(parts) < 3 {
			return false
		}

		resource := parts[0]
		action := parts[1]
		target := parts[2]

		if resource == "" || action == "" || target == "" {
			return false
		}

		// Handle tenant:member:* scopes specially
		if resource == string(ResourceTenant) && action == "member" {
			if len(parts) < 4 {
				return false
			}
			memberAction := parts[2]
			if !validMemberActions[Action(memberAction)] {
				return false
			}
			// The trailing tenantID must be present (wildcard or concrete ID).
			// Empty here means the scope can never match, so reject it.
			if parts[3] == "" {
				return false
			}
			continue
		}

		actions, ok := validActions[Resource(resource)]
		if !ok {
			return false
		}

		if !actions[Action(action)] {
			return false
		}

		// create applies to POST /triggers, which has no trigger id: only the
		// wildcard target can ever match, a specific id would be a dead scope.
		if Action(action) == ActionCreate && target != ScopeWildcard {
			return false
		}
	}

	return true
}

// ExtractTriggerIDsFromScopes returns all specific trigger IDs referenced in scopes
// Wildcard scopes (*) are ignored since they don't reference specific triggers
func ExtractTriggerIDsFromScopes(scopes []string) []string {
	var triggerIDs []string
	seen := make(map[string]bool)

	for _, scope := range scopes {
		resource, _, target := ParseScope(scope)
		// Only extract from trigger scopes with specific IDs (not wildcards)
		if resource == "trigger" && target != "" && target != ScopeWildcard {
			if !seen[target] {
				triggerIDs = append(triggerIDs, target)
				seen[target] = true
			}
		}
	}

	return triggerIDs
}
